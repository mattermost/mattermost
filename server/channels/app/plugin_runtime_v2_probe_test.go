// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const probePluginID = "com.example.probe"

var probeScopes = []string{"posts:read", "files:read", "users:read", "channels:read", "teams:read", "reactions:read", "properties:read"}

type hookProbe struct {
	mu    sync.Mutex
	calls map[string]int
}

func (p *hookProbe) record(hook string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls[hook]++
}

func (p *hookProbe) count(hook string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[hook]
}

func (p *hookProbe) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = map[string]int{}
}

// server returns a v2 plugin server that records every hook it receives.
func (p *hookProbe) server() *sdk.Server {
	srv := sdk.NewServer(nil)
	message := func(hook string) func(context.Context, *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		return func(context.Context, *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
			p.record(hook)
			return &sdk.MessageHookResponse{}, nil
		}
	}
	channel := func(hook string) func(context.Context, *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
		return func(context.Context, *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
			p.record(hook)
			return &sdk.ChannelHookResponse{}, nil
		}
	}
	srv.OnMessageWillBePosted(message(sdk.HookMessageWillBePosted))
	srv.OnMessageWillBeUpdated(message(sdk.HookMessageWillBeUpdated))
	srv.OnMessageHasBeenPosted(func(context.Context, *sdk.MessageHookRequest) error {
		p.record(sdk.HookMessageHasBeenPosted)
		return nil
	})
	srv.OnMessageHasBeenUpdated(func(context.Context, *sdk.MessageHookRequest) error {
		p.record(sdk.HookMessageHasBeenUpdated)
		return nil
	})
	srv.OnValidateMessage(func(context.Context, *sdk.MessageHookRequest) (*sdk.ValidationResponse, error) {
		p.record(sdk.HookValidateMessage)
		return &sdk.ValidationResponse{Allow: true}, nil
	})
	srv.OnExecuteCommand(func(context.Context, *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
		p.record(sdk.HookExecuteCommand)
		return &sdk.ExecuteCommandResponse{Text: "ok"}, nil
	})
	srv.OnEntityLookup(func(context.Context, *sdk.EntityLookupRequest) (*sdk.EntityLookupResponse, error) {
		p.record(sdk.HookEntityLookup)
		return &sdk.EntityLookupResponse{}, nil
	})
	srv.OnDeliverEvent(func(_ context.Context, req *sdk.DeliverEventRequest) (*sdk.DeliverEventResponse, error) {
		p.record(req.EventType)
		return &sdk.DeliverEventResponse{Ack: true}, nil
	})
	srv.OnConfigurationChange(func(context.Context) error {
		p.record(sdk.HookOnConfigurationChange)
		return nil
	})
	srv.OnInstall(func(context.Context, *sdk.LifecycleRequest) error {
		p.record(sdk.HookOnInstall)
		return nil
	})
	srv.OnReceiveReplicaEvent(func(context.Context, *sdk.ReplicaEvent) error {
		p.record(sdk.HookReceiveReplicaEvent)
		return nil
	})
	srv.OnDeactivate(func(context.Context) error {
		p.record(sdk.HookOnDeactivate)
		return nil
	})
	srv.OnChannelWillBeArchived(channel(sdk.HookChannelWillBeArchived))
	srv.OnChannelWillBeRestored(channel(sdk.HookChannelWillBeRestored))
	srv.OnPropertyValuesHaveBeenUpdated(func(context.Context, *sdk.PropertyValuesUpdatedRequest) error {
		p.record(sdk.HookPropertyValuesHaveBeenUpdated)
		return nil
	})
	srv.OnGenerateSupportData(func(context.Context) (*sdk.SupportDataResponse, error) {
		p.record(sdk.HookGenerateSupportData)
		return &sdk.SupportDataResponse{}, nil
	})
	srv.OnFileWillBeUploaded(func(context.Context, *sdk.FileUploadRequest) (*sdk.FileUploadResponse, error) {
		p.record(sdk.HookFileWillBeUploaded)
		return &sdk.FileUploadResponse{}, nil
	})
	for _, hook := range []string{"UserWillLogIn", "OnSAMLLogin", "ConfigurationWillBeSaved"} {
		srv.HandleHook(hook, func(context.Context, string, []byte) ([]byte, error) {
			p.record(hook)
			return nil, nil
		})
	}
	srv.SetHTTPHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { p.record("ServeHTTP") }))
	return srv
}

