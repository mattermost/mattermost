// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// The ordered authentication policies. The built-in ones are listed but not
// changed here: Default's MFA section is the MFA page, and Emergency access
// has its own routes, which only a system admin may use.

func (api *API) InitAuthenticationPolicies() {
	initAuthenticationPolicyRoutes(api.BaseRoutes.APIRoot, api.APISessionRequired)
}

func (api *API) InitAuthenticationPoliciesLocal() {
	initAuthenticationPolicyRoutes(api.BaseRoutes.APIRoot, api.APILocal)
}

func initAuthenticationPolicyRoutes(root *mux.Router, handler func(handlerFunc, ...APIHandlerOption) http.Handler) {
	root.Handle("/authentication_policies", handler(getAuthenticationPolicies)).Methods(http.MethodGet)
	root.Handle("/authentication_policies", handler(createAuthenticationPolicy)).Methods(http.MethodPost)
	root.Handle("/authentication_policies/order", handler(reorderAuthenticationPolicies)).Methods(http.MethodPut)
	root.Handle("/authentication_policies/simulate", handler(simulateAuthenticationPolicies)).Methods(http.MethodPost)
	root.Handle("/authentication_policies/emergency_access", handler(updateEmergencyAccessPolicy)).Methods(http.MethodPut)
	root.Handle("/authentication_policies/emergency_access/accounts", handler(getEmergencyAccessAccounts)).Methods(http.MethodGet)
	root.Handle("/authentication_policies/emergency_access/accounts/{user_id:[A-Za-z0-9]+}/setup_link", handler(issueEmergencySetupLink)).Methods(http.MethodPost)
	root.Handle("/authentication_policies/{policy_id:[A-Za-z0-9]+}", handler(getAuthenticationPolicy)).Methods(http.MethodGet)
	root.Handle("/authentication_policies/{policy_id:[A-Za-z0-9]+}", handler(updateAuthenticationPolicy)).Methods(http.MethodPut)
	root.Handle("/authentication_policies/{policy_id:[A-Za-z0-9]+}", handler(deleteAuthenticationPolicy)).Methods(http.MethodDelete)
}

func getAuthenticationPolicies(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.SessionCanReadAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationPolicies)
		return
	}
	policies, err := c.App.GetAuthenticationPolicies()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	writeAuthenticationPolicies(c, w, policies)
}

func getAuthenticationPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}
	if !c.App.SessionCanReadAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationPolicies)
		return
	}
	policy, err := c.App.GetAuthenticationPolicy(c.Params.PolicyId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	writeAuthenticationPolicy(c, w, policy)
}

// simulateAuthenticationPolicies is "Test with users". A draft can ask about
// any attribute of the people it names, so it needs the write permission;
// testing the saved policies needs only read.
func simulateAuthenticationPolicies(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.SessionCanReadAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleReadAuthenticationPolicies)
		return
	}
	var simRequest model.AuthenticationPolicySimulationRequest
	if err := json.NewDecoder(r.Body).Decode(&simRequest); err != nil {
		c.SetInvalidParamWithErr("simulation", err)
		return
	}
	if simRequest.Policy != nil && !c.App.SessionCanWriteAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationPolicies)
		return
	}
	sim, err := c.App.SimulateAuthenticationPolicies(c.AppContext, &simRequest)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if err := json.NewEncoder(w).Encode(sim); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func decodeAuthenticationPolicy(c *Context, r *http.Request) *model.AuthenticationPolicy {
	var policy model.AuthenticationPolicy
	if err := json.NewDecoder(r.Body).Decode(&policy); err != nil {
		c.SetInvalidParamWithErr("authentication_policy", err)
		return nil
	}
	return &policy
}

// canAttachSessionPolicy reports whether the session may give a policy the
// session policy id, which also needs the Session Policies write permission.
func canAttachSessionPolicy(c *Context, id string) bool {
	if id == "" || c.App.SessionCanWriteSessionPolicies(*c.AppContext.Session()) {
		return true
	}
	c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationSessionPolicies)
	return false
}

var systemAdminRoleRef = regexp.MustCompile(`\bsystem_admin\b`)

// authenticationPolicyAffectsSystemAdmins reports whether policy's who reads
// the system_admin role, so the policy decides system admins' sign-ins.
func authenticationPolicyAffectsSystemAdmins(policy *model.AuthenticationPolicy) bool {
	return policy != nil && systemAdminRoleRef.MatchString(policy.Who)
}

