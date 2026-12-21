// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdktest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
)

const (
	bufConnSize   = 4 << 20 // 4 MiB in-memory buffer
	fileChunkSize = 64 * 1024
)

// RecordedCall captures a single RPC call received by FakeGateway.
type RecordedCall struct {
	Method     string
	ActorToken string
	Request    proto.Message
}

type cacheItem struct {
	value     []byte
	expiresAt time.Time
}

type kvItem struct {
	value     []byte
	expiresAt time.Time
}

type leaseItem struct {
	holderID  string
	expiresAt time.Time
}

// FakeGateway is an in-memory, race-safe CoreGatewayService gRPC server backed by bufconn.
// It provides a real *sdk.GatewayClient so plugins can be unit-tested in-process without Core.
type FakeGateway struct {
	pb.UnimplementedCoreGatewayServiceServer

	mu sync.RWMutex

	// Core/site state.
	PluginConfig  map[string]any
	SiteConfig    *pb.SiteConfigResponse
	License       *pb.LicenseResponse
	ServerVersion string

	// Mattermost entities.
	Posts           map[string]*pb.PostResponse
	EphemeralPosts  []*pb.PostResponse
	Channels        map[string]*pb.ChannelResponse
	ChannelMembers  map[string]*pb.ChannelMemberResponse // key: channelID + ":" + userID
	ChannelAdmins   map[string][]string
	SchemeRoles     map[string]*pb.SchemeRolesResponse // key: channelID
	Teams           map[string]*pb.TeamResponse
	UserTeams       map[string][]*pb.TeamResponse
	Users           map[string]*pb.UserResponse
	UsersByUsername map[string]*pb.UserResponse
	Bots            map[string]*pb.EnsureBotUserResponse
	Reactions       map[string][]*pb.ReactionResponse // key: postID
	Files           map[string][]byte
	FileInfos       map[string]*pb.FileInfoResponse
	PrefixFiles     map[string][]byte
	ProfileImages   map[string][]byte

	// Gateway-first storage & coordination.
	kv              map[string]kvItem
	cache           map[string]cacheItem
	cacheCounters   map[string]int64
	leases          map[string]leaseItem
	Commands        map[string]*pb.CommandRegistration // key: teamID + ":" + trigger
	HookFilters     map[string]*pb.UpdateHookFilterRequest
	FilterRevision  int64
	ChannelGuards   map[string]bool
	ClusterNodes    []string
	WebSocketEvents []*pb.PublishWebSocketEventRequest
	ReplicaEvents   []*pb.ReplicaEvent
	AuditRecords    [][]byte
	PostDeliveries  []*pb.RecordPostDeliveryRequest
	Replicas        []*pb.RegisterReplicaRequest

	// Permissions (default allow when Permissions map has no explicit entry).
	DefaultAllowPermissions bool
	Permissions             map[string]bool

	// Properties API state.
	PropertyGroups       map[string]*pb.PropertyGroupResponse
	PropertyFields       map[string]*pb.PropertyFieldResponse
	PropertyFieldOptions map[string][]byte
	PropertyValues       map[string]*pb.PropertyValueResponse

	// Fault injection & call recording.
	injectedErrors map[string]error
	calls          []RecordedCall
	idSeq          atomic.Int64

	// In-memory gRPC transport.
	ln      *bufconn.Listener
	grpcSrv *grpc.Server
	conn    *grpc.ClientConn
	client  *sdk.GatewayClient
	closed  atomic.Bool
}

// NewFakeGateway starts an in-memory gRPC CoreGatewayService over bufconn and returns it.
func NewFakeGateway() (*FakeGateway, error) {
	fg := &FakeGateway{
		PluginConfig: make(map[string]any),
		SiteConfig: &pb.SiteConfigResponse{
			SiteUrl:               "http://localhost:8065",
			MaxFileSize:           50 << 20,
			EnableFileAttachments: true,
		},
		License: &pb.LicenseResponse{
			Id:           "test-license",
			SkuShortName: "enterprise",
			Licensed:     true,
		},
		ServerVersion:           "10.0.0",
		Posts:                   make(map[string]*pb.PostResponse),
		Channels:                make(map[string]*pb.ChannelResponse),
		ChannelMembers:          make(map[string]*pb.ChannelMemberResponse),
		ChannelAdmins:           make(map[string][]string),
		SchemeRoles:             make(map[string]*pb.SchemeRolesResponse),
		Teams:                   make(map[string]*pb.TeamResponse),
		UserTeams:               make(map[string][]*pb.TeamResponse),
		Users:                   make(map[string]*pb.UserResponse),
		UsersByUsername:         make(map[string]*pb.UserResponse),
		Bots:                    make(map[string]*pb.EnsureBotUserResponse),
		Reactions:               make(map[string][]*pb.ReactionResponse),
		Files:                   make(map[string][]byte),
		FileInfos:               make(map[string]*pb.FileInfoResponse),
		PrefixFiles:             make(map[string][]byte),
		ProfileImages:           make(map[string][]byte),
		kv:                      make(map[string]kvItem),
		cache:                   make(map[string]cacheItem),
		cacheCounters:           make(map[string]int64),
		leases:                  make(map[string]leaseItem),
		Commands:                make(map[string]*pb.CommandRegistration),
		HookFilters:             make(map[string]*pb.UpdateHookFilterRequest),
		ChannelGuards:           make(map[string]bool),
		ClusterNodes:            []string{"node-1"},
		DefaultAllowPermissions: true,
		Permissions:             make(map[string]bool),
		PropertyGroups:          make(map[string]*pb.PropertyGroupResponse),
		PropertyFields:          make(map[string]*pb.PropertyFieldResponse),
		PropertyFieldOptions:    make(map[string][]byte),
		PropertyValues:          make(map[string]*pb.PropertyValueResponse),
		injectedErrors:          make(map[string]error),
	}

	ln := bufconn.Listen(bufConnSize)
	gs := grpc.NewServer()
	pb.RegisterCoreGatewayServiceServer(gs, fg)
	go func() { _ = gs.Serve(ln) }()

	conn, err := grpc.NewClient(
		"passthrough:///bufconn",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return ln.DialContext(ctx)
		}),
	)
	if err != nil {
		gs.Stop()
		_ = ln.Close()
		return nil, err
	}

	fg.ln = ln
	fg.grpcSrv = gs
	fg.conn = conn
	fg.client = sdk.NewGRPCGatewayClient(conn)
	return fg, nil
}

