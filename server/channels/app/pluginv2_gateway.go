// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// PluginV2GatewayBackend adapts Mattermost Core (*App) to the Plugin v2 Gateway
// backend interfaces (V2CoreBackend, V2PropertyBackend, V2KVBackend, V2LeaseBackend).
type PluginV2GatewayBackend struct {
	app         *App
	scoped      *contract.ScopedGateway
	kv          contract.DurableKVService
	leases      *contract.LeaseService
	filterStore *filters.FilterStore
	broadcaster func(ctx context.Context, pluginID, topic string, payload []byte) error
}

var (
	_ gateway.V2CoreBackend           = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PropertyBackend       = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2KVBackend             = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2LeaseBackend          = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PostAndFileExtBackend = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PluginAPIExtBackend   = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2FilestoreBackend      = (*PluginV2GatewayBackend)(nil)
)

// NewPluginV2GatewayBackend constructs a Core production backend for the Plugin v2 Gateway.
func NewPluginV2GatewayBackend(a *App, scoped *contract.ScopedGateway, kv contract.DurableKVService, leases *contract.LeaseService) *PluginV2GatewayBackend {
	return &PluginV2GatewayBackend{
		app:         a,
		scoped:      scoped,
		kv:          kv,
		leases:      leases,
		filterStore: filters.NewFilterStore(100),
	}
}

// SetFilterStore overrides the FilterStore used for RegisterChannelGuard / UnregisterChannelGuard.
func (b *PluginV2GatewayBackend) SetFilterStore(fs *filters.FilterStore) {
	b.filterStore = fs
}

// SetReplicaBroadcaster wires a cluster fan-out callback for BroadcastReplicaEvent.
func (b *PluginV2GatewayBackend) SetReplicaBroadcaster(fn func(ctx context.Context, pluginID, topic string, payload []byte) error) {
	b.broadcaster = fn
}

// PluginV2GatewayHandler returns a V2RPCHandler wired to this App's production Core and Property backends.
func (a *App) PluginV2GatewayHandler(scoped *contract.ScopedGateway, kv contract.DurableKVService, leases *contract.LeaseService) gateway.V2RPCHandler {
	return gateway.NewV2Dispatcher(NewPluginV2GatewayBackend(a, scoped, kv, leases))
}

func (a *App) PluginV2LegacyAPIHandler() gateway.LegacyAPIHandler {
	var dispatchers sync.Map
	return func(ctx context.Context, pluginID, method string, payload []byte) ([]byte, error) {
		if fn, ok := dispatchers.Load(pluginID); ok {
			return fn.(plugin.LegacyCallFunc)(ctx, method, payload)
		}
		api := NewPluginAPI(a, request.EmptyContext(a.Log()), &model.Manifest{Id: pluginID})
		created := plugin.NewLegacyAPIDispatcher(api)
		actual, _ := dispatchers.LoadOrStore(pluginID, created)
		return actual.(plugin.LegacyCallFunc)(ctx, method, payload)
	}
}

// NewPluginV2GatewayServer constructs a gateway.Server with ServerConfig.V2Handler wired to
// this App's production V2CoreBackend and V2PropertyBackend (unless cfg.V2Handler is already set).
func (a *App) NewPluginV2GatewayServer(cfg gateway.ServerConfig, kv contract.DurableKVService, leases *contract.LeaseService) *gateway.Server {
	if cfg.V2Handler == nil {
		cfg.V2Handler = a.PluginV2GatewayHandler(cfg.ScopedGateway, kv, leases)
	}
	if cfg.LegacyHandler == nil {
		cfg.LegacyHandler = a.PluginV2LegacyAPIHandler()
	}
	return gateway.NewServer(cfg)
}

type registryConsentStore struct {
	reg registry.PluginRegistry
}

func (s *registryConsentStore) Approve(_ gateway.ConsentRecord) error { return nil }
func (s *registryConsentStore) Revoke(_ string) error                { return nil }

func (s *registryConsentStore) Check(pluginID string, needsSharedDB bool) error {
	entry, ok := s.reg.Get(pluginID)
	if !ok || !entry.ConsentApproved {
		return gateway.ErrConsentRequired
	}
	if needsSharedDB && !entry.LegacySharedDBOptIn {
		return gateway.ErrSharedDBConsentRequired
	}
	return nil
}

func (s *Server) PluginV2Registry() registry.PluginRegistry {
	return s.pluginV2Registry
}