// canChangeAuthenticationPolicy reports whether the session may make a change
// touching any of policies. A change that affects system admins — a policy
// that decides their sign-ins, before or after the change — needs
// manage_system on top of the policies write permission, so a delegated
// policy admin cannot weaken the sign-in rules for system admins.
func canChangeAuthenticationPolicy(c *Context, policies ...*model.AuthenticationPolicy) bool {
	for _, policy := range policies {
		if authenticationPolicyAffectsSystemAdmins(policy) &&
			!c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
			c.SetPermissionError(model.PermissionManageSystem)
			return false
		}
	}
	return true
}

func createAuthenticationPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	policy := decodeAuthenticationPolicy(c, r)
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCreateAuthenticationPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "authentication_policy", policy)

	if !c.App.SessionCanWriteAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationPolicies)
		return
	}
	if !canAttachSessionPolicy(c, policy.SessionPolicyId) {
		return
	}
	if !canChangeAuthenticationPolicy(c, policy) {
		return
	}
	saved, err := c.App.CreateAuthenticationPolicy(c.AppContext, policy)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddEventResultState(saved)
	auditRec.AddEventObjectType("authentication_policy")
	c.LogAudit("name=" + saved.Name)

	w.WriteHeader(http.StatusCreated)
	writeAuthenticationPolicy(c, w, saved)
}

func updateAuthenticationPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}
	policy := decodeAuthenticationPolicy(c, r)
	if c.Err != nil {
		return
	}
	if policy.Id != "" && policy.Id != c.Params.PolicyId {
		c.SetInvalidParam("id")
		return
	}
	policy.Id = c.Params.PolicyId

	auditRec := c.MakeAuditRecord(model.AuditEventUpdateAuthenticationPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterAuditableToAuditRec(auditRec, "authentication_policy", policy)

	if !c.App.SessionCanWriteAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationPolicies)
		return
	}
	old, err := c.App.GetAuthenticationPolicy(policy.Id)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.AddEventPriorState(old)
	if policy.SessionPolicyId != old.SessionPolicyId && !canAttachSessionPolicy(c, policy.SessionPolicyId) {
		return
	}
	// Built-in policies are refused by the update itself, whatever the
	// permission; the manage_system check is for the policies that can change.
	if old.BuiltIn == "" && !canChangeAuthenticationPolicy(c, old, policy) {
		return
	}
	updated, err := c.App.UpdateAuthenticationPolicy(c.AppContext, policy)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	auditRec.AddEventResultState(updated)
	auditRec.AddEventObjectType("authentication_policy")
	writeAuthenticationPolicy(c, w, updated)
}

func deleteAuthenticationPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequirePolicyId()
	if c.Err != nil {
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventDeleteAuthenticationPolicy, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "id", c.Params.PolicyId)

	if !c.App.SessionCanWriteAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationPolicies)
		return
	}
	old, err := c.App.GetAuthenticationPolicy(c.Params.PolicyId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	if !canChangeAuthenticationPolicy(c, old) {
		return
	}
	if err := c.App.DeleteAuthenticationPolicy(c.AppContext, c.Params.PolicyId); err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	ReturnStatusOK(w)
}

func reorderAuthenticationPolicies(c *Context, w http.ResponseWriter, r *http.Request) {
	var order model.AuthenticationPolicyOrder
	if err := json.NewDecoder(r.Body).Decode(&order); err != nil {
		c.SetInvalidParamWithErr("ids", err)
		return
	}

	auditRec := c.MakeAuditRecord(model.AuditEventReorderAuthenticationPolicies, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	model.AddEventParameterToAuditRec(auditRec, "ids", order.Ids)

	if !c.App.SessionCanWriteAuthenticationPolicies(*c.AppContext.Session()) {
		c.SetPermissionError(model.PermissionSysconsoleWriteAuthenticationPolicies)
		return
	}
	all, err := c.App.GetAuthenticationPolicies()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	byID := make(map[string]*model.AuthenticationPolicy, len(all))
	for _, policy := range all {
		byID[policy.Id] = policy
	}
	ordered := make([]*model.AuthenticationPolicy, 0, len(order.Ids))
	for _, id := range order.Ids {
		if policy := byID[id]; policy != nil {
			ordered = append(ordered, policy)
		}
	}
	if !canChangeAuthenticationPolicy(c, ordered...) {
		return
	}
	policies, err := c.App.ReorderAuthenticationPolicies(c.AppContext, order.Ids)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}
	auditRec.Success()
	writeAuthenticationPolicies(c, w, policies)
}

func writeAuthenticationPolicy(c *Context, w http.ResponseWriter, policy *model.AuthenticationPolicy) {
	if err := json.NewEncoder(w).Encode(policy); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func writeAuthenticationPolicies(c *Context, w http.ResponseWriter, policies []*model.AuthenticationPolicy) {
	if err := json.NewEncoder(w).Encode(policies); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}
