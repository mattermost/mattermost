// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

const (
	// ActorTokenMetadataKey is the gRPC metadata key carrying the Core-signed actor token.
	ActorTokenMetadataKey = "x-mm-actor-token"
	ActorTokenHeader      = "X-MM-Actor-Token"
)

// ClientTLSProvider supplies a live-reloading mTLS client configuration (satisfied by *mtls.CertReloader).
type ClientTLSProvider interface {
	ClientTLSConfig(serverName string, nextProtos ...string) *tls.Config
}

// GatewayClient is the typed Go SDK gRPC client for CoreGatewayService v2 RPCs.
// It speaks protobuf over gRPC identically over Mode 4 mTLS (:8444) and Mode 3 Linux UDS.
type GatewayClient struct {
	conn       *grpc.ClientConn
	client     pb.CoreGatewayServiceClient
	owned      bool
	dialErr    error
	spawnToken string
}

// SetSpawnToken configures the Mode 3 UDS spawn token sent on all outgoing gateway RPCs.
func (c *GatewayClient) SetSpawnToken(token string) {
	if c == nil {
		return
	}
	c.spawnToken = token
}

func dialGatewayClient(target string, opts ...grpc.DialOption) *GatewayClient {
	opts = append(opts,
		// The proxy in the environment is for the plugin's requests to the internet.
		grpc.WithNoProxy(),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxGRPCMsgSize),
			grpc.MaxCallSendMsgSize(maxGRPCMsgSize),
		))
	conn, err := grpc.NewClient("passthrough:///"+target, opts...)
	if err != nil {
		return &GatewayClient{dialErr: err}
	}
	return &GatewayClient{
		conn:   conn,
		client: pb.NewCoreGatewayServiceClient(conn),
		owned:  true,
	}
}

// NewMTLSGatewayClient creates a Mode 4 mTLS gRPC GatewayClient.
func NewMTLSGatewayClient(endpoint, coreServerSAN string, tlsProvider ClientTLSProvider) *GatewayClient {
	creds := credentials.NewTLS(tlsProvider.ClientTLSConfig(coreServerSAN, "h2"))
	return dialGatewayClient(normalizeGRPCTarget(endpoint), grpc.WithTransportCredentials(creds))
}

// NewUDSGatewayClient creates a Mode 3 Linux Unix Domain Socket gRPC GatewayClient.
func NewUDSGatewayClient(socketPath string) *GatewayClient {
	return NewUDSGatewayClientWithSpawnToken(socketPath, "")
}

// NewUDSGatewayClientWithSpawnToken creates a Mode 3 UDS gRPC GatewayClient that sends
// spawnToken in x-mm-spawn-token metadata on every outgoing gateway RPC.
func NewUDSGatewayClientWithSpawnToken(socketPath, spawnToken string) *GatewayClient {
	c := dialGatewayClient("unix",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		}),
	)
	c.spawnToken = spawnToken
	return c
}

// NewInsecureGatewayClient creates an insecure plaintext gRPC GatewayClient for local tests.
func NewInsecureGatewayClient(endpoint string) *GatewayClient {
	return dialGatewayClient(normalizeGRPCTarget(endpoint), grpc.WithTransportCredentials(insecure.NewCredentials()))
}

// NewGRPCGatewayClient wraps an existing caller-managed *grpc.ClientConn.
func NewGRPCGatewayClient(conn *grpc.ClientConn) *GatewayClient {
	return &GatewayClient{
		conn:   conn,
		client: pb.NewCoreGatewayServiceClient(conn),
	}
}

// Close closes the underlying gRPC connection if owned by this GatewayClient.
func (c *GatewayClient) Close() error {
	if c == nil || !c.owned || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// RawClient returns the underlying generated protobuf CoreGatewayServiceClient.
func (c *GatewayClient) RawClient() pb.CoreGatewayServiceClient {
	return c.client
}

func (c *GatewayClient) callCtx(ctx context.Context, actorToken string) (context.Context, error) {
	if c == nil {
		return ctx, errors.New("sdk/gateway: client is nil")
	}
	if c.dialErr != nil {
		return ctx, c.dialErr
	}
	if c.spawnToken != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, SpawnTokenMetadataKey, c.spawnToken)
	}
	if actorToken != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, ActorTokenMetadataKey, actorToken)
	}
	return ctx, nil
}

type Post struct {
	ID        string            `json:"id,omitempty"`
	ChannelID string            `json:"channel_id,omitempty"`
	UserID    string            `json:"user_id,omitempty"`
	Message   string            `json:"message,omitempty"`
	Type      string            `json:"type,omitempty"`
	RootID    string            `json:"root_id,omitempty"`
	FileIDs   []string          `json:"file_ids,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	PropsJSON json.RawMessage   `json:"props_json,omitempty"`
	CreateAt  int64             `json:"create_at,omitempty"`
	UpdateAt  int64             `json:"update_at,omitempty"`
	DeleteAt  int64             `json:"delete_at,omitempty"`
}

type CreatePostRequest struct {
	ChannelID string            `json:"channel_id"`
	UserID    string            `json:"user_id,omitempty"`
	Message   string            `json:"message"`
	Type      string            `json:"type,omitempty"`
	RootID    string            `json:"root_id,omitempty"`
	FileIDs   []string          `json:"file_ids,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	PropsJSON json.RawMessage   `json:"props_json,omitempty"`
	CreateAt  int64             `json:"create_at,omitempty"`
}

