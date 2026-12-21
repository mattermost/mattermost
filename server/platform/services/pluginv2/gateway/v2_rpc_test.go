// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway_test

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

type fakeV2CoreBackend struct {
	wsEvents       []*gateway.V2PublishWebSocketEventRequest
	registeredCmds []*gateway.V2CommandRegistration
	profileImages  map[string][]byte
	deletedPosts   []string
	posts          map[string]*gateway.V2Post
	reactions      map[string][]*gateway.V2Reaction
	files          map[string]*gateway.V2FileInfo
}

func newFakeV2CoreBackend() *fakeV2CoreBackend {
	return &fakeV2CoreBackend{
		profileImages: make(map[string][]byte),
		posts:         make(map[string]*gateway.V2Post),
		reactions:     make(map[string][]*gateway.V2Reaction),
		files:         make(map[string]*gateway.V2FileInfo),
	}
}

func (f *fakeV2CoreBackend) GetOwnPluginConfig(_ context.Context, _ string, _ *gateway.V2GetOwnPluginConfigRequest) (*gateway.V2GetOwnPluginConfigResponse, error) {
	return &gateway.V2GetOwnPluginConfigResponse{Config: map[string]any{"enabled": true}}, nil
}

func (f *fakeV2CoreBackend) GetConfig(_ context.Context, _ string) (*gateway.V2SiteConfigResponse, error) {
	return &gateway.V2SiteConfigResponse{SiteURL: "https://mm.example.com", MaxFileSize: 50_000_000, EnableFileAttachments: true}, nil
}

func (f *fakeV2CoreBackend) GetPost(_ context.Context, _ string, req *gateway.V2GetPostRequest) (*gateway.V2Post, error) {
	return f.posts[req.PostID], nil
}

func (f *fakeV2CoreBackend) CreatePost(_ context.Context, _ string, req *gateway.V2CreatePostRequest) (*gateway.V2Post, error) {
	p := &gateway.V2Post{
		ID:        "post-1",
		ChannelID: req.ChannelID,
		UserID:    req.UserID,
		Message:   req.Message,
		Type:      req.Type,
		RootID:    req.RootID,
		FileIDs:   req.FileIDs,
		Props:     req.Props,
		PropsJSON: req.PropsJSON,
		CreateAt:  req.CreateAt,
	}
	f.posts[p.ID] = p
	return p, nil
}

func (f *fakeV2CoreBackend) UpdatePost(_ context.Context, _ string, req *gateway.V2UpdatePostRequest) (*gateway.V2Post, error) {
	p := &gateway.V2Post{
		ID:        req.ID,
		ChannelID: req.ChannelID,
		UserID:    req.UserID,
		Message:   req.Message,
		Type:      req.Type,
		RootID:    req.RootID,
		FileIDs:   req.FileIDs,
		Props:     req.Props,
		PropsJSON: req.PropsJSON,
		UpdateAt:  2000,
	}
	f.posts[p.ID] = p
	return p, nil
}

func (f *fakeV2CoreBackend) DeletePost(_ context.Context, _ string, req *gateway.V2DeletePostRequest) error {
	f.deletedPosts = append(f.deletedPosts, req.PostID)
	delete(f.posts, req.PostID)
	return nil
}

func (f *fakeV2CoreBackend) GetPostsSince(_ context.Context, _ string, req *gateway.V2GetPostsSinceRequest) (*gateway.V2PostsListResponse, error) {
	var out []*gateway.V2Post
	for _, p := range f.posts {
		if p.ChannelID == req.ChannelID && p.CreateAt >= req.SinceMS {
			out = append(out, p)
		}
	}
	return &gateway.V2PostsListResponse{Posts: out}, nil
}

func (f *fakeV2CoreBackend) SendEphemeralPost(_ context.Context, _ string, req *gateway.V2SendEphemeralPostRequest) (*gateway.V2Post, error) {
	return &gateway.V2Post{
		ID:        "eph-1",
		ChannelID: req.ChannelID,
		UserID:    req.UserID,
		Message:   req.Message,
		Type:      req.Type,
		RootID:    req.RootID,
		Props:     req.Props,
		PropsJSON: req.PropsJSON,
	}, nil
}

