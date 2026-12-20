// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import "encoding/json"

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