func (s *Server) startPluginV2Gateway() error {
	if s.platform == nil || s.platform.Config() == nil || !s.platform.Config().FeatureFlags.PluginV2Gateway {
		return nil
	}

	cfg := s.platform.Config()
	addr := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2GatewayListenAddress))
	if addr == "" {
		addr = model.PluginSettingsDefaultV2GatewayListenAddress
	}
	tlsDir := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2GatewayTLSDir))
	if tlsDir == "" {
		return errors.New("PluginSettings.PluginV2GatewayTLSDir is required when FeatureFlags.PluginV2Gateway is enabled")
	}

	var reg registry.PluginRegistry
	var regCloser io.Closer
	if registryPath := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2RegistryPath)); registryPath != "" {
		staticReg, err := registry.NewStaticYAMLRegistry(registryPath)
		if err != nil {
			return fmt.Errorf("load plugin v2 registry: %w", err)
		}
		reg = staticReg
		regCloser = staticReg
	} else {
		reg = registry.NewOperatorRegistry()
	}

	reloader, err := mtls.NewCertReloader(tlsDir)
	if err != nil {
		if regCloser != nil {
			_ = regCloser.Close()
		}
		return fmt.Errorf("init plugin v2 gateway tls: %w", err)
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		_ = reloader.Close()
		if regCloser != nil {
			_ = regCloser.Close()
		}
		return fmt.Errorf("listen plugin v2 gateway on %q: %w", addr, err)
	}

	leases := contract.NewLeaseService()
	kv := contract.NewMemoryDurableKVService()
	scoped := contract.NewScopedGateway(nil, nil, nil, leases)
	gwHandler := New(ServerConnector(s.Channels())).NewPluginV2GatewayServer(gateway.ServerConfig{
		Registry:      reg,
		Consent:       &registryConsentStore{reg: reg},
		ScopedGateway: scoped,
	}, kv, leases)

	srv := &http.Server{
		Handler:           gwHandler,
		TLSConfig:         reloader.ServerTLSConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		ErrorLog:          s.Log().With(mlog.String("source", "pluginv2_gateway")).StdLogger(mlog.LvlError),
	}

	done := make(chan struct{})
	s.PluginV2GatewayListenAddr = ln.Addr().(*net.TCPAddr)
	s.pluginV2GatewayServer = srv
	s.pluginV2GatewayDidFinishListen = done
	s.pluginV2CertReloader = reloader
	s.pluginV2Registry = reg
	s.pluginV2RegistryCloser = regCloser

	s.Log().Info("Plugin v2 gateway is listening", mlog.String("address", ln.Addr().String()))

	go func() {
		defer close(done)
		if serveErr := srv.ServeTLS(ln, "", ""); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.Log().Error("Error serving plugin v2 gateway", mlog.Err(serveErr))
		}
	}()

	return nil
}

func (s *Server) stopPluginV2Gateway() {
	if s.pluginV2GatewayServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), TimeToWaitForConnectionsToCloseOnServerShutdown)
		defer cancel()
		if err := s.pluginV2GatewayServer.Shutdown(ctx); err != nil {
			s.Log().Warn("Unable to shutdown plugin v2 gateway", mlog.Err(err))
		}
		if s.pluginV2GatewayDidFinishListen != nil {
			<-s.pluginV2GatewayDidFinishListen
		}
		_ = s.pluginV2GatewayServer.Close()
		s.pluginV2GatewayServer = nil
		s.pluginV2GatewayDidFinishListen = nil
	}
	if s.pluginV2CertReloader != nil {
		_ = s.pluginV2CertReloader.Close()
		s.pluginV2CertReloader = nil
	}
	if s.pluginV2RegistryCloser != nil {
		_ = s.pluginV2RegistryCloser.Close()
		s.pluginV2RegistryCloser = nil
	}
	s.pluginV2Registry = nil
	s.PluginV2GatewayListenAddr = nil
}

func (b *PluginV2GatewayBackend) apiFor(pluginID string) *PluginAPI {
	return NewPluginAPI(b.app, request.EmptyContext(b.app.Log()), &model.Manifest{Id: pluginID})
}

func (b *PluginV2GatewayBackend) GetOwnPluginConfig(_ context.Context, pluginID string, req *gateway.V2GetOwnPluginConfigRequest) (*gateway.V2GetOwnPluginConfigResponse, error) {
	if req != nil && req.PluginID != "" && req.PluginID != pluginID {
		return nil, fmt.Errorf("%w: plugin %q requested config for %q", contract.ErrCrossPluginDeny, pluginID, req.PluginID)
	}
	cfg := b.app.Config()
	raw := map[string]any{}
	if cfg != nil && cfg.PluginSettings.Plugins != nil {
		if m, ok := cfg.PluginSettings.Plugins[strings.ToLower(pluginID)]; ok {
			for k, v := range m {
				raw[k] = v
			}
		} else if m, ok := cfg.PluginSettings.Plugins[pluginID]; ok {
			for k, v := range m {
				raw[k] = v
			}
		}
	}
	return &gateway.V2GetOwnPluginConfigResponse{Config: raw}, nil
}

func (b *PluginV2GatewayBackend) GetConfig(_ context.Context, _ string) (*gateway.V2SiteConfigResponse, error) {
	cfg := b.app.Config()
	resp := &gateway.V2SiteConfigResponse{
		ChimeraOAuthProxyURL: os.Getenv("MM_PLUGINSETTINGS_CHIMERAOAUTHPROXYURL"),
	}
	if cfg != nil {
		if cfg.ServiceSettings.SiteURL != nil {
			resp.SiteURL = *cfg.ServiceSettings.SiteURL
		}
		if cfg.FileSettings.MaxFileSize != nil {
			resp.MaxFileSize = *cfg.FileSettings.MaxFileSize
		}
		if cfg.FileSettings.EnableFileAttachments != nil {
			resp.EnableFileAttachments = *cfg.FileSettings.EnableFileAttachments
		}
	}
	return resp, nil
}