type UpdatePostRequest struct {
	ID        string            `json:"id"`
	ChannelID string            `json:"channel_id,omitempty"`
	UserID    string            `json:"user_id,omitempty"`
	Message   string            `json:"message"`
	Type      string            `json:"type,omitempty"`
	RootID    string            `json:"root_id,omitempty"`
	FileIDs   []string          `json:"file_ids,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	PropsJSON json.RawMessage   `json:"props_json,omitempty"`
}

type SendEphemeralPostRequest struct {
	UserID    string            `json:"user_id"`
	ChannelID string            `json:"channel_id"`
	Message   string            `json:"message"`
	Type      string            `json:"type,omitempty"`
	RootID    string            `json:"root_id,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	PropsJSON json.RawMessage   `json:"props_json,omitempty"`
}

type PublishWebSocketEventRequest struct {
	Event       string          `json:"event"`
	PayloadJSON json.RawMessage `json:"payload_json,omitempty"`
	UserID      string          `json:"user_id,omitempty"`
	ChannelID   string          `json:"channel_id,omitempty"`
	TeamID      string          `json:"team_id,omitempty"`
	OmitUsers   map[string]bool `json:"omit_users,omitempty"`
}

type User struct {
	ID        string            `json:"id"`
	Username  string            `json:"username"`
	Email     string            `json:"email,omitempty"`
	FirstName string            `json:"first_name,omitempty"`
	LastName  string            `json:"last_name,omitempty"`
	Nickname  string            `json:"nickname,omitempty"`
	Roles     string            `json:"roles,omitempty"`
	IsBot     bool              `json:"is_bot,omitempty"`
	DeleteAt  int64             `json:"delete_at,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	Locale    string            `json:"locale,omitempty"`
}

type Channel struct {
	ID          string `json:"id"`
	TeamID      string `json:"team_id,omitempty"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Header      string `json:"header,omitempty"`
	Purpose     string `json:"purpose,omitempty"`
	DeleteAt    int64  `json:"delete_at,omitempty"`
}

type ChannelMember struct {
	ChannelID   string `json:"channel_id"`
	UserID      string `json:"user_id"`
	Roles       string `json:"roles,omitempty"`
	SchemeUser  bool   `json:"scheme_user,omitempty"`
	SchemeAdmin bool   `json:"scheme_admin,omitempty"`
	SchemeGuest bool   `json:"scheme_guest,omitempty"`
}

type Team struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Type        string `json:"type,omitempty"`
	DeleteAt    int64  `json:"delete_at,omitempty"`
}

type SiteConfig struct {
	SiteURL                    string `json:"site_url"`
	MaxFileSize                int64  `json:"max_file_size,omitempty"`
	EnableFileAttachments      bool   `json:"enable_file_attachments,omitempty"`
	ChimeraOAuthProxyURL       string `json:"chimera_oauth_proxy_url,omitempty"`
	SiteName                   string `json:"site_name,omitempty"`
	DefaultClientLocale        string `json:"default_client_locale,omitempty"`
	EnableCustomEmoji          bool   `json:"enable_custom_emoji,omitempty"`
	EnableLinkPreviews         bool   `json:"enable_link_previews,omitempty"`
	EnablePostUsernameOverride bool   `json:"enable_post_username_override,omitempty"`
	EnablePostIconOverride     bool   `json:"enable_post_icon_override,omitempty"`
	EnableUserAccessTokens     bool   `json:"enable_user_access_tokens,omitempty"`
	ShowEmailAddress           bool   `json:"show_email_address,omitempty"`
	// AllowedUntrustedInternalConnections and EnableInsecureOutgoingConnections apply to the
	// plugin's own HTTP requests.
	AllowedUntrustedInternalConnections string `json:"allowed_untrusted_internal_connections,omitempty"`
	EnableInsecureOutgoingConnections   bool   `json:"enable_insecure_outgoing_connections,omitempty"`
}

type License struct {
	ID           string          `json:"id,omitempty"`
	SkuShortName string          `json:"sku_short_name,omitempty"`
	FeaturesJSON json.RawMessage `json:"features_json,omitempty"`
	Licensed     bool            `json:"licensed"`
}

type EnsureBotUserRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
}

type FileInfo struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id,omitempty"`
	PostID    string `json:"post_id,omitempty"`
	ChannelID string `json:"channel_id,omitempty"`
	Name      string `json:"name"`
	Extension string `json:"extension,omitempty"`
	Size      int64  `json:"size"`
	MimeType  string `json:"mime_type,omitempty"`
	CreateAt  int64  `json:"create_at,omitempty"`
}

type Reaction struct {
	UserID    string `json:"user_id"`
	PostID    string `json:"post_id"`
	EmojiName string `json:"emoji_name"`
	CreateAt  int64  `json:"create_at,omitempty"`
}