func resolverFor(addrs ...string) *transport.EndpointResolver {
	resolver := transport.NewEndpointResolver(transport.ResolverConfig{})
	resolver.UpdateEndpoints(addrs)
	return resolver
}

// serveBridge starts what a runner serves and returns a client for it.
func serveBridge(t *testing.T, pluginID string, cfg transport.BridgeServerConfig) *transport.BridgeClient {
	t.Helper()
	srvReloader, cliReloader := setupMode4MTLSFixtures(t, pluginID, "mm")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(srvReloader.ServerTLSConfig())))
	pb.RegisterBridgeServiceServer(srv, transport.NewBridgeGRPCService(cfg))
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	client := transport.NewBridgeClient(pluginID, registry.SANForPlugin(pluginID, "mm"), cliReloader, resolverFor(ln.Addr().String()))
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func attachRemotePlugin(rt *V2PluginRuntime, mp *managedV2Plugin) {
	mp.state = model.PluginStateRunning
	mp.bundle = &model.BundleInfo{Manifest: mp.manifest}
	mp.hooks = rt.newV2PluginHooks(mp)
	if mp.mode == PluginMode4RemoteV2 {
		rt.discoverV2Implemented(mp)
		mp.unsupportedHooks, mp.unsupportedCloser = rt.newUnsupportedHooks(mp)
	}
	rt.mu.Lock()
	rt.plugins[mp.pluginID] = mp
	rt.mu.Unlock()
	rt.lockPlugin(mp.pluginID)()
}

func attachProbe(t *testing.T, th *TestHelper, mode PluginMode, probe *hookProbe) {
	t.Helper()
	rt := th.App.ch.GetPluginRuntime().V2()
	manifest := &model.Manifest{Id: probePluginID, Name: "Probe", Version: "1.0.0", ProtocolVersion: 2, Permissions: &model.ManifestPermissions{APIScopes: probeScopes}}
	var hooks []string
	for name := range hookDispatchByName {
		if hookSupported(name, mode) {
			hooks = append(hooks, name)
		}
	}

	switch mode {
	case PluginMode2RemoteRunner:
		dispatch := plugin.NewHooksDispatcher(plugin.NewNoopHooks(), hooks)
		call := func(ctx context.Context, method string, payload []byte) ([]byte, error) {
			probe.record(strings.TrimPrefix(method, "Plugin."))
			return dispatch(ctx, method, payload)
		}
		mp := &managedV2Plugin{pluginID: probePluginID, mode: mode, manifest: manifest, implemented: map[string]bool{}}
		mp.bridgeClient = serveBridge(t, probePluginID, transport.BridgeServerConfig{
			MetricsHandler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { probe.record("ServeMetrics") }),
			UploadHandler: func(_ context.Context, arguments []byte, file io.Reader, output io.Writer) ([]byte, error) {
				probe.record("FileWillBeUploaded")
				return plugin.ServeFileWillBeUploaded(plugin.NewNoopHooks(), arguments, file, output)
			},
		})
		for _, hook := range hooks {
			mp.implemented[hook] = true
		}
		mp.mode2Hooks, mp.mode2HooksErr, mp.mode2Closer = plugin.NewRPCClientHooks(call, th.Server.Log(), hooks)
		mp.httpProxy = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { probe.record("ServeHTTP") })
		attachRemotePlugin(rt, mp)
	case PluginMode3LocalUDS:
		manifest.Hooks = hooks
		sock := filepath.Join(t.TempDir(), "p.sock")
		srv := probe.server()
		require.NoError(t, srv.Activate(t.Context()))
		go func() { _ = srv.ServeUDS(sock) }()
		t.Cleanup(func() { _ = srv.Close() })
		require.NoError(t, rt.AttachExternalUDSPlugin(manifest, sock))
	case PluginMode4RemoteV2:
		manifest.Hooks = hooks
		srvReloader, cliReloader := setupMode4MTLSFixtures(t, probePluginID, "mm")
		srv := probe.server()
		addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader, "mm-core.mm.svc")
		require.NoError(t, err)
		require.NoError(t, srv.Activate(t.Context()))
		t.Cleanup(func() { _ = srv.Drain(context.Background()) })
		th.Server.SyncPluginV2GrantFromManifest(manifest)
		pool := newMode4ClientPool(registry.SANForPlugin(probePluginID, "mm"), cliReloader, resolverFor(addr))
		attachRemotePlugin(rt, &managedV2Plugin{
			pluginID: probePluginID, mode: mode, manifest: manifest, implemented: map[string]bool{},
			mode4Pool: pool, httpProxy: rt.buildMode4StreamingProxy(pool),
		})
	}
}

