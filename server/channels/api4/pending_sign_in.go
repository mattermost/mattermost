// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func pendingSignInToken(r *http.Request) string {
	cookie, err := r.Cookie(model.PendingSignInCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func getPendingSignIn(c *Context, w http.ResponseWriter, r *http.Request) {
	status, err := c.App.GetPendingSignInStatus(pendingSignInToken(r))
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if err = json.NewEncoder(w).Encode(status); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func generatePendingSignInMfaSecret(c *Context, w http.ResponseWriter, r *http.Request) {
	var body model.PendingSignInCompletion
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventGeneratePendingSignInMfaSecret, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	secret, err := c.App.GeneratePendingSignInMfaSecret(c.AppContext, pendingSignInToken(r), body.ClientToken)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()

	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	if err = json.NewEncoder(w).Encode(secret); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func completePendingSignIn(c *Context, w http.ResponseWriter, r *http.Request) {
	var completion model.PendingSignInCompletion
	if err := json.NewDecoder(r.Body).Decode(&completion); err != nil {
		c.SetInvalidParamWithErr("body", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCompletePendingSignIn, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	result, err := c.App.CompletePendingSignIn(c.AppContext, w, r, pendingSignInToken(r), &completion)
	if err != nil {
		appErr := model.AsAppError(err)
		if appErr.Id == "app.pending_sign_in.invalid.app_error" {
			http.SetCookie(w, c.App.PendingSignInCookie(r, ""))
		}
		c.Err = appErr
		return
	}
	http.SetCookie(w, c.App.PendingSignInCookie(r, ""))
	auditRec.Success()
	c.LogAuditWithUserId(result.UserId, "success")

	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	if err = json.NewEncoder(w).Encode(result); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