// Client returns a real *sdk.GatewayClient wired to this FakeGateway over bufconn.
func (fg *FakeGateway) Client() *sdk.GatewayClient {
	return fg.client
}

// Close shuts down the in-memory gRPC server and client connection.
func (fg *FakeGateway) Close() error {
	if !fg.closed.CompareAndSwap(false, true) {
		return nil
	}
	var firstErr error
	if fg.conn != nil {
		if err := fg.conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if fg.grpcSrv != nil {
		fg.grpcSrv.Stop()
	}
	if fg.ln != nil {
		if err := fg.ln.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// InjectError forces the named CoreGatewayService RPC (e.g., "CreatePost", "KVGet")
// to return err until ClearError is called.
func (fg *FakeGateway) InjectError(method string, err error) {
	fg.mu.Lock()
	fg.injectedErrors[method] = err
	fg.mu.Unlock()
}

// ClearError removes an injected error for method.
func (fg *FakeGateway) ClearError(method string) {
	fg.mu.Lock()
	delete(fg.injectedErrors, method)
	fg.mu.Unlock()
}

// Calls returns a snapshot of all recorded RPC calls in invocation order.
func (fg *FakeGateway) Calls() []RecordedCall {
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	out := make([]RecordedCall, len(fg.calls))
	copy(out, fg.calls)
	return out
}

// CallsFor returns all recorded calls matching method (e.g., "CreatePost").
func (fg *FakeGateway) CallsFor(method string) []RecordedCall {
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []RecordedCall
	for _, c := range fg.calls {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// ResetCalls clears the recorded call log.
func (fg *FakeGateway) ResetCalls() {
	fg.mu.Lock()
	fg.calls = nil
	fg.mu.Unlock()
}

// Seeding helpers for tests.

func (fg *FakeGateway) SetPluginConfig(cfg map[string]any) {
	fg.mu.Lock()
	fg.PluginConfig = cfg
	fg.mu.Unlock()
}

func (fg *FakeGateway) SeedPost(post *sdk.Post) {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	id := post.ID
	if id == "" {
		id = fg.nextID("post")
	}
	fg.Posts[id] = &pb.PostResponse{
		Id:        id,
		ChannelId: post.ChannelID,
		UserId:    post.UserID,
		Message:   post.Message,
		Type:      post.Type,
		RootId:    post.RootID,
		FileIds:   append([]string(nil), post.FileIDs...),
		Props:     cloneStringMap(post.Props),
		PropsJson: append([]byte(nil), post.PropsJSON...),
		CreateAt:  post.CreateAt,
		UpdateAt:  post.UpdateAt,
		DeleteAt:  post.DeleteAt,
	}
}

func (fg *FakeGateway) SeedChannel(ch *sdk.Channel) {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	fg.Channels[ch.ID] = &pb.ChannelResponse{
		Id:          ch.ID,
		TeamId:      ch.TeamID,
		Type:        ch.Type,
		Name:        ch.Name,
		DisplayName: ch.DisplayName,
		Header:      ch.Header,
		Purpose:     ch.Purpose,
		DeleteAt:    ch.DeleteAt,
	}
}

func (fg *FakeGateway) SeedUser(u *sdk.User) {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	pbUser := &pb.UserResponse{
		Id:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Nickname:  u.Nickname,
		Roles:     u.Roles,
		IsBot:     u.IsBot,
		DeleteAt:  u.DeleteAt,
		Props:     cloneStringMap(u.Props),
		Locale:    u.Locale,
	}
	fg.Users[u.ID] = pbUser
	if u.Username != "" {
		fg.UsersByUsername[u.Username] = pbUser
	}
}

func (fg *FakeGateway) SeedTeam(tm *sdk.Team) {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	fg.Teams[tm.ID] = &pb.TeamResponse{
		Id:          tm.ID,
		Name:        tm.Name,
		DisplayName: tm.DisplayName,
		Type:        tm.Type,
		DeleteAt:    tm.DeleteAt,
	}
}

func (fg *FakeGateway) SeedKV(key string, val []byte) {
	fg.mu.Lock()
	fg.kv[key] = kvItem{value: append([]byte(nil), val...)}
	fg.mu.Unlock()
}

func (fg *FakeGateway) SeedFile(id, name string, data []byte) {
	fg.mu.Lock()
	fg.Files[id] = append([]byte(nil), data...)
	fg.FileInfos[id] = &pb.FileInfoResponse{
		Id:       id,
		Name:     name,
		Size:     int64(len(data)),
		CreateAt: time.Now().UnixMilli(),
	}
	fg.mu.Unlock()
}

func (fg *FakeGateway) nextID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, fg.idSeq.Add(1))
}

func (fg *FakeGateway) recordAndCheck(ctx context.Context, method string, req proto.Message) error {
	actorToken := ""
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(sdk.ActorTokenMetadataKey); len(vals) > 0 {
			actorToken = vals[0]
		}
	}
	var cloned proto.Message
	if req != nil {
		cloned = proto.Clone(req)
	}
	fg.mu.Lock()
	fg.calls = append(fg.calls, RecordedCall{
		Method:     method,
		ActorToken: actorToken,
		Request:    cloned,
	})
	err := fg.injectedErrors[method]
	fg.mu.Unlock()
	return err
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ============================================================================
// CoreGatewayServiceServer RPC implementations
// ============================================================================

func (fg *FakeGateway) RegisterReplica(ctx context.Context, req *pb.RegisterReplicaRequest) (*pb.RegisterReplicaResponse, error) {
	if err := fg.recordAndCheck(ctx, "RegisterReplica", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.Replicas = append(fg.Replicas, proto.Clone(req).(*pb.RegisterReplicaRequest))
	fg.mu.Unlock()
	return &pb.RegisterReplicaResponse{Accepted: true, IsolationLevel: req.GetIsolationLevel()}, nil
}

func (fg *FakeGateway) GetOwnPluginConfig(ctx context.Context, req *pb.GetOwnPluginConfigRequest) (*pb.GetOwnPluginConfigResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetOwnPluginConfig", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	raw, err := json.Marshal(fg.PluginConfig)
	fg.mu.RUnlock()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "marshal plugin config: %v", err)
	}
	return &pb.GetOwnPluginConfigResponse{ConfigJson: raw}, nil
}

func (fg *FakeGateway) GetConfig(ctx context.Context, req *pb.EmptyRequest) (*pb.SiteConfigResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetConfig", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	return proto.Clone(fg.SiteConfig).(*pb.SiteConfigResponse), nil
}

func (fg *FakeGateway) SavePluginConfig(ctx context.Context, req *pb.SavePluginConfigRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "SavePluginConfig", req); err != nil {
		return nil, err
	}
	var cfg map[string]any
	if len(req.GetConfigJson()) > 0 {
		if err := json.Unmarshal(req.GetConfigJson(), &cfg); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid config json: %v", err)
		}
	}
	fg.mu.Lock()
	fg.PluginConfig = cfg
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) GetLicense(ctx context.Context, req *pb.EmptyRequest) (*pb.LicenseResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetLicense", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	return proto.Clone(fg.License).(*pb.LicenseResponse), nil
}

