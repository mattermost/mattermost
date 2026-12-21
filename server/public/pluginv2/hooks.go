// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import "encoding/json"

// Hook method names matching PluginHooksService in proto/v2/plugin_v2.proto.
const (
	HookMessageWillBePosted           = "MessageWillBePosted"
	HookMessageWillBeUpdated          = "MessageWillBeUpdated"
	HookMessageHasBeenPosted          = "MessageHasBeenPosted"
	HookMessageHasBeenUpdated         = "MessageHasBeenUpdated"
	HookValidateMessage               = "ValidateMessage"
	HookExecuteCommand                = "ExecuteCommand"
	HookEntityLookup                  = "EntityLookup"
	HookDeliverEvent                  = "DeliverEvent"
	HookReceiveReplicaEvent           = "ReceiveReplicaEvent"
	HookOnConfigurationChange         = "OnConfigurationChange"
	HookOnInstall                     = "OnInstall"
	HookOnDeactivate                  = "OnDeactivate"
	HookChannelWillBeArchived         = "ChannelWillBeArchived"
	HookChannelWillBeRestored         = "ChannelWillBeRestored"
	HookPropertyValuesHaveBeenUpdated = "PropertyValuesHaveBeenUpdated"
	HookGenerateSupportData           = "GenerateSupportData"
)

// Typed hook wire DTOs matching PluginHooksService in proto/v2/plugin_v2.proto.

type PostSnapshot struct {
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
}

type MessageHookRequest struct {
	PostID     string            `json:"post_id,omitempty"`
	ChannelID  string            `json:"channel_id,omitempty"`
	TeamID     string            `json:"team_id,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	Message    string            `json:"message,omitempty"`
	Type       string            `json:"type,omitempty"`
	RootID     string            `json:"root_id,omitempty"`
	FileIDs    []string          `json:"file_ids,omitempty"`
	Props      map[string]string `json:"props,omitempty"`
	PropsJSON  json.RawMessage   `json:"props_json,omitempty"`
	OldPost    *PostSnapshot     `json:"old_post,omitempty"`
	SessionID  string            `json:"session_id,omitempty"`
	ActorToken string            `json:"actor_token,omitempty"`
}

type MessageHookResponse struct {
	ModifiedMessage   string            `json:"modified_message,omitempty"`
	RejectReason      string            `json:"reject_reason,omitempty"`
	ModifiedProps     map[string]string `json:"modified_props,omitempty"`
	ModifiedFileIDs   []string          `json:"modified_file_ids,omitempty"`
	ModifiedPropsJSON json.RawMessage   `json:"modified_props_json,omitempty"`
}

type ValidationResponse struct {
	Allow        bool   `json:"allow"`
	RejectReason string `json:"reject_reason,omitempty"`
}

type ExecuteCommandRequest struct {
	TeamID     string `json:"team_id,omitempty"`
	ChannelID  string `json:"channel_id,omitempty"`
	UserID     string `json:"user_id,omitempty"`
	Command    string `json:"command"`
	ActorToken string `json:"actor_token,omitempty"`
	RootID     string `json:"root_id,omitempty"`
	ParentID   string `json:"parent_id,omitempty"`
	SiteURL    string `json:"site_url,omitempty"`
	TriggerID  string `json:"trigger_id,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
	SourceIP   string `json:"source_ip,omitempty"`
	UserAgent  string `json:"user_agent,omitempty"`
}

type ExecuteCommandResponse struct {
	ResponseType string         `json:"response_type,omitempty"`
	Text         string         `json:"text,omitempty"`
	Username     string         `json:"username,omitempty"`
	IconURL      string         `json:"icon_url,omitempty"`
	Type         string         `json:"type,omitempty"`
	Props        map[string]any `json:"props,omitempty"`
	GotoLocation string         `json:"goto_location,omitempty"`
}

type EntityLookupRequest struct {
	EntityRef  string `json:"entity_ref"` // the value to describe
	UserID     string `json:"user_id,omitempty"`
	ActorToken string `json:"actor_token,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Type       string `json:"type,omitempty"`
	// PostID is the post the value was read from. If it is empty, Mattermost has not checked what
	// the user may read and the plugin decides.
	PostID     string `json:"post_id,omitempty"`
	CreateAtMS int64  `json:"create_at_ms,omitempty"`
}

type EntityLookupResponse struct {
	Found    bool   `json:"found"`
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	URL      string `json:"url,omitempty"`
}

type DeliverEventRequest struct {
	EventID     string          `json:"event_id"`
	EventType   string          `json:"event_type"`
	OrderingKey string          `json:"ordering_key,omitempty"`
	PayloadJSON json.RawMessage `json:"payload_json,omitempty"`
	CreatedAtMS int64           `json:"created_at_ms,omitempty"`
}

type DeliverEventResponse struct {
	Ack          bool   `json:"ack"`
	ErrorMessage string `json:"error_message,omitempty"`
}

type ReplicaEvent struct {
	Topic   string `json:"topic"`
	Payload []byte `json:"payload,omitempty"`
}

type ConfigurationChangeRequest struct {
	PluginID   string          `json:"plugin_id,omitempty"`
	ConfigJSON json.RawMessage `json:"config_json,omitempty"`
}

type LifecycleRequest struct {
	PluginID string `json:"plugin_id,omitempty"`
	Version  string `json:"version,omitempty"`
	UserID   string `json:"user_id,omitempty"` // who installed the plugin, only for OnInstall
}

type LifecycleResponse struct {
	ErrorMessage string `json:"error_message,omitempty"`
}

type ChannelHookRequest struct {
	ChannelID  string `json:"channel_id"`
	TeamID     string `json:"team_id,omitempty"`
	UserID     string `json:"user_id,omitempty"`
	ActorToken string `json:"actor_token,omitempty"`
}

type ChannelHookResponse struct {
	RejectReason string `json:"reject_reason,omitempty"`
}

type PropertyValuesUpdatedRequest struct {
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	GroupID    string          `json:"group_id"`
	FieldIDs   []string        `json:"field_ids,omitempty"`
	ValuesJSON json.RawMessage `json:"values_json,omitempty"`
}

type SupportDataResponse struct {
	Filename string `json:"filename"`
	Content  []byte `json:"content"`
}

const HookFileWillBeUploaded = "FileWillBeUploaded"

type FileUploadRequest struct {
	FileID    string `json:"file_id,omitempty"`
	ChannelID string `json:"channel_id,omitempty"`
	Data      []byte `json:"data,omitempty"`
}

type FileUploadResponse struct {
	FileID       string `json:"file_id,omitempty"`
	ChannelID    string `json:"channel_id,omitempty"`
	Data         []byte `json:"data,omitempty"`
	RejectReason string `json:"reject_reason,omitempty"`
}
