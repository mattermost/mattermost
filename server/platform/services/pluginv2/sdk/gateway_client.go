// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	GatewayV2RPCPathPrefix = "/_mm/gateway.v2/rpc/"
	ActorTokenHeader       = "X-MM-Actor-Token"
)

// ClientTLSProvider supplies a live-reloading mTLS client configuration (satisfied by *mtls.CertReloader).
type ClientTLSProvider interface {
	ClientTLSConfig(serverName string, nextProtos ...string) *tls.Config
}

// GatewayClient is the typed Go SDK client for CoreGatewayService v2 RPCs.
// It works identically over Mode 4 mTLS HTTP/2 (:8444) and Mode 3 Linux UDS.
type GatewayClient struct {
	endpoint   string
	httpClient *http.Client
}

// NewMTLSGatewayClient creates a Mode 4 mTLS HTTP/2 GatewayClient.
func NewMTLSGatewayClient(endpoint, coreServerSAN string, tlsProvider ClientTLSProvider) *GatewayClient {
	return &GatewayClient{
		endpoint: strings.TrimRight(endpoint, "/"),
		httpClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig:     tlsProvider.ClientTLSConfig(coreServerSAN),
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     90 * time.Second,
			},
			Timeout: 15 * time.Second,
		},
	}
}

// NewUDSGatewayClient creates a Mode 3 Linux Unix Domain Socket GatewayClient.
func NewUDSGatewayClient(socketPath string) *GatewayClient {
	return &GatewayClient{
		endpoint: "http://uds",
		httpClient: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socketPath)
				},
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 64,
				IdleConnTimeout:     90 * time.Second,
			},
			Timeout: 15 * time.Second,
		},
	}
}

// NewHTTPGatewayClient creates a GatewayClient backed by a caller-supplied http.Client.
func NewHTTPGatewayClient(endpoint string, client *http.Client) *GatewayClient {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &GatewayClient{
		endpoint:   strings.TrimRight(endpoint, "/"),
		httpClient: client,
	}
}