func (fg *FakeGateway) GetServerVersion(ctx context.Context, req *pb.EmptyRequest) (*pb.ServerVersionResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetServerVersion", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	v := fg.ServerVersion
	fg.mu.RUnlock()
	return &pb.ServerVersionResponse{Version: v}, nil
}

func (fg *FakeGateway) GetPost(ctx context.Context, req *pb.GetPostRequest) (*pb.PostResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPost", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	p, ok := fg.Posts[req.GetPostId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "post %q not found", req.GetPostId())
	}
	return proto.Clone(p).(*pb.PostResponse), nil
}

func (fg *FakeGateway) CreatePost(ctx context.Context, req *pb.CreatePostRequest) (*pb.PostResponse, error) {
	if err := fg.recordAndCheck(ctx, "CreatePost", req); err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	createAt := req.GetCreateAt()
	if createAt == 0 {
		createAt = now
	}
	id := fg.nextID("post")
	p := &pb.PostResponse{
		Id:        id,
		ChannelId: req.GetChannelId(),
		UserId:    req.GetUserId(),
		Message:   req.GetMessage(),
		Type:      req.GetType(),
		RootId:    req.GetRootId(),
		FileIds:   append([]string(nil), req.GetFileIds()...),
		Props:     cloneStringMap(req.GetProps()),
		PropsJson: append([]byte(nil), req.GetPropsJson()...),
		CreateAt:  createAt,
		UpdateAt:  createAt,
	}
	fg.mu.Lock()
	fg.Posts[id] = p
	fg.mu.Unlock()
	return proto.Clone(p).(*pb.PostResponse), nil
}

func (fg *FakeGateway) UpdatePost(ctx context.Context, req *pb.UpdatePostRequest) (*pb.PostResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpdatePost", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	existing, ok := fg.Posts[req.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "post %q not found", req.GetId())
	}
	updated := proto.Clone(existing).(*pb.PostResponse)
	updated.Message = req.GetMessage()
	if req.GetChannelId() != "" {
		updated.ChannelId = req.GetChannelId()
	}
	if req.GetType() != "" {
		updated.Type = req.GetType()
	}
	if req.GetProps() != nil {
		updated.Props = cloneStringMap(req.GetProps())
	}
	if len(req.GetPropsJson()) > 0 {
		updated.PropsJson = append([]byte(nil), req.GetPropsJson()...)
	}
	if req.GetFileIds() != nil {
		updated.FileIds = append([]string(nil), req.GetFileIds()...)
	}
	updated.UpdateAt = time.Now().UnixMilli()
	fg.Posts[req.GetId()] = updated
	return proto.Clone(updated).(*pb.PostResponse), nil
}

func (fg *FakeGateway) DeletePost(ctx context.Context, req *pb.DeletePostRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "DeletePost", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.Posts, req.GetPostId())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) GetPostsSince(ctx context.Context, req *pb.GetPostsSinceRequest) (*pb.PostsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPostsSince", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PostResponse
	for _, p := range fg.Posts {
		if p.GetChannelId() == req.GetChannelId() && p.GetUpdateAt() >= req.GetSinceMs() {
			out = append(out, proto.Clone(p).(*pb.PostResponse))
		}
	}
	return &pb.PostsListResponse{Posts: out}, nil
}

func (fg *FakeGateway) GetPostThread(ctx context.Context, req *pb.GetPostThreadRequest) (*pb.PostsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPostThread", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PostResponse
	for _, p := range fg.Posts {
		if p.GetId() == req.GetPostId() || p.GetRootId() == req.GetPostId() {
			out = append(out, proto.Clone(p).(*pb.PostResponse))
		}
	}
	return &pb.PostsListResponse{Posts: out}, nil
}

func (fg *FakeGateway) GetPostsForChannel(ctx context.Context, req *pb.GetPostsForChannelRequest) (*pb.PostsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPostsForChannel", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PostResponse
	for _, p := range fg.Posts {
		if p.GetChannelId() == req.GetChannelId() {
			out = append(out, proto.Clone(p).(*pb.PostResponse))
		}
	}
	return &pb.PostsListResponse{Posts: out}, nil
}

func (fg *FakeGateway) SendEphemeralPost(ctx context.Context, req *pb.SendEphemeralPostRequest) (*pb.PostResponse, error) {
	if err := fg.recordAndCheck(ctx, "SendEphemeralPost", req); err != nil {
		return nil, err
	}
	p := &pb.PostResponse{
		Id:        fg.nextID("ephem"),
		ChannelId: req.GetChannelId(),
		UserId:    req.GetUserId(),
		Message:   req.GetMessage(),
		Type:      req.GetType(),
		RootId:    req.GetRootId(),
		Props:     cloneStringMap(req.GetProps()),
		PropsJson: append([]byte(nil), req.GetPropsJson()...),
		CreateAt:  time.Now().UnixMilli(),
	}
	fg.mu.Lock()
	fg.EphemeralPosts = append(fg.EphemeralPosts, p)
	fg.mu.Unlock()
	return proto.Clone(p).(*pb.PostResponse), nil
}

