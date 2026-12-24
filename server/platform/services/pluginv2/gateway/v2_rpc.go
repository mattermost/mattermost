// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

// ErrUnknownV2RPC is returned when the backend does not implement the invoked CoreGatewayService RPC.
var ErrUnknownV2RPC = errors.New("gateway/v2: unknown rpc")

// Wire DTOs for CoreGatewayService v2 RPC backends (matching proto/v2/gateway.proto).

type V2Post struct {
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

type V2GetPostRequest struct {
	PostID string `json:"post_id"`
}

type V2CreatePostRequest struct {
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

type V2UpdatePostRequest struct {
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

type V2DeletePostRequest struct {
	PostID string `json:"post_id"`
}

type V2GetPostsSinceRequest struct {
	ChannelID string `json:"channel_id"`
	SinceMS   int64  `json:"since_ms"`
}

type V2GetPostThreadRequest struct {
	PostID string `json:"post_id"`
}

type V2GetPostsForChannelRequest struct {
	ChannelID string `json:"channel_id"`
	Page      int    `json:"page"`
	PerPage   int    `json:"per_page"`
}

type V2GetFileRequest struct {
	FileID string `json:"file_id"`
	UserID string `json:"user_id,omitempty"`
}

type V2GetFileResponse struct {
	Data []byte `json:"data"`
}

type V2PostsListResponse struct {
	Posts []*V2Post `json:"posts"`
}

type V2SendEphemeralPostRequest struct {
	UserID    string            `json:"user_id"`
	ChannelID string            `json:"channel_id"`
	Message   string            `json:"message"`
	Type      string            `json:"type,omitempty"`
	RootID    string            `json:"root_id,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	PropsJSON json.RawMessage   `json:"props_json,omitempty"`
}

type V2PublishWebSocketEventRequest struct {
	Event       string          `json:"event"`
	PayloadJSON json.RawMessage `json:"payload_json,omitempty"`
	UserID      string          `json:"user_id,omitempty"`
	ChannelID   string          `json:"channel_id,omitempty"`
	TeamID      string          `json:"team_id,omitempty"`
	OmitUsers   map[string]bool `json:"omit_users,omitempty"`
}

type V2GetUserRequest struct {
	UserID string `json:"user_id"`
}

type V2User struct {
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

type V2GetChannelRequest struct {
	ChannelID string `json:"channel_id"`
}

type V2Channel struct {
	ID          string `json:"id"`
	TeamID      string `json:"team_id,omitempty"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Header      string `json:"header,omitempty"`
	Purpose     string `json:"purpose,omitempty"`
	DeleteAt    int64  `json:"delete_at,omitempty"`
}

type V2GetChannelMemberRequest struct {
	ChannelID string `json:"channel_id"`
	UserID    string `json:"user_id"`
}

type V2ChannelMember struct {
	ChannelID   string `json:"channel_id"`
	UserID      string `json:"user_id"`
	Roles       string `json:"roles,omitempty"`
	SchemeUser  bool   `json:"scheme_user,omitempty"`
	SchemeAdmin bool   `json:"scheme_admin,omitempty"`
	SchemeGuest bool   `json:"scheme_guest,omitempty"`
}

type V2GetDirectChannelRequest struct {
	UserID1 string `json:"user_id_1"`
	UserID2 string `json:"user_id_2"`
}

type V2GetChannelsForTeamForUserRequest struct {
	TeamID         string `json:"team_id"`
	UserID         string `json:"user_id"`
	IncludeDeleted bool   `json:"include_deleted,omitempty"`
}

type V2ChannelsListResponse struct {
	Channels []*V2Channel `json:"channels"`
}

type V2GetTeamRequest struct {
	TeamID string `json:"team_id"`
}

type V2Team struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Type        string `json:"type,omitempty"`
	DeleteAt    int64  `json:"delete_at,omitempty"`
}

type V2GetTeamsForUserRequest struct {
	UserID string `json:"user_id"`
}

type V2TeamsListResponse struct {
	Teams []*V2Team `json:"teams"`
}

type V2HasPermissionToChannelRequest struct {
	UserID     string `json:"user_id"`
	ChannelID  string `json:"channel_id"`
	Permission string `json:"permission"`
}

type V2HasPermissionToTeamRequest struct {
	UserID     string `json:"user_id"`
	TeamID     string `json:"team_id"`
	Permission string `json:"permission"`
}

type V2PermissionResponse struct {
	Allowed bool `json:"allowed"`
}

type V2SiteConfigResponse struct {
	SiteURL                             string `json:"site_url"`
	MaxFileSize                         int64  `json:"max_file_size,omitempty"`
	EnableFileAttachments               bool   `json:"enable_file_attachments,omitempty"`
	ChimeraOAuthProxyURL                string `json:"chimera_oauth_proxy_url,omitempty"`
	SiteName                            string `json:"site_name,omitempty"`
	DefaultClientLocale                 string `json:"default_client_locale,omitempty"`
	EnableCustomEmoji                   bool   `json:"enable_custom_emoji,omitempty"`
	EnableLinkPreviews                  bool   `json:"enable_link_previews,omitempty"`
	EnablePostUsernameOverride          bool   `json:"enable_post_username_override,omitempty"`
	EnablePostIconOverride              bool   `json:"enable_post_icon_override,omitempty"`
	EnableUserAccessTokens              bool   `json:"enable_user_access_tokens,omitempty"`
	ShowEmailAddress                    bool   `json:"show_email_address,omitempty"`
	AllowedUntrustedInternalConnections string `json:"allowed_untrusted_internal_connections,omitempty"`
	EnableInsecureOutgoingConnections   bool   `json:"enable_insecure_outgoing_connections,omitempty"`
}

type V2EnsureBotUserRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
}

type V2EnsureBotUserResponse struct {
	BotUserID string `json:"bot_user_id"`
}

type V2SetProfileImageRequest struct {
	UserID    string `json:"user_id"`
	ImageData []byte `json:"image_data"`
}

type V2GetFileInfoRequest struct {
	FileID string `json:"file_id"`
}

type V2UploadFileRequest struct {
	ChannelID string `json:"channel_id"`
	Filename  string `json:"filename"`
	Data      []byte `json:"data"`
}

type V2FileInfo struct {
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

type V2GetReactionsRequest struct {
	PostID string `json:"post_id"`
}

type V2Reaction struct {
	UserID    string `json:"user_id"`
	PostID    string `json:"post_id"`
	EmojiName string `json:"emoji_name"`
	CreateAt  int64  `json:"create_at,omitempty"`
}

type V2ReactionsListResponse struct {
	Reactions []*V2Reaction `json:"reactions"`
}

type V2CommandRegistration struct {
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

type V2CommandUnregistration struct {
	TeamID  string `json:"team_id,omitempty"`
	Trigger string `json:"trigger"`
}

type V2GetOwnPluginConfigRequest struct {
	PluginID string `json:"plugin_id,omitempty"`
}

type V2GetOwnPluginConfigResponse struct {
	Config map[string]any `json:"config"`
}

type V2KVGetRequest struct {
	Key string `json:"key"`
}

type V2KVGetResponse struct {
	Found bool   `json:"found"`
	Value []byte `json:"value,omitempty"`
}

type V2KVSetRequest struct {
	Key        string `json:"key"`
	Value      []byte `json:"value"`
	TTLSeconds int64  `json:"ttl_seconds,omitempty"`
}

type V2KVCompareAndSetRequest struct {
	Key           string `json:"key"`
	HasOldValue   bool   `json:"has_old_value,omitempty"`
	OldValue      []byte `json:"old_value,omitempty"`
	DeleteOnMatch bool   `json:"delete_on_match,omitempty"`
	NewValue      []byte `json:"new_value,omitempty"`
	TTLSeconds    int64  `json:"ttl_seconds,omitempty"`
}

type V2KVCompareAndSetResponse struct {
	Swapped bool `json:"swapped"`
}

type V2KVDeleteRequest struct {
	Key string `json:"key"`
}

type V2KVListRequest struct {
	Prefix  string `json:"prefix,omitempty"`
	Page    int    `json:"page,omitempty"`
	PerPage int    `json:"per_page,omitempty"`
}

type V2KVListResponse struct {
	Keys []string `json:"keys"`
}

// V2KVBackend is an optional interface implemented by backends supporting durable plugin KV RPCs.
type V2KVBackend interface {
	KVGet(ctx context.Context, pluginID string, req *V2KVGetRequest) (*V2KVGetResponse, error)
	KVSet(ctx context.Context, pluginID string, req *V2KVSetRequest) error
	KVCompareAndSet(ctx context.Context, pluginID string, req *V2KVCompareAndSetRequest) (*V2KVCompareAndSetResponse, error)
	KVDelete(ctx context.Context, pluginID string, req *V2KVDeleteRequest) error
	KVList(ctx context.Context, pluginID string, req *V2KVListRequest) (*V2KVListResponse, error)
}

type V2LeaseRequest struct {
	Key        string `json:"key"`
	HolderID   string `json:"holder_id"`
	TTLSeconds int64  `json:"ttl_seconds,omitempty"`
}

type V2LeaseResponse struct {
	Acquired      bool   `json:"acquired"`
	CurrentHolder string `json:"current_holder,omitempty"`
}

// V2LeaseBackend is an optional interface implemented by backends supporting LeaseService RPCs.
type V2LeaseBackend interface {
	LeaseAcquire(ctx context.Context, pluginID string, req *V2LeaseRequest) (*V2LeaseResponse, error)
	LeaseRenew(ctx context.Context, pluginID string, req *V2LeaseRequest) (*V2LeaseResponse, error)
	LeaseRelease(ctx context.Context, pluginID string, req *V2LeaseRequest) error
}

// V2PostAndFileExtBackend is an optional interface implemented by backends supporting
// thread reads, channel post pagination, and actor-scoped file reads.
type V2PostAndFileExtBackend interface {
	GetPostThread(ctx context.Context, pluginID string, req *V2GetPostThreadRequest) (*V2PostsListResponse, error)
	GetPostsForChannel(ctx context.Context, pluginID string, req *V2GetPostsForChannelRequest) (*V2PostsListResponse, error)
	GetFile(ctx context.Context, pluginID string, req *V2GetFileRequest) (*V2GetFileResponse, error)
}

type actorTokenContextKey struct{}
type actorClaimsContextKey struct{}

// ActorTokenFromContext returns the raw X-MM-Actor-Token sent with the RPC, or "" if absent.
func ActorTokenFromContext(ctx context.Context) string {
	v, _ := ctx.Value(actorTokenContextKey{}).(string)
	return v
}

// ContextWithActorClaims attaches verified ActorClaims to ctx.
func ContextWithActorClaims(ctx context.Context, claims *contract.ActorClaims) context.Context {
	return context.WithValue(ctx, actorClaimsContextKey{}, claims)
}

// ActorClaimsFromContext extracts the Core-verified ActorClaims from ctx, or nil if absent.
func ActorClaimsFromContext(ctx context.Context) *contract.ActorClaims {
	v, _ := ctx.Value(actorClaimsContextKey{}).(*contract.ActorClaims)
	return v
}

// V2CoreBackend is implemented by Mattermost Core (or test fakes) to serve CoreGatewayService v2 RPCs.
type V2CoreBackend interface {
	GetOwnPluginConfig(ctx context.Context, pluginID string, req *V2GetOwnPluginConfigRequest) (*V2GetOwnPluginConfigResponse, error)
	GetConfig(ctx context.Context, pluginID string) (*V2SiteConfigResponse, error)
	GetPost(ctx context.Context, pluginID string, req *V2GetPostRequest) (*V2Post, error)
	CreatePost(ctx context.Context, pluginID string, req *V2CreatePostRequest) (*V2Post, error)
	UpdatePost(ctx context.Context, pluginID string, req *V2UpdatePostRequest) (*V2Post, error)
	DeletePost(ctx context.Context, pluginID string, req *V2DeletePostRequest) error
	GetPostsSince(ctx context.Context, pluginID string, req *V2GetPostsSinceRequest) (*V2PostsListResponse, error)
	SendEphemeralPost(ctx context.Context, pluginID string, req *V2SendEphemeralPostRequest) (*V2Post, error)
	PublishWebSocketEvent(ctx context.Context, pluginID string, req *V2PublishWebSocketEventRequest) error
	GetUser(ctx context.Context, pluginID string, req *V2GetUserRequest) (*V2User, error)
	GetChannel(ctx context.Context, pluginID string, req *V2GetChannelRequest) (*V2Channel, error)
	GetChannelMember(ctx context.Context, pluginID string, req *V2GetChannelMemberRequest) (*V2ChannelMember, error)
	GetDirectChannel(ctx context.Context, pluginID string, req *V2GetDirectChannelRequest) (*V2Channel, error)
	GetChannelsForTeamForUser(ctx context.Context, pluginID string, req *V2GetChannelsForTeamForUserRequest) (*V2ChannelsListResponse, error)
	GetTeam(ctx context.Context, pluginID string, req *V2GetTeamRequest) (*V2Team, error)
	GetTeamsForUser(ctx context.Context, pluginID string, req *V2GetTeamsForUserRequest) (*V2TeamsListResponse, error)
	HasPermissionToChannel(ctx context.Context, pluginID string, req *V2HasPermissionToChannelRequest) (*V2PermissionResponse, error)
	HasPermissionToTeam(ctx context.Context, pluginID string, req *V2HasPermissionToTeamRequest) (*V2PermissionResponse, error)
	EnsureBotUser(ctx context.Context, pluginID string, req *V2EnsureBotUserRequest) (*V2EnsureBotUserResponse, error)
	SetProfileImage(ctx context.Context, pluginID string, req *V2SetProfileImageRequest) error
	GetFileInfo(ctx context.Context, pluginID string, req *V2GetFileInfoRequest) (*V2FileInfo, error)
	UploadFile(ctx context.Context, pluginID string, req *V2UploadFileRequest) (*V2FileInfo, error)
	GetReactions(ctx context.Context, pluginID string, req *V2GetReactionsRequest) (*V2ReactionsListResponse, error)
	AddReaction(ctx context.Context, pluginID string, req *V2Reaction) (*V2Reaction, error)
	RegisterCommand(ctx context.Context, pluginID string, req *V2CommandRegistration) error
	UnregisterCommand(ctx context.Context, pluginID string, req *V2CommandUnregistration) error
}