// probeSteps makes the server do what triggers each hook. Hooks without a step are sent through
// RunMultiHook.
func probeSteps(t *testing.T, th *TestHelper) map[string]func() {
	ok := func(appErr *model.AppError) { t.Helper(); require.Nil(t, appErr) }
	direct := func(call func(plugin.Hooks)) func() {
		return func() {
			hooks, err := th.App.ch.HooksForPlugin(probePluginID)
			require.NoError(t, err)
			call(hooks)
		}
	}
	newPost := func() *model.Post {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "hello",
		}, th.BasicChannel, model.CreatePostFlags{})
		ok(appErr)
		return post
	}
	post, member, leaver := newPost(), th.CreateUser(t), th.CreateUser(t)
	th.LinkUserToTeam(t, member, th.BasicTeam)
	th.LinkUserToTeam(t, leaver, th.BasicTeam)
	outsider, inactive := th.CreateUser(t), th.CreateUser(t)
	channel := th.CreateChannel(t, th.BasicTeam)
	reaction := &model.Reaction{UserId: th.BasicUser.Id, PostId: post.Id, EmojiName: "smile"}
	update := func() {
		edited := post.Clone()
		edited.Message = model.NewId()
		_, _, appErr := th.App.UpdatePost(th.Context, edited, nil)
		ok(appErr)
	}
	login := func() {
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), th.BasicUser, model.LoginOptions{})
		ok(appErr)
	}
	return map[string]func(){
		"MessageWillBePosted":  func() { newPost() },
		"ValidateMessage":      func() { newPost() },
		"MessageHasBeenPosted": func() { newPost() },
		"MessageWillBeUpdated": update, "MessageHasBeenUpdated": update,
		"MessageHasBeenDeleted": func() {
			_, appErr := th.App.DeletePost(th.Context, newPost().Id, th.BasicUser.Id)
			ok(appErr)
		},
		"UserHasBeenCreated": func() { th.CreateUser(t) },
		"UserWillLogIn":      login, "UserHasLoggedIn": login,
		"UserHasBeenDeactivated": func() {
			_, appErr := th.App.UpdateActive(th.Context, inactive, false)
			ok(appErr)
		},
		"UserHasJoinedTeam": func() { th.LinkUserToTeam(t, outsider, th.BasicTeam) },
		"UserHasLeftTeam": func() {
			ok(th.App.RemoveUserFromTeam(th.Context, th.BasicTeam.Id, leaver.Id, th.BasicUser.Id))
		},
		"UserHasJoinedChannel": func() { ok(th.App.JoinChannel(th.Context, th.BasicChannel, member.Id)) },
		"UserHasLeftChannel": func() {
			ok(th.App.RemoveUserFromChannel(th.Context, member.Id, th.BasicUser.Id, th.BasicChannel))
		},
		"ChannelHasBeenCreated": func() { th.CreateChannel(t, th.BasicTeam) },
		"ChannelWillBeArchived": func() { ok(th.App.DeleteChannel(th.Context, channel, th.BasicUser.Id)) },
		"ChannelWillBeRestored": func() {
			archived, appErr := th.App.GetChannel(th.Context, channel.Id)
			ok(appErr)
			_, appErr = th.App.RestoreChannel(th.Context, archived, th.BasicUser.Id, RestoreChannelOptions{})
			ok(appErr)
		},
		"ReactionHasBeenAdded": func() {
			_, appErr := th.App.SaveReactionForPost(th.Context, reaction)
			ok(appErr)
		},
		"ReactionHasBeenRemoved": func() { ok(th.App.DeleteReactionForPost(th.Context, reaction)) },
		"PreferencesHaveChanged": func() {
			ok(th.App.UpdatePreferences(th.Context, th.BasicUser.Id, model.Preferences{{UserId: th.BasicUser.Id, Category: "probe", Name: "a", Value: "b"}}))
		},
		"FileWillBeUploaded": func() {
			_, appErr := th.App.UploadFile(th.Context, []byte("data"), th.BasicChannel.Id, "a.txt")
			ok(appErr)
		},
		"ServeMetrics": func() {
			hooks, err := th.App.ch.HooksForPlugin(probePluginID)
			require.NoError(t, err)
			hooks.ServeMetrics(&plugin.Context{}, httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/metrics", nil))
		},
		"GenerateSupportData": func() { th.App.GenerateSupportPacket(th.Context, &model.SupportPacketOptions{}) },
		"ConfigurationWillBeSaved": func() {
			cfg := th.App.Config().Clone()
			cfg.PluginSettings.PluginStates[probePluginID] = &model.PluginState{Enable: true}
			// Saving this would make the settings listener stop the probe, which has no approval.
			_, err := th.App.ch.RunV2ConfigurationWillBeSaved(cfg, platform.SaveConfigOptions{})
			require.NoError(t, err)
		},
		"OnSAMLLogin": func() { ok(model.AsAppError(th.App.ch.RunV2OnSAMLLogin(&plugin.Context{}, th.BasicUser, nil))) },
		"OnConfigurationChange": func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = model.NewId() })
		},
		"ExecuteCommand": direct(func(h plugin.Hooks) { _, _ = h.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{Command: "/x"}) }),
		"OnInstall":      direct(func(h plugin.Hooks) { _ = h.OnInstall(&plugin.Context{}, model.OnInstallEvent{}) }),
		"EntityLookup": direct(func(h plugin.Hooks) {
			_, _ = h.EntityLookup(&plugin.Context{}, &model.EntityLookupRequest{Type: "a", Value: "b"})
		}),
		"ServeHTTP": direct(func(h plugin.Hooks) {
			h.ServeHTTP(&plugin.Context{}, httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		}),
		"ReceiveReplicaEvent": func() {
			require.NoError(t, th.Server.HandlePluginV2ReplicaEvent(probePluginID, "topic", nil))
		},
		"OnSharedChannelsSyncMsg": direct(func(h plugin.Hooks) { _, _ = h.OnSharedChannelsSyncMsg(&model.SyncMsg{}, &model.RemoteCluster{}) }),
	}
}

