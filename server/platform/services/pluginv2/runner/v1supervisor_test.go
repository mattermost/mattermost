// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

// fakeCoreAPI is a thread-safe in-memory Core plugin.API used behind Core's real
// :8444 mTLS gateway.Server to verify unmodified v1 plugins end-to-end.
type fakeCoreAPI struct {
	plugin.API

	mu             sync.Mutex
	pluginConfig   map[string]any
	serverConfig   *model.Config
	license        *model.License
	serverVersion  string
	users          map[string]*model.User
	bots           map[string]*model.Bot
	commands       map[string]*model.Command
	kv             map[string][]byte
	profileImages  map[string][]byte
	ephemeralPosts []*model.Post
}

func newFakeCoreAPI(siteURL string, pluginCfg map[string]any) *fakeCoreAPI {
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.ServiceSettings.SiteURL = model.NewPointer(siteURL)
	return &fakeCoreAPI{
		pluginConfig:  pluginCfg,
		serverConfig:  cfg,
		serverVersion: "12.0.0",
		users:         make(map[string]*model.User),
		bots:          make(map[string]*model.Bot),
		commands:      make(map[string]*model.Command),
		kv:            make(map[string][]byte),
		profileImages: make(map[string][]byte),
	}
}

func (f *fakeCoreAPI) LoadPluginConfiguration(dest any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := json.Marshal(f.pluginConfig)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dest)
}

func (f *fakeCoreAPI) GetPluginConfig() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]any, len(f.pluginConfig))
	maps.Copy(out, f.pluginConfig)
	return out
}

func (f *fakeCoreAPI) GetConfig() *model.Config {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.serverConfig
}

func (f *fakeCoreAPI) GetUnsanitizedConfig() *model.Config {
	return f.GetConfig()
}

func (f *fakeCoreAPI) GetLicense() *model.License {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.license
}

func (f *fakeCoreAPI) GetServerVersion() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.serverVersion
}

func (f *fakeCoreAPI) RegisterCommand(cmd *model.Command) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *cmd
	f.commands[cmd.Trigger] = &cp
	return nil
}

func (f *fakeCoreAPI) UnregisterCommand(_, trigger string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.commands, trigger)
	return nil
}

func (f *fakeCoreAPI) EnsureBotUser(bot *model.Bot) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, existing := range f.bots {
		if existing.Username == bot.Username {
			return id, nil
		}
	}
	id := "bot-" + bot.Username + "-" + model.NewId()[:6]
	cp := *bot
	cp.UserId = id
	f.bots[id] = &cp
	f.users[id] = &model.User{Id: id, Username: bot.Username, IsBot: true}
	return id, nil
}

func (f *fakeCoreAPI) CreateBot(bot *model.Bot) (*model.Bot, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := "bot-" + bot.Username + "-" + model.NewId()[:6]
	cp := *bot
	cp.UserId = id
	f.bots[id] = &cp
	f.users[id] = &model.User{Id: id, Username: bot.Username, IsBot: true}
	return &cp, nil
}

func (f *fakeCoreAPI) GetBot(botUserID string, _ bool) (*model.Bot, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.bots[botUserID]
	if !ok {
		return nil, model.NewAppError("GetBot", "app.bot.get.missing", nil, "bot not found", http.StatusNotFound)
	}
	cp := *b
	return &cp, nil
}

func (f *fakeCoreAPI) GetUser(userID string) (*model.User, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[userID]
	if !ok {
		return nil, model.NewAppError("GetUser", "app.user.get.app_error", nil, "user not found", http.StatusNotFound)
	}
	cp := *u
	return &cp, nil
}

func (f *fakeCoreAPI) GetUserByUsername(name string) (*model.User, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Username == name {
			cp := *u
			return &cp, nil
		}
	}
	return nil, model.NewAppError("GetUserByUsername", "app.user.get_by_username.app_error", nil, "user not found", http.StatusNotFound)
}

func (f *fakeCoreAPI) SetProfileImage(userID string, data []byte) *model.AppError {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	f.profileImages[userID] = cp
	return nil
}

func (f *fakeCoreAPI) HasPermissionTo(userID string, permission *model.Permission) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[userID]
	if !ok {
		return false
	}
	if u.IsSystemAdmin() {
		return true
	}
	return permission != nil && permission.Id != model.PermissionManageSystem.Id
}

func (f *fakeCoreAPI) SendEphemeralPost(userID string, post *model.Post) *model.Post {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := post.Clone()
	if cp.Id == "" {
		cp.Id = model.NewId()
	}
	f.ephemeralPosts = append(f.ephemeralPosts, cp)
	return cp
}

func (f *fakeCoreAPI) CreatePost(post *model.Post) (*model.Post, *model.AppError) {
	cp := post.Clone()
	if cp.Id == "" {
		cp.Id = model.NewId()
	}
	return cp, nil
}

