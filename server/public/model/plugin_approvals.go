// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
)

const (
	PluginV2ApprovalStateApproved = "approved"
	PluginV2ApprovalStatePending  = "pending"
	PluginV2ApprovalStateRevoked  = "revoked"
	PluginV2ApprovalStateExpired  = "expired"

	PluginV2PermissionAdded     = "added"
	PluginV2PermissionRemoved   = "removed"
	PluginV2PermissionChanged   = "changed"
	PluginV2PermissionUnchanged = "unchanged"

	PluginV2BlockedPrivilegedDisabled = "privileged_disabled"

	// Keys in AppError.Props when a plugin needs approval before it can be enabled or upgraded.
	PluginConsentPropPluginID      = "consent_plugin_id"
	PluginConsentPropPluginName    = "consent_plugin_name"
	PluginConsentPropPluginVersion = "consent_plugin_version"
)

// PluginV2Permission is one thing a plugin can do, with the author's reason for it.
type PluginV2Permission struct {
	// Key is an API scope, "database_access", "legacy_full", "egress_hosts",
	// "core_metrics", "fail_closed" or "hook:<HookName>".
	Key  string `json:"key"`
	Tier string `json:"tier"`
	// Values holds folders, slash commands or the database access level.
	Values        []string `json:"values,omitempty"`
	Justification string   `json:"justification,omitempty"`
	// ApprovedJustification is the text an admin approved, when the author has changed it since.
	ApprovedJustification string `json:"approved_justification,omitempty"`

	// Change is set when the version is compared to another one.
	Change        string   `json:"change,omitempty"`
	AddedValues   []string `json:"added_values,omitempty"`
	RemovedValues []string `json:"removed_values,omitempty"`
}

// PluginV2ApprovalStatus is one version of a plugin with its permissions and approval state.
type PluginV2ApprovalStatus struct {
	PluginID          string                `json:"plugin_id"`
	Name              string                `json:"name"`
	Version           string                `json:"version"`
	Installed         bool                  `json:"installed"`
	Enabled           bool                  `json:"enabled"`
	Active            bool                  `json:"active"`
	RiskTier          string                `json:"risk_tier"`
	PermissionsSHA256 string                `json:"permissions_sha256"`
	IsolationLevel    string                `json:"isolation_level,omitempty"`
	QPSLimit          int                   `json:"qps_limit,omitempty"`
	Permissions       []*PluginV2Permission `json:"permissions"`
	ComparedToVersion string                `json:"compared_to_version,omitempty"`

	State       string `json:"state"`
	StateSource string `json:"state_source,omitempty"`
	Allowed     bool   `json:"allowed"`
	// BlockedReason says why an admin can't approve this version now.
	BlockedReason string `json:"blocked_reason,omitempty"`

	ApprovedVersion    string `json:"approved_version,omitempty"`
	ApprovedBy         string `json:"approved_by,omitempty"`
	ApprovedByUsername string `json:"approved_by_username,omitempty"`
	ApprovedAt         int64  `json:"approved_at,omitempty"`
	ExpiresAt          int64  `json:"expires_at,omitempty"`
	RevokedBy          string `json:"revoked_by,omitempty"`
	RevokedByUsername  string `json:"revoked_by_username,omitempty"`
	RevokedSource      string `json:"revoked_source,omitempty"`
	RevokedAt          int64  `json:"revoked_at,omitempty"`

	// ReviewDigest identifies what an admin reviewed. An approval must send it back.
	ReviewDigest string `json:"review_digest"`
	HistoryCount int    `json:"history_count"`
}

// PluginV2ApproveRequest is the request payload for POST /api/v4/plugins/{plugin_id}/approvals.
type PluginV2ApproveRequest struct {
	PermissionsSHA256 string `json:"permissions_sha256"`
	ReviewDigest      string `json:"review_digest"`
	// ConfirmPluginID is required for the Privileged risk tier. It must equal the plugin ID.
	ConfirmPluginID string `json:"confirm_plugin_id,omitempty"`
	ExpiresAt       int64  `json:"expires_at,omitempty"`
}

