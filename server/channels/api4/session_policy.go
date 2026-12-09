// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app/sessionpolicy"
)

// The session policies. Default and Single sign-on are also the Session
// Lengths page, so the legacy Session Lengths permissions cover them, and
// Cloud keeps their limits from its admins as it keeps Session Lengths.

func (api *API) InitSessionPolicies() {
	initSessionPolicyRoutes(api.BaseRoutes.APIRoot, api.APISessionRequired)
}

func (api *API) InitSessionPoliciesLocal() {
	initSessionPolicyRoutes(api.BaseRoutes.APIRoot, api.APILocal)
}

func initSessionPolicyRoutes(root *mux.Router, handler func(handlerFunc, ...APIHandlerOption) http.Handler) {
	root.Handle("/session_policies", handler(getSessionPolicies)).Methods(http.MethodGet)
	root.Handle("/session_policies", handler(createSessionPolicy)).Methods(http.MethodPost)
	root.Handle("/session_policies/check", handler(checkSessionPolicy)).Methods(http.MethodPost)
	root.Handle("/session_policies/{policy_id:[A-Za-z0-9]+}", handler(getSessionPolicy)).Methods(http.MethodGet)
	root.Handle("/session_policies/{policy_id:[A-Za-z0-9]+}", handler(updateSessionPolicy)).Methods(http.MethodPut)
	root.Handle("/session_policies/{policy_id:[A-Za-z0-9]+}", handler(deleteSessionPolicy)).Methods(http.MethodDelete)
}

func shownSessionPolicy(c *Context, policy *model.SessionPolicy) *model.SessionPolicy {
	if c.App.SessionPoliciesHideBuiltInLimits(*c.AppContext.Session()) {
		return sessionpolicy.HideBuiltInLimits(policy)
	}
	return policy
}

func getSessionPolicies(c *Context, w http.ResponseWriter, r *http.Request) {
	session := *c.AppContext.Session()
	if !c.App.SessionHasPermissionToAny(session, []*model.Permission{
		model.PermissionSysconsoleReadAuthenticationSessionPolicies,
		model.PermissionSysconsoleReadEnvironmentSessionLengths,
	}) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationSessionPolicies)
		return
	}
	policies, err := c.App.GetSessionPolicies()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	shown := make([]*model.SessionPolicy, 0, len(policies))
	for _, policy := range policies {
		if c.App.SessionCanReadSessionPolicy(session, policy) {
			shown = append(shown, shownSessionPolicy(c, policy))
		}
	}
	if err := json.NewEncoder(w).Encode(shown); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getSessionPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}
	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(), []*model.Permission{
		model.PermissionSysconsoleReadAuthenticationSessionPolicies,
		model.PermissionSysconsoleReadEnvironmentSessionLengths,
	}) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationSessionPolicies)
		return
	}
	policy, err := c.App.GetSessionPolicy(c.Params.PolicyId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if !c.App.SessionCanReadSessionPolicy(*c.AppContext.Session(), policy) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationSessionPolicies)
		return
	}
	writeSessionPolicy(c, w, shownSessionPolicy(c, policy))
}

func decodeSessionPolicy(c *Context, r *http.Request) *model.SessionPolicy {
	var policy model.SessionPolicy
	if err := json.NewDecoder(r.Body).Decode(&policy); err != nil {
		c.SetInvalidParamWithErr("session_policy", err)
		return nil
	}
	return &policy
}

// canWriteSessionPolicy reports whether the session may change old, or add a
// policy when old is nil. The built-in policies' limits stay out of reach of
// a session that may not change Session Lengths.
func canWriteSessionPolicy(c *Context, old *model.SessionPolicy) bool {
	session := *c.AppContext.Session()
	if old == nil {
		if !c.App.SessionCanWriteSessionPolicies(session) {
			c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationSessionPolicies)
			return false
		}
		return true
	}
	if !c.App.SessionCanWriteSessionPolicy(session, old) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationSessionPolicies)
		return false
	}
	if old.BuiltIn != "" && c.App.SessionPoliciesKeepBuiltInLimits(session) {
		c.Err = model.NewAppError("canWriteSessionPolicy", "api.session_policy.restricted.app_error", nil, "", http.StatusForbidden)
		return false
	}
	return true
}

func createSessionPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	policy := decodeSessionPolicy(c, r)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateSessionPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "session_policy", policy)

	if !canWriteSessionPolicy(c, nil) {
		return
	}
	saved, err := c.App.CreateSessionPolicy(c.AppContext, policy)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddEventResultState(saved)
	auditRec.AddEventObjectType("session_policy")
	c.LogAudit("name=" + saved.Name)

	w.WriteHeader(http.StatusCreated)
	writeSessionPolicy(c, w, saved)
}

// checkSessionPolicy says what saving a draft would do. It saves nothing, but
// warns about the editor's own session, so it needs the write permission.
func checkSessionPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	policy := decodeSessionPolicy(c, r)
	if c.Err != nil {
		return
	}
	var old *model.SessionPolicy
	if policy.Id != "" {
		if !model.IsValidId(policy.Id) {
			c.SetInvalidParam("id")
			return
		}
		var err error
		if old, err = c.App.GetSessionPolicy(policy.Id); err != nil {
			c.Err = model.AsAppError(err)
			return
		}
	}
	if !canWriteSessionPolicy(c, old) {
		return
	}
	check, err := c.App.CheckSessionPolicy(c.AppContext, policy)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if err := json.NewEncoder(w).Encode(check); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func updateSessionPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}
	policy := decodeSessionPolicy(c, r)
	if c.Err != nil {
		return
	}
	if policy.Id != "" && policy.Id != c.Params.PolicyId {
		c.SetInvalidParam("id")
		return
	}
	policy.Id = c.Params.PolicyId

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateSessionPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "session_policy", policy)

	if !c.App.SessionHasPermissionToAny(*c.AppContext.Session(), []*model.Permission{
		model.PermissionSysconsoleWriteAuthenticationSessionPolicies,
		model.PermissionSysconsoleWriteEnvironmentSessionLengths,
	}) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationSessionPolicies)
		return
	}
	old, err := c.App.GetSessionPolicy(policy.Id)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.AddEventPriorState(old)
	if !canWriteSessionPolicy(c, old) {
		return
	}
	updated, err := c.App.UpdateSessionPolicy(c.AppContext, policy)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddEventResultState(updated)
	auditRec.AddEventObjectType("session_policy")
	writeSessionPolicy(c, w, updated)
}

func deleteSessionPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventDeleteSessionPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "id", c.Params.PolicyId)

	if !canWriteSessionPolicy(c, nil) {
		return
	}
	if err := c.App.DeleteSessionPolicy(c.AppContext, c.Params.PolicyId); err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	ReturnStatusOK(w)
}

func writeSessionPolicy(c *Context, w http.ResponseWriter, policy *model.SessionPolicy) {
	if err := json.NewEncoder(w).Encode(policy); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