// CallRPC invokes any CoreGatewayService v2 RPC with JSON request/response marshaling.
func (c *GatewayClient) CallRPC(ctx context.Context, rpcName, actorToken string, reqBody, respBody any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("sdk/gateway: marshal %s request: %w", rpcName, err)
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader([]byte("{}"))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+GatewayV2RPCPathPrefix+rpcName, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if actorToken != "" {
		req.Header.Set(ActorTokenHeader, actorToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(rawResp, &errBody) == nil && errBody.Error != "" {
			return fmt.Errorf("gateway %s (%d): %s", rpcName, resp.StatusCode, errBody.Error)
		}
		return fmt.Errorf("gateway %s status %d: %s", rpcName, resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}
	if respBody != nil && len(rawResp) > 0 {
		if err := json.Unmarshal(rawResp, respBody); err != nil {
			return fmt.Errorf("sdk/gateway: unmarshal %s response: %w", rpcName, err)
		}
	}
	return nil
}

// Typed wire DTOs matching proto/v2/plugin_v2.proto.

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
	SiteURL               string `json:"site_url"`
	MaxFileSize           int64  `json:"max_file_size,omitempty"`
	EnableFileAttachments bool   `json:"enable_file_attachments,omitempty"`
	ChimeraOAuthProxyURL  string `json:"chimera_oauth_proxy_url,omitempty"`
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

// Typed CoreGatewayService v2 client methods.

func (c *GatewayClient) GetOwnPluginConfig(ctx context.Context, pluginID string) (map[string]any, error) {
	var resp struct {
		Config map[string]any `json:"config"`
	}
	err := c.CallRPC(ctx, "GetOwnPluginConfig", "", map[string]string{"plugin_id": pluginID}, &resp)
	return resp.Config, err
}

func (c *GatewayClient) GetConfig(ctx context.Context) (*SiteConfig, error) {
	var resp SiteConfig
	err := c.CallRPC(ctx, "GetConfig", "", nil, &resp)
	return &resp, err
}

func (c *GatewayClient) GetPost(ctx context.Context, actorToken, postID string) (*Post, error) {
	var resp Post
	err := c.CallRPC(ctx, "GetPost", actorToken, map[string]string{"post_id": postID}, &resp)
	return &resp, err
}

func (c *GatewayClient) CreatePost(ctx context.Context, actorToken string, req *CreatePostRequest) (*Post, error) {
	var resp Post
	err := c.CallRPC(ctx, "CreatePost", actorToken, req, &resp)
	return &resp, err
}

func (c *GatewayClient) UpdatePost(ctx context.Context, actorToken string, req *UpdatePostRequest) (*Post, error) {
	var resp Post
	err := c.CallRPC(ctx, "UpdatePost", actorToken, req, &resp)
	return &resp, err
}

func (c *GatewayClient) DeletePost(ctx context.Context, actorToken, postID string) error {
	return c.CallRPC(ctx, "DeletePost", actorToken, map[string]string{"post_id": postID}, nil)
}

func (c *GatewayClient) GetPostsSince(ctx context.Context, actorToken, channelID string, sinceMS int64) ([]*Post, error) {
	var resp struct {
		Posts []*Post `json:"posts"`
	}
	err := c.CallRPC(ctx, "GetPostsSince", actorToken, map[string]any{
		"channel_id": channelID,
		"since_ms":   sinceMS,
	}, &resp)
	return resp.Posts, err
}

func (c *GatewayClient) SendEphemeralPost(ctx context.Context, actorToken string, req *SendEphemeralPostRequest) (*Post, error) {
	var resp Post
	err := c.CallRPC(ctx, "SendEphemeralPost", actorToken, req, &resp)
	return &resp, err
}

func (c *GatewayClient) PublishWebSocketEvent(ctx context.Context, req *PublishWebSocketEventRequest) error {
	return c.CallRPC(ctx, "PublishWebSocketEvent", "", req, nil)
}

func (c *GatewayClient) GetUser(ctx context.Context, actorToken, userID string) (*User, error) {
	var resp User
	err := c.CallRPC(ctx, "GetUser", actorToken, map[string]string{"user_id": userID}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetChannel(ctx context.Context, actorToken, channelID string) (*Channel, error) {
	var resp Channel
	err := c.CallRPC(ctx, "GetChannel", actorToken, map[string]string{"channel_id": channelID}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetChannelMember(ctx context.Context, actorToken, channelID, userID string) (*ChannelMember, error) {
	var resp ChannelMember
	err := c.CallRPC(ctx, "GetChannelMember", actorToken, map[string]string{
		"channel_id": channelID,
		"user_id":    userID,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetDirectChannel(ctx context.Context, actorToken, userID1, userID2 string) (*Channel, error) {
	var resp Channel
	err := c.CallRPC(ctx, "GetDirectChannel", actorToken, map[string]string{
		"user_id_1": userID1,
		"user_id_2": userID2,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetChannelsForTeamForUser(ctx context.Context, actorToken, teamID, userID string, includeDeleted bool) ([]*Channel, error) {
	var resp struct {
		Channels []*Channel `json:"channels"`
	}
	err := c.CallRPC(ctx, "GetChannelsForTeamForUser", actorToken, map[string]any{
		"team_id":         teamID,
		"user_id":         userID,
		"include_deleted": includeDeleted,
	}, &resp)
	return resp.Channels, err
}

func (c *GatewayClient) GetTeam(ctx context.Context, actorToken, teamID string) (*Team, error) {
	var resp Team
	err := c.CallRPC(ctx, "GetTeam", actorToken, map[string]string{"team_id": teamID}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetTeamsForUser(ctx context.Context, actorToken, userID string) ([]*Team, error) {
	var resp struct {
		Teams []*Team `json:"teams"`
	}
	err := c.CallRPC(ctx, "GetTeamsForUser", actorToken, map[string]string{"user_id": userID}, &resp)
	return resp.Teams, err
}

func (c *GatewayClient) HasPermissionToChannel(ctx context.Context, actorToken, userID, channelID, permission string) (bool, error) {
	var resp struct {
		Allowed bool `json:"allowed"`
	}
	err := c.CallRPC(ctx, "HasPermissionToChannel", actorToken, map[string]string{
		"user_id":    userID,
		"channel_id": channelID,
		"permission": permission,
	}, &resp)
	return resp.Allowed, err
}

func (c *GatewayClient) HasPermissionToTeam(ctx context.Context, actorToken, userID, teamID, permission string) (bool, error) {
	var resp struct {
		Allowed bool `json:"allowed"`
	}
	err := c.CallRPC(ctx, "HasPermissionToTeam", actorToken, map[string]string{
		"user_id":    userID,
		"team_id":    teamID,
		"permission": permission,
	}, &resp)
	return resp.Allowed, err
}

func (c *GatewayClient) EnsureBotUser(ctx context.Context, req *EnsureBotUserRequest) (string, error) {
	var resp struct {
		BotUserID string `json:"bot_user_id"`
	}
	err := c.CallRPC(ctx, "EnsureBotUser", "", req, &resp)
	return resp.BotUserID, err
}

func (c *GatewayClient) SetProfileImage(ctx context.Context, userID string, imageData []byte) error {
	return c.CallRPC(ctx, "SetProfileImage", "", map[string]any{
		"user_id":    userID,
		"image_data": imageData,
	}, nil)
}

func (c *GatewayClient) GetFileInfo(ctx context.Context, actorToken, fileID string) (*FileInfo, error) {
	var resp FileInfo
	err := c.CallRPC(ctx, "GetFileInfo", actorToken, map[string]string{"file_id": fileID}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetFile(ctx context.Context, actorToken, fileID, userID string) ([]byte, error) {
	var resp struct {
		Data []byte `json:"data"`
	}
	err := c.CallRPC(ctx, "GetFile", actorToken, map[string]string{
		"file_id": fileID,
		"user_id": userID,
	}, &resp)
	return resp.Data, err
}

func (c *GatewayClient) GetPostThread(ctx context.Context, actorToken, postID string) ([]*Post, error) {
	var resp struct {
		Posts []*Post `json:"posts"`
	}
	err := c.CallRPC(ctx, "GetPostThread", actorToken, map[string]string{"post_id": postID}, &resp)
	return resp.Posts, err
}

func (c *GatewayClient) GetPostsForChannel(ctx context.Context, actorToken, channelID string, page, perPage int) ([]*Post, error) {
	var resp struct {
		Posts []*Post `json:"posts"`
	}
	err := c.CallRPC(ctx, "GetPostsForChannel", actorToken, map[string]any{
		"channel_id": channelID,
		"page":       page,
		"per_page":   perPage,
	}, &resp)
	return resp.Posts, err
}

func (c *GatewayClient) UploadFile(ctx context.Context, actorToken, channelID, filename string, data []byte) (*FileInfo, error) {
	var resp FileInfo
	err := c.CallRPC(ctx, "UploadFile", actorToken, map[string]any{
		"channel_id": channelID,
		"filename":   filename,
		"data":       data,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetReactions(ctx context.Context, actorToken, postID string) ([]*Reaction, error) {
	var resp struct {
		Reactions []*Reaction `json:"reactions"`
	}
	err := c.CallRPC(ctx, "GetReactions", actorToken, map[string]string{"post_id": postID}, &resp)
	return resp.Reactions, err
}

func (c *GatewayClient) AddReaction(ctx context.Context, actorToken string, reaction *Reaction) (*Reaction, error) {
	var resp Reaction
	err := c.CallRPC(ctx, "AddReaction", actorToken, reaction, &resp)
	return &resp, err
}

func (c *GatewayClient) RegisterCommand(ctx context.Context, cmd *CommandRegistration) error {
	return c.CallRPC(ctx, "RegisterCommand", "", cmd, nil)
}

func (c *GatewayClient) UnregisterCommand(ctx context.Context, teamID, trigger string) error {
	return c.CallRPC(ctx, "UnregisterCommand", "", map[string]string{
		"team_id": teamID,
		"trigger": trigger,
	}, nil)
}

func (c *GatewayClient) SavePluginConfig(ctx context.Context, config map[string]any) error {
	return c.CallRPC(ctx, "SavePluginConfig", "", map[string]any{"config": config}, nil)
}

func (c *GatewayClient) GetLicense(ctx context.Context) (*License, error) {
	var resp License
	err := c.CallRPC(ctx, "GetLicense", "", map[string]any{}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetServerVersion(ctx context.Context) (string, error) {
	var resp struct {
		Version string `json:"version"`
	}
	err := c.CallRPC(ctx, "GetServerVersion", "", map[string]any{}, &resp)
	return resp.Version, err
}

func (c *GatewayClient) GetUserByUsername(ctx context.Context, actorToken, username string) (*User, error) {
	var resp User
	err := c.CallRPC(ctx, "GetUserByUsername", actorToken, map[string]string{"username": username}, &resp)
	return &resp, err
}

func (c *GatewayClient) UpdateUser(ctx context.Context, actorToken string, user *User) (*User, error) {
	var resp User
	err := c.CallRPC(ctx, "UpdateUser", actorToken, map[string]any{"user": user}, &resp)
	return &resp, err
}

func (c *GatewayClient) OpenInteractiveDialog(ctx context.Context, actorToken string, dialogJSON json.RawMessage) error {
	return c.CallRPC(ctx, "OpenInteractiveDialog", actorToken, map[string]any{"dialog_json": dialogJSON}, nil)
}

func (c *GatewayClient) LogAuditRec(ctx context.Context, recordJSON json.RawMessage) error {
	return c.CallRPC(ctx, "LogAuditRec", "", map[string]any{"record_json": recordJSON}, nil)
}

func (c *GatewayClient) RegisterChannelGuard(ctx context.Context, channelIDs []string) error {
	return c.CallRPC(ctx, "RegisterChannelGuard", "", map[string]any{"channel_ids": channelIDs}, nil)
}

func (c *GatewayClient) UnregisterChannelGuard(ctx context.Context, channelIDs []string) error {
	return c.CallRPC(ctx, "UnregisterChannelGuard", "", map[string]any{"channel_ids": channelIDs}, nil)
}

func (c *GatewayClient) HasPermissionToFileAction(ctx context.Context, actorToken, sessionID, fileID, action string) (bool, error) {
	var resp struct {
		Allowed bool `json:"allowed"`
	}
	err := c.CallRPC(ctx, "HasPermissionToFileAction", actorToken, map[string]string{
		"session_id": sessionID,
		"file_id":    fileID,
		"action":     action,
	}, &resp)
	return resp.Allowed, err
}

func (c *GatewayClient) HasPermissionToChannelAction(ctx context.Context, actorToken, sessionID, channelID, action string) (bool, error) {
	var resp struct {
		Allowed bool `json:"allowed"`
	}
	err := c.CallRPC(ctx, "HasPermissionToChannelAction", actorToken, map[string]string{
		"session_id": sessionID,
		"channel_id": channelID,
		"action":     action,
	}, &resp)
	return resp.Allowed, err
}

func (c *GatewayClient) BroadcastReplicaEvent(ctx context.Context, topic string, payload []byte) error {
	return c.CallRPC(ctx, "BroadcastReplicaEvent", "", map[string]any{
		"topic":   topic,
		"payload": payload,
	}, nil)
}

type FilesWritePrefixResponse struct {
	Path         string `json:"path"`
	BytesWritten int64  `json:"bytes_written"`
}

func (c *GatewayClient) FilesWritePrefix(ctx context.Context, relPath string, data []byte) (*FilesWritePrefixResponse, error) {
	var resp FilesWritePrefixResponse
	err := c.CallRPC(ctx, "FilesWritePrefix", "", map[string]any{
		"path": relPath,
		"data": data,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) FilesReadContent(ctx context.Context, fileID string) ([]byte, error) {
	var resp struct {
		Data []byte `json:"data"`
	}
	err := c.CallRPC(ctx, "FilesReadContent", "", map[string]string{
		"file_id": fileID,
	}, &resp)
	return resp.Data, err
}

type KVCompareAndSetRequest struct {
	Key           string `json:"key"`
	HasOldValue   bool   `json:"has_old_value,omitempty"`
	OldValue      []byte `json:"old_value,omitempty"`
	DeleteOnMatch bool   `json:"delete_on_match,omitempty"`
	NewValue      []byte `json:"new_value,omitempty"`
	TTLSeconds    int64  `json:"ttl_seconds,omitempty"`
}

func (c *GatewayClient) KVGet(ctx context.Context, key string) ([]byte, bool, error) {
	var resp struct {
		Found bool   `json:"found"`
		Value []byte `json:"value"`
	}
	err := c.CallRPC(ctx, "KVGet", "", map[string]string{"key": key}, &resp)
	return resp.Value, resp.Found, err
}

func (c *GatewayClient) KVSet(ctx context.Context, key string, val []byte, ttlSeconds int64) error {
	return c.CallRPC(ctx, "KVSet", "", map[string]any{
		"key":         key,
		"value":       val,
		"ttl_seconds": ttlSeconds,
	}, nil)
}

func (c *GatewayClient) KVCompareAndSet(ctx context.Context, req *KVCompareAndSetRequest) (bool, error) {
	var resp struct {
		Swapped bool `json:"swapped"`
	}
	err := c.CallRPC(ctx, "KVCompareAndSet", "", req, &resp)
	return resp.Swapped, err
}

func (c *GatewayClient) KVDelete(ctx context.Context, key string) error {
	return c.CallRPC(ctx, "KVDelete", "", map[string]string{"key": key}, nil)
}

func (c *GatewayClient) KVList(ctx context.Context, prefix string, page, perPage int) ([]string, error) {
	var resp struct {
		Keys []string `json:"keys"`
	}
	err := c.CallRPC(ctx, "KVList", "", map[string]any{
		"prefix":   prefix,
		"page":     page,
		"per_page": perPage,
	}, &resp)
	return resp.Keys, err
}

func (c *GatewayClient) LeaseAcquire(ctx context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	var resp struct {
		Acquired      bool   `json:"acquired"`
		CurrentHolder string `json:"current_holder"`
	}
	err := c.CallRPC(ctx, "LeaseAcquire", "", map[string]any{
		"key":         key,
		"holder_id":   holderID,
		"ttl_seconds": ttlSeconds,
	}, &resp)
	return resp.Acquired, resp.CurrentHolder, err
}

func (c *GatewayClient) LeaseRenew(ctx context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	var resp struct {
		Acquired      bool   `json:"acquired"`
		CurrentHolder string `json:"current_holder"`
	}
	err := c.CallRPC(ctx, "LeaseRenew", "", map[string]any{
		"key":         key,
		"holder_id":   holderID,
		"ttl_seconds": ttlSeconds,
	}, &resp)
	return resp.Acquired, resp.CurrentHolder, err
}

func (c *GatewayClient) LeaseRelease(ctx context.Context, key, holderID string) error {
	return c.CallRPC(ctx, "LeaseRelease", "", map[string]string{
		"key":       key,
		"holder_id": holderID,
	}, nil)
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

func (c *GatewayClient) RegisterReplica(ctx context.Context, req *RegisterReplicaRequest) (*RegisterReplicaResponse, error) {
	var resp RegisterReplicaResponse
	err := c.CallRPC(ctx, "RegisterReplica", "", req, &resp)
	return &resp, err
}

type UpdateHookFilterRequest struct {
	HookName         string   `json:"hook_name"`
	ExpectedRevision int64    `json:"expected_revision"`
	ChannelIDs       []string `json:"channel_ids,omitempty"`
	FailPolicy       string   `json:"fail_policy,omitempty"`
}

func (c *GatewayClient) UpdateHookFilter(ctx context.Context, req *UpdateHookFilterRequest) (int64, error) {
	var resp struct {
		NewRevision int64 `json:"new_revision"`
	}
	err := c.CallRPC(ctx, "UpdateHookFilter", "", req, &resp)
	return resp.NewRevision, err
}

func (c *GatewayClient) CacheGet(ctx context.Context, key string) ([]byte, bool, error) {
	var resp struct {
		Found bool   `json:"found"`
		Value []byte `json:"value"`
	}
	err := c.CallRPC(ctx, "CacheGet", "", map[string]string{"key": key}, &resp)
	return resp.Value, resp.Found, err
}

func (c *GatewayClient) CacheSet(ctx context.Context, key string, val []byte, ttlSeconds int64) error {
	return c.CallRPC(ctx, "CacheSet", "", map[string]any{
		"key":         key,
		"value":       val,
		"ttl_seconds": ttlSeconds,
	}, nil)
}

func (c *GatewayClient) CacheDelete(ctx context.Context, key string) error {
	return c.CallRPC(ctx, "CacheDelete", "", map[string]string{"key": key}, nil)
}

func (c *GatewayClient) CacheIncrWithTTL(ctx context.Context, key string, delta, ttlSeconds int64) (int64, error) {
	var resp struct {
		Value int64 `json:"value"`
	}
	err := c.CallRPC(ctx, "CacheIncrWithTTL", "", map[string]any{
		"key":         key,
		"delta":       delta,
		"ttl_seconds": ttlSeconds,
	}, &resp)
	return resp.Value, err
}

func (c *GatewayClient) ClusterListNodes(ctx context.Context) ([]string, error) {
	var resp struct {
		NodeIDs []string `json:"node_ids"`
	}
	err := c.CallRPC(ctx, "ClusterListNodes", "", map[string]any{}, &resp)
	return resp.NodeIDs, err
}

func (c *GatewayClient) ChannelsGetAdmins(ctx context.Context, actorToken, channelID string, limit int32) ([]string, error) {
	var resp struct {
		UserIDs []string `json:"user_ids"`
	}
	err := c.CallRPC(ctx, "ChannelsGetAdmins", actorToken, map[string]any{
		"channel_id": channelID,
		"limit":      limit,
	}, &resp)
	return resp.UserIDs, err
}

type SchemeRoles struct {
	ChannelUserRole  string `json:"channel_user_role"`
	ChannelAdminRole string `json:"channel_admin_role"`
	ChannelGuestRole string `json:"channel_guest_role"`
}

func (c *GatewayClient) ChannelsGetSchemeRoles(ctx context.Context, actorToken, channelID, teamID string) (*SchemeRoles, error) {
	var resp SchemeRoles
	err := c.CallRPC(ctx, "ChannelsGetSchemeRoles", actorToken, map[string]string{
		"channel_id": channelID,
		"team_id":    teamID,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) PostsQueryByProp(ctx context.Context, actorToken, channelID, key, value string) ([]*Post, error) {
	var resp struct {
		Posts []*Post `json:"posts"`
	}
	err := c.CallRPC(ctx, "PostsQueryByProp", actorToken, map[string]string{
		"channel_id": channelID,
		"key":        key,
		"value":      value,
	}, &resp)
	return resp.Posts, err
}

func (c *GatewayClient) FilesAttachToPost(ctx context.Context, actorToken, fileID, channelID, postID string) error {
	return c.CallRPC(ctx, "FilesAttachToPost", actorToken, map[string]string{
		"file_id":    fileID,
		"channel_id": channelID,
		"post_id":    postID,
	}, nil)
}

func (c *GatewayClient) RecordPostDeliveryToPlugins(ctx context.Context, postID string, pluginIDs []string) error {
	return c.CallRPC(ctx, "RecordPostDeliveryToPlugins", "", map[string]any{
		"post_id":    postID,
		"plugin_ids": pluginIDs,
	}, nil)
}