func (f *fakeCoreAPI) KVGet(key string) ([]byte, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	val, ok := f.kv[key]
	if !ok {
		return nil, nil
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	return cp, nil
}

func (f *fakeCoreAPI) KVSet(key string, value []byte) *model.AppError {
	f.mu.Lock()
	defer f.mu.Unlock()
	if value == nil {
		delete(f.kv, key)
		return nil
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return nil
}

func (f *fakeCoreAPI) KVSetWithOptions(key string, value []byte, opts model.PluginKVSetOptions) (bool, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if opts.Atomic {
		cur, exists := f.kv[key]
		if opts.OldValue == nil {
			if exists {
				return false, nil
			}
		} else if !exists || !bytes.Equal(cur, opts.OldValue) {
			return false, nil
		}
	}
	if value == nil {
		delete(f.kv, key)
		return true, nil
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return true, nil
}

func (f *fakeCoreAPI) KVDelete(key string) *model.AppError {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.kv, key)
	return nil
}

func (f *fakeCoreAPI) LogDebug(string, ...any) {}
func (f *fakeCoreAPI) LogInfo(string, ...any)  {}
func (f *fakeCoreAPI) LogWarn(string, ...any)  {}
func (f *fakeCoreAPI) LogError(string, ...any) {}

type v1TestHarness struct {
	pluginID  string
	pluginSAN string
	coreSAN   string
	pluginDir string
	pluginRel *mtls.CertReloader
	coreRel   *mtls.CertReloader
	gwURL     string
	gwClient  *gateway.Client
	relayHits atomic.Int64
}

func newV1TestHarness(t *testing.T, pluginID string, coreAPI *fakeCoreAPI) *v1TestHarness {
	t.Helper()
	namespace := "mattermost"
	ca, err := mtls.GenerateInternalCA("mm-v1-proof-ca", 24*time.Hour)
	require.NoError(t, err)

	pluginSAN := registry.SANForPlugin(pluginID, namespace)
	coreSAN := fmt.Sprintf("mm-core-gateway.%s.svc", namespace)

	pCert, pKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cCert, cKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	pDir, cDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(pDir, pCert, pKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cDir, cCert, cKey, ca.CertPEM))

	pRel, err := mtls.NewCertReloader(pDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pRel.Close() })

	cRel, err := mtls.NewCertReloader(cDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cRel.Close() })

	opReg := registry.NewOperatorRegistry()
	require.NoError(t, opReg.Upsert(registry.PluginEntry{
		PluginID:  pluginID,
		Placement: registry.PlacementRemote,
		Runtime:   registry.RuntimeRunner,
		Namespace: namespace,
	}))
	consent := gateway.NewMemoryConsentStore()
	require.NoError(t, consent.Approve(gateway.ConsentRecord{
		PluginID:           pluginID,
		ApprovedByUserID:   "sysadmin",
		LegacyFullApproved: true,
	}))

	dispatcher := plugin.NewLegacyAPIDispatcher(coreAPI)
	h := &v1TestHarness{
		pluginID:  pluginID,
		pluginSAN: pluginSAN,
		coreSAN:   coreSAN,
		pluginDir: pDir,
		pluginRel: pRel,
		coreRel:   cRel,
	}

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry: opReg,
		Consent:  consent,
		LegacyHandler: func(ctx context.Context, pid, method string, payload []byte) ([]byte, error) {
			if pid != pluginID {
				return nil, fmt.Errorf("unexpected plugin id %q", pid)
			}
			if strings.HasPrefix(method, "Runner.") {
				return json.Marshal(transport.RunnerAnswer{Yes: true})
			}
			return dispatcher(ctx, method, payload)
		},
		RelayHandler: func(_ context.Context, callerID, targetID string, r *http.Request) (*http.Response, error) {
			h.relayHits.Add(1)
			body := fmt.Sprintf("relayed:%s->%s:%s", callerID, targetID, r.URL.Path)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/plain"}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		},
	})
	gwLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gwSrv := gw.NewGRPCServer(cRel)
	go func() { _ = gwSrv.Serve(gwLn) }()
	t.Cleanup(gwSrv.Stop)

	h.gwURL = "https://" + gwLn.Addr().String()
	h.gwClient = gateway.NewClient(h.gwURL, coreSAN, pRel)
	t.Cleanup(func() { _ = h.gwClient.Close() })
	return h
}

func (h *v1TestHarness) newCoreClients(t *testing.T, r *runner.Runner) (plugin.Hooks, http.Handler) {
	t.Helper()
	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	t.Cleanup(res.Close)
	res.UpdateEndpoints([]string{r.TLSAddr()})

	bridgeClient := transport.NewBridgeClient(h.pluginID, h.pluginSAN, h.coreRel, res)
	hooks, _, closer := plugin.NewRPCClientHooks(bridgeClient.Call, nil, nil)
	t.Cleanup(func() { _ = closer.Close() })

	proxy := transport.NewGRPCBridgeHTTPProxy(
		bridgeClient,
		func(auth string) bool { return strings.HasPrefix(auth, "Bearer session-") },
		func(req *http.Request) transport.AuditContext {
			return transport.AuditContext{UserID: req.Header.Get("X-Test-Auth-User")}
		},
	)
	return hooks, proxy
}