func (b *PluginV2GatewayBackend) GetPost(_ context.Context, pluginID string, req *gateway.V2GetPostRequest) (*gateway.V2Post, error) {
	p, appErr := b.apiFor(pluginID).GetPost(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(p), nil
}

func (b *PluginV2GatewayBackend) CreatePost(_ context.Context, pluginID string, req *gateway.V2CreatePostRequest) (*gateway.V2Post, error) {
	post := &model.Post{
		ChannelId: req.ChannelID,
		UserId:    req.UserID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
		FileIds:   model.StringArray(req.FileIDs),
		CreateAt:  req.CreateAt,
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	created, appErr := b.apiFor(pluginID).CreatePost(post)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(created), nil
}

func (b *PluginV2GatewayBackend) UpdatePost(_ context.Context, pluginID string, req *gateway.V2UpdatePostRequest) (*gateway.V2Post, error) {
	post := &model.Post{
		Id:        req.ID,
		ChannelId: req.ChannelID,
		UserId:    req.UserID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
		FileIds:   model.StringArray(req.FileIDs),
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	updated, appErr := b.apiFor(pluginID).UpdatePost(post)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(updated), nil
}

func (b *PluginV2GatewayBackend) DeletePost(_ context.Context, pluginID string, req *gateway.V2DeletePostRequest) error {
	if appErr := b.apiFor(pluginID).DeletePost(req.PostID); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetPostsSince(_ context.Context, pluginID string, req *gateway.V2GetPostsSinceRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostsSince(req.ChannelID, req.SinceMS)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

func (b *PluginV2GatewayBackend) GetPostThread(_ context.Context, pluginID string, req *gateway.V2GetPostThreadRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostThread(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

func (b *PluginV2GatewayBackend) GetPostsForChannel(_ context.Context, pluginID string, req *gateway.V2GetPostsForChannelRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostsForChannel(req.ChannelID, req.Page, req.PerPage)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

// GetFile enforces actor-scoped channel read permission before returning file content
// (fail-closed: never bypasses membership like privileged FilesReadContent).
func (b *PluginV2GatewayBackend) GetFile(_ context.Context, pluginID string, req *gateway.V2GetFileRequest) (*gateway.V2GetFileResponse, error) {
	if req.UserID == "" {
		return nil, fmt.Errorf("%w: GetFile requires user_id for actor-scoped authorization", contract.ErrScopeDenied)
	}
	api := b.apiFor(pluginID)
	fi, appErr := api.GetFileInfo(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	if fi.ChannelId == "" || !api.HasPermissionToChannel(req.UserID, fi.ChannelId, model.PermissionReadChannel) {
		return nil, fmt.Errorf("%w: user %q lacks read access to file %q", contract.ErrScopeDenied, req.UserID, req.FileID)
	}
	data, appErr := api.GetFile(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2GetFileResponse{Data: data}, nil
}

func (b *PluginV2GatewayBackend) SendEphemeralPost(_ context.Context, pluginID string, req *gateway.V2SendEphemeralPostRequest) (*gateway.V2Post, error) {
	post := &model.Post{
		ChannelId: req.ChannelID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	sent := b.apiFor(pluginID).SendEphemeralPost(req.UserID, post)
	return modelPostToV2(sent), nil
}

func (b *PluginV2GatewayBackend) PublishWebSocketEvent(_ context.Context, pluginID string, req *gateway.V2PublishWebSocketEventRequest) error {
	payload := map[string]any{}
	if len(req.PayloadJSON) > 0 {
		if err := json.Unmarshal(req.PayloadJSON, &payload); err != nil {
			return fmt.Errorf("invalid payload_json: %w", err)
		}
	}
	broadcast := &model.WebsocketBroadcast{
		UserId:    req.UserID,
		ChannelId: req.ChannelID,
		TeamId:    req.TeamID,
		OmitUsers: req.OmitUsers,
	}
	b.apiFor(pluginID).PublishWebSocketEvent(req.Event, payload, broadcast)
	return nil
}

func (b *PluginV2GatewayBackend) GetUser(_ context.Context, pluginID string, req *gateway.V2GetUserRequest) (*gateway.V2User, error) {
	u, appErr := b.apiFor(pluginID).GetUser(req.UserID)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(u), nil
}

func (b *PluginV2GatewayBackend) GetChannel(_ context.Context, pluginID string, req *gateway.V2GetChannelRequest) (*gateway.V2Channel, error) {
	ch, appErr := b.apiFor(pluginID).GetChannel(req.ChannelID)
	if appErr != nil {
		return nil, appErr
	}
	return modelChannelToV2(ch), nil
}

func (b *PluginV2GatewayBackend) GetChannelMember(_ context.Context, pluginID string, req *gateway.V2GetChannelMemberRequest) (*gateway.V2ChannelMember, error) {
	cm, appErr := b.apiFor(pluginID).GetChannelMember(req.ChannelID, req.UserID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2ChannelMember{
		ChannelID:   cm.ChannelId,
		UserID:      cm.UserId,
		Roles:       cm.Roles,
		SchemeUser:  cm.SchemeUser,
		SchemeAdmin: cm.SchemeAdmin,
		SchemeGuest: cm.SchemeGuest,
	}, nil
}

func (b *PluginV2GatewayBackend) GetDirectChannel(_ context.Context, pluginID string, req *gateway.V2GetDirectChannelRequest) (*gateway.V2Channel, error) {
	ch, appErr := b.apiFor(pluginID).GetDirectChannel(req.UserID1, req.UserID2)
	if appErr != nil {
		return nil, appErr
	}
	return modelChannelToV2(ch), nil
}

func (b *PluginV2GatewayBackend) GetChannelsForTeamForUser(_ context.Context, pluginID string, req *gateway.V2GetChannelsForTeamForUserRequest) (*gateway.V2ChannelsListResponse, error) {
	chs, appErr := b.apiFor(pluginID).GetChannelsForTeamForUser(req.TeamID, req.UserID, req.IncludeDeleted)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Channel, 0, len(chs))
	for _, ch := range chs {
		out = append(out, modelChannelToV2(ch))
	}
	return &gateway.V2ChannelsListResponse{Channels: out}, nil
}

func (b *PluginV2GatewayBackend) GetTeam(_ context.Context, pluginID string, req *gateway.V2GetTeamRequest) (*gateway.V2Team, error) {
	t, appErr := b.apiFor(pluginID).GetTeam(req.TeamID)
	if appErr != nil {
		return nil, appErr
	}
	return modelTeamToV2(t), nil
}

func (b *PluginV2GatewayBackend) GetTeamsForUser(_ context.Context, pluginID string, req *gateway.V2GetTeamsForUserRequest) (*gateway.V2TeamsListResponse, error) {
	teams, appErr := b.apiFor(pluginID).GetTeamsForUser(req.UserID)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Team, 0, len(teams))
	for _, t := range teams {
		out = append(out, modelTeamToV2(t))
	}
	return &gateway.V2TeamsListResponse{Teams: out}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToChannel(_ context.Context, pluginID string, req *gateway.V2HasPermissionToChannelRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToChannel(req.UserID, req.ChannelID, &model.Permission{Id: req.Permission})
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToTeam(_ context.Context, pluginID string, req *gateway.V2HasPermissionToTeamRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToTeam(req.UserID, req.TeamID, &model.Permission{Id: req.Permission})
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) EnsureBotUser(_ context.Context, pluginID string, req *gateway.V2EnsureBotUserRequest) (*gateway.V2EnsureBotUserResponse, error) {
	id, err := b.apiFor(pluginID).EnsureBotUser(&model.Bot{
		Username:    req.Username,
		DisplayName: req.DisplayName,
		Description: req.Description,
	})
	if err != nil {
		return nil, err
	}
	return &gateway.V2EnsureBotUserResponse{BotUserID: id}, nil
}

func (b *PluginV2GatewayBackend) SetProfileImage(_ context.Context, pluginID string, req *gateway.V2SetProfileImageRequest) error {
	if appErr := b.apiFor(pluginID).SetProfileImage(req.UserID, req.ImageData); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetFileInfo(_ context.Context, pluginID string, req *gateway.V2GetFileInfoRequest) (*gateway.V2FileInfo, error) {
	fi, appErr := b.apiFor(pluginID).GetFileInfo(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	return modelFileInfoToV2(fi), nil
}

func (b *PluginV2GatewayBackend) UploadFile(_ context.Context, pluginID string, req *gateway.V2UploadFileRequest) (*gateway.V2FileInfo, error) {
	fi, appErr := b.apiFor(pluginID).UploadFile(req.Data, req.ChannelID, req.Filename)
	if appErr != nil {
		return nil, appErr
	}
	return modelFileInfoToV2(fi), nil
}

func (b *PluginV2GatewayBackend) GetReactions(_ context.Context, pluginID string, req *gateway.V2GetReactionsRequest) (*gateway.V2ReactionsListResponse, error) {
	rxns, appErr := b.apiFor(pluginID).GetReactions(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Reaction, 0, len(rxns))
	for _, r := range rxns {
		out = append(out, &gateway.V2Reaction{
			UserID:    r.UserId,
			PostID:    r.PostId,
			EmojiName: r.EmojiName,
			CreateAt:  r.CreateAt,
		})
	}
	return &gateway.V2ReactionsListResponse{Reactions: out}, nil
}

func (b *PluginV2GatewayBackend) AddReaction(_ context.Context, pluginID string, req *gateway.V2Reaction) (*gateway.V2Reaction, error) {
	r, appErr := b.apiFor(pluginID).AddReaction(&model.Reaction{
		UserId:    req.UserID,
		PostId:    req.PostID,
		EmojiName: req.EmojiName,
	})
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2Reaction{
		UserID:    r.UserId,
		PostID:    r.PostId,
		EmojiName: r.EmojiName,
		CreateAt:  r.CreateAt,
	}, nil
}

func (b *PluginV2GatewayBackend) RegisterCommand(_ context.Context, pluginID string, req *gateway.V2CommandRegistration) error {
	cmd := &model.Command{
		TeamId:               req.TeamID,
		Trigger:              req.Trigger,
		DisplayName:          req.DisplayName,
		Description:          req.Description,
		AutoComplete:         req.AutoComplete,
		AutoCompleteDesc:     req.AutoCompleteDesc,
		AutoCompleteHint:     req.AutoCompleteHint,
		AutocompleteIconData: req.AutocompleteIconData,
		IconURL:              req.IconURL,
		Username:             req.Username,
	}
	if len(req.AutocompleteDataJSON) > 0 {
		var ac model.AutocompleteData
		if err := json.Unmarshal(req.AutocompleteDataJSON, &ac); err != nil {
			return fmt.Errorf("invalid autocomplete_data_json: %w", err)
		}
		cmd.AutocompleteData = &ac
	}
	return b.apiFor(pluginID).RegisterCommand(cmd)
}

func (b *PluginV2GatewayBackend) UnregisterCommand(_ context.Context, pluginID string, req *gateway.V2CommandUnregistration) error {
	return b.apiFor(pluginID).UnregisterCommand(req.TeamID, req.Trigger)
}

// --- V2PropertyBackend ---

func (b *PluginV2GatewayBackend) GetPropertyGroup(_ context.Context, pluginID string, req *gateway.V2GetPropertyGroupRequest) (*gateway.V2PropertyGroup, error) {
	pg, err := b.apiFor(pluginID).GetPropertyGroup(req.Name)
	if err != nil {
		return nil, err
	}
	return &gateway.V2PropertyGroup{ID: pg.ID, Name: pg.Name}, nil
}

func (b *PluginV2GatewayBackend) GetPropertyField(_ context.Context, pluginID string, req *gateway.V2GetPropertyFieldRequest) (*gateway.V2PropertyField, error) {
	pf, err := b.apiFor(pluginID).GetPropertyField(req.GroupID, req.FieldID)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(pf), nil
}

func (b *PluginV2GatewayBackend) CreatePropertyField(_ context.Context, pluginID string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	mf, err := v2PropertyFieldToModel(field)
	if err != nil {
		return nil, err
	}
	created, err := b.apiFor(pluginID).CreatePropertyField(mf)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(created), nil
}

func (b *PluginV2GatewayBackend) UpdatePropertyField(_ context.Context, pluginID string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	mf, err := v2PropertyFieldToModel(field)
	if err != nil {
		return nil, err
	}
	updated, err := b.apiFor(pluginID).UpdatePropertyField(field.GroupID, mf)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(updated), nil
}

func (b *PluginV2GatewayBackend) DeletePropertyField(_ context.Context, pluginID string, req *gateway.V2DeletePropertyFieldRequest) error {
	return b.apiFor(pluginID).DeletePropertyField(req.GroupID, req.FieldID)
}

func (b *PluginV2GatewayBackend) SearchPropertyFields(_ context.Context, pluginID string, req *gateway.V2SearchPropertyFieldsRequest) (*gateway.V2PropertyFieldsListResponse, error) {
	opts := model.PropertyFieldSearchOpts{
		GroupID:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIDs:      req.TargetIDs,
		ObjectType:     req.ObjectType,
		IncludeDeleted: req.IncludeDeleted,
		PerPage:        req.PerPage,
	}
	if req.CursorID != "" {
		opts.Cursor.PropertyFieldID = req.CursorID
	}
	fields, err := b.apiFor(pluginID).SearchPropertyFields(req.GroupID, opts)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyField, 0, len(fields))
	for _, f := range fields {
		out = append(out, modelPropertyFieldToV2(f))
	}
	return &gateway.V2PropertyFieldsListResponse{Fields: out}, nil
}

func (b *PluginV2GatewayBackend) GetPropertyFieldOptions(_ context.Context, pluginID string, req *gateway.V2GetPropertyFieldOptionsRequest) (*gateway.V2PropertyFieldOptionsResponse, error) {
	page, err := b.apiFor(pluginID).GetPropertyFieldOptions("", req.FieldID, 0, "", 0)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	return &gateway.V2PropertyFieldOptionsResponse{OptionsJSON: raw}, nil
}

func (b *PluginV2GatewayBackend) SearchPropertyValues(_ context.Context, pluginID string, req *gateway.V2SearchPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	opts := model.PropertyValueSearchOpts{
		GroupID:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIDs:      req.TargetIDs,
		FieldID:        req.FieldID,
		IncludeDeleted: req.IncludeDeleted,
		SinceUpdateAt:  req.SinceUpdateAt,
		PerPage:        req.PerPage,
	}
	if req.CursorID != "" {
		opts.Cursor.PropertyValueID = req.CursorID
	}
	vals, err := b.apiFor(pluginID).SearchPropertyValues(req.GroupID, opts)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyValue, 0, len(vals))
	for _, v := range vals {
		out = append(out, modelPropertyValueToV2(v))
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (b *PluginV2GatewayBackend) UpsertPropertyValue(_ context.Context, pluginID string, val *gateway.V2PropertyValue) (*gateway.V2PropertyValue, error) {
	mv := v2PropertyValueToModel(val)
	upserted, err := b.apiFor(pluginID).UpsertPropertyValue(mv)
	if err != nil {
		return nil, err
	}
	return modelPropertyValueToV2(upserted), nil
}

func (b *PluginV2GatewayBackend) UpsertPropertyValues(_ context.Context, pluginID string, req *gateway.V2UpsertPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	mvs := make([]*model.PropertyValue, 0, len(req.Values))
	for _, v := range req.Values {
		mvs = append(mvs, v2PropertyValueToModel(v))
	}
	upserted, err := b.apiFor(pluginID).UpsertPropertyValues(mvs)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyValue, 0, len(upserted))
	for _, v := range upserted {
		out = append(out, modelPropertyValueToV2(v))
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (b *PluginV2GatewayBackend) DeletePropertyValue(_ context.Context, pluginID string, req *gateway.V2DeletePropertyValueRequest) error {
	return b.apiFor(pluginID).DeletePropertyValue(req.GroupID, req.ValueID)
}

// --- V2KVBackend ---

func (b *PluginV2GatewayBackend) KVGet(ctx context.Context, pluginID string, req *gateway.V2KVGetRequest) (*gateway.V2KVGetResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	val, found, err := b.kv.Get(ctx, pluginID, req.Key)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVGetResponse{Found: found, Value: val}, nil
}

func (b *PluginV2GatewayBackend) KVSet(ctx context.Context, pluginID string, req *gateway.V2KVSetRequest) error {
	if b.kv == nil {
		return errors.New("pluginv2: durable kv service not configured")
	}
	return b.kv.Set(ctx, pluginID, req.Key, req.Value, time.Duration(req.TTLSeconds)*time.Second)
}

func (b *PluginV2GatewayBackend) KVCompareAndSet(ctx context.Context, pluginID string, req *gateway.V2KVCompareAndSetRequest) (*gateway.V2KVCompareAndSetResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	swapped, err := b.kv.CompareAndSet(
		ctx,
		pluginID,
		req.Key,
		req.HasOldValue,
		req.OldValue,
		req.DeleteOnMatch,
		req.NewValue,
		time.Duration(req.TTLSeconds)*time.Second,
	)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVCompareAndSetResponse{Swapped: swapped}, nil
}

func (b *PluginV2GatewayBackend) KVDelete(ctx context.Context, pluginID string, req *gateway.V2KVDeleteRequest) error {
	if b.kv == nil {
		return errors.New("pluginv2: durable kv service not configured")
	}
	return b.kv.Delete(ctx, pluginID, req.Key)
}

func (b *PluginV2GatewayBackend) KVList(ctx context.Context, pluginID string, req *gateway.V2KVListRequest) (*gateway.V2KVListResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	keys, err := b.kv.List(ctx, pluginID, req.Prefix, req.Page, req.PerPage)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVListResponse{Keys: keys}, nil
}

// --- V2LeaseBackend ---

func (b *PluginV2GatewayBackend) LeaseAcquire(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) (*gateway.V2LeaseResponse, error) {
	if b.leases == nil {
		return nil, errors.New("pluginv2: lease service not configured")
	}
	acquired, holder := b.leases.Acquire(pluginID, req.Key, req.HolderID, time.Duration(req.TTLSeconds)*time.Second)
	return &gateway.V2LeaseResponse{Acquired: acquired, CurrentHolder: holder}, nil
}

func (b *PluginV2GatewayBackend) LeaseRenew(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) (*gateway.V2LeaseResponse, error) {
	if b.leases == nil {
		return nil, errors.New("pluginv2: lease service not configured")
	}
	ok, holder := b.leases.Renew(pluginID, req.Key, req.HolderID, time.Duration(req.TTLSeconds)*time.Second)
	return &gateway.V2LeaseResponse{Acquired: ok, CurrentHolder: holder}, nil
}

func (b *PluginV2GatewayBackend) LeaseRelease(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) error {
	if b.leases == nil {
		return errors.New("pluginv2: lease service not configured")
	}
	b.leases.Release(pluginID, req.Key, req.HolderID)
	return nil
}

// --- V2PluginAPIExtBackend ---

func (b *PluginV2GatewayBackend) SavePluginConfig(_ context.Context, pluginID string, req *gateway.V2SavePluginConfigRequest) error {
	if appErr := b.apiFor(pluginID).SavePluginConfig(req.Config); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetLicense(_ context.Context, pluginID string) (*gateway.V2LicenseResponse, error) {
	lic := b.apiFor(pluginID).GetLicense()
	if lic == nil {
		return &gateway.V2LicenseResponse{Licensed: false}, nil
	}
	var featuresJSON json.RawMessage
	if lic.Features != nil {
		if raw, err := json.Marshal(lic.Features); err == nil {
			featuresJSON = raw
		}
	}
	return &gateway.V2LicenseResponse{
		ID:           lic.Id,
		SkuShortName: lic.SkuShortName,
		FeaturesJSON: featuresJSON,
		Licensed:     true,
	}, nil
}

// GetServerVersion returns a non-empty semantic version string so callers like
// pluginapi.BotService.EnsureBot never panic on an empty server version.
func (b *PluginV2GatewayBackend) GetServerVersion(_ context.Context, pluginID string) (*gateway.V2ServerVersionResponse, error) {
	ver := strings.TrimSpace(b.apiFor(pluginID).GetServerVersion())
	if ver == "" {
		ver = strings.TrimSpace(model.CurrentVersion)
	}
	if ver == "" {
		ver = "10.0.0"
	}
	return &gateway.V2ServerVersionResponse{Version: ver}, nil
}

func (b *PluginV2GatewayBackend) GetUserByUsername(_ context.Context, pluginID string, req *gateway.V2GetUserByUsernameRequest) (*gateway.V2User, error) {
	u, appErr := b.apiFor(pluginID).GetUserByUsername(req.Username)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(u), nil
}

func (b *PluginV2GatewayBackend) UpdateUser(_ context.Context, pluginID string, req *gateway.V2UpdateUserRequest) (*gateway.V2User, error) {
	if req == nil || req.User == nil {
		return nil, errors.New("pluginv2: user is required")
	}
	u := &model.User{
		Id:        req.User.ID,
		Username:  req.User.Username,
		Email:     req.User.Email,
		FirstName: req.User.FirstName,
		LastName:  req.User.LastName,
		Nickname:  req.User.Nickname,
		Roles:     req.User.Roles,
		IsBot:     req.User.IsBot,
		Locale:    req.User.Locale,
	}
	if len(req.User.Props) > 0 {
		u.Props = model.StringMap(req.User.Props)
	}
	updated, appErr := b.apiFor(pluginID).UpdateUser(u)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(updated), nil
}

func (b *PluginV2GatewayBackend) OpenInteractiveDialog(_ context.Context, pluginID string, req *gateway.V2OpenInteractiveDialogRequest) error {
	var dialog model.OpenDialogRequest
	if err := json.Unmarshal(req.DialogJSON, &dialog); err != nil {
		return fmt.Errorf("invalid dialog_json: %w", err)
	}
	if appErr := b.apiFor(pluginID).OpenInteractiveDialog(dialog); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) LogAuditRec(_ context.Context, pluginID string, req *gateway.V2LogAuditRecRequest) error {
	var rec model.AuditRecord
	if err := json.Unmarshal(req.RecordJSON, &rec); err != nil {
		return fmt.Errorf("invalid record_json: %w", err)
	}
	b.apiFor(pluginID).LogAuditRec(&rec)
	return nil
}

func (b *PluginV2GatewayBackend) RegisterChannelGuard(_ context.Context, pluginID string, req *gateway.V2ChannelGuardRequest) error {
	if b.filterStore == nil {
		return errors.New("pluginv2: filter store not configured")
	}
	_, err := b.filterStore.RegisterChannelGuard(pluginID, req.ChannelIDs)
	return err
}

func (b *PluginV2GatewayBackend) UnregisterChannelGuard(_ context.Context, pluginID string, req *gateway.V2ChannelGuardRequest) error {
	if b.filterStore == nil {
		return errors.New("pluginv2: filter store not configured")
	}
	_, err := b.filterStore.UnregisterChannelGuard(pluginID, req.ChannelIDs)
	return err
}

func (b *PluginV2GatewayBackend) HasPermissionToFileAction(_ context.Context, pluginID string, req *gateway.V2HasPermissionToFileActionRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToFileAction(req.SessionID, req.FileID, req.Action)
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToChannelAction(_ context.Context, pluginID string, req *gateway.V2HasPermissionToChannelActionRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToChannelAction(req.SessionID, req.ChannelID, req.Action)
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) BroadcastReplicaEvent(ctx context.Context, pluginID string, req *gateway.V2ReplicaEvent) error {
	if b.broadcaster != nil {
		return b.broadcaster(ctx, pluginID, req.Topic, req.Payload)
	}
	b.apiFor(pluginID).PublishWebSocketEvent("plugin_v2_replica_event", map[string]any{
		"plugin_id": pluginID,
		"topic":     req.Topic,
		"payload":   req.Payload,
	}, &model.WebsocketBroadcast{})
	return nil
}

// --- V2FilestoreBackend ---

// FilesWritePrefix writes archive/export bytes to Core's configured filestore using Core's own
// FileSettings (so storage secrets never leave Core), strictly scoped to the plugin's declared prefix.
func (b *PluginV2GatewayBackend) FilesWritePrefix(_ context.Context, pluginID string, req *gateway.V2FilesWritePrefixRequest) (*gateway.V2FilesWritePrefixResponse, error) {
	if b.scoped == nil {
		return nil, fmt.Errorf("%w: scoped gateway not configured", contract.ErrFilestorePrefixDenied)
	}
	cleanedPath, err := b.scoped.ValidateFilestorePath(pluginID, req.Path)
	if err != nil {
		return nil, err
	}
	written, appErr := b.app.WriteFile(bytes.NewReader(req.Data), cleanedPath)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2FilesWritePrefixResponse{
		Path:         cleanedPath,
		BytesWritten: written,
	}, nil
}

// FilesReadContent performs a privileged file read for plugins granted files:read_all_bypass_membership.
func (b *PluginV2GatewayBackend) FilesReadContent(_ context.Context, pluginID string, req *gateway.V2FilesReadContentRequest) (*gateway.V2FilesReadContentResponse, error) {
	data, appErr := b.apiFor(pluginID).GetFile(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2FilesReadContentResponse{Data: data}, nil
}

// --- Conversion helpers ---

func decodeV2PostProps(strProps map[string]string, rawJSON json.RawMessage) (model.StringInterface, error) {
	out := model.StringInterface{}
	if len(rawJSON) > 0 {
		if err := json.Unmarshal(rawJSON, &out); err != nil {
			return nil, fmt.Errorf("invalid props_json: %w", err)
		}
	}
	for k, v := range strProps {
		out[k] = v
	}
	return out, nil
}

func modelPostToV2(p *model.Post) *gateway.V2Post {
	if p == nil {
		return nil
	}
	out := &gateway.V2Post{
		ID:        p.Id,
		ChannelID: p.ChannelId,
		UserID:    p.UserId,
		Message:   p.Message,
		Type:      p.Type,
		RootID:    p.RootId,
		FileIDs:   []string(p.FileIds),
		CreateAt:  p.CreateAt,
		UpdateAt:  p.UpdateAt,
		DeleteAt:  p.DeleteAt,
	}
	if props := p.GetProps(); len(props) > 0 {
		if raw, err := json.Marshal(props); err == nil {
			out.PropsJSON = raw
		}
		strProps := make(map[string]string, len(props))
		for k, v := range props {
			if s, ok := v.(string); ok {
				strProps[k] = s
			}
		}
		if len(strProps) > 0 {
			out.Props = strProps
		}
	}
	return out
}

func modelPostListToV2(pl *model.PostList) *gateway.V2PostsListResponse {
	if pl == nil {
		return &gateway.V2PostsListResponse{}
	}
	out := make([]*gateway.V2Post, 0, len(pl.Order))
	for _, id := range pl.Order {
		if p, ok := pl.Posts[id]; ok {
			out = append(out, modelPostToV2(p))
		}
	}
	return &gateway.V2PostsListResponse{Posts: out}
}

func modelUserToV2(u *model.User) *gateway.V2User {
	if u == nil {
		return nil
	}
	var props map[string]string
	if len(u.Props) > 0 {
		props = make(map[string]string, len(u.Props))
		for k, v := range u.Props {
			props[k] = v
		}
	}
	return &gateway.V2User{
		ID:        u.Id,
		Username:  u.Username,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Nickname:  u.Nickname,
		Roles:     u.Roles,
		IsBot:     u.IsBot,
		DeleteAt:  u.DeleteAt,
		Props:     props,
		Locale:    u.Locale,
	}
}

func modelChannelToV2(ch *model.Channel) *gateway.V2Channel {
	if ch == nil {
		return nil
	}
	return &gateway.V2Channel{
		ID:          ch.Id,
		TeamID:      ch.TeamId,
		Type:        string(ch.Type),
		Name:        ch.Name,
		DisplayName: ch.DisplayName,
		Header:      ch.Header,
		Purpose:     ch.Purpose,
		DeleteAt:    ch.DeleteAt,
	}
}

func modelTeamToV2(t *model.Team) *gateway.V2Team {
	if t == nil {
		return nil
	}
	return &gateway.V2Team{
		ID:          t.Id,
		Name:        t.Name,
		DisplayName: t.DisplayName,
		Type:        t.Type,
		DeleteAt:    t.DeleteAt,
	}
}

func modelFileInfoToV2(fi *model.FileInfo) *gateway.V2FileInfo {
	if fi == nil {
		return nil
	}
	return &gateway.V2FileInfo{
		ID:        fi.Id,
		UserID:    fi.CreatorId,
		PostID:    fi.PostId,
		ChannelID: fi.ChannelId,
		Name:      fi.Name,
		Extension: fi.Extension,
		Size:      fi.Size,
		MimeType:  fi.MimeType,
		CreateAt:  fi.CreateAt,
	}
}

func modelPropertyFieldToV2(pf *model.PropertyField) *gateway.V2PropertyField {
	if pf == nil {
		return nil
	}
	out := &gateway.V2PropertyField{
		ID:         pf.ID,
		GroupID:    pf.GroupID,
		Name:       pf.Name,
		Type:       string(pf.Type),
		TargetID:   pf.TargetID,
		TargetType: pf.TargetType,
		ObjectType: pf.ObjectType,
		CreateAt:   pf.CreateAt,
		UpdateAt:   pf.UpdateAt,
		DeleteAt:   pf.DeleteAt,
	}
	if len(pf.Attrs) > 0 {
		if raw, err := json.Marshal(pf.Attrs); err == nil {
			out.AttrsJSON = raw
		}
	}
	return out
}

func v2PropertyFieldToModel(pf *gateway.V2PropertyField) (*model.PropertyField, error) {
	out := &model.PropertyField{
		ID:         pf.ID,
		GroupID:    pf.GroupID,
		Name:       pf.Name,
		Type:       model.PropertyFieldType(pf.Type),
		TargetID:   pf.TargetID,
		TargetType: pf.TargetType,
		ObjectType: pf.ObjectType,
	}
	if len(pf.AttrsJSON) > 0 {
		var attrs model.StringInterface
		if err := json.Unmarshal(pf.AttrsJSON, &attrs); err != nil {
			return nil, fmt.Errorf("invalid attrs_json: %w", err)
		}
		out.Attrs = attrs
	}
	return out, nil
}

func modelPropertyValueToV2(pv *model.PropertyValue) *gateway.V2PropertyValue {
	if pv == nil {
		return nil
	}
	return &gateway.V2PropertyValue{
		ID:         pv.ID,
		TargetID:   pv.TargetID,
		TargetType: pv.TargetType,
		GroupID:    pv.GroupID,
		FieldID:    pv.FieldID,
		ValueJSON:  pv.Value,
		CreateAt:   pv.CreateAt,
		UpdateAt:   pv.UpdateAt,
		DeleteAt:   pv.DeleteAt,
	}
}

func v2PropertyValueToModel(pv *gateway.V2PropertyValue) *model.PropertyValue {
	return &model.PropertyValue{
		ID:         pv.ID,
		TargetID:   pv.TargetID,
		TargetType: pv.TargetType,
		GroupID:    pv.GroupID,
		FieldID:    pv.FieldID,
		Value:      pv.ValueJSON,
	}
}