func TestEverySupportedHookArrivesOnce(t *testing.T) {
	hookIDs := map[string]int{}
	for id := range plugin.TotalHooksID {
		hookIDs[plugin.HookName(id)] = id
	}

	for _, mode := range []PluginMode{PluginMode2RemoteRunner, PluginMode3LocalUDS, PluginMode4RemoteV2} {
		t.Run(mode.String(), func(t *testing.T) {
			th := Setup(t)
			enablePluginV2Mode3(th)
			th.InitBasic(t)
			env, err := plugin.NewEnvironment(
				func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
				NewDriverImpl(th.Server), t.TempDir(), t.TempDir(), th.App.Log(), nil,
			)
			require.NoError(t, err)
			th.App.ch.SetPluginsEnvironment(env)
			t.Cleanup(th.App.ch.GetPluginRuntime().Shutdown)
			// The settings listener would stop the probe, which has no approval.
			th.App.ch.RemoveConfigListener(th.App.ch.pluginConfigListenerID)
			th.App.ch.pluginConfigListenerID = th.App.ch.AddConfigListener(func(_, _ *model.Config) {
				th.App.ch.GetPluginRuntime().OnConfigurationChange(context.Background())
				th.App.ch.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
					_ = hooks.OnConfigurationChange()
					return true
				}, plugin.OnConfigurationChangeID)
			})

			steps := probeSteps(t, th)
			probe := &hookProbe{calls: map[string]int{}}
			attachProbe(t, th, mode, probe)

			skipped := []string{"OnActivate", "Implemented", "OnDeactivate", sdk.HookDeliverEvent}
			for _, entry := range HookDispatchMatrix() {
				hook := entry.HookName
				if !hookSupported(hook, mode) || slices.Contains(skipped, hook) {
					continue
				}
				probe.reset()
				if step, ok := steps[hook]; ok {
					step()
				} else {
					th.App.ch.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
						method := reflect.ValueOf(hooks).MethodByName(hook)
						args := make([]reflect.Value, method.Type().NumIn())
						for i := range args {
							args[i] = reflect.New(method.Type().In(i)).Elem()
						}
						method.Call(args)
						return true
					}, hookIDs[hook])
				}
				require.Eventually(t, func() bool { return probe.count(hook) > 0 }, 5*time.Second, 5*time.Millisecond, "%s never arrived", hook)
				require.Never(t, func() bool { return probe.count(hook) > 1 }, 50*time.Millisecond, 10*time.Millisecond, "%s arrived twice", hook)
			}

			if mode != PluginMode2RemoteRunner {
				withoutScope := &model.Manifest{Id: probePluginID, Version: "1.0.0", ProtocolVersion: 2, Permissions: &model.ManifestPermissions{APIScopes: []string{"reactions:read"}}}
				th.Server.SyncPluginV2GrantFromManifest(withoutScope)
				probe.reset()
				for _, hook := range []string{"MessageHasBeenPosted", "MessageHasBeenUpdated", "MessageHasBeenDeleted", "ReactionHasBeenAdded"} {
					steps[hook]()
				}
				// The reaction is queued behind the deleted message.
				require.Eventually(t, func() bool { return probe.count("ReactionHasBeenAdded") == 1 }, 5*time.Second, 5*time.Millisecond)
				for hook := range hookDispatchByName {
					if scope := contract.HookScope(hook); scope != "" && scope != "reactions:read" {
						require.Zero(t, probe.count(hook), "%s arrived without %s", hook, scope)
					}
				}

				probe.reset()
				require.True(t, th.App.ch.GetPluginRuntime().Deactivate(probePluginID))
				require.Equal(t, 1, probe.count(sdk.HookOnDeactivate))
			}
		})
	}
}