// copyTree copies srcDir into dstDir skipping .git, webapp, and dist so we can build
// an unmodified sibling plugin repo inside t.TempDir() with ZERO writes to the source repo.
func copyTree(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	err := filepath.Walk(srcDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dstDir, 0755)
		}
		top, _, _ := strings.Cut(rel, string(os.PathSeparator))
		if top == ".git" || top == "webapp" || top == "dist" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode()|0700)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, linkErr := os.Readlink(path)
			if linkErr != nil {
				return linkErr
			}
			return os.Symlink(linkTarget, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
	require.NoError(t, err)
}

// v1PluginRepo returns a checkout of a real v1 plugin under MM_PLUGIN_V2_TEST_REPOS_DIR.
func v1PluginRepo(t *testing.T, name string) string {
	t.Helper()
	dir := os.Getenv("MM_PLUGIN_V2_TEST_REPOS_DIR")
	if dir == "" {
		t.Skip("set MM_PLUGIN_V2_TEST_REPOS_DIR to a directory with checkouts of the v1 plugins")
	}
	return filepath.Join(dir, name)
}

// buildUnmodifiedV1PluginBundle builds an unmodified Mattermost v1 plugin repo inside a
// temporary workspace and outputs a read-only PLUGIN_BUNDLE_DIR containing plugin.json,
// assets/, and server/dist/plugin-<goos>-<goarch>.
func buildUnmodifiedV1PluginBundle(t *testing.T, repoPath, pluginID string, nestedLayout bool) string {
	t.Helper()
	buildWork := t.TempDir()
	copyTree(t, repoPath, buildWork)
	require.NoError(t, os.MkdirAll(filepath.Join(buildWork, "webapp", "src"), 0755))

	// Run the plugin's own manifest generator inside the temp copy (never mutates repoPath).
	applyCmd := exec.Command("go", "run", "./build/manifest", "apply")
	applyCmd.Dir = buildWork
	if out, err := applyCmd.CombinedOutput(); err != nil {
		t.Fatalf("manifest apply for %s failed: %v\n%s", pluginID, err, string(out))
	}

	bundleBase := t.TempDir()
	bundleRoot := bundleBase
	if nestedLayout {
		bundleRoot = filepath.Join(bundleBase, pluginID)
	}
	osArch := fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH)
	binRel := filepath.Join("server", "dist", "plugin-"+osArch)
	binPath := filepath.Join(bundleRoot, binRel)
	require.NoError(t, os.MkdirAll(filepath.Dir(binPath), 0755))

	buildCmd := exec.Command("go", "build", "-o", binPath, "./server")
	buildCmd.Dir = buildWork
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build unmodified %s failed: %v\n%s", pluginID, err, string(out))
	}

	manifestBytes, err := os.ReadFile(filepath.Join(buildWork, "plugin.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleRoot, "plugin.json"), manifestBytes, 0444))

	if _, err := os.Stat(filepath.Join(buildWork, "assets")); err == nil {
		copyTree(t, filepath.Join(buildWork, "assets"), filepath.Join(bundleRoot, "assets"))
	}

	// Lock bundle directories read-only (0555) to prove readOnlyRootFilesystem: true compatibility.
	makeReadOnlyTree(t, bundleBase)
	return bundleBase
}

func makeReadOnlyTree(t *testing.T, root string) {
	t.Helper()
	var dirs []string
	require.NoError(t, filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	}))
	// Restore write permissions before t.TempDir cleanup removes the directory.
	t.Cleanup(func() {
		for _, d := range dirs {
			_ = os.Chmod(d, 0755)
		}
	})
	for _, dir := range slices.Backward(dirs) {
		require.NoError(t, os.Chmod(dir, 0555))
	}
}

func assertRepoUntouched(t *testing.T, repoPath string) {
	t.Helper()
	cmd := exec.Command("git", "-C", repoPath, "status", "--porcelain")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.Empty(t, strings.TrimSpace(string(out)), "plugin repo %s must have zero edits", repoPath)
}

