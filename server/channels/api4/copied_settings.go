// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// The MFA and Session Lengths settings copied into the built-in policies.
// Reading their status follows the pages that show them; importing them from
// config and writing them back to config change config's role for them, which
// is a system admin's.

func (api *API) InitCopiedSettings() {
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings", api.APISessionRequired(getCopiedSettings)).Methods(http.MethodGet)
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings/import", api.APISessionRequired(importCopiedSettings)).Methods(http.MethodPost)
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings/write_back", api.APISessionRequired(writeBackCopiedSettings)).Methods(http.MethodPost)
}

func (api *API) InitCopiedSettingsLocal() {
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings", api.APILocal(getCopiedSettings)).Methods(http.MethodGet)
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings/import", api.APILocal(importCopiedSettings)).Methods(http.MethodPost)
	api.BaseRoutes.APIRoot.Handle("/config/copied_settings/write_back", api.APILocal(writeBackCopiedSettings)).Methods(http.MethodPost)
}

var copiedSettingsReadPermissions = []*model.Permission{
	model.PermissionSysconsoleReadAuthenticationMfa,
	model.PermissionSysconsoleReadAuthenticationPolicies,
	model.PermissionSysconsoleReadEnvironmentSessionLengths,
	model.PermissionSysconsoleReadAuthenticationSessionPolicies,
}

func getCopiedSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(), copiedSettingsReadPermissions) {
		c.SetPermissionError(copiedSettingsReadPermissions...)
		return
	}
	status, err := c.App.GetCopiedSettingsStatus()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	writeCopiedSettingsStatus(c, w, status)
}

func importCopiedSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	var body model.CopiedSettingsImport
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		c.SetInvalidParamWithErr("keys", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventImportCopiedSettings, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "keys", body.Keys)

	if !c.App.SessionHasPermissionToAndNotRestrictedAdmin(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}
	status, err := c.App.ImportCopiedSettings(body.Keys)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	writeCopiedSettingsStatus(c, w, status)
}

func writeBackCopiedSettings(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventWriteBackCopiedSettings, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !c.App.SessionHasPermissionToAndNotRestrictedAdmin(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}
	status, err := c.App.WriteBackCopiedSettings()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	writeCopiedSettingsStatus(c, w, status)
}

func writeCopiedSettingsStatus(c *Context, w http.ResponseWriter, status *model.CopiedSettingsStatus) {
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(status); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