func (fg *FakeGateway) PostsQueryByProp(ctx context.Context, req *pb.PostsQueryByPropRequest) (*pb.PostsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "PostsQueryByProp", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PostResponse
	for _, p := range fg.Posts {
		if req.GetChannelId() != "" && p.GetChannelId() != req.GetChannelId() {
			continue
		}
		if p.GetProps()[req.GetKey()] == req.GetValue() {
			out = append(out, proto.Clone(p).(*pb.PostResponse))
		}
	}
	return &pb.PostsListResponse{Posts: out}, nil
}

func (fg *FakeGateway) GetChannel(ctx context.Context, req *pb.GetChannelRequest) (*pb.ChannelResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetChannel", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	ch, ok := fg.Channels[req.GetChannelId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "channel %q not found", req.GetChannelId())
	}
	return proto.Clone(ch).(*pb.ChannelResponse), nil
}

func (fg *FakeGateway) GetChannelMember(ctx context.Context, req *pb.GetChannelMemberRequest) (*pb.ChannelMemberResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetChannelMember", req); err != nil {
		return nil, err
	}
	key := req.GetChannelId() + ":" + req.GetUserId()
	fg.mu.RLock()
	m, ok := fg.ChannelMembers[key]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "channel member %q not found", key)
	}
	return proto.Clone(m).(*pb.ChannelMemberResponse), nil
}

func (fg *FakeGateway) GetDirectChannel(ctx context.Context, req *pb.GetDirectChannelRequest) (*pb.ChannelResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetDirectChannel", req); err != nil {
		return nil, err
	}
	ids := []string{req.GetUserId_1(), req.GetUserId_2()}
	sort.Strings(ids)
	dmID := "dm_" + ids[0] + "_" + ids[1]
	fg.mu.Lock()
	defer fg.mu.Unlock()
	if ch, ok := fg.Channels[dmID]; ok {
		return proto.Clone(ch).(*pb.ChannelResponse), nil
	}
	ch := &pb.ChannelResponse{Id: dmID, Type: "D", Name: ids[0] + "__" + ids[1]}
	fg.Channels[dmID] = ch
	return proto.Clone(ch).(*pb.ChannelResponse), nil
}

func (fg *FakeGateway) GetChannelsForTeamForUser(ctx context.Context, req *pb.GetChannelsForTeamForUserRequest) (*pb.ChannelsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetChannelsForTeamForUser", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.ChannelResponse
	for _, ch := range fg.Channels {
		if req.GetTeamId() == "" || ch.GetTeamId() == req.GetTeamId() {
			if req.GetIncludeDeleted() || ch.GetDeleteAt() == 0 {
				out = append(out, proto.Clone(ch).(*pb.ChannelResponse))
			}
		}
	}
	return &pb.ChannelsListResponse{Channels: out}, nil
}

func (fg *FakeGateway) ChannelsGetAdmins(ctx context.Context, req *pb.ChannelsGetAdminsRequest) (*pb.UserIDsResponse, error) {
	if err := fg.recordAndCheck(ctx, "ChannelsGetAdmins", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	admins := append([]string(nil), fg.ChannelAdmins[req.GetChannelId()]...)
	fg.mu.RUnlock()
	return &pb.UserIDsResponse{UserIds: admins}, nil
}

func (fg *FakeGateway) ChannelsGetSchemeRoles(ctx context.Context, req *pb.ChannelsGetSchemeRolesRequest) (*pb.SchemeRolesResponse, error) {
	if err := fg.recordAndCheck(ctx, "ChannelsGetSchemeRoles", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	sr, ok := fg.SchemeRoles[req.GetChannelId()]
	fg.mu.RUnlock()
	if !ok {
		return &pb.SchemeRolesResponse{
			ChannelUserRole:  "channel_user",
			ChannelAdminRole: "channel_admin",
			ChannelGuestRole: "channel_guest",
		}, nil
	}
	return proto.Clone(sr).(*pb.SchemeRolesResponse), nil
}

func (fg *FakeGateway) GetUser(ctx context.Context, req *pb.GetUserRequest) (*pb.UserResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetUser", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	u, ok := fg.Users[req.GetUserId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "user %q not found", req.GetUserId())
	}
	return proto.Clone(u).(*pb.UserResponse), nil
}

func (fg *FakeGateway) GetUserByUsername(ctx context.Context, req *pb.GetUserByUsernameRequest) (*pb.UserResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetUserByUsername", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	u, ok := fg.UsersByUsername[req.GetUsername()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "username %q not found", req.GetUsername())
	}
	return proto.Clone(u).(*pb.UserResponse), nil
}

func (fg *FakeGateway) UpdateUser(ctx context.Context, req *pb.UpdateUserRequest) (*pb.UserResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpdateUser", req); err != nil {
		return nil, err
	}
	u := proto.Clone(req.GetUser()).(*pb.UserResponse)
	fg.mu.Lock()
	fg.Users[u.GetId()] = u
	if u.GetUsername() != "" {
		fg.UsersByUsername[u.GetUsername()] = u
	}
	fg.mu.Unlock()
	return proto.Clone(u).(*pb.UserResponse), nil
}