func httpGetStatus(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestV1Supervisor_UnmodifiedWranglerEndToEnd(t *testing.T) {
	repoPath := v1PluginRepo(t, "mattermost-plugin-wrangler")
	bundleDir := buildUnmodifiedV1PluginBundle(t, repoPath, "com.mattermost.wrangler", false)

	coreAPI := newFakeCoreAPI("https://mm.example.test", map[string]any{
		"PermittedWranglerUsers":    "all-users",
		"EnableWebUI":               true,
		"MergeThreadEnable":         true,
		"CommandAutoCompleteEnable": true,
	})
	coreAPI.users["user-admin"] = &model.User{
		Id:       "user-admin",
		Username: "sysadmin",
		Email:    "admin@example.test",
		Roles:    model.SystemAdminRoleId + " " + model.SystemUserRoleId,
	}

	h := newV1TestHarness(t, "com.mattermost.wrangler", coreAPI)

	sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: h.gwClient,
	})
	require.NoError(t, err)
	require.Equal(t, "com.mattermost.wrangler", sup.Manifest().Id)

	r := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  h.pluginRel,
		CoreSAN:   h.coreSAN,
		Target:    sup,
	})
	require.NoError(t, r.Start())
	probeBase := "http://" + r.ProbeAddr()

	// 1. Before Activate: /livez=200, /readyz=503.
	require.Equal(t, http.StatusOK, httpGetStatus(t, probeBase+"/livez"))
	require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, probeBase+"/readyz"))

	// 2. Activate spawns unmodified Wrangler binary, runs OnConfigurationChange + OnActivate.
	require.NoError(t, activate(t, r))
	require.Equal(t, http.StatusOK, httpGetStatus(t, probeBase+"/readyz"))

	// Verify Wrangler's OnActivate ran real plugin.API calls over :8444 mTLS Gateway.
	coreAPI.mu.Lock()
	_, hasWranglerCmd := coreAPI.commands["wrangler"]
	botCount := len(coreAPI.bots)
	profileImgCount := len(coreAPI.profileImages)
	coreAPI.mu.Unlock()
	require.True(t, hasWranglerCmd, "Wrangler OnActivate must register /wrangler command via :8444 Gateway")
	require.Equal(t, 1, botCount, "Wrangler OnActivate must ensure bot user via :8444 Gateway")
	require.Equal(t, 1, profileImgCount, "Wrangler OnActivate must read assets/profile.png via GetBundlePath() and call SetProfileImage")

	hooks, proxy := h.newCoreClients(t, r)

	// 3. Slash command `/wrangler info` over :8443 mTLS Bridge -> local UDS -> Wrangler -> :8444 GetUser.
	cmdResp, appErr := hooks.ExecuteCommand(&plugin.Context{RequestId: "req-wrangler-info"}, &model.CommandArgs{
		UserId:    "user-admin",
		ChannelId: "chan-1",
		TeamId:    "team-1",
		Command:   "/wrangler info",
	})
	require.Nil(t, appErr)
	require.NotNil(t, cmdResp)
	require.Equal(t, model.CommandResponseTypeEphemeral, cmdResp.ResponseType)
	require.Contains(t, cmdResp.Text, "Wrangler plugin version:")

	// 4. HTTP ServeHTTP `/api/v1/settings` over :8443 mTLS ReverseProxy.
	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodGet, "https://mm.example.test/api/v1/settings", nil)
	httpReq.Header.Set("X-Test-Auth-User", "user-admin")
	proxy.ServeHTTP(rec, httpReq)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var settingsBody struct {
		EnableWebUI       bool `json:"enable_web_ui"`
		EnableMergeThread bool `json:"enable_merge_thread"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &settingsBody))
	require.True(t, settingsBody.EnableWebUI)
	require.True(t, settingsBody.EnableMergeThread)

	// 5. HTTP ServeHTTP `/profile.png` proves GetBundlePath() works under read-only bundle dir.
	imgRec := httptest.NewRecorder()
	imgReq := httptest.NewRequest(http.MethodGet, "https://mm.example.test/profile.png", nil)
	proxy.ServeHTTP(imgRec, imgReq)
	require.Equal(t, http.StatusOK, imgRec.Code)
	require.Equal(t, "image/png", imgRec.Header().Get("Content-Type"))
	require.Greater(t, imgRec.Body.Len(), 100)

	// 6. SIGTERM / Drain cleanly tears down :8443 and kills child without OnDeactivate.
	require.NoError(t, r.Drain(context.Background()))
	require.Error(t, sup.Ping(), "child process must be stopped after Drain")

	assertRepoUntouched(t, repoPath)
}

func TestV1Supervisor_UnmodifiedZoomEndToEnd(t *testing.T) {
	repoPath := v1PluginRepo(t, "mattermost-plugin-zoom")
	// Use standard Mattermost nested tarball layout (<PLUGIN_BUNDLE_DIR>/zoom/plugin.json).
	bundleDir := buildUnmodifiedV1PluginBundle(t, repoPath, "zoom", true)

	const webhookSecret = "mm-zoom-webhook-secret-42"
	const zoomWebhookSecret = "zm-secret-token-99"
	coreAPI := newFakeCoreAPI("https://mm.example.test", map[string]any{
		"OAuthClientID":     "zoom-client-id",
		"OAuthClientSecret": "zoom-client-secret",
		"EncryptionKey":     "0123456789abcdef0123456789abcdef",
		"WebhookSecret":     webhookSecret,
		"ZoomWebhookSecret": zoomWebhookSecret,
	})
	coreAPI.users["user-admin"] = &model.User{
		Id:       "user-admin",
		Username: "sysadmin",
		Email:    "admin@example.test",
		Roles:    model.SystemAdminRoleId + " " + model.SystemUserRoleId,
	}

	h := newV1TestHarness(t, "zoom", coreAPI)

	sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: h.gwClient,
	})
	require.NoError(t, err)
	require.Equal(t, "zoom", sup.Manifest().Id)

	r := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  h.pluginRel,
		CoreSAN:   h.coreSAN,
		Target:    sup,
	})
	require.NoError(t, r.Start())
	probeBase := "http://" + r.ProbeAddr()

	// 1. Before Activate: /readyz = 503.
	require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, probeBase+"/readyz"))

	// 2. Activate spawns unmodified Zoom binary (exercises pluginapi.Client.Bot.EnsureBot
	// cluster mutex KVSetWithOptions, GetConfig, GetLicense, GetBundlePath for SVG+PNG, RegisterCommand).
	require.NoError(t, activate(t, r))
	require.Equal(t, http.StatusOK, httpGetStatus(t, probeBase+"/readyz"))

	coreAPI.mu.Lock()
	zoomCmd, hasZoomCmd := coreAPI.commands["zoom"]
	botCount := len(coreAPI.bots)
	profileImgCount := len(coreAPI.profileImages)
	coreAPI.mu.Unlock()
	require.True(t, hasZoomCmd, "Zoom OnActivate must register /zoom command via :8444 Gateway")
	require.NotEmpty(t, zoomCmd.AutocompleteIconData, "Zoom command must load assets/profile.svg via GetBundlePath()")
	require.Equal(t, 1, botCount)
	require.Equal(t, 1, profileImgCount)

	hooks, proxy := h.newCoreClients(t, r)

	// 3. Slash command `/zoom help` over :8443 mTLS Bridge -> Zoom -> :8444 SendEphemeralPost.
	cmdResp, appErr := hooks.ExecuteCommand(&plugin.Context{RequestId: "req-zoom-help"}, &model.CommandArgs{
		UserId:    "user-admin",
		ChannelId: "chan-zoom",
		TeamId:    "team-1",
		Command:   "/zoom help",
	})
	require.Nil(t, appErr)
	require.NotNil(t, cmdResp)

	coreAPI.mu.Lock()
	require.Len(t, coreAPI.ephemeralPosts, 1)
	helpPost := coreAPI.ephemeralPosts[0]
	coreAPI.mu.Unlock()
	require.Contains(t, helpPost.Message, "Mattermost Zoom Plugin - Slash Command Help")
	require.Contains(t, helpPost.Message, "/zoom start")
	require.Contains(t, helpPost.Message, "/zoom channel-settings")

	// 4. HTTP ServeHTTP `/webhook` URL validation challenge over :8443 mTLS ReverseProxy.
	const plainToken = "zoom-challenge-token-123"
	payload := fmt.Sprintf(`{"event":"endpoint.url_validation","payload":{"plainToken":%q}}`, plainToken)
	whRec := httptest.NewRecorder()
	whReq := httptest.NewRequest(http.MethodPost, "https://mm.example.test/webhook?secret="+webhookSecret, strings.NewReader(payload))
	whReq.Header.Set("Content-Type", "application/json")
	proxy.ServeHTTP(whRec, whReq)
	require.Equal(t, http.StatusOK, whRec.Code, whRec.Body.String())

	var valResp struct {
		PlainToken     string `json:"plainToken"`
		EncryptedToken string `json:"encryptedToken"`
	}
	require.NoError(t, json.Unmarshal(whRec.Body.Bytes(), &valResp))
	require.Equal(t, plainToken, valResp.PlainToken)

	mac := hmac.New(sha256.New, []byte(zoomWebhookSecret))
	_, _ = mac.Write([]byte(plainToken))
	require.Equal(t, hex.EncodeToString(mac.Sum(nil)), valResp.EncryptedToken)

	// Invalid webhook secret must be rejected with 401.
	badRec := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "https://mm.example.test/webhook?secret=wrong", strings.NewReader(payload))
	badReq.Header.Set("Content-Type", "application/json")
	proxy.ServeHTTP(badRec, badReq)
	require.Equal(t, http.StatusUnauthorized, badRec.Code)

	// 5. SIGTERM / Drain cleanly tears down :8443 and kills child.
	require.NoError(t, r.Drain(context.Background()))
	require.Error(t, sup.Ping())

	assertRepoUntouched(t, repoPath)
}

const syntheticV1PluginSource = `package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type testCfg struct {
	Greeting string
	DelayMs  int
}

type synthPlugin struct {
	plugin.MattermostPlugin
	mu           sync.RWMutex
	cfg          testCfg
	events       []string
	deactivateFn string
}

func (p *synthPlugin) OnConfigurationChange() error {
	var c testCfg
	if err := p.API.LoadPluginConfiguration(&c); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = c
	p.events = append(p.events, "config:"+c.Greeting)
	p.mu.Unlock()
	return nil
}

func (p *synthPlugin) OnActivate() error {
	p.mu.RLock()
	delay := p.cfg.DelayMs
	p.mu.RUnlock()
	if delay > 0 {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}
	p.mu.Lock()
	p.events = append(p.events, "activate")
	p.mu.Unlock()

	bp, err := p.API.GetBundlePath()
	if err != nil {
		return err
	}
	asset, err := os.ReadFile(filepath.Join(bp, "assets", "marker.txt"))
	if err != nil {
		return err
	}
	if appErr := p.API.KVSet("bundle_marker", asset); appErr != nil {
		return appErr
	}
	// Verify Core DB / Redis credentials were scrubbed from child env.
	leaked := []string{}
	for _, k := range []string{"MM_SQLSETTINGS_DATASOURCE", "PGPASSWORD", "REDIS_PASSWORD", "DATABASE_URL"} {
		if os.Getenv(k) != "" {
			leaked = append(leaked, k)
		}
	}
	if appErr := p.API.KVSet("leaked_env", []byte(strings.Join(leaked, ","))); appErr != nil {
		return appErr
	}
	return p.API.RegisterCommand(&model.Command{Trigger: "synth"})
}

func (p *synthPlugin) OnDeactivate() error {
	_ = p.API.KVSet("deactivated", []byte("yes"))
	return nil
}

func (p *synthPlugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	if args.Command == "/crash" {
		os.Exit(1)
	}
	p.mu.RLock()
	g := p.cfg.Greeting
	evs := strings.Join(p.events, ",")
	p.mu.RUnlock()
	return &model.CommandResponse{
		ResponseType: model.CommandResponseTypeEphemeral,
		Text:         fmt.Sprintf("cmd=%s|greeting=%s|events=%s", args.Command, g, evs),
	}, nil
}

func (p *synthPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/relay" {
		req, _ := http.NewRequest(http.MethodGet, "/other.plugin/ping", nil)
		resp := p.API.PluginHTTP(req)
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(b)
		return
	}
	p.mu.RLock()
	g := p.cfg.Greeting
	p.mu.RUnlock()
	w.Header().Set("Content-Type", "text/plain")
	_, _ = fmt.Fprintf(w, "uid=%s|greeting=%s|path=%s", r.Header.Get("Mattermost-User-Id"), g, r.URL.Path)
}