func (f *fakeV2CoreBackend) PublishWebSocketEvent(_ context.Context, _ string, req *gateway.V2PublishWebSocketEventRequest) error {
	f.wsEvents = append(f.wsEvents, req)
	return nil
}

func (f *fakeV2CoreBackend) GetUser(_ context.Context, _ string, req *gateway.V2GetUserRequest) (*gateway.V2User, error) {
	return &gateway.V2User{ID: req.UserID, Username: "alice", Email: "alice@example.com", Roles: "system_user"}, nil
}

func (f *fakeV2CoreBackend) GetChannel(_ context.Context, _ string, req *gateway.V2GetChannelRequest) (*gateway.V2Channel, error) {
	return &gateway.V2Channel{ID: req.ChannelID, TeamID: "team-1", Type: "O", Name: "town-square", DisplayName: "Town Square"}, nil
}

func (f *fakeV2CoreBackend) GetChannelMember(_ context.Context, _ string, req *gateway.V2GetChannelMemberRequest) (*gateway.V2ChannelMember, error) {
	return &gateway.V2ChannelMember{ChannelID: req.ChannelID, UserID: req.UserID, SchemeUser: true, SchemeAdmin: true}, nil
}

func (f *fakeV2CoreBackend) GetDirectChannel(_ context.Context, _ string, req *gateway.V2GetDirectChannelRequest) (*gateway.V2Channel, error) {
	return &gateway.V2Channel{ID: "dm-" + req.UserID1 + "-" + req.UserID2, Type: "D", Name: req.UserID1 + "__" + req.UserID2}, nil
}

func (f *fakeV2CoreBackend) GetChannelsForTeamForUser(_ context.Context, _ string, req *gateway.V2GetChannelsForTeamForUserRequest) (*gateway.V2ChannelsListResponse, error) {
	return &gateway.V2ChannelsListResponse{
		Channels: []*gateway.V2Channel{{ID: "ch-1", TeamID: req.TeamID, Name: "general"}},
	}, nil
}

func (f *fakeV2CoreBackend) GetTeam(_ context.Context, _ string, req *gateway.V2GetTeamRequest) (*gateway.V2Team, error) {
	return &gateway.V2Team{ID: req.TeamID, Name: "core", DisplayName: "Core Team", Type: "O"}, nil
}

func (f *fakeV2CoreBackend) GetTeamsForUser(_ context.Context, _ string, _ *gateway.V2GetTeamsForUserRequest) (*gateway.V2TeamsListResponse, error) {
	return &gateway.V2TeamsListResponse{
		Teams: []*gateway.V2Team{{ID: "team-1", Name: "core", DisplayName: "Core Team"}},
	}, nil
}

func (f *fakeV2CoreBackend) HasPermissionToChannel(_ context.Context, _ string, req *gateway.V2HasPermissionToChannelRequest) (*gateway.V2PermissionResponse, error) {
	return &gateway.V2PermissionResponse{Allowed: req.Permission == "create_post"}, nil
}

func (f *fakeV2CoreBackend) HasPermissionToTeam(_ context.Context, _ string, req *gateway.V2HasPermissionToTeamRequest) (*gateway.V2PermissionResponse, error) {
	return &gateway.V2PermissionResponse{Allowed: req.Permission == "create_public_channel"}, nil
}

func (f *fakeV2CoreBackend) EnsureBotUser(_ context.Context, _ string, req *gateway.V2EnsureBotUserRequest) (*gateway.V2EnsureBotUserResponse, error) {
	return &gateway.V2EnsureBotUserResponse{BotUserID: "bot-" + req.Username}, nil
}

func (f *fakeV2CoreBackend) SetProfileImage(_ context.Context, _ string, req *gateway.V2SetProfileImageRequest) error {
	f.profileImages[req.UserID] = append([]byte(nil), req.ImageData...)
	return nil
}

func (f *fakeV2CoreBackend) GetFileInfo(_ context.Context, _ string, req *gateway.V2GetFileInfoRequest) (*gateway.V2FileInfo, error) {
	return f.files[req.FileID], nil
}

func (f *fakeV2CoreBackend) UploadFile(_ context.Context, _ string, req *gateway.V2UploadFileRequest) (*gateway.V2FileInfo, error) {
	fi := &gateway.V2FileInfo{
		ID:        "file-1",
		ChannelID: req.ChannelID,
		Name:      req.Filename,
		Size:      int64(len(req.Data)),
		MimeType:  "text/plain",
	}
	f.files[fi.ID] = fi
	return fi, nil
}

