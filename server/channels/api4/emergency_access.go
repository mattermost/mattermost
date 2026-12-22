// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

// The Emergency access policy is changed only by a system admin, whatever page
// permission the caller has, or in local mode. Its sign-in and setup link
// routes need no session.

func getEmergencyAccessAccounts(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.SessionCanReadAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationPolicies)
		return
	}
	accounts, err := c.App.GetEmergencyAccessAccounts(c.AppContext)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if err := json.NewEncoder(w).Encode(accounts); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func updateEmergencyAccessPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	var patch model.EmergencyAccessPolicyPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		c.SetInvalidParamWithErr("emergency_access", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateEmergencyAccessPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "mode", patch.Mode)
	model.AddEventParameterToAuditRec(auditRec, "named_account_ids", patch.NamedAccountIds)
	model.AddEventParameterToAuditRec(auditRec, "allowed_provider_ids", patch.AllowedProviderIds)

	if !c.App.SessionCanManageEmergencyAccess(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}
	updated, err := c.App.UpdateEmergencyAccessPolicy(c.AppContext, &patch)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddEventResultState(updated)
	auditRec.AddEventObjectType("authentication_policy")
	writeAuthenticationPolicy(c, w, updated)
}

func issueEmergencySetupLink(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireUserId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventIssueEmergencySetupLink, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)

	if !c.App.SessionCanManageEmergencyAccess(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}
	issue, err := c.App.IssueEmergencySetupLink(c.AppContext, r, c.Params.UserId, c.AppContext.Session().UserId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddMeta("expires_at", issue.ExpiresAt)
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(issue); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func redeemEmergencySetupLink(c *Context, w http.ResponseWriter, r *http.Request) {
	var redeem model.EmergencySetupRedeem
	if err := json.NewDecoder(r.Body).Decode(&redeem); err != nil {
		c.SetInvalidParamWithErr("token", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventRedeemEmergencySetupLink, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	start, err := c.App.RedeemEmergencySetupLink(c.AppContext, r, redeem.Token)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	if err := json.NewEncoder(w).Encode(start); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func confirmEmergencySetup(c *Context, w http.ResponseWriter, r *http.Request) {
	var confirm model.EmergencySetupConfirm
	if err := json.NewDecoder(r.Body).Decode(&confirm); err != nil {
		c.SetInvalidParamWithErr("confirm", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventConfirmEmergencySetup, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if err := c.App.ConfirmEmergencySetup(c.AppContext, r, confirm.ConfirmToken, confirm.Code); err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	ReturnStatusOK(w)
}

// loginEmergency signs in at the emergency access link. Wrong credentials and
// accounts that cannot use it are all refused the same way.
func loginEmergency(c *Context, w http.ResponseWriter, r *http.Request) {
	var signInRequest model.EmergencySignIn
	if err := json.NewDecoder(r.Body).Decode(&signInRequest); err != nil {
		c.SetInvalidParamWithErr("login", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventLoginEmergency, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "device_id", model.RedactDeviceId(signInRequest.DeviceId))

	user, signIn, err := c.App.AuthenticateEmergencySignIn(c.AppContext, r, signInRequest.LoginId, signInRequest.Password, signInRequest.Token)
	if user != nil {
		// Never the login ID as typed: people type passwords there.
		auditRec.AddMeta("user_id", user.Id)
	}
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	session, appErr := c.App.DoLogin(c.AppContext, w, r, user, model.LoginOptions{
		DeviceId:        signInRequest.DeviceId,
		IsMobile:        utils.IsMobileRequest(r),
		SignIn:          signIn,
		EmergencyAccess: true,
	})
	if appErr != nil {
		c.Err = appErr
		return
	}
	c.AppContext = c.AppContext.WithSession(session)
	if r.Header.Get(model.HeaderRequestedWith) == model.HeaderRequestedWithXML {
		c.App.AttachSessionCookies(c.AppContext, w, r)
	}

	auditRec.Success()
	auditRec.AddEventResultState(user)
	user.Sanitize(map[string]bool{})
	if err := json.NewEncoder(w).Encode(user); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