func main() {
	plugin.ClientMain(&synthPlugin{})
}
`

func buildSyntheticV1Bundle(t *testing.T, pluginID string, nested bool) string {
	t.Helper()
	srcDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(syntheticV1PluginSource), 0600))

	bundleBase := t.TempDir()
	bundleRoot := bundleBase
	if nested {
		bundleRoot = filepath.Join(bundleBase, pluginID)
	}
	osArch := fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH)
	binRel := filepath.Join("server", "dist", "plugin-"+osArch)
	binPath := filepath.Join(bundleRoot, binRel)
	require.NoError(t, os.MkdirAll(filepath.Dir(binPath), 0755))
	require.NoError(t, os.MkdirAll(filepath.Join(bundleRoot, "assets"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(bundleRoot, "assets", "marker.txt"), []byte("readonly-ok"), 0444))

	// Build inside the mattermost server module so go.work resolves server/public cleanly with zero network access.
	buildCmd := exec.Command("go", "build", "-o", binPath, filepath.Join(srcDir, "main.go"))
	buildCmd.Dir = findServerModuleDir(t)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build synthetic v1 plugin failed: %v\n%s", err, string(out))
	}

	manifestJSON := fmt.Sprintf(`{"id":%q,"name":"Synth","version":"1.0.0","server":{"executables":{%q:%q}}}`, pluginID, osArch, binRel)
	require.NoError(t, os.WriteFile(filepath.Join(bundleRoot, "plugin.json"), []byte(manifestJSON), 0444))

	makeReadOnlyTree(t, bundleBase)
	return bundleBase
}

func TestV1Supervisor_LifecycleHygieneEnvScrubDeactivateAndBinary(t *testing.T) {
	// Inject sensitive env vars into the parent process to verify SanitizeChildEnv strips them from child.
	t.Setenv("MM_SQLSETTINGS_DATASOURCE", "postgres://mmuser:topsecret@db:5432/mattermost")
	t.Setenv("PGPASSWORD", "topsecret")
	t.Setenv("REDIS_PASSWORD", "topsecret")
	t.Setenv("DATABASE_URL", "postgres://topsecret")

	const pluginID = "com.mattermost.synthv1"
	bundleDir := buildSyntheticV1Bundle(t, pluginID, true)

	coreAPI := newFakeCoreAPI("https://mm.example.test", map[string]any{
		"Greeting": "hello-v1",
		"DelayMs":  200, // Keep OnActivate running briefly so we can verify /readyz stays 503 during startup.
	})
	h := newV1TestHarness(t, pluginID, coreAPI)

	sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: h.gwClient,
	})
	require.NoError(t, err)

	r := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  h.pluginRel,
		CoreSAN:   h.coreSAN,
		Target:    sup,
	})
	require.NoError(t, r.Start())
	probeBase := "http://" + r.ProbeAddr()

	// Start Activate asynchronously and confirm /readyz stays 503 while OnActivate is in flight.
	actDone := make(chan error, 1)
	go func() { actDone <- activate(t, r) }()

	require.Equal(t, http.StatusOK, httpGetStatus(t, probeBase+"/livez"))
	require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, probeBase+"/readyz"))

	require.NoError(t, <-actDone)
	require.Equal(t, http.StatusOK, httpGetStatus(t, probeBase+"/readyz"))

	// Verify GetBundlePath() worked under read-only dir and child env had zero leaked secrets.
	marker, _ := coreAPI.KVGet("bundle_marker")
	require.Equal(t, "readonly-ok", string(marker))
	leaked, _ := coreAPI.KVGet("leaked_env")
	require.Empty(t, string(leaked), "child process must not inherit Core DB/Redis secrets")

	hooks, proxy := h.newCoreClients(t, r)

	// Verify OnConfigurationChange ran BEFORE OnActivate, and runtime OnConfigurationChange updates config.
	resp, appErr := hooks.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{Command: "/synth"})
	require.Nil(t, appErr)
	require.Equal(t, "cmd=/synth|greeting=hello-v1|events=config:hello-v1,activate", resp.Text)

	coreAPI.mu.Lock()
	coreAPI.pluginConfig["Greeting"] = "reloaded-v1"
	coreAPI.mu.Unlock()
	require.NoError(t, hooks.OnConfigurationChange())

	resp, appErr = hooks.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{Command: "/synth"})
	require.Nil(t, appErr)
	require.Equal(t, "cmd=/synth|greeting=reloaded-v1|events=config:hello-v1,activate,config:reloaded-v1", resp.Text)

	// Verify ServeHTTP + inter-plugin PluginHTTP relay over :8444.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://mm.example.test/hello", nil)
	req.Header.Set("X-Test-Auth-User", "u123")
	proxy.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "uid=u123|greeting=reloaded-v1|path=/hello", rec.Body.String())

	relayRec := httptest.NewRecorder()
	relayReq := httptest.NewRequest(http.MethodGet, "https://mm.example.test/relay", nil)
	proxy.ServeHTTP(relayRec, relayReq)
	require.Equal(t, http.StatusOK, relayRec.Code)
	require.Contains(t, relayRec.Body.String(), "relayed:com.mattermost.synthv1->other.plugin")
	require.Equal(t, int64(1), h.relayHits.Load())

	// Verify SIGTERM / Drain does NOT fire OnDeactivate.
	require.NoError(t, r.Drain(context.Background()))
	deactVal, _ := coreAPI.KVGet("deactivated")
	require.Empty(t, string(deactVal), "SIGTERM/Drain must NOT fire cluster-wide OnDeactivate")

	// Start a second runner instance to prove DeactivateCluster RPC explicitly fires OnDeactivate.
	sup2, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: h.gwClient,
	})
	require.NoError(t, err)
	r2 := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  h.pluginRel,
		CoreSAN:   h.coreSAN,
		Target:    sup2,
	})
	require.NoError(t, r2.Start())
	require.NoError(t, activate(t, r2))

	res2 := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res2.Close()
	res2.UpdateEndpoints([]string{r2.TLSAddr()})
	bc2 := transport.NewBridgeClient(pluginID, h.pluginSAN, h.coreRel, res2)

	_, err = bc2.Call(context.Background(), transport.MethodDeactivateCluster, nil)
	require.NoError(t, err)
	deactVal, _ = coreAPI.KVGet("deactivated")
	require.Equal(t, "yes", string(deactVal), "DeactivateCluster RPC must explicitly invoke OnDeactivate")
	require.NoError(t, r2.Drain(context.Background()))
}

func TestV1Supervisor_RejectsPathTraversalExecutable(t *testing.T) {
	dir := t.TempDir()
	manifest := `{"id":"bad.plugin","name":"Bad","version":"1.0.0","server":{"executable":"../../bin/sh"}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0600))

	ca, err := mtls.GenerateInternalCA("ca", time.Hour)
	require.NoError(t, err)
	cert, key, err := ca.IssueLeafCert("mm-plugin-bad.mattermost.svc", time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cdir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(cdir, cert, key, ca.CertPEM))
	rel, err := mtls.NewCertReloader(cdir)
	require.NoError(t, err)
	defer func() { _ = rel.Close() }()

	_, err = runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     dir,
		GatewayClient: gateway.NewClient("https://127.0.0.1:8444", "mm-core-gateway.mattermost.svc", rel),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "escapes bundle dir")
}