func (f *fakeV2CoreBackend) GetReactions(_ context.Context, _ string, req *gateway.V2GetReactionsRequest) (*gateway.V2ReactionsListResponse, error) {
	return &gateway.V2ReactionsListResponse{Reactions: f.reactions[req.PostID]}, nil
}

func (f *fakeV2CoreBackend) AddReaction(_ context.Context, _ string, req *gateway.V2Reaction) (*gateway.V2Reaction, error) {
	r := &gateway.V2Reaction{UserID: req.UserID, PostID: req.PostID, EmojiName: req.EmojiName, CreateAt: 3000}
	f.reactions[req.PostID] = append(f.reactions[req.PostID], r)
	return r, nil
}

func (f *fakeV2CoreBackend) RegisterCommand(_ context.Context, _ string, req *gateway.V2CommandRegistration) error {
	f.registeredCmds = append(f.registeredCmds, req)
	return nil
}

func (f *fakeV2CoreBackend) UnregisterCommand(_ context.Context, _ string, _ *gateway.V2CommandUnregistration) error {
	return nil
}

func TestGatewayV2RPCs_MTLSAndMode3UDS_All21RPCsAndScopeEnforcement(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("gw-v2-ca", 24*time.Hour)
	require.NoError(t, err)

	coreSAN := "mm-core-gateway.mattermost.svc"
	pluginID := "com.mattermost.zoom"
	pluginSAN := registry.SANForPlugin(pluginID, "mattermost")

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	pluginCert, pluginKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour)
	require.NoError(t, err)

	coreDir, pluginDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(pluginDir, pluginCert, pluginKey, ca.CertPEM))

	coreRel, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	defer func() { _ = coreRel.Close() }()
	pluginRel, err := mtls.NewCertReloader(pluginDir)
	require.NoError(t, err)
	defer func() { _ = pluginRel.Close() }()

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  pluginID,
		Placement: registry.PlacementRemote,
		Namespace: "mattermost",
	}))

	allScopes := map[string]struct{}{}
	scopeList := make([]string, 0, len(contract.RPCScopeTable))
	for _, sc := range contract.RPCScopeTable {
		if _, ok := allScopes[sc]; !ok {
			allScopes[sc] = struct{}{}
			scopeList = append(scopeList, sc)
		}
	}

	consentEval := contract.NewConsentEvaluator()
	manifest := contract.ManifestPermissions{
		PluginID:       pluginID,
		Scopes:         scopeList,
		DatabaseTier:   "none",
		IsolationLevel: contract.IsolationNone,
	}
	require.NoError(t, consentEval.RecordApproval(contract.ApprovalRecord{
		PluginID:          pluginID,
		PermissionsSHA256: manifest.PermissionsSHA256(),
		Tier:              contract.ClassifyRiskTier(manifest),
		ApprovedBy:        "admin-1",
	}))

	scoped := contract.NewScopedGateway(nil, consentEval, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes:   allScopes,
		Manifest: manifest,
	})

	backend := newFakeV2CoreBackend()

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry:      reg,
		ScopedGateway: scoped,
		V2Backend:     backend,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	grpcSrv := gw.NewGRPCServer(coreRel)
	go func() { _ = grpcSrv.Serve(ln) }()
	defer grpcSrv.Stop()

	// Exercise all 21 new RPCs + enriched CreatePost + RegisterCommand over Mode 4 mTLS gRPC.
	cli := sdk.NewMTLSGatewayClient(ln.Addr().String(), coreSAN, pluginRel)
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// 1. GetConfig (SiteURL)
	cfg, err := cli.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, "https://mm.example.com", cfg.SiteURL)

	// 2. CreatePost with type, props, root_id, file_ids, props_json
	created, err := cli.CreatePost(ctx, "", &sdk.CreatePostRequest{
		ChannelID: "ch-1",
		UserID:    "bot-zoom",
		Message:   "Zoom meeting started",
		Type:      "custom_zoom",
		RootID:    "root-9",
		FileIDs:   []string{"f-1", "f-2"},
		Props:     map[string]string{"meeting_id": "12345"},
		PropsJSON: json.RawMessage(`{"attachments":[{"title":"Join"}]}`),
		CreateAt:  1000,
	})
	require.NoError(t, err)
	require.Equal(t, "custom_zoom", created.Type)
	require.Equal(t, "root-9", created.RootID)
	require.Equal(t, []string{"f-1", "f-2"}, created.FileIDs)
	require.Equal(t, "12345", created.Props["meeting_id"])

	// 3. GetPostsSince
	sincePosts, err := cli.GetPostsSince(ctx, "", "ch-1", 500)
	require.NoError(t, err)
	require.Len(t, sincePosts, 1)

	// 4. UpdatePost
	updated, err := cli.UpdatePost(ctx, "", &sdk.UpdatePostRequest{
		ID:        created.ID,
		ChannelID: "ch-1",
		Message:   "Zoom meeting ended",
		Type:      "custom_zoom",
		Props:     map[string]string{"meeting_status": "ENDED"},
	})
	require.NoError(t, err)
	require.Equal(t, "Zoom meeting ended", updated.Message)

	// 5. SendEphemeralPost
	eph, err := cli.SendEphemeralPost(ctx, "", &sdk.SendEphemeralPostRequest{
		UserID:    "u-1",
		ChannelID: "ch-1",
		Message:   "Usage: /zoom start",
		RootID:    "root-9",
	})
	require.NoError(t, err)
	require.Equal(t, "eph-1", eph.ID)

	// 6. PublishWebSocketEvent
	require.NoError(t, cli.PublishWebSocketEvent(ctx, &sdk.PublishWebSocketEventRequest{
		Event:       "meeting_started",
		PayloadJSON: json.RawMessage(`{"url":"https://zoom.us/j/123"}`),
		ChannelID:   "ch-1",
	}))
	require.Len(t, backend.wsEvents, 1)
	require.Equal(t, "meeting_started", backend.wsEvents[0].Event)

	// 7. GetUser
	u, err := cli.GetUser(ctx, "", "u-1")
	require.NoError(t, err)
	require.Equal(t, "alice", u.Username)

	// 8. GetChannel & 9. GetChannelMember & 10. GetDirectChannel & 11. GetChannelsForTeamForUser
	ch, err := cli.GetChannel(ctx, "", "ch-1")
	require.NoError(t, err)
	require.Equal(t, "town-square", ch.Name)

	cm, err := cli.GetChannelMember(ctx, "", "ch-1", "u-1")
	require.NoError(t, err)
	require.True(t, cm.SchemeAdmin)

	dm, err := cli.GetDirectChannel(ctx, "", "u-1", "bot-zoom")
	require.NoError(t, err)
	require.Equal(t, "D", dm.Type)

	chs, err := cli.GetChannelsForTeamForUser(ctx, "", "team-1", "u-1", false)
	require.NoError(t, err)
	require.Len(t, chs, 1)

	// 12. GetTeam & 13. GetTeamsForUser
	team, err := cli.GetTeam(ctx, "", "team-1")
	require.NoError(t, err)
	require.Equal(t, "core", team.Name)

	teams, err := cli.GetTeamsForUser(ctx, "", "u-1")
	require.NoError(t, err)
	require.Len(t, teams, 1)

	// 14. HasPermissionToChannel & 15. HasPermissionToTeam
	okCh, err := cli.HasPermissionToChannel(ctx, "", "u-1", "ch-1", "create_post")
	require.NoError(t, err)
	require.True(t, okCh)

	okTeam, err := cli.HasPermissionToTeam(ctx, "", "u-1", "team-1", "create_public_channel")
	require.NoError(t, err)
	require.True(t, okTeam)

	// 16. EnsureBotUser & 17. SetProfileImage
	botID, err := cli.EnsureBotUser(ctx, &sdk.EnsureBotUserRequest{Username: "zoom", DisplayName: "Zoom"})
	require.NoError(t, err)
	require.Equal(t, "bot-zoom", botID)

	require.NoError(t, cli.SetProfileImage(ctx, botID, []byte("png-bytes")))
	require.Equal(t, []byte("png-bytes"), backend.profileImages[botID])

	// 18. UploadFile & 19. GetFileInfo
	fi, err := cli.UploadFile(ctx, "", "ch-1", "transcript.txt", []byte("hello world"))
	require.NoError(t, err)
	require.Equal(t, int64(11), fi.Size)

	gotFI, err := cli.GetFileInfo(ctx, "", fi.ID)
	require.NoError(t, err)
	require.Equal(t, "transcript.txt", gotFI.Name)

	// 20. AddReaction & 21. GetReactions
	rx, err := cli.AddReaction(ctx, "", &sdk.Reaction{UserID: "u-1", PostID: created.ID, EmojiName: "+1"})
	require.NoError(t, err)
	require.Equal(t, "+1", rx.EmojiName)

	rxs, err := cli.GetReactions(ctx, "", created.ID)
	require.NoError(t, err)
	require.Len(t, rxs, 1)

	// 22. DeletePost
	require.NoError(t, cli.DeletePost(ctx, "", created.ID))
	require.Equal(t, []string{created.ID}, backend.deletedPosts)

	// 23. RegisterCommand with autocomplete metadata
	require.NoError(t, cli.RegisterCommand(ctx, &sdk.CommandRegistration{
		Trigger:              "zoom",
		DisplayName:          "Zoom",
		Description:          "Start a Zoom meeting",
		AutoComplete:         true,
		AutoCompleteDesc:     "Available commands: start, help",
		AutoCompleteHint:     "[command]",
		AutocompleteDataJSON: json.RawMessage(`{"trigger":"zoom","sub_commands":[{"trigger":"start"}]}`),
		AutocompleteIconData: "data:image/svg+xml;base64,AAA",
	}))
	require.Len(t, backend.registeredCmds, 1)
	require.True(t, backend.registeredCmds[0].AutoComplete)
	require.Equal(t, "data:image/svg+xml;base64,AAA", backend.registeredCmds[0].AutocompleteIconData)

	// Verify Mode 3 UDS GatewayClient + NewMode3V2GatewayGRPCServer + scope denial (PermissionDenied).
	narrowScoped := contract.NewScopedGateway(nil, nil, nil, nil)
	narrowScoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes:   map[string]struct{}{"config:site": {}},
	})
	udsPath := filepath.Join(t.TempDir(), "gw.sock")
	udsLn, err := net.Listen("unix", udsPath)
	require.NoError(t, err)
	udsSrv := gateway.NewMode3V2GatewayGRPCServer(pluginID, narrowScoped, backend)
	go func() { _ = udsSrv.Serve(udsLn) }()
	defer udsSrv.Stop()

	udsCli := sdk.NewUDSGatewayClient(udsPath)
	defer func() { _ = udsCli.Close() }()
	udsCfg, err := udsCli.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, "https://mm.example.com", udsCfg.SiteURL)

	// Missing websocket:write scope MUST fail closed with PermissionDenied.
	err = udsCli.PublishWebSocketEvent(ctx, &sdk.PublishWebSocketEventRequest{Event: "denied"})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// Mode 3 spawn-token enforcement: missing or wrong token fails closed with Unauthenticated.
	tok, err := sdk.GenerateSpawnToken()
	require.NoError(t, err)
	tokPath := sdk.SocketPathForPluginSpawn(t.TempDir(), "gw-tok", sdk.GenerateSpawnID())
	tokLn, err := net.Listen("unix", tokPath)
	require.NoError(t, err)
	tokSrv := gateway.NewMode3V2GatewayGRPCServerWithToken(pluginID, tok, narrowScoped, backend)
	go func() { _ = tokSrv.Serve(tokLn) }()
	defer tokSrv.Stop()

	noTokCli := sdk.NewUDSGatewayClient(tokPath)
	defer func() { _ = noTokCli.Close() }()
	_, err = noTokCli.GetConfig(ctx)
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	badTokCli := sdk.NewUDSGatewayClientWithSpawnToken(tokPath, "wrong-token")
	defer func() { _ = badTokCli.Close() }()
	_, err = badTokCli.GetConfig(ctx)
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	goodTokCli := sdk.NewUDSGatewayClientWithSpawnToken(tokPath, tok)
	defer func() { _ = goodTokCli.Close() }()
	tokCfg, err := goodTokCli.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, "https://mm.example.com", tokCfg.SiteURL)
}