type CommandRegistration struct {
	TeamID               string          `json:"team_id,omitempty"`
	Trigger              string          `json:"trigger"`
	DisplayName          string          `json:"display_name,omitempty"`
	Description          string          `json:"description,omitempty"`
	AutoComplete         bool            `json:"auto_complete,omitempty"`
	AutoCompleteDesc     string          `json:"auto_complete_desc,omitempty"`
	AutoCompleteHint     string          `json:"auto_complete_hint,omitempty"`
	AutocompleteDataJSON json.RawMessage `json:"autocomplete_data_json,omitempty"`
	AutocompleteIconData string          `json:"autocomplete_icon_data,omitempty"`
	IconURL              string          `json:"icon_url,omitempty"`
	Username             string          `json:"username,omitempty"`
}

type FilesWritePrefixResponse struct {
	Path         string `json:"path"`
	BytesWritten int64  `json:"bytes_written"`
}

type KVCompareAndSetRequest struct {
	Key           string `json:"key"`
	HasOldValue   bool   `json:"has_old_value,omitempty"`
	OldValue      []byte `json:"old_value,omitempty"`
	DeleteOnMatch bool   `json:"delete_on_match,omitempty"`
	NewValue      []byte `json:"new_value,omitempty"`
	TTLSeconds    int64  `json:"ttl_seconds,omitempty"`
}

type RegisterReplicaRequest struct {
	PluginID          string `json:"plugin_id,omitempty"`
	Version           string `json:"version,omitempty"`
	PermissionsSHA256 string `json:"permissions_sha256,omitempty"`
	IsolationLevel    string `json:"isolation_level,omitempty"`
}

type RegisterReplicaResponse struct {
	Accepted       bool   `json:"accepted"`
	IsolationLevel string `json:"isolation_level,omitempty"`
	RejectReason   string `json:"reject_reason,omitempty"`
}

type UpdateHookFilterRequest struct {
	HookName         string   `json:"hook_name"`
	ExpectedRevision int64    `json:"expected_revision"`
	ChannelIDs       []string `json:"channel_ids,omitempty"`
	TeamIDs          []string `json:"team_ids,omitempty"`
	ChannelTypes     []string `json:"channel_types,omitempty"`
	PostTypes        []string `json:"post_types,omitempty"`
	MessageContains  []string `json:"message_contains,omitempty"`
	FailPolicy       string   `json:"fail_policy,omitempty"`
}

type SchemeRoles struct {
	ChannelUserRole  string `json:"channel_user_role"`
	ChannelAdminRole string `json:"channel_admin_role"`
	ChannelGuestRole string `json:"channel_guest_role"`
}

func convertSlice[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, 0, len(in))
	for _, v := range in {
		out = append(out, convert(v))
	}
	return out
}

func postFromProto(p *pb.PostResponse) *Post {
	if p == nil {
		return nil
	}
	return &Post{
		ID:        p.GetId(),
		ChannelID: p.GetChannelId(),
		UserID:    p.GetUserId(),
		Message:   p.GetMessage(),
		Type:      p.GetType(),
		RootID:    p.GetRootId(),
		FileIDs:   p.GetFileIds(),
		Props:     p.GetProps(),
		PropsJSON: p.GetPropsJson(),
		CreateAt:  p.GetCreateAt(),
		UpdateAt:  p.GetUpdateAt(),
		DeleteAt:  p.GetDeleteAt(),
	}
}

func userFromProto(u *pb.UserResponse) *User {
	if u == nil {
		return nil
	}
	return &User{
		ID:        u.GetId(),
		Username:  u.GetUsername(),
		Email:     u.GetEmail(),
		FirstName: u.GetFirstName(),
		LastName:  u.GetLastName(),
		Nickname:  u.GetNickname(),
		Roles:     u.GetRoles(),
		IsBot:     u.GetIsBot(),
		DeleteAt:  u.GetDeleteAt(),
		Props:     u.GetProps(),
		Locale:    u.GetLocale(),
	}
}

func userToProto(u *User) *pb.UserResponse {
	if u == nil {
		return nil
	}
	return &pb.UserResponse{
		Id:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Nickname:  u.Nickname,
		Roles:     u.Roles,
		IsBot:     u.IsBot,
		DeleteAt:  u.DeleteAt,
		Props:     u.Props,
		Locale:    u.Locale,
	}
}

func channelFromProto(ch *pb.ChannelResponse) *Channel {
	if ch == nil {
		return nil
	}
	return &Channel{
		ID:          ch.GetId(),
		TeamID:      ch.GetTeamId(),
		Type:        ch.GetType(),
		Name:        ch.GetName(),
		DisplayName: ch.GetDisplayName(),
		Header:      ch.GetHeader(),
		Purpose:     ch.GetPurpose(),
		DeleteAt:    ch.GetDeleteAt(),
	}
}

func teamFromProto(tm *pb.TeamResponse) *Team {
	if tm == nil {
		return nil
	}
	return &Team{
		ID:          tm.GetId(),
		Name:        tm.GetName(),
		DisplayName: tm.GetDisplayName(),
		Type:        tm.GetType(),
		DeleteAt:    tm.GetDeleteAt(),
	}
}

func fileInfoFromProto(fi *pb.FileInfoResponse) *FileInfo {
	if fi == nil {
		return nil
	}
	return &FileInfo{
		ID:        fi.GetId(),
		UserID:    fi.GetUserId(),
		PostID:    fi.GetPostId(),
		ChannelID: fi.GetChannelId(),
		Name:      fi.GetName(),
		Extension: fi.GetExtension(),
		Size:      fi.GetSize(),
		MimeType:  fi.GetMimeType(),
		CreateAt:  fi.GetCreateAt(),
	}
}