func TestPluginRunnerBinary_SIGTERMHygieneEndToEnd(t *testing.T) {
	const pluginID = "com.mattermost.synthbin"
	coreAPI := newFakeCoreAPI("https://mm.example.test", map[string]any{"Greeting": "from-binary"})
	h := newV1TestHarness(t, pluginID, coreAPI)
	proc, stderrBuf, bc, _ := startRunnerBinary(t, h, buildSyntheticV1Bundle(t, pluginID, false))

	hooks, _, closer := plugin.NewRPCClientHooks(bc.Call, nil, nil)
	defer func() { _ = closer.Close() }()

	cmdResp, appErr := hooks.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{Command: "/synth"})
	require.Nil(t, appErr)
	require.Contains(t, cmdResp.Text, "greeting=from-binary")

	// Send SIGTERM -> plugin-runner must drain cleanly, exit 0, and NOT invoke OnDeactivate.
	require.NoError(t, proc.Process.Signal(syscall.SIGTERM))
	require.NoError(t, proc.Wait(), "plugin-runner stderr: %s", stderrBuf.String())

	deactVal, _ := coreAPI.KVGet("deactivated")
	require.Empty(t, string(deactVal), "SIGTERM to plugin-runner must NOT fire OnDeactivate")
}

// startRunnerBinary builds and starts plugin-runner and waits until it is ready. It also returns the
// address of the probes.
func startRunnerBinary(t *testing.T, h *v1TestHarness, bundleDir string) (*exec.Cmd, *lockedBuffer, *transport.BridgeClient, string) {
	t.Helper()
	// Compile cmd/plugin-runner binary.
	runnerBin := filepath.Join(t.TempDir(), "plugin-runner")
	buildCmd := exec.Command("go", "build", "-o", runnerBin, "./cmd/plugin-runner")
	buildCmd.Dir = findServerModuleDir(t)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/plugin-runner failed: %v\n%s", err, string(out))
	}

	// Reserve two free loopback ports for :8443 and :9090.
	tlsAddr := reserveFreeAddr(t)
	probeAddr := reserveFreeAddr(t)

	proc := exec.Command(runnerBin)
	proc.Env = append(os.Environ(),
		"MM_PLUGIN_TLS_DIR="+h.pluginDir,
		"MM_PLUGIN_LISTEN_ADDR="+tlsAddr,
		"MM_PLUGIN_PROBE_ADDR="+probeAddr,
		"PLUGIN_BUNDLE_DIR="+bundleDir,
		"MM_CORE_GATEWAY_URL="+h.gwURL,
		"MM_CORE_GATEWAY_SAN="+h.coreSAN,
	)
	stderrBuf := &lockedBuffer{}
	proc.Stderr = stderrBuf
	require.NoError(t, proc.Start())
	t.Cleanup(func() { _ = proc.Process.Kill() })

	// Wait for /readyz -> 200 OK.
	require.Eventually(t, func() bool {
		resp, reqErr := http.Get("http://" + probeAddr + "/readyz")
		if reqErr != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 15*time.Second, 50*time.Millisecond)

	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	t.Cleanup(res.Close)
	res.UpdateEndpoints([]string{tlsAddr})
	bc := transport.NewBridgeClient(h.pluginID, h.pluginSAN, h.coreRel, res)
	return proc, stderrBuf, bc, probeAddr
}