// breakingReader calls onRead before the third chunk is read.
type breakingReader struct {
	*bytes.Reader
	reads  int
	onRead func()
}

func (r *breakingReader) Read(p []byte) (int, error) {
	r.reads++
	if r.reads == 3 {
		r.onRead()
	}
	return r.Reader.Read(p)
}

func TestFileWillBeUploadedWhenAReplicaDiesMidFile(t *testing.T) {
	const pluginID = "com.example.upload"
	data := bytes.Repeat([]byte("0123456789abcdef"), 64*1024)

	setup := func(t *testing.T, received *atomic.Pointer[[]byte]) plugin.Hooks {
		srvReloader, cliReloader := setupMode4MTLSFixtures(t, pluginID, "mm")
		var addrs []string
		for range 2 {
			srv := sdk.NewServer(nil)
			srv.OnFileWillBeUploaded(func(_ context.Context, req *sdk.FileUploadRequest) (*sdk.FileUploadResponse, error) {
				received.Store(&req.Data)
				return &sdk.FileUploadResponse{Data: bytes.ToUpper(req.Data)}, nil
			})
			addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader, "mm-core.mm.svc")
			require.NoError(t, err)
			require.NoError(t, srv.Activate(t.Context()))
			t.Cleanup(func() { _ = srv.Close() })
			addrs = append(addrs, addr)
		}
		rt := NewV2PluginRuntime(nil, nil)
		t.Cleanup(rt.Shutdown)
		mp := &managedV2Plugin{
			pluginID: pluginID, mode: PluginMode4RemoteV2, implemented: map[string]bool{},
			manifest:  &model.Manifest{Id: pluginID, Hooks: []string{sdk.HookFileWillBeUploaded}, Permissions: &model.ManifestPermissions{APIScopes: []string{"files:read"}}},
			mode4Pool: newMode4ClientPool(registry.SANForPlugin(pluginID, "mm"), cliReloader, resolverFor(addrs...)),
		}
		attachRemotePlugin(rt, mp)
		return mp.hooks
	}
	// failOnce makes the first attempt fail the way a replica that goes away does.
	failOnce := func(t *testing.T, hooks plugin.Hooks) *breakingReader {
		pool := hooks.(*v2PluginHooks).mp.mode4Pool
		return &breakingReader{Reader: bytes.NewReader(data), onRead: func() {
			pool.mu.RLock()
			defer pool.mu.RUnlock()
			for _, cli := range pool.clients {
				_ = cli.Close()
			}
		}}
	}
	info := &model.FileInfo{Id: "f1", Name: "a.txt"}

	t.Run("a file that can be read again is sent whole to another replica", func(t *testing.T) {
		var received atomic.Pointer[[]byte]
		hooks := setup(t, &received)
		var out bytes.Buffer
		_, reason := hooks.FileWillBeUploaded(nil, info, failOnce(t, hooks), &out)
		require.Empty(t, reason)
		require.NotNil(t, received.Load())
		require.True(t, bytes.Equal(data, *received.Load()), "the plugin got %d of %d bytes", len(*received.Load()), len(data))
		require.True(t, bytes.Equal(bytes.ToUpper(data), out.Bytes()))
	})

	t.Run("a stream that cannot be read again is not sent in part", func(t *testing.T) {
		var received atomic.Pointer[[]byte]
		hooks := setup(t, &received)
		var out bytes.Buffer
		got, reason := hooks.FileWillBeUploaded(nil, info, struct{ io.Reader }{failOnce(t, hooks)}, &out)
		require.Empty(t, reason)
		require.Same(t, info, got)
		require.Nil(t, received.Load(), "the plugin was given part of the file")
		require.Zero(t, out.Len())
	})

	t.Run("a read error reaches the plugin as an error", func(t *testing.T) {
		var received atomic.Pointer[[]byte]
		hooks := setup(t, &received)
		file := io.MultiReader(bytes.NewReader(data), errReader{status.Error(codes.DataLoss, "disk")})
		var out bytes.Buffer
		_, reason := hooks.FileWillBeUploaded(nil, info, file, &out)
		require.Empty(t, reason)
		require.Never(t, func() bool { return received.Load() != nil }, 100*time.Millisecond, 10*time.Millisecond)
		require.Zero(t, out.Len())
	})
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