// PluginV2ApprovalEvent is one entry in a plugin's approval history.
type PluginV2ApprovalEvent struct {
	ID                string                `json:"id"`
	PluginID          string                `json:"plugin_id"`
	Name              string                `json:"name"`
	Version           string                `json:"version"`
	PermissionsSHA256 string                `json:"permissions_sha256"`
	Event             string                `json:"event"`
	Source            string                `json:"source,omitempty"`
	SignOff           string                `json:"sign_off,omitempty"`
	ActorID           string                `json:"actor_id,omitempty"`
	ActorUsername     string                `json:"actor_username,omitempty"`
	CreatedAt         int64                 `json:"created_at"`
	ExpiresAt         int64                 `json:"expires_at,omitempty"`
	RiskTier          string                `json:"risk_tier"`
	Permissions       []*PluginV2Permission `json:"permissions"`
}

// Auditable leaves out the justifications, which are free text from the plugin author.
func (e *PluginV2ApprovalEvent) Auditable() map[string]any {
	permissions := make([]map[string]any, 0, len(e.Permissions))
	for _, p := range e.Permissions {
		permissions = append(permissions, map[string]any{"key": p.Key, "tier": p.Tier, "values": p.Values})
	}
	return map[string]any{
		"id":                 e.ID,
		"event":              e.Event,
		"version":            e.Version,
		"permissions_sha256": e.PermissionsSHA256,
		"risk_tier":          e.RiskTier,
		"source":             e.Source,
		"sign_off":           e.SignOff,
		"permissions":        permissions,
	}
}

// GetPluginV2Approvals returns the versions of each v2 plugin that are installed, approved or waiting for approval.
func (c *Client4) GetPluginV2Approvals(ctx context.Context) ([]*PluginV2ApprovalStatus, *Response, error) {
	r, err := c.doAPIGet(ctx, c.pluginsRoute().Join("v2", "approvals"), "")
	if err != nil {
		return nil, BuildResponse(r), err
	}
	defer closeBody(r)
	return DecodeJSONFromResponse[[]*PluginV2ApprovalStatus](r)
}

// GetPluginV2ApprovalHistory returns a plugin's approval history, newest first. Pass the ID of
// the last entry as before to get the next page.
func (c *Client4) GetPluginV2ApprovalHistory(ctx context.Context, pluginID, before string, perPage int) ([]*PluginV2ApprovalEvent, *Response, error) {
	q := url.Values{}
	q.Set("per_page", strconv.Itoa(perPage))
	if before != "" {
		q.Set("before", before)
	}
	r, err := c.doAPIGetWithQuery(ctx, c.pluginRoute(pluginID).Join("approvals", "history"), q, "")
	if err != nil {
		return nil, BuildResponse(r), err
	}
	defer closeBody(r)
	return DecodeJSONFromResponse[[]*PluginV2ApprovalEvent](r)
}

// ApprovePluginV2Permissions approves the permissions of one plugin version.
func (c *Client4) ApprovePluginV2Permissions(ctx context.Context, pluginID string, req *PluginV2ApproveRequest) (*PluginV2ApprovalStatus, *Response, error) {
	if req == nil {
		req = &PluginV2ApproveRequest{}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	r, err := c.doAPIPost(ctx, c.pluginRoute(pluginID).Join("approvals"), string(body))
	if err != nil {
		return nil, BuildResponse(r), err
	}
	defer closeBody(r)
	return DecodeJSONFromResponse[*PluginV2ApprovalStatus](r)
}

// RevokePluginV2Permissions revokes the approval of one plugin version.
// When permissionsSHA256 is empty, all approvals for pluginID are revoked.
func (c *Client4) RevokePluginV2Permissions(ctx context.Context, pluginID, permissionsSHA256 string) (*Response, error) {
	route := c.pluginRoute(pluginID).Join("approvals")
	if permissionsSHA256 != "" {
		q := url.Values{}
		q.Set("permissions_sha256", permissionsSHA256)
		r, err := c.doAPIDeleteWithQuery(ctx, route, q)
		if err != nil {
			return BuildResponse(r), err
		}
		defer closeBody(r)
		return BuildResponse(r), nil
	}
	r, err := c.doAPIDelete(ctx, route)
	if err != nil {
		return BuildResponse(r), err
	}
	defer closeBody(r)
	return BuildResponse(r), nil
}