func reactionFromProto(r *pb.ReactionResponse) *Reaction {
	if r == nil {
		return nil
	}
	return &Reaction{
		UserID:    r.GetUserId(),
		PostID:    r.GetPostId(),
		EmojiName: r.GetEmojiName(),
		CreateAt:  r.GetCreateAt(),
	}
}

// maskedSetting is what Mattermost shows instead of a secret.
const maskedSetting = "********************************"

// GetOwnPluginConfig returns the plugin's settings with the real values of its secrets. Never log them.
func (c *GatewayClient) GetOwnPluginConfig(ctx context.Context, pluginID string) (map[string]any, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetOwnPluginConfig(ctx, &pb.GetOwnPluginConfigRequest{PluginId: pluginID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	var out map[string]any
	if len(resp.GetConfigJson()) > 0 {
		if err := json.Unmarshal(resp.GetConfigJson(), &out); err != nil {
			return nil, fmt.Errorf("sdk/gateway: unmarshal own plugin config: %w", err)
		}
	}
	for key, value := range out {
		if value == maskedSetting {
			return nil, fmt.Errorf("sdk/gateway: Mattermost returned a masked value for the setting %q", key)
		}
	}
	return out, nil
}

func (c *GatewayClient) GetConfig(ctx context.Context) (*SiteConfig, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetConfig(ctx, &pb.EmptyRequest{})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &SiteConfig{
		SiteURL:                             resp.GetSiteUrl(),
		MaxFileSize:                         resp.GetMaxFileSize(),
		EnableFileAttachments:               resp.GetEnableFileAttachments(),
		ChimeraOAuthProxyURL:                resp.GetChimeraOauthProxyUrl(),
		SiteName:                            resp.GetSiteName(),
		DefaultClientLocale:                 resp.GetDefaultClientLocale(),
		EnableCustomEmoji:                   resp.GetEnableCustomEmoji(),
		EnableLinkPreviews:                  resp.GetEnableLinkPreviews(),
		EnablePostUsernameOverride:          resp.GetEnablePostUsernameOverride(),
		EnablePostIconOverride:              resp.GetEnablePostIconOverride(),
		EnableUserAccessTokens:              resp.GetEnableUserAccessTokens(),
		ShowEmailAddress:                    resp.GetShowEmailAddress(),
		AllowedUntrustedInternalConnections: resp.GetAllowedUntrustedInternalConnections(),
		EnableInsecureOutgoingConnections:   resp.GetEnableInsecureOutgoingConnections(),
	}, nil
}

func (c *GatewayClient) GetPost(ctx context.Context, actorToken, postID string) (*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPost(ctx, &pb.GetPostRequest{PostId: postID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return postFromProto(resp), nil
}

func (c *GatewayClient) CreatePost(ctx context.Context, actorToken string, req *CreatePostRequest) (*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.CreatePost(ctx, &pb.CreatePostRequest{
		ChannelId:  req.ChannelID,
		Message:    req.Message,
		ActorToken: makeProtoActorToken(actorToken),
		Type:       req.Type,
		Props:      req.Props,
		RootId:     req.RootID,
		FileIds:    req.FileIDs,
		UserId:     req.UserID,
		CreateAt:   req.CreateAt,
		PropsJson:  req.PropsJSON,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return postFromProto(resp), nil
}

func (c *GatewayClient) UpdatePost(ctx context.Context, actorToken string, req *UpdatePostRequest) (*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.UpdatePost(ctx, &pb.UpdatePostRequest{
		Id:         req.ID,
		ChannelId:  req.ChannelID,
		UserId:     req.UserID,
		Message:    req.Message,
		Type:       req.Type,
		Props:      req.Props,
		RootId:     req.RootID,
		FileIds:    req.FileIDs,
		PropsJson:  req.PropsJSON,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return postFromProto(resp), nil
}

func (c *GatewayClient) DeletePost(ctx context.Context, actorToken, postID string) error {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return err
	}
	_, err = c.client.DeletePost(ctx, &pb.DeletePostRequest{PostId: postID, ActorToken: makeProtoActorToken(actorToken)})
	return mapGRPCError(err)
}

func (c *GatewayClient) GetPostsSince(ctx context.Context, actorToken, channelID string, sinceMS int64) ([]*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPostsSince(ctx, &pb.GetPostsSinceRequest{
		ChannelId:  channelID,
		SinceMs:    sinceMS,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetPosts(), postFromProto), nil
}

func (c *GatewayClient) SendEphemeralPost(ctx context.Context, actorToken string, req *SendEphemeralPostRequest) (*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.SendEphemeralPost(ctx, &pb.SendEphemeralPostRequest{
		UserId:     req.UserID,
		ChannelId:  req.ChannelID,
		Message:    req.Message,
		Type:       req.Type,
		Props:      req.Props,
		RootId:     req.RootID,
		PropsJson:  req.PropsJSON,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return postFromProto(resp), nil
}

func (c *GatewayClient) PublishWebSocketEvent(ctx context.Context, req *PublishWebSocketEventRequest) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.PublishWebSocketEvent(ctx, &pb.PublishWebSocketEventRequest{
		Event:       req.Event,
		PayloadJson: req.PayloadJSON,
		UserId:      req.UserID,
		ChannelId:   req.ChannelID,
		TeamId:      req.TeamID,
		OmitUsers:   req.OmitUsers,
	})
	return mapGRPCError(err)
}

func (c *GatewayClient) GetUser(ctx context.Context, actorToken, userID string) (*User, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetUser(ctx, &pb.GetUserRequest{UserId: userID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return userFromProto(resp), nil
}

func (c *GatewayClient) GetChannel(ctx context.Context, actorToken, channelID string) (*Channel, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannel(ctx, &pb.GetChannelRequest{ChannelId: channelID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return channelFromProto(resp), nil
}

func (c *GatewayClient) GetChannelMember(ctx context.Context, actorToken, channelID, userID string) (*ChannelMember, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannelMember(ctx, &pb.GetChannelMemberRequest{
		ChannelId:  channelID,
		UserId:     userID,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &ChannelMember{
		ChannelID:   resp.GetChannelId(),
		UserID:      resp.GetUserId(),
		Roles:       resp.GetRoles(),
		SchemeUser:  resp.GetSchemeUser(),
		SchemeAdmin: resp.GetSchemeAdmin(),
		SchemeGuest: resp.GetSchemeGuest(),
	}, nil
}

func (c *GatewayClient) GetDirectChannel(ctx context.Context, actorToken, userID1, userID2 string) (*Channel, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetDirectChannel(ctx, &pb.GetDirectChannelRequest{
		UserId_1:   userID1,
		UserId_2:   userID2,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return channelFromProto(resp), nil
}

func (c *GatewayClient) GetChannelsForTeamForUser(ctx context.Context, actorToken, teamID, userID string, includeDeleted bool) ([]*Channel, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannelsForTeamForUser(ctx, &pb.GetChannelsForTeamForUserRequest{
		TeamId:         teamID,
		UserId:         userID,
		IncludeDeleted: includeDeleted,
		ActorToken:     makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetChannels(), channelFromProto), nil
}

func (c *GatewayClient) GetTeam(ctx context.Context, actorToken, teamID string) (*Team, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetTeam(ctx, &pb.GetTeamRequest{TeamId: teamID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return teamFromProto(resp), nil
}

func (c *GatewayClient) GetTeamsForUser(ctx context.Context, actorToken, userID string) ([]*Team, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetTeamsForUser(ctx, &pb.GetTeamsForUserRequest{UserId: userID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetTeams(), teamFromProto), nil
}

func (c *GatewayClient) HasPermissionToChannel(ctx context.Context, actorToken, userID, channelID, permission string) (bool, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return false, err
	}
	resp, err := c.client.HasPermissionToChannel(ctx, &pb.HasPermissionToChannelRequest{
		UserId:     userID,
		ChannelId:  channelID,
		Permission: permission,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetAllowed(), nil
}

func (c *GatewayClient) HasPermissionToTeam(ctx context.Context, actorToken, userID, teamID, permission string) (bool, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return false, err
	}
	resp, err := c.client.HasPermissionToTeam(ctx, &pb.HasPermissionToTeamRequest{
		UserId:     userID,
		TeamId:     teamID,
		Permission: permission,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetAllowed(), nil
}

func (c *GatewayClient) EnsureBotUser(ctx context.Context, req *EnsureBotUserRequest) (string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return "", err
	}
	resp, err := c.client.EnsureBotUser(ctx, &pb.EnsureBotUserRequest{
		Username:    req.Username,
		DisplayName: req.DisplayName,
		Description: req.Description,
	})
	if err != nil {
		return "", mapGRPCError(err)
	}
	return resp.GetBotUserId(), nil
}

func (c *GatewayClient) SetProfileImage(ctx context.Context, userID string, imageData []byte) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.SetProfileImage(ctx, &pb.SetProfileImageRequest{UserId: userID, ImageData: imageData})
	return mapGRPCError(err)
}

func (c *GatewayClient) GetFileInfo(ctx context.Context, actorToken, fileID string) (*FileInfo, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetFileInfo(ctx, &pb.GetFileInfoRequest{FileId: fileID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return fileInfoFromProto(resp), nil
}

func (c *GatewayClient) GetFile(ctx context.Context, actorToken, fileID, userID string) ([]byte, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetFile(ctx, &pb.GetFileRequest{FileId: fileID, UserId: userID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetData(), nil
}

func (c *GatewayClient) GetPostThread(ctx context.Context, actorToken, postID string) ([]*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPostThread(ctx, &pb.GetPostThreadRequest{PostId: postID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetPosts(), postFromProto), nil
}

func (c *GatewayClient) GetPostsForChannel(ctx context.Context, actorToken, channelID string, page, perPage int) ([]*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPostsForChannel(ctx, &pb.GetPostsForChannelRequest{
		ChannelId: channelID,
		Page:      int32(page),
		PerPage:   int32(perPage),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetPosts(), postFromProto), nil
}

func (c *GatewayClient) UploadFile(ctx context.Context, actorToken, channelID, filename string, data []byte) (*FileInfo, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.UploadFile(ctx, &pb.UploadFileRequest{
		ChannelId:  channelID,
		Filename:   filename,
		Data:       data,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return fileInfoFromProto(resp), nil
}

func (c *GatewayClient) GetReactions(ctx context.Context, actorToken, postID string) ([]*Reaction, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetReactions(ctx, &pb.GetReactionsRequest{PostId: postID, ActorToken: makeProtoActorToken(actorToken)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetReactions(), reactionFromProto), nil
}

func (c *GatewayClient) AddReaction(ctx context.Context, actorToken string, reaction *Reaction) (*Reaction, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.AddReaction(ctx, &pb.AddReactionRequest{
		UserId:     reaction.UserID,
		PostId:     reaction.PostID,
		EmojiName:  reaction.EmojiName,
		ActorToken: makeProtoActorToken(actorToken),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return reactionFromProto(resp), nil
}

func (c *GatewayClient) RegisterCommand(ctx context.Context, cmd *CommandRegistration) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.RegisterCommand(ctx, &pb.CommandRegistration{
		TeamId:               cmd.TeamID,
		Trigger:              cmd.Trigger,
		DisplayName:          cmd.DisplayName,
		Description:          cmd.Description,
		AutoComplete:         cmd.AutoComplete,
		AutoCompleteDesc:     cmd.AutoCompleteDesc,
		AutoCompleteHint:     cmd.AutoCompleteHint,
		AutocompleteDataJson: cmd.AutocompleteDataJSON,
		AutocompleteIconData: cmd.AutocompleteIconData,
		IconUrl:              cmd.IconURL,
		Username:             cmd.Username,
	})
	return mapGRPCError(err)
}

func (c *GatewayClient) UnregisterCommand(ctx context.Context, teamID, trigger string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.UnregisterCommand(ctx, &pb.CommandUnregistration{TeamId: teamID, Trigger: trigger})
	return mapGRPCError(err)
}

func (c *GatewayClient) SavePluginConfig(ctx context.Context, config map[string]any) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("sdk/gateway: marshal plugin config: %w", err)
	}
	_, err = c.client.SavePluginConfig(ctx, &pb.SavePluginConfigRequest{ConfigJson: raw})
	return mapGRPCError(err)
}

func (c *GatewayClient) GetLicense(ctx context.Context) (*License, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetLicense(ctx, &pb.EmptyRequest{})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &License{
		ID:           resp.GetId(),
		SkuShortName: resp.GetSkuShortName(),
		FeaturesJSON: resp.GetFeaturesJson(),
		Licensed:     resp.GetLicensed(),
	}, nil
}

func (c *GatewayClient) GetServerVersion(ctx context.Context) (string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return "", err
	}
	resp, err := c.client.GetServerVersion(ctx, &pb.EmptyRequest{})
	if err != nil {
		return "", mapGRPCError(err)
	}
	return resp.GetVersion(), nil
}

func (c *GatewayClient) GetUserByUsername(ctx context.Context, actorToken, username string) (*User, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetUserByUsername(ctx, &pb.GetUserByUsernameRequest{Username: username})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return userFromProto(resp), nil
}

func (c *GatewayClient) UpdateUser(ctx context.Context, actorToken string, user *User) (*User, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.UpdateUser(ctx, &pb.UpdateUserRequest{User: userToProto(user)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return userFromProto(resp), nil
}

func (c *GatewayClient) OpenInteractiveDialog(ctx context.Context, actorToken string, dialogJSON json.RawMessage) error {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return err
	}
	_, err = c.client.OpenInteractiveDialog(ctx, &pb.OpenInteractiveDialogRequest{DialogJson: dialogJSON})
	return mapGRPCError(err)
}

func (c *GatewayClient) LogAuditRec(ctx context.Context, recordJSON json.RawMessage) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.LogAuditRec(ctx, &pb.LogAuditRecRequest{RecordJson: recordJSON})
	return mapGRPCError(err)
}

func (c *GatewayClient) RegisterChannelGuard(ctx context.Context, channelIDs []string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.RegisterChannelGuard(ctx, &pb.ChannelGuardRequest{ChannelIds: channelIDs})
	return mapGRPCError(err)
}

func (c *GatewayClient) UnregisterChannelGuard(ctx context.Context, channelIDs []string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.UnregisterChannelGuard(ctx, &pb.ChannelGuardRequest{ChannelIds: channelIDs})
	return mapGRPCError(err)
}

func (c *GatewayClient) HasPermissionToFileAction(ctx context.Context, actorToken, sessionID, fileID, action string) (bool, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return false, err
	}
	resp, err := c.client.HasPermissionToFileAction(ctx, &pb.HasPermissionToFileActionRequest{
		SessionId: sessionID,
		FileId:    fileID,
		Action:    action,
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetAllowed(), nil
}

func (c *GatewayClient) HasPermissionToChannelAction(ctx context.Context, actorToken, sessionID, channelID, action string) (bool, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return false, err
	}
	resp, err := c.client.HasPermissionToChannelAction(ctx, &pb.HasPermissionToChannelActionRequest{
		SessionId: sessionID,
		ChannelId: channelID,
		Action:    action,
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetAllowed(), nil
}

func (c *GatewayClient) BroadcastReplicaEvent(ctx context.Context, topic string, payload []byte) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.BroadcastReplicaEvent(ctx, &pb.ReplicaEvent{Topic: topic, Payload: payload})
	return mapGRPCError(err)
}

func (c *GatewayClient) FilesWritePrefix(ctx context.Context, relPath string, data []byte) (*FilesWritePrefixResponse, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.FilesWritePrefix(ctx, &pb.FilesWritePrefixRequest{Path: relPath, Data: data})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &FilesWritePrefixResponse{Path: resp.GetPath(), BytesWritten: resp.GetBytesWritten()}, nil
}

const (
	// DefaultMaxFileReadBytes caps buffered file reads in FilesReadContent to prevent unbounded memory growth.
	DefaultMaxFileReadBytes int64 = 64 << 20 // 64 MiB
)

// ErrFileSizeLimitExceeded is returned when a buffered file read exceeds the configured size cap.
var ErrFileSizeLimitExceeded = errors.New("sdk/gateway: file size exceeds limit")

type grpcFileStreamReader struct {
	stream pb.CoreGatewayService_FilesReadContentClient
	cancel context.CancelFunc
	buf    []byte
	eof    bool
}

func (r *grpcFileStreamReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		chunk, err := r.stream.Recv()
		if errors.Is(err, io.EOF) {
			r.eof = true
			return 0, io.EOF
		}
		if err != nil {
			return 0, mapGRPCError(err)
		}
		r.buf = chunk.GetData()
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

func (r *grpcFileStreamReader) Close() error {
	r.cancel()
	return nil
}

// FilesReadContentStream opens a streaming io.ReadCloser over CoreGatewayService.FilesReadContent
// without buffering the full file in memory. Callers must close the returned reader.
func (c *GatewayClient) FilesReadContentStream(ctx context.Context, fileID string) (io.ReadCloser, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	callCtx, err := c.callCtx(streamCtx, "")
	if err != nil {
		cancel()
		return nil, err
	}
	stream, err := c.client.FilesReadContent(callCtx, &pb.FilesReadContentRequest{FileId: fileID})
	if err != nil {
		cancel()
		return nil, mapGRPCError(err)
	}
	return &grpcFileStreamReader{
		stream: stream,
		cancel: cancel,
	}, nil
}

// FilesReadContentWithLimit consumes the server-streaming CoreGatewayService.FilesReadContent RPC
// up to maxBytes, returning ErrFileSizeLimitExceeded if the stream exceeds the cap.
func (c *GatewayClient) FilesReadContentWithLimit(ctx context.Context, fileID string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxFileReadBytes
	}
	rc, err := c.FilesReadContentStream(ctx, fileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	out, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxBytes {
		return nil, fmt.Errorf("%w: limit %d bytes", ErrFileSizeLimitExceeded, maxBytes)
	}
	return out, nil
}

// FilesReadContent consumes the server-streaming CoreGatewayService.FilesReadContent RPC
// with the default DefaultMaxFileReadBytes (64 MiB) safety cap.
func (c *GatewayClient) FilesReadContent(ctx context.Context, fileID string) ([]byte, error) {
	return c.FilesReadContentWithLimit(ctx, fileID, DefaultMaxFileReadBytes)
}

func (c *GatewayClient) KVGet(ctx context.Context, key string) ([]byte, bool, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, false, err
	}
	resp, err := c.client.KVGet(ctx, &pb.KVGetRequest{Key: key})
	if err != nil {
		return nil, false, mapGRPCError(err)
	}
	return resp.GetValue(), resp.GetFound(), nil
}

func (c *GatewayClient) KVSet(ctx context.Context, key string, val []byte, ttlSeconds int64) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.KVSet(ctx, &pb.KVSetRequest{Key: key, Value: val, TtlSeconds: ttlSeconds})
	return mapGRPCError(err)
}

func (c *GatewayClient) KVCompareAndSet(ctx context.Context, req *KVCompareAndSetRequest) (bool, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return false, err
	}
	resp, err := c.client.KVCompareAndSet(ctx, &pb.KVCompareAndSetRequest{
		Key:           req.Key,
		HasOldValue:   req.HasOldValue,
		OldValue:      req.OldValue,
		DeleteOnMatch: req.DeleteOnMatch,
		NewValue:      req.NewValue,
		TtlSeconds:    req.TTLSeconds,
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetSwapped(), nil
}

func (c *GatewayClient) KVDelete(ctx context.Context, key string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.KVDelete(ctx, &pb.KVDeleteRequest{Key: key})
	return mapGRPCError(err)
}

func (c *GatewayClient) KVList(ctx context.Context, prefix string, page, perPage int) ([]string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.KVList(ctx, &pb.KVListRequest{
		Prefix:  prefix,
		Page:    int32(page),
		PerPage: int32(perPage),
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetKeys(), nil
}

func (c *GatewayClient) LeaseAcquire(ctx context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return false, "", err
	}
	resp, err := c.client.LeaseAcquire(ctx, &pb.LeaseAcquireRequest{Key: key, HolderId: holderID, TtlSeconds: ttlSeconds})
	if err != nil {
		return false, "", mapGRPCError(err)
	}
	return resp.GetAcquired(), resp.GetCurrentHolder(), nil
}

func (c *GatewayClient) LeaseRenew(ctx context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return false, "", err
	}
	resp, err := c.client.LeaseRenew(ctx, &pb.LeaseRenewRequest{Key: key, HolderId: holderID, TtlSeconds: ttlSeconds})
	if err != nil {
		return false, "", mapGRPCError(err)
	}
	return resp.GetAcquired(), resp.GetCurrentHolder(), nil
}

func (c *GatewayClient) LeaseRelease(ctx context.Context, key, holderID string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.LeaseRelease(ctx, &pb.LeaseReleaseRequest{Key: key, HolderId: holderID})
	return mapGRPCError(err)
}

func (c *GatewayClient) RegisterReplica(ctx context.Context, req *RegisterReplicaRequest) (*RegisterReplicaResponse, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.RegisterReplica(ctx, &pb.RegisterReplicaRequest{
		PluginId:          req.PluginID,
		Version:           req.Version,
		PermissionsSha256: req.PermissionsSHA256,
		IsolationLevel:    req.IsolationLevel,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &RegisterReplicaResponse{
		Accepted:       resp.GetAccepted(),
		IsolationLevel: resp.GetIsolationLevel(),
		RejectReason:   resp.GetRejectReason(),
	}, nil
}

func (c *GatewayClient) UpdateHookFilter(ctx context.Context, req *UpdateHookFilterRequest) (int64, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return 0, err
	}
	resp, err := c.client.UpdateHookFilter(ctx, &pb.UpdateHookFilterRequest{
		HookName:         req.HookName,
		ExpectedRevision: req.ExpectedRevision,
		ChannelIds:       req.ChannelIDs,
		TeamIds:          req.TeamIDs,
		ChannelTypes:     req.ChannelTypes,
		PostTypes:        req.PostTypes,
		MessageContains:  req.MessageContains,
		FailPolicy:       req.FailPolicy,
	})
	if err != nil {
		return 0, mapGRPCError(err)
	}
	return resp.GetNewRevision(), nil
}

func (c *GatewayClient) CacheGet(ctx context.Context, key string) ([]byte, bool, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, false, err
	}
	resp, err := c.client.CacheGet(ctx, &pb.CacheGetRequest{Key: key})
	if err != nil {
		return nil, false, mapGRPCError(err)
	}
	return resp.GetValue(), resp.GetFound(), nil
}

func (c *GatewayClient) CacheSet(ctx context.Context, key string, val []byte, ttlSeconds int64) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.CacheSet(ctx, &pb.CacheSetRequest{Key: key, Value: val, TtlSeconds: ttlSeconds})
	return mapGRPCError(err)
}

func (c *GatewayClient) CacheDelete(ctx context.Context, key string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.CacheDelete(ctx, &pb.CacheDeleteRequest{Key: key})
	return mapGRPCError(err)
}

func (c *GatewayClient) CacheIncrWithTTL(ctx context.Context, key string, delta, ttlSeconds int64) (int64, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return 0, err
	}
	resp, err := c.client.CacheIncrWithTTL(ctx, &pb.CacheIncrWithTTLRequest{Key: key, Delta: delta, TtlSeconds: ttlSeconds})
	if err != nil {
		return 0, mapGRPCError(err)
	}
	return resp.GetValue(), nil
}

func (c *GatewayClient) ClusterListNodes(ctx context.Context) ([]string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.ClusterListNodes(ctx, &pb.EmptyRequest{})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetNodeIds(), nil
}

func (c *GatewayClient) ChannelsGetAdmins(ctx context.Context, actorToken, channelID string, limit int32) ([]string, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.ChannelsGetAdmins(ctx, &pb.ChannelsGetAdminsRequest{ChannelId: channelID, Limit: limit})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetUserIds(), nil
}

func (c *GatewayClient) ChannelsGetSchemeRoles(ctx context.Context, actorToken, channelID, teamID string) (*SchemeRoles, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.ChannelsGetSchemeRoles(ctx, &pb.ChannelsGetSchemeRolesRequest{ChannelId: channelID, TeamId: teamID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &SchemeRoles{
		ChannelUserRole:  resp.GetChannelUserRole(),
		ChannelAdminRole: resp.GetChannelAdminRole(),
		ChannelGuestRole: resp.GetChannelGuestRole(),
	}, nil
}

func (c *GatewayClient) PostsQueryByProp(ctx context.Context, actorToken, channelID, key, value string) ([]*Post, error) {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.PostsQueryByProp(ctx, &pb.PostsQueryByPropRequest{ChannelId: channelID, Key: key, Value: value})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetPosts(), postFromProto), nil
}

func (c *GatewayClient) FilesAttachToPost(ctx context.Context, actorToken, fileID, channelID, postID string) error {
	ctx, err := c.callCtx(ctx, actorToken)
	if err != nil {
		return err
	}
	_, err = c.client.FilesAttachToPost(ctx, &pb.FilesAttachToPostRequest{FileId: fileID, ChannelId: channelID, PostId: postID})
	return mapGRPCError(err)
}

func (c *GatewayClient) RecordPostDeliveryToPlugins(ctx context.Context, postID string, pluginIDs []string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.RecordPostDeliveryToPlugins(ctx, &pb.RecordPostDeliveryRequest{PostId: postID, PluginIds: pluginIDs})
	return mapGRPCError(err)
}