func TestPluginRunnerBinary_ExitsWhenThePluginDied(t *testing.T) {
	const pluginID = "com.mattermost.synthdies"
	h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", nil))
	proc, stderrBuf, bc, _ := startRunnerBinary(t, h, buildSyntheticV1Bundle(t, pluginID, true))
	_, hooks, closer := plugin.NewRPCClientHooks(bc.Call, nil, nil)
	defer func() { _ = closer.Close() }()

	_, _, err := hooks.ExecuteCommandWithRPCErr(&plugin.Context{}, &model.CommandArgs{Command: "/crash"})
	require.Error(t, err)

	exited := make(chan error, 1)
	go func() { exited <- proc.Wait() }()
	select {
	case err := <-exited:
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr)
		require.Equal(t, 1, exitErr.ExitCode())
		require.Contains(t, stderrBuf.String(), "the plugin stopped working")
	case <-time.After(30 * time.Second):
		require.Fail(t, "plugin-runner still runs without its plugin")
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func reserveFreeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return addr
}

func TestV1Supervisor_ReportsThatThePluginDied(t *testing.T) {
	const pluginID = "com.mattermost.synthv1"
	h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", nil))
	sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{BundleDir: buildSyntheticV1Bundle(t, pluginID, true), GatewayClient: h.gwClient})
	require.NoError(t, err)
	require.NoError(t, sup.OnActivate(t.Context()))
	t.Cleanup(func() { _ = sup.Stop() })

	hooks, hooksErr, closer := plugin.NewRPCClientHooks(sup.HandleBridgeCall, mlog.CreateConsoleTestLogger(t), sup.ImplementedHooks())
	t.Cleanup(func() { _ = closer.Close() })
	require.NoError(t, hooks.OnConfigurationChange())

	for _, command := range []string{"/crash", "/synth"} {
		_, _, rpcErr := hooksErr.ExecuteCommandWithRPCErr(&plugin.Context{}, &model.CommandArgs{Command: command})
		require.Error(t, rpcErr, command)
	}
}
