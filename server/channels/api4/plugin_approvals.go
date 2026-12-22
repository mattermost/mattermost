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
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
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

	statuses, err := c.App.ListPluginV2Approvals(r.Context())
	if err != nil {
		c.Err = model.AsAppError(err)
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	actor, appErr := pluginV2ApprovalActor(c)
	if appErr != nil {
		c.Err = appErr
		return
	}

	model.AddEventParameterToAuditRec(auditRec, "permissions_sha256", req.PermissionsSHA256)
	status, event, err := c.App.ApprovePluginV2PermissionsFromAPI(r.Context(), c.Params.PluginId, actor, &req)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	model.AddEventParameterToAuditRec(auditRec, "already_approved", event == nil)
	if event != nil {
		model.AddEventParameterAuditableToAuditRec(auditRec, "approval_event", event)
	}
	auditRec.Success()

	if err := json.NewEncoder(w).Encode(status); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// pluginV2ApprovalActor returns who is approving or revoking. A local mode session has no user.
func pluginV2ApprovalActor(c *Context) (contract.ApprovalActor, *model.AppError) {
	session := c.AppContext.Session()
	if session.UserId == "" && session.IsUnrestricted() {
		return contract.ApprovalActor{Source: contract.ApprovalSourceLocal}, nil
	}
	user, appErr := c.App.GetUser(c.AppContext, session.UserId)
	if appErr != nil {
		return contract.ApprovalActor{}, appErr
	}
	return contract.ApprovalActor{ID: user.Id, Username: user.Username, Source: contract.ApprovalSourceAdmin}, nil
}

func getPluginV2ApprovalHistory(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePluginId()
	if c.Err != nil {
		return
	}

	if !*c.App.Config().PluginSettings.Enable {
		c.Err = model.NewAppError("getPluginV2ApprovalHistory", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
		return
	}

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionSysconsoleReadPlugins) {
		c.SetPermissionError(model.PermissionSysconsoleReadPlugins)
		return
	}

	events, err := c.App.GetPluginV2ApprovalHistory(r.Context(), c.Params.PluginId, r.URL.Query().Get("before"), c.Params.PerPage)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(events); err != nil {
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

	actor, appErr := pluginV2ApprovalActor(c)
	if appErr != nil {
		c.Err = appErr
		return
	}

	events, err := c.App.Srv().RevokePluginV2Permissions(r.Context(), c.Params.PluginId, sha, actor)
	if err != nil {
		c.Err = model.NewAppError("revokePluginV2Permissions", "app.plugin.approvals.revoke.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		return
	}
	model.AddEventParameterAuditableArrayToAuditRec(auditRec, "approval_events", events)

	auditRec.Success()
	ReturnStatusOK(w)
}
