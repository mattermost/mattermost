// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func getPluginV2Approvals(c *Context, w http.ResponseWriter, r *http.Request) {
	if !*c.App.Config().PluginSettings.Enable {
		c.Err = model.NewAppError("getPluginV2Approvals", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadPlugins) {
		c.SetPermissionError(model.PermissionSysconsoleReadPlugins)
		return
	}

	statuses, appErr := c.App.ListPluginV2Approvals(r.Context())
	if appErr != nil {
		c.Err = appErr
		return
	}

	if err := json.NewEncoder(w).Encode(statuses); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func approvePluginV2Permissions(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePluginId()
	if c.Err != nil {
		return
	}

	if !*c.App.Config().PluginSettings.Enable {
		c.Err = model.NewAppError("approvePluginV2Permissions", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventApprovePluginV2Permissions, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleWritePlugins) {
		c.SetPermissionError(model.PermissionSysconsoleWritePlugins)
		return
	}

	var req model.PluginV2ApproveRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			c.SetInvalidParamWithErr("body", err)
			return
		}
	}

	approvedBy := c.AppContext.Session().UserId
	if approvedBy == "" && c.AppContext.Session().IsUnrestricted() {
		approvedBy = "local"
	}

	status, appErr := c.App.ApprovePluginV2PermissionsFromAPI(r.Context(), c.Params.PluginId, approvedBy, &req)
	if appErr != nil {
		c.Err = appErr
		return
	}

	model.AddEventParameterToAuditRec(auditRec, "permissions_sha256", status.PermissionsSHA256)
	model.AddEventParameterToAuditRec(auditRec, "risk_tier", status.RiskTier)
	auditRec.Success()

	if err := json.NewEncoder(w).Encode(status); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func revokePluginV2Permissions(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePluginId()
	if c.Err != nil {
		return
	}

	if !*c.App.Config().PluginSettings.Enable {
		c.Err = model.NewAppError("revokePluginV2Permissions", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventRevokePluginV2Permissions, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", c.Params.PluginId)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleWritePlugins) {
		c.SetPermissionError(model.PermissionSysconsoleWritePlugins)
		return
	}

	sha := strings.TrimSpace(r.URL.Query().Get("permissions_sha256"))
	if sha != "" {
		model.AddEventParameterToAuditRec(auditRec, "permissions_sha256", sha)
	}

	if err := c.App.RevokePluginV2Permissions(c.Params.PluginId, sha); err != nil {
		c.Err = model.NewAppError("revokePluginV2Permissions", "app.plugin.approvals.revoke.app_error", nil, err.Error(), http.StatusInternalServerError)
		return
	}

	auditRec.Success()
	ReturnStatusOK(w)
}