type uploadHookPlugin struct {
	plugin.Hooks
	upload func(info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string)
}

func (p *uploadHookPlugin) FileWillBeUploaded(_ *plugin.Context, info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string) {
	return p.upload(info, file, output)
}

func (p *uploadHookPlugin) ServeMetrics(_ *plugin.Context, w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "uploads_total 3\n")
}

func TestUploadsAndMetricsOfAV1PluginInAPod(t *testing.T) {
	const pluginID = "com.example.upload"
	for name, tc := range map[string]struct {
		upload      func(info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string)
		wantInfo    *model.FileInfo
		wantReason  string
		wantContent string
	}{
		"reads only": {
			upload: func(_ *model.FileInfo, file io.Reader, _ io.Writer) (*model.FileInfo, string) {
				_, _ = io.ReadAll(file)
				return nil, ""
			},
			wantInfo: &model.FileInfo{Name: "a.txt", Size: 5},
		},
		"replaces content and details": {
			upload: func(info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string) {
				data, _ := io.ReadAll(file)
				_, _ = output.Write(bytes.ToUpper(data))
				info.Name = "b.txt"
				return info, ""
			},
			wantInfo:    &model.FileInfo{Name: "b.txt", Size: 5},
			wantContent: "HELLO",
		},
		"rejects": {
			upload:     func(*model.FileInfo, io.Reader, io.Writer) (*model.FileInfo, string) { return nil, "not allowed" },
			wantInfo:   &model.FileInfo{Name: "a.txt", Size: 5},
			wantReason: "not allowed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			v1 := &uploadHookPlugin{Hooks: plugin.NewNoopHooks(), upload: tc.upload}
			rt := NewV2PluginRuntime(nil, nil)
			t.Cleanup(rt.Shutdown)
			mp := &managedV2Plugin{
				pluginID: pluginID, mode: PluginMode2RemoteRunner, manifest: &model.Manifest{Id: pluginID},
				implemented: map[string]bool{"FileWillBeUploaded": true, "ServeMetrics": true},
				bridgeClient: serveBridge(t, pluginID, transport.BridgeServerConfig{
					MetricsHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { v1.ServeMetrics(nil, w, r) }),
					UploadHandler: func(_ context.Context, arguments []byte, file io.Reader, output io.Writer) ([]byte, error) {
						return plugin.ServeFileWillBeUploaded(v1, arguments, file, output)
					},
				}),
			}
			attachRemotePlugin(rt, mp)

			var output bytes.Buffer
			info, reason := mp.hooks.FileWillBeUploaded(&plugin.Context{}, &model.FileInfo{Name: "a.txt", Size: 5}, strings.NewReader("hello"), &output)
			require.Equal(t, tc.wantInfo, info)
			require.Equal(t, tc.wantReason, reason)
			require.Equal(t, tc.wantContent, output.String())

			w := httptest.NewRecorder()
			mp.hooks.ServeMetrics(&plugin.Context{}, w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "uploads_total 3\n", w.Body.String())
		})
	}
}