func (fg *FakeGateway) OpenInteractiveDialog(ctx context.Context, req *pb.OpenInteractiveDialogRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "OpenInteractiveDialog", req); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) LogAuditRec(ctx context.Context, req *pb.LogAuditRecRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "LogAuditRec", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.AuditRecords = append(fg.AuditRecords, append([]byte(nil), req.GetRecordJson()...))
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) RegisterChannelGuard(ctx context.Context, req *pb.ChannelGuardRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "RegisterChannelGuard", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	for _, cid := range req.GetChannelIds() {
		fg.ChannelGuards[cid] = true
	}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) UnregisterChannelGuard(ctx context.Context, req *pb.ChannelGuardRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "UnregisterChannelGuard", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	for _, cid := range req.GetChannelIds() {
		delete(fg.ChannelGuards, cid)
	}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) checkPerm(key string) bool {
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	if v, ok := fg.Permissions[key]; ok {
		return v
	}
	return fg.DefaultAllowPermissions
}

func (fg *FakeGateway) HasPermissionToFileAction(ctx context.Context, req *pb.HasPermissionToFileActionRequest) (*pb.PermissionResponse, error) {
	if err := fg.recordAndCheck(ctx, "HasPermissionToFileAction", req); err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: fg.checkPerm("file:" + req.GetFileId() + ":" + req.GetAction())}, nil
}

func (fg *FakeGateway) HasPermissionToChannelAction(ctx context.Context, req *pb.HasPermissionToChannelActionRequest) (*pb.PermissionResponse, error) {
	if err := fg.recordAndCheck(ctx, "HasPermissionToChannelAction", req); err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: fg.checkPerm("channel_action:" + req.GetChannelId() + ":" + req.GetAction())}, nil
}

func (fg *FakeGateway) GetTeam(ctx context.Context, req *pb.GetTeamRequest) (*pb.TeamResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetTeam", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	tm, ok := fg.Teams[req.GetTeamId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "team %q not found", req.GetTeamId())
	}
	return proto.Clone(tm).(*pb.TeamResponse), nil
}

func (fg *FakeGateway) GetTeamsForUser(ctx context.Context, req *pb.GetTeamsForUserRequest) (*pb.TeamsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetTeamsForUser", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	list := fg.UserTeams[req.GetUserId()]
	out := make([]*pb.TeamResponse, 0, len(list))
	for _, tm := range list {
		out = append(out, proto.Clone(tm).(*pb.TeamResponse))
	}
	return &pb.TeamsListResponse{Teams: out}, nil
}

func (fg *FakeGateway) HasPermissionToChannel(ctx context.Context, req *pb.HasPermissionToChannelRequest) (*pb.PermissionResponse, error) {
	if err := fg.recordAndCheck(ctx, "HasPermissionToChannel", req); err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: fg.checkPerm("channel:" + req.GetUserId() + ":" + req.GetChannelId() + ":" + req.GetPermission())}, nil
}

func (fg *FakeGateway) HasPermissionToTeam(ctx context.Context, req *pb.HasPermissionToTeamRequest) (*pb.PermissionResponse, error) {
	if err := fg.recordAndCheck(ctx, "HasPermissionToTeam", req); err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: fg.checkPerm("team:" + req.GetUserId() + ":" + req.GetTeamId() + ":" + req.GetPermission())}, nil
}

