// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"context"
	"encoding/json"
	"net/url"
)

const (
	PluginV2ApprovalStateApproved    = "approved"
	PluginV2ApprovalStatePending     = "pending"
	PluginV2ApprovalStateRevoked     = "revoked"
	PluginV2ApprovalStateExpired     = "expired"
	PluginV2ApprovalStateAutoAllowed = "auto_allowed"
)

// PluginV2ApprovalStatus summarizes a Plugin v2's risk tier, permissions hash,
// warning posture, and current consent approval state for System Console admins.
type PluginV2ApprovalStatus struct {
	PluginID               string   `json:"plugin_id"`
	Name                   string   `json:"name,omitempty"`
	Version                string   `json:"version,omitempty"`
	Installed              bool     `json:"installed"`
	Active                 bool     `json:"active"`
	RiskTier               string   `json:"risk_tier"`
	PermissionsSHA256      string   `json:"permissions_sha256"`
	DatabaseAccess         string   `json:"database_access,omitempty"`
	FullConfig             bool     `json:"full_config,omitempty"` // it gets the whole configuration with all secrets
	IsolationLevel         string   `json:"isolation_level,omitempty"`
	Scopes                 []string `json:"scopes"`
	Privileged             bool     `json:"privileged"`
	PrivilegedWarning      string   `json:"privileged_warning,omitempty"`
	ApprovalState          string   `json:"approval_state"`
	Allowed                bool     `json:"allowed"`
	RequiresReapproval     bool     `json:"requires_reapproval"`
	Reason                 string   `json:"reason,omitempty"`
	ApprovedBy             string   `json:"approved_by,omitempty"`
	ApprovedAt             int64    `json:"approved_at,omitempty"`
	ExpiresAt              int64    `json:"expires_at,omitempty"`
	Revoked                bool     `json:"revoked"`
	PrivilegedAcknowledged bool     `json:"privileged_acknowledged"`

	// HookFailPolicies says, for each of OnSAMLLogin and ConfigurationWillBeSaved that the plugin
	// has, whether logins or settings changes are blocked when the plugin does not answer.
	HookFailPolicies map[string]string `json:"hook_fail_policies,omitempty"`
}

// PluginV2ApproveRequest is the request payload for POST /api/v4/plugins/{plugin_id}/approvals.
type PluginV2ApproveRequest struct {
	PermissionsSHA256      string `json:"permissions_sha256,omitempty"`
	PrivilegedAcknowledged bool   `json:"privileged_acknowledged"`
	ExpiresAt              int64  `json:"expires_at,omitempty"`
}

// GetPluginV2Approvals returns consent approval status for all Plugin v2 plugins and persisted approvals.
func (c *Client4) GetPluginV2Approvals(ctx context.Context) ([]*PluginV2ApprovalStatus, *Response, error) {
	r, err := c.doAPIGet(ctx, c.pluginsRoute().Join("v2", "approvals"), "")
	if err != nil {
		return nil, BuildResponse(r), err
	}
	defer closeBody(r)
	return DecodeJSONFromResponse[[]*PluginV2ApprovalStatus](r)
}

// ApprovePluginV2Permissions records an admin consent approval for a Plugin v2 plugin.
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

// RevokePluginV2Permissions revokes persisted consent approval(s) for a Plugin v2 plugin.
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