func (fg *FakeGateway) EnsureBotUser(ctx context.Context, req *pb.EnsureBotUserRequest) (*pb.EnsureBotUserResponse, error) {
	if err := fg.recordAndCheck(ctx, "EnsureBotUser", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	if existing, ok := fg.Bots[req.GetUsername()]; ok {
		return proto.Clone(existing).(*pb.EnsureBotUserResponse), nil
	}
	bot := &pb.EnsureBotUserResponse{BotUserId: fg.nextID("bot")}
	fg.Bots[req.GetUsername()] = bot
	return proto.Clone(bot).(*pb.EnsureBotUserResponse), nil
}

func (fg *FakeGateway) SetProfileImage(ctx context.Context, req *pb.SetProfileImageRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "SetProfileImage", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.ProfileImages[req.GetUserId()] = append([]byte(nil), req.GetImageData()...)
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) PublishWebSocketEvent(ctx context.Context, req *pb.PublishWebSocketEventRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "PublishWebSocketEvent", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.WebSocketEvents = append(fg.WebSocketEvents, proto.Clone(req).(*pb.PublishWebSocketEventRequest))
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) GetReactions(ctx context.Context, req *pb.GetReactionsRequest) (*pb.ReactionsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetReactions", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	list := fg.Reactions[req.GetPostId()]
	out := make([]*pb.ReactionResponse, 0, len(list))
	for _, r := range list {
		out = append(out, proto.Clone(r).(*pb.ReactionResponse))
	}
	return &pb.ReactionsListResponse{Reactions: out}, nil
}

func (fg *FakeGateway) AddReaction(ctx context.Context, req *pb.AddReactionRequest) (*pb.ReactionResponse, error) {
	if err := fg.recordAndCheck(ctx, "AddReaction", req); err != nil {
		return nil, err
	}
	r := &pb.ReactionResponse{
		UserId:    req.GetUserId(),
		PostId:    req.GetPostId(),
		EmojiName: req.GetEmojiName(),
		CreateAt:  time.Now().UnixMilli(),
	}
	fg.mu.Lock()
	fg.Reactions[req.GetPostId()] = append(fg.Reactions[req.GetPostId()], r)
	fg.mu.Unlock()
	return proto.Clone(r).(*pb.ReactionResponse), nil
}

func (fg *FakeGateway) ClusterListNodes(ctx context.Context, req *pb.EmptyRequest) (*pb.ClusterNodesResponse, error) {
	if err := fg.recordAndCheck(ctx, "ClusterListNodes", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	nodes := append([]string(nil), fg.ClusterNodes...)
	fg.mu.RUnlock()
	return &pb.ClusterNodesResponse{NodeIds: nodes}, nil
}

func (fg *FakeGateway) BroadcastReplicaEvent(ctx context.Context, req *pb.ReplicaEvent) (*pb.ReplicaEventAck, error) {
	if err := fg.recordAndCheck(ctx, "BroadcastReplicaEvent", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.ReplicaEvents = append(fg.ReplicaEvents, proto.Clone(req).(*pb.ReplicaEvent))
	fg.mu.Unlock()
	return &pb.ReplicaEventAck{}, nil
}

func (fg *FakeGateway) GetFileInfo(ctx context.Context, req *pb.GetFileInfoRequest) (*pb.FileInfoResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetFileInfo", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	fi, ok := fg.FileInfos[req.GetFileId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "file info %q not found", req.GetFileId())
	}
	return proto.Clone(fi).(*pb.FileInfoResponse), nil
}

func (fg *FakeGateway) GetFile(ctx context.Context, req *pb.GetFileRequest) (*pb.GetFileResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetFile", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	data, ok := fg.Files[req.GetFileId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "file %q not found", req.GetFileId())
	}
	return &pb.GetFileResponse{Data: append([]byte(nil), data...)}, nil
}

func (fg *FakeGateway) UploadFile(ctx context.Context, req *pb.UploadFileRequest) (*pb.FileInfoResponse, error) {
	if err := fg.recordAndCheck(ctx, "UploadFile", req); err != nil {
		return nil, err
	}
	id := fg.nextID("file")
	fi := &pb.FileInfoResponse{
		Id:        id,
		ChannelId: req.GetChannelId(),
		Name:      req.GetFilename(),
		Size:      int64(len(req.GetData())),
		CreateAt:  time.Now().UnixMilli(),
	}
	fg.mu.Lock()
	fg.Files[id] = append([]byte(nil), req.GetData()...)
	fg.FileInfos[id] = fi
	fg.mu.Unlock()
	return proto.Clone(fi).(*pb.FileInfoResponse), nil
}

func (fg *FakeGateway) FilesAttachToPost(ctx context.Context, req *pb.FilesAttachToPostRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "FilesAttachToPost", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	if fi, ok := fg.FileInfos[req.GetFileId()]; ok {
		fi.PostId = req.GetPostId()
		if req.GetChannelId() != "" {
			fi.ChannelId = req.GetChannelId()
		}
	}
	if p, ok := fg.Posts[req.GetPostId()]; ok {
		p.FileIds = append(p.FileIds, req.GetFileId())
	}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) FilesWritePrefix(ctx context.Context, req *pb.FilesWritePrefixRequest) (*pb.FilesWritePrefixResponse, error) {
	if err := fg.recordAndCheck(ctx, "FilesWritePrefix", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.PrefixFiles[req.GetPath()] = append([]byte(nil), req.GetData()...)
	fg.mu.Unlock()
	return &pb.FilesWritePrefixResponse{
		Path:         req.GetPath(),
		BytesWritten: int64(len(req.GetData())),
	}, nil
}

func (fg *FakeGateway) FilesReadContent(req *pb.FilesReadContentRequest, stream pb.CoreGatewayService_FilesReadContentServer) error {
	if err := fg.recordAndCheck(stream.Context(), "FilesReadContent", req); err != nil {
		return err
	}
	fg.mu.RLock()
	data, ok := fg.Files[req.GetFileId()]
	fg.mu.RUnlock()
	if !ok {
		return status.Errorf(codes.NotFound, "file %q not found", req.GetFileId())
	}
	if len(data) == 0 {
		return stream.Send(&pb.FileContentChunk{})
	}
	for off := 0; off < len(data); off += fileChunkSize {
		end := off + fileChunkSize
		if end > len(data) {
			end = len(data)
		}
		if err := stream.Send(&pb.FileContentChunk{Data: data[off:end]}); err != nil {
			return err
		}
	}
	return nil
}

func (fg *FakeGateway) RegisterCommand(ctx context.Context, req *pb.CommandRegistration) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "RegisterCommand", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.Commands[req.GetTeamId()+":"+req.GetTrigger()] = proto.Clone(req).(*pb.CommandRegistration)
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) UnregisterCommand(ctx context.Context, req *pb.CommandUnregistration) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "UnregisterCommand", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.Commands, req.GetTeamId()+":"+req.GetTrigger())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) UpdateHookFilter(ctx context.Context, req *pb.UpdateHookFilterRequest) (*pb.UpdateHookFilterResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpdateHookFilter", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	if req.GetExpectedRevision() > 0 && req.GetExpectedRevision() != fg.FilterRevision {
		return nil, status.Errorf(codes.Aborted, "filter revision conflict: expected %d, actual %d", req.GetExpectedRevision(), fg.FilterRevision)
	}
	fg.FilterRevision++
	fg.HookFilters[req.GetHookName()] = proto.Clone(req).(*pb.UpdateHookFilterRequest)
	return &pb.UpdateHookFilterResponse{NewRevision: fg.FilterRevision}, nil
}

func (fg *FakeGateway) CacheGet(ctx context.Context, req *pb.CacheGetRequest) (*pb.CacheGetResponse, error) {
	if err := fg.recordAndCheck(ctx, "CacheGet", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	item, ok := fg.cache[req.GetKey()]
	if !ok {
		return &pb.CacheGetResponse{Found: false}, nil
	}
	if !item.expiresAt.IsZero() && time.Now().After(item.expiresAt) {
		delete(fg.cache, req.GetKey())
		return &pb.CacheGetResponse{Found: false}, nil
	}
	return &pb.CacheGetResponse{Found: true, Value: append([]byte(nil), item.value...)}, nil
}

func (fg *FakeGateway) CacheSet(ctx context.Context, req *pb.CacheSetRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "CacheSet", req); err != nil {
		return nil, err
	}
	var exp time.Time
	if req.GetTtlSeconds() > 0 {
		exp = time.Now().Add(time.Duration(req.GetTtlSeconds()) * time.Second)
	}
	fg.mu.Lock()
	fg.cache[req.GetKey()] = cacheItem{value: append([]byte(nil), req.GetValue()...), expiresAt: exp}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) CacheDelete(ctx context.Context, req *pb.CacheDeleteRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "CacheDelete", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.cache, req.GetKey())
	delete(fg.cacheCounters, req.GetKey())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) CacheIncrWithTTL(ctx context.Context, req *pb.CacheIncrWithTTLRequest) (*pb.CacheIncrWithTTLResponse, error) {
	if err := fg.recordAndCheck(ctx, "CacheIncrWithTTL", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.cacheCounters[req.GetKey()] += req.GetDelta()
	val := fg.cacheCounters[req.GetKey()]
	fg.mu.Unlock()
	return &pb.CacheIncrWithTTLResponse{Value: val}, nil
}

func (fg *FakeGateway) KVGet(ctx context.Context, req *pb.KVGetRequest) (*pb.KVGetResponse, error) {
	if err := fg.recordAndCheck(ctx, "KVGet", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	item, ok := fg.kv[req.GetKey()]
	if !ok {
		return &pb.KVGetResponse{Found: false}, nil
	}
	if !item.expiresAt.IsZero() && time.Now().After(item.expiresAt) {
		delete(fg.kv, req.GetKey())
		return &pb.KVGetResponse{Found: false}, nil
	}
	return &pb.KVGetResponse{Found: true, Value: append([]byte(nil), item.value...)}, nil
}

func (fg *FakeGateway) KVSet(ctx context.Context, req *pb.KVSetRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "KVSet", req); err != nil {
		return nil, err
	}
	var exp time.Time
	if req.GetTtlSeconds() > 0 {
		exp = time.Now().Add(time.Duration(req.GetTtlSeconds()) * time.Second)
	}
	fg.mu.Lock()
	fg.kv[req.GetKey()] = kvItem{value: append([]byte(nil), req.GetValue()...), expiresAt: exp}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) KVCompareAndSet(ctx context.Context, req *pb.KVCompareAndSetRequest) (*pb.KVCompareAndSetResponse, error) {
	if err := fg.recordAndCheck(ctx, "KVCompareAndSet", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	item, exists := fg.kv[req.GetKey()]
	if exists && !item.expiresAt.IsZero() && time.Now().After(item.expiresAt) {
		delete(fg.kv, req.GetKey())
		exists = false
	}
	if req.GetHasOldValue() {
		if !exists || !bytes.Equal(item.value, req.GetOldValue()) {
			return &pb.KVCompareAndSetResponse{Swapped: false}, nil
		}
	} else if exists {
		return &pb.KVCompareAndSetResponse{Swapped: false}, nil
	}
	if req.GetDeleteOnMatch() {
		delete(fg.kv, req.GetKey())
		return &pb.KVCompareAndSetResponse{Swapped: true}, nil
	}
	var exp time.Time
	if req.GetTtlSeconds() > 0 {
		exp = time.Now().Add(time.Duration(req.GetTtlSeconds()) * time.Second)
	}
	fg.kv[req.GetKey()] = kvItem{value: append([]byte(nil), req.GetNewValue()...), expiresAt: exp}
	return &pb.KVCompareAndSetResponse{Swapped: true}, nil
}

func (fg *FakeGateway) KVDelete(ctx context.Context, req *pb.KVDeleteRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "KVDelete", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.kv, req.GetKey())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) KVList(ctx context.Context, req *pb.KVListRequest) (*pb.KVListResponse, error) {
	if err := fg.recordAndCheck(ctx, "KVList", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	now := time.Now()
	var keys []string
	for k, item := range fg.kv {
		if !item.expiresAt.IsZero() && now.After(item.expiresAt) {
			delete(fg.kv, k)
			continue
		}
		if strings.HasPrefix(k, req.GetPrefix()) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	perPage := int(req.GetPerPage())
	if perPage <= 0 {
		perPage = len(keys)
	}
	start := int(req.GetPage()) * perPage
	if start >= len(keys) {
		return &pb.KVListResponse{}, nil
	}
	end := start + perPage
	if end > len(keys) {
		end = len(keys)
	}
	return &pb.KVListResponse{Keys: keys[start:end]}, nil
}

func (fg *FakeGateway) LeaseAcquire(ctx context.Context, req *pb.LeaseAcquireRequest) (*pb.LeaseResponse, error) {
	if err := fg.recordAndCheck(ctx, "LeaseAcquire", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	now := time.Now()
	if cur, ok := fg.leases[req.GetKey()]; ok && now.Before(cur.expiresAt) && cur.holderID != req.GetHolderId() {
		return &pb.LeaseResponse{Acquired: false, CurrentHolder: cur.holderID}, nil
	}
	ttl := time.Duration(req.GetTtlSeconds()) * time.Second
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	fg.leases[req.GetKey()] = leaseItem{holderID: req.GetHolderId(), expiresAt: now.Add(ttl)}
	return &pb.LeaseResponse{Acquired: true, CurrentHolder: req.GetHolderId()}, nil
}

func (fg *FakeGateway) LeaseRenew(ctx context.Context, req *pb.LeaseRenewRequest) (*pb.LeaseResponse, error) {
	if err := fg.recordAndCheck(ctx, "LeaseRenew", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	defer fg.mu.Unlock()
	now := time.Now()
	cur, ok := fg.leases[req.GetKey()]
	if !ok || now.After(cur.expiresAt) || cur.holderID != req.GetHolderId() {
		holder := ""
		if ok && now.Before(cur.expiresAt) {
			holder = cur.holderID
		}
		return &pb.LeaseResponse{Acquired: false, CurrentHolder: holder}, nil
	}
	ttl := time.Duration(req.GetTtlSeconds()) * time.Second
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	fg.leases[req.GetKey()] = leaseItem{holderID: req.GetHolderId(), expiresAt: now.Add(ttl)}
	return &pb.LeaseResponse{Acquired: true, CurrentHolder: req.GetHolderId()}, nil
}

func (fg *FakeGateway) LeaseRelease(ctx context.Context, req *pb.LeaseReleaseRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "LeaseRelease", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	if cur, ok := fg.leases[req.GetKey()]; ok && cur.holderID == req.GetHolderId() {
		delete(fg.leases, req.GetKey())
	}
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) RecordPostDeliveryToPlugins(ctx context.Context, req *pb.RecordPostDeliveryRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "RecordPostDeliveryToPlugins", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	fg.PostDeliveries = append(fg.PostDeliveries, proto.Clone(req).(*pb.RecordPostDeliveryRequest))
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) GetPropertyGroup(ctx context.Context, req *pb.GetPropertyGroupRequest) (*pb.PropertyGroupResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPropertyGroup", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	g, ok := fg.PropertyGroups[req.GetName()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "property group %q not found", req.GetName())
	}
	return proto.Clone(g).(*pb.PropertyGroupResponse), nil
}

func (fg *FakeGateway) GetPropertyField(ctx context.Context, req *pb.GetPropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPropertyField", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	f, ok := fg.PropertyFields[req.GetFieldId()]
	fg.mu.RUnlock()
	if !ok {
		return nil, status.Errorf(codes.NotFound, "property field %q not found", req.GetFieldId())
	}
	return proto.Clone(f).(*pb.PropertyFieldResponse), nil
}

func (fg *FakeGateway) CreatePropertyField(ctx context.Context, req *pb.CreatePropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	if err := fg.recordAndCheck(ctx, "CreatePropertyField", req); err != nil {
		return nil, err
	}
	f := proto.Clone(req.GetField()).(*pb.PropertyFieldResponse)
	if f.Id == "" {
		f.Id = fg.nextID("pf")
	}
	now := time.Now().UnixMilli()
	f.CreateAt = now
	f.UpdateAt = now
	fg.mu.Lock()
	fg.PropertyFields[f.Id] = f
	fg.mu.Unlock()
	return proto.Clone(f).(*pb.PropertyFieldResponse), nil
}

func (fg *FakeGateway) UpdatePropertyField(ctx context.Context, req *pb.UpdatePropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpdatePropertyField", req); err != nil {
		return nil, err
	}
	f := proto.Clone(req.GetField()).(*pb.PropertyFieldResponse)
	f.UpdateAt = time.Now().UnixMilli()
	fg.mu.Lock()
	fg.PropertyFields[f.GetId()] = f
	fg.mu.Unlock()
	return proto.Clone(f).(*pb.PropertyFieldResponse), nil
}

func (fg *FakeGateway) DeletePropertyField(ctx context.Context, req *pb.DeletePropertyFieldRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "DeletePropertyField", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.PropertyFields, req.GetFieldId())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}

func (fg *FakeGateway) SearchPropertyFields(ctx context.Context, req *pb.SearchPropertyFieldsRequest) (*pb.PropertyFieldsListResponse, error) {
	if err := fg.recordAndCheck(ctx, "SearchPropertyFields", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PropertyFieldResponse
	for _, f := range fg.PropertyFields {
		if req.GetGroupId() != "" && f.GetGroupId() != req.GetGroupId() {
			continue
		}
		if req.GetTargetType() != "" && f.GetTargetType() != req.GetTargetType() {
			continue
		}
		out = append(out, proto.Clone(f).(*pb.PropertyFieldResponse))
	}
	return &pb.PropertyFieldsListResponse{Fields: out}, nil
}

func (fg *FakeGateway) GetPropertyFieldOptions(ctx context.Context, req *pb.GetPropertyFieldOptionsRequest) (*pb.PropertyFieldOptionsResponse, error) {
	if err := fg.recordAndCheck(ctx, "GetPropertyFieldOptions", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	raw := append([]byte(nil), fg.PropertyFieldOptions[req.GetFieldId()]...)
	fg.mu.RUnlock()
	return &pb.PropertyFieldOptionsResponse{OptionsJson: raw}, nil
}

func (fg *FakeGateway) SearchPropertyValues(ctx context.Context, req *pb.SearchPropertyValuesRequest) (*pb.PropertyValuesListResponse, error) {
	if err := fg.recordAndCheck(ctx, "SearchPropertyValues", req); err != nil {
		return nil, err
	}
	fg.mu.RLock()
	defer fg.mu.RUnlock()
	var out []*pb.PropertyValueResponse
	for _, v := range fg.PropertyValues {
		if req.GetGroupId() != "" && v.GetGroupId() != req.GetGroupId() {
			continue
		}
		if req.GetFieldId() != "" && v.GetFieldId() != req.GetFieldId() {
			continue
		}
		out = append(out, proto.Clone(v).(*pb.PropertyValueResponse))
	}
	return &pb.PropertyValuesListResponse{Values: out}, nil
}

func (fg *FakeGateway) UpsertPropertyValue(ctx context.Context, req *pb.UpsertPropertyValueRequest) (*pb.PropertyValueResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpsertPropertyValue", req); err != nil {
		return nil, err
	}
	v := proto.Clone(req.GetValue()).(*pb.PropertyValueResponse)
	if v.Id == "" {
		v.Id = fg.nextID("pv")
	}
	now := time.Now().UnixMilli()
	if v.CreateAt == 0 {
		v.CreateAt = now
	}
	v.UpdateAt = now
	fg.mu.Lock()
	fg.PropertyValues[v.Id] = v
	fg.mu.Unlock()
	return proto.Clone(v).(*pb.PropertyValueResponse), nil
}

func (fg *FakeGateway) UpsertPropertyValues(ctx context.Context, req *pb.UpsertPropertyValuesRequest) (*pb.PropertyValuesListResponse, error) {
	if err := fg.recordAndCheck(ctx, "UpsertPropertyValues", req); err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	out := make([]*pb.PropertyValueResponse, 0, len(req.GetValues()))
	fg.mu.Lock()
	for _, raw := range req.GetValues() {
		v := proto.Clone(raw).(*pb.PropertyValueResponse)
		if v.Id == "" {
			v.Id = fg.nextID("pv")
		}
		if v.CreateAt == 0 {
			v.CreateAt = now
		}
		v.UpdateAt = now
		fg.PropertyValues[v.Id] = v
		out = append(out, proto.Clone(v).(*pb.PropertyValueResponse))
	}
	fg.mu.Unlock()
	return &pb.PropertyValuesListResponse{Values: out}, nil
}

func (fg *FakeGateway) DeletePropertyValue(ctx context.Context, req *pb.DeletePropertyValueRequest) (*pb.EmptyResponse, error) {
	if err := fg.recordAndCheck(ctx, "DeletePropertyValue", req); err != nil {
		return nil, err
	}
	fg.mu.Lock()
	delete(fg.PropertyValues, req.GetValueId())
	fg.mu.Unlock()
	return &pb.EmptyResponse{}, nil
}
