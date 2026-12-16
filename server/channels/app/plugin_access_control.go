// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// Plugin-owned access control (PDP + PAP proxies for the plugin API). Policy
// types are keyed "<pluginID>:<resourceType>", so verifying that the type's
// plugin-ID prefix matches the calling plugin is the entire ownership check.

// Bounds for plugin-supplied paging; max mirrors the api4 autocomplete cap.
const (
	pluginAccessControlQueryLimitDefault = 50
	pluginAccessControlQueryLimitMax     = 100
)

// pluginAccessControlEvaluationsMax caps the items in a single
// EvaluatePluginAccessEvaluations request, bounding the existence probe to a
// single query.
const pluginAccessControlEvaluationsMax = 500

// pluginAccessControlScopeCheck validates resourceType's format and that its
// plugin-ID prefix matches pluginID.
func (a *App) pluginAccessControlScopeCheck(where, pluginID, resourceType string) error {
	if !model.IsPluginAccessControlPolicyType(resourceType) {
		return model.NewAppError(where, "app.access_control.plugin.invalid_resource_type.app_error", nil, resourceType, http.StatusBadRequest)
	}
	if !model.PluginOwnsAccessControlPolicyType(pluginID, resourceType) {
		return model.NewAppError(where, "app.access_control.plugin.resource_type_forbidden.app_error", nil, "plugin_id="+pluginID, http.StatusForbidden)
	}
	return nil
}

// pluginAccessControlMode reports whether the engine serves policies of
// policyType and whether they may use attribute conditions (otherwise only
// people-list rules). Checked before calling enterprise so its readiness
// AppErrors never leak into plugin decision calls.
func (a *App) pluginAccessControlMode(rctx request.CTX, policyType string) (available, conditionsAllowed bool) {
	acs := a.Srv().ch.AccessControl
	if acs == nil {
		return false, false
	}
	return acs.PluginPolicyMode(rctx, policyType)
}

// validatePluginActingUser validates actingUserID is a well-formed ID of an
// existing user. Permission checks are the calling plugin's responsibility.
func (a *App) validatePluginActingUser(rctx request.CTX, where, actingUserID string) error {
	if !model.IsValidId(actingUserID) {
		return model.NewAppError(where, "app.access_control.plugin.invalid_acting_user.app_error", nil, "", http.StatusBadRequest)
	}
	if _, appErr := a.GetUser(rctx, actingUserID); appErr != nil {
		return model.NewAppError(where, "app.access_control.plugin.invalid_acting_user.app_error", nil, "", http.StatusBadRequest).Wrap(appErr)
	}
	return nil
}

// resolvePluginPolicyExistence resolves policy existence via a raw open-core
// store read when evaluation is impossible. A row of the requested type makes
// the resource policy-gated, so the caller gets an error and must fail closed.
// Absent, or a row of any other type, yields the vacuous no-policy allow: a
// foreign row can never be the caller's policy, and the caller's own policy can
// never become foreign (Type is save-immutable and plugins may only save their
// own types). Treating a colliding foreign row as a deny would instead let any
// plugin grief another's resource IDs.
func (a *App) resolvePluginPolicyExistence(rctx request.CTX, where, pluginID, resourceType, resourceID, reason string) (*model.AccessDecision, *model.AppError) {
	noPolicy := func() (*model.AccessDecision, *model.AppError) {
		decision := model.NewNoPolicyAccessDecision()
		return &decision, nil
	}
	unavailable := func() *model.AppError {
		return model.NewAppError(where, "app.access_control.plugin.evaluation_unavailable.app_error", nil, "reason="+reason, http.StatusServiceUnavailable)
	}

	policy, err := a.Srv().Store().AccessControlPolicy().Get(rctx, resourceID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return noPolicy()
		}
		// Existence is genuinely unknown; fail closed.
		rctx.Logger().Warn("Plugin access evaluation: existence fallback store read failed",
			mlog.String("plugin_id", pluginID), mlog.String("resource_id", resourceID),
			mlog.String("reason", reason), mlog.Err(err))
		return nil, unavailable()
	}
	if policy.Type != resourceType {
		rctx.Logger().Debug("Plugin access evaluation: existence fallback found only a foreign-type policy under the resource ID",
			mlog.String("plugin_id", pluginID), mlog.String("resource_id", resourceID),
			mlog.String("requested_type", resourceType), mlog.String("stored_type", policy.Type),
			mlog.String("reason", reason))
		return noPolicy()
	}
	return nil, unavailable()
}

// EvaluatePluginAccessRequest evaluates whether userID may perform action on
// the plugin-owned resource (resourceType, resourceID).
//
// When evaluation is impossible, policy existence is still resolved via a raw
// store read: a no-policy decision means no policy exists for the resource (the
// caller can safely apply legacy behavior). Every other failure — including a
// policy existing under the resource ID whose rules could not be evaluated — is
// an AppError the caller must treat as a deny.
func (a *App) EvaluatePluginAccessRequest(rctx request.CTX, pluginID, userID, resourceType, resourceID, action string) (*model.AccessDecision, *model.AppError) {
	if err := a.pluginAccessControlScopeCheck("EvaluatePluginAccessRequest", pluginID, resourceType); err != nil {
		return nil, model.AsAppError(err)
	}
	if !model.IsValidPolicyAction(action) {
		return nil, model.NewAppError("EvaluatePluginAccessRequest", "app.access_control.plugin.invalid_action.app_error", nil, "action="+action, http.StatusBadRequest)
	}
	if !model.IsValidId(userID) || !model.IsValidId(resourceID) {
		return nil, model.NewAppError("EvaluatePluginAccessRequest", "app.access_control.plugin.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}

	const where = "EvaluatePluginAccessRequest"

	if available, _ := a.pluginAccessControlMode(rctx, resourceType); !available {
		return a.resolvePluginPolicyExistence(rctx, where, pluginID, resourceType, resourceID, "abac_unavailable")
	}

	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		rctx.Logger().Warn("Plugin access evaluation: failed to load user; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.String("user_id", userID),
			mlog.Err(appErr))
		return a.resolvePluginPolicyExistence(rctx, where, pluginID, resourceType, resourceID, "user_load_failed")
	}
	subject, appErr := a.BuildAccessControlSubject(rctx, userID, user.Roles, "")
	if appErr != nil {
		rctx.Logger().Warn("Plugin access evaluation: failed to build subject; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.String("user_id", userID),
			mlog.Err(appErr))
		return a.resolvePluginPolicyExistence(rctx, where, pluginID, resourceType, resourceID, "subject_build_failed")
	}

	decision, evalErr := a.Srv().ch.AccessControl.EvaluatePluginResource(rctx, model.AccessRequest{
		Subject:  *subject,
		Resource: model.Resource{ID: resourceID, Type: resourceType},
		Action:   action,
	})
	if evalErr != nil {
		// The evaluator converts CEL errors to deny; an error here is an
		// infra failure before policy resolution.
		rctx.Logger().Warn("Plugin access evaluation: evaluator error; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.String("resource_id", resourceID),
			mlog.Err(evalErr))
		return a.resolvePluginPolicyExistence(rctx, where, pluginID, resourceType, resourceID, "evaluator_error")
	}

	return &decision, nil
}

// pluginAccessEvaluation is one resource and action pair of an Access
// Evaluations request, with the request's defaults applied.
type pluginAccessEvaluation struct {
	resource model.Resource
	action   string
}

// EvaluatePluginAccessEvaluations answers an AuthZEN Access Evaluations
// request on plugin-owned resources: one decision per item, in request order.
// Each item takes its resource and action from the item or, failing that, the
// request.
//
// Every item gets a decision. The subject is built once and each distinct
// resource and action pair is evaluated once. When evaluation is impossible,
// or the engine errors for some pairs, policy existence is resolved with one
// primary-backed read: a resource without a policy of its type gets the
// no-policy allow, and one with such a policy gets an error deny. The returned
// error covers invalid requests, and a failed read when nothing could be
// evaluated.
func (a *App) EvaluatePluginAccessEvaluations(rctx request.CTX, pluginID string, req *model.AccessEvaluationsRequest) (*model.AccessEvaluationsResponse, error) {
	const where = "EvaluatePluginAccessEvaluations"

	if req == nil {
		return nil, model.NewAppError(where, "app.access_control.plugin.invalid_evaluations_request.app_error", nil, "request is required", http.StatusBadRequest)
	}
	if req.Subject.Type != model.AccessSubjectTypeUser {
		return nil, model.NewAppError(where, "app.access_control.plugin.invalid_evaluations_request.app_error", nil, "subject_type="+req.Subject.Type, http.StatusBadRequest)
	}
	if !model.IsValidId(req.Subject.ID) {
		return nil, model.NewAppError(where, "app.access_control.plugin.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}
	if len(req.Evaluations) == 0 {
		return nil, model.NewAppError(where, "app.access_control.plugin.evaluations_empty.app_error", nil, "", http.StatusBadRequest)
	}
	if len(req.Evaluations) > pluginAccessControlEvaluationsMax {
		return nil, model.NewAppError(where, "app.access_control.plugin.evaluations_too_large.app_error", map[string]any{"Max": pluginAccessControlEvaluationsMax}, "", http.StatusBadRequest)
	}

	items := make([]pluginAccessEvaluation, len(req.Evaluations))
	for i, item := range req.Evaluations {
		resource := req.Resource
		if item.Resource != nil {
			resource = item.Resource
		}
		if resource == nil {
			return nil, model.NewAppError(where, "app.access_control.plugin.invalid_evaluations_request.app_error", nil, "resource is required", http.StatusBadRequest)
		}
		if err := a.pluginAccessControlScopeCheck(where, pluginID, resource.Type); err != nil {
			return nil, err
		}
		if !model.IsValidId(resource.ID) {
			return nil, model.NewAppError(where, "app.access_control.plugin.invalid_id.app_error", nil, "resource_id="+resource.ID, http.StatusBadRequest)
		}

		var action string
		if item.Action != nil {
			action = item.Action.Name
		} else if req.Action != nil {
			action = req.Action.Name
		}
		if !model.IsValidPolicyAction(action) {
			return nil, model.NewAppError(where, "app.access_control.plugin.invalid_action.app_error", nil, "action="+action, http.StatusBadRequest)
		}
		items[i] = pluginAccessEvaluation{resource: model.Resource{ID: resource.ID, Type: resource.Type}, action: action}
	}

	decisions, err := a.evaluatePluginAccessEvaluations(rctx, where, pluginID, req.Subject.ID, items)
	if err != nil {
		return nil, err
	}

	resp := &model.AccessEvaluationsResponse{Evaluations: make([]model.AccessDecision, len(items))}
	for i, item := range items {
		resp.Evaluations[i] = decisions[item]
	}
	return resp, nil
}

// evaluatePluginAccessEvaluations returns a decision for every item, keyed by
// item, evaluating each distinct item once.
func (a *App) evaluatePluginAccessEvaluations(rctx request.CTX, where, pluginID, userID string, items []pluginAccessEvaluation) (map[pluginAccessEvaluation]model.AccessDecision, error) {
	distinct := make([]pluginAccessEvaluation, 0, len(items))
	seen := make(map[pluginAccessEvaluation]struct{}, len(items))
	for _, item := range items {
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		distinct = append(distinct, item)
	}

	checkedTypes := make(map[string]struct{})
	for _, item := range distinct {
		if _, ok := checkedTypes[item.resource.Type]; ok {
			continue
		}
		checkedTypes[item.resource.Type] = struct{}{}
		if available, _ := a.pluginAccessControlMode(rctx, item.resource.Type); !available {
			return a.pluginUnevaluatedDecisions(rctx, where, pluginID, distinct, "abac_unavailable")
		}
	}

	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		rctx.Logger().Warn("Plugin access evaluations: failed to load user; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.String("user_id", userID),
			mlog.Err(appErr))
		return a.pluginUnevaluatedDecisions(rctx, where, pluginID, distinct, "user_load_failed")
	}
	subject, appErr := a.BuildAccessControlSubject(rctx, userID, user.Roles, "")
	if appErr != nil {
		rctx.Logger().Warn("Plugin access evaluations: failed to build subject; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.String("user_id", userID),
			mlog.Err(appErr))
		return a.pluginUnevaluatedDecisions(rctx, where, pluginID, distinct, "subject_build_failed")
	}

	acs := a.Srv().ch.AccessControl
	decisions := make(map[pluginAccessEvaluation]model.AccessDecision, len(distinct))
	var failed []pluginAccessEvaluation
	var firstEvalErr error
	for _, item := range distinct {
		decision, evalErr := acs.EvaluatePluginResource(rctx, model.AccessRequest{
			Subject:  *subject,
			Resource: item.resource,
			Action:   item.action,
		})
		if evalErr != nil {
			if firstEvalErr == nil {
				firstEvalErr = evalErr
			}
			failed = append(failed, item)
			continue
		}
		decisions[item] = decision
	}

	if len(failed) > 0 {
		// One line per call, not per item: an evaluator outage fails every
		// item, and a plugin calling this per page view would otherwise flood
		// the log.
		rctx.Logger().Warn("Plugin access evaluations: evaluator errors; resolving policy existence",
			mlog.String("plugin_id", pluginID),
			mlog.Int("failed_count", len(failed)),
			mlog.Int("evaluation_count", len(distinct)),
			mlog.Err(firstEvalErr))

		// These failures belong to individual items, so a failed read denies
		// them with the error instead of failing the whole call.
		fallback, readErr := a.pluginUnevaluatedDecisions(rctx, where, pluginID, failed, "evaluator_error")
		if readErr != nil {
			errDecision := model.NewErrorAccessDecision(readErr)
			for _, item := range failed {
				decisions[item] = errDecision
			}
		} else {
			maps.Copy(decisions, fallback)
		}
	}

	return decisions, nil
}

// pluginUnevaluatedDecisions answers items that could not be evaluated, with
// the same existence rules as resolvePluginPolicyExistence: the no-policy
// allow for a resource without a policy of its type, an error deny for one
// with such a policy. Every resource is read in one primary-backed query, as
// a replica could miss a just-saved policy and report it as absent. The
// returned error means that read failed.
func (a *App) pluginUnevaluatedDecisions(rctx request.CTX, where, pluginID string, items []pluginAccessEvaluation, reason string) (map[pluginAccessEvaluation]model.AccessDecision, error) {
	unavailable := model.NewAppError(where, "app.access_control.plugin.evaluation_unavailable.app_error", nil, "reason="+reason, http.StatusServiceUnavailable)

	ids := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(ids, item.resource.ID) {
			ids = append(ids, item.resource.ID)
		}
	}
	types, err := a.Srv().Store().AccessControlPolicy().GetTypesByIDs(rctx, ids)
	if err != nil {
		rctx.Logger().Warn("Plugin access evaluations: existence fallback store read failed",
			mlog.String("plugin_id", pluginID), mlog.Int("resource_count", len(ids)),
			mlog.String("reason", reason), mlog.Err(err))
		return nil, unavailable
	}

	decisions := make(map[pluginAccessEvaluation]model.AccessDecision, len(items))
	for _, item := range items {
		if storedType, ok := types[item.resource.ID]; ok && storedType == item.resource.Type {
			decisions[item] = model.NewErrorAccessDecision(unavailable)
			continue
		}
		decisions[item] = model.NewNoPolicyAccessDecision()
	}
	return decisions, nil
}

// SavePluginAccessControlPolicy creates or updates a plugin-owned access
// control policy. Version is forced to v0.5 and Active to true (plugin types
// have no separate activation lifecycle); policy.ID must be the resource's
// stable ID.
//
// Write guards go through enforceAccessControlPolicyWriteGuards with
// mergeFromStore=false: plugin GET returns unmasked policies, so there is no
// masked-value round-trip to repair. Non-system-admin acting users must always
// satisfy the saved expression (self-inclusion), including when
// AttributeValueMasking is off. System admins may author policies they do not
// match, but remain subject to value-holding validation when masking is on.
// While attribute conditions are not allowed (people-list rules only) there
// are no attribute values to validate, so the masking guards are skipped.
//
// Saves need the engine to serve the policy type; there is no store fallback.
func (a *App) SavePluginAccessControlPolicy(rctx request.CTX, pluginID, actingUserID string, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
	// Audit every attempt, including precondition failures.
	auditRec := a.MakeAuditRecord(rctx, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail)
	defer a.LogAuditRec(rctx, auditRec, nil)
	model.AddEventParameterToAuditRec(auditRec, "actor", actingUserID)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", pluginID)
	// Refined to create/update once the existence probe resolves.
	model.AddEventParameterToAuditRec(auditRec, "operation", "create_or_update")
	if policy != nil {
		model.AddEventParameterToAuditRec(auditRec, "resource_type", policy.Type)
		model.AddEventParameterAuditableToAuditRec(auditRec, "policy", policy)
	}

	acs := a.Srv().ch.AccessControl
	if acs == nil {
		return nil, model.NewAppError("SavePluginAccessControlPolicy", "app.pap.create_access_control_policy.app_error", nil, "Policy Administration Point is not initialized", http.StatusNotImplemented)
	}

	if policy == nil || policy.ID == "" {
		return nil, model.NewAppError("SavePluginAccessControlPolicy", "app.access_control.plugin.invalid_id.app_error", nil, "policy ID is required", http.StatusBadRequest)
	}

	if err := a.pluginAccessControlScopeCheck("SavePluginAccessControlPolicy", pluginID, policy.Type); err != nil {
		return nil, model.AsAppError(err)
	}
	if err := a.validatePluginActingUser(rctx, "SavePluginAccessControlPolicy", actingUserID); err != nil {
		return nil, model.AsAppError(err)
	}

	available, conditionsAllowed := a.pluginAccessControlMode(rctx, policy.Type)
	if !available {
		return nil, model.NewAppError("SavePluginAccessControlPolicy", "app.pap.plugin.unavailable", nil, "", http.StatusNotImplemented)
	}
	engineMode := "plugin"
	if conditionsAllowed {
		engineMode = "licensed"
	}
	model.AddEventParameterToAuditRec(auditRec, "engine_mode", engineMode)

	policy.Version = model.AccessControlPolicyVersionV0_5
	policy.Active = true

	// Existence probe: create-vs-update for the audit trail, plus a guard
	// against overwriting a policy of a different type sharing the ID.
	//
	// Rows are keyed by ID alone, so a foreign type already holding this ID
	// wins first-writer-wins and this save is rejected. That is accepted under
	// the trusted-plugin model: the squatting row is attributable by its Type,
	// and evaluation reports the resource as no_policy rather than denying it.
	operation := "update"
	existing, getErr := acs.GetPluginPolicy(rctx, policy.Type, policy.ID)
	if getErr != nil {
		if getErr.StatusCode != http.StatusNotFound {
			return nil, getErr
		}
		operation = "create"
	} else if existing != nil && existing.Type != policy.Type {
		return nil, model.NewAppError("SavePluginAccessControlPolicy", "app.access_control.plugin.type_conflict.app_error", nil, "stored_type="+existing.Type, http.StatusBadRequest)
	}
	model.AddEventParameterToAuditRec(auditRec, "operation", operation)

	if appErr := policy.IsValid(); appErr != nil {
		return nil, appErr
	}

	if _, appErr := a.enforceAccessControlPolicyWriteGuards(rctx, policy, actingUserID, false, conditionsAllowed); appErr != nil {
		return nil, appErr
	}

	// Enterprise SavePolicy derives the caller ID from the session, so
	// synthesize one for the acting user.
	saveCtx := rctx.WithSession(&model.Session{UserId: actingUserID})
	saved, appErr := acs.SavePluginPolicy(saveCtx, policy)
	if appErr != nil {
		return nil, appErr
	}

	auditRec.Success()
	auditRec.AddEventResultState(saved)
	auditRec.AddEventObjectType("access_control_policy")

	return saved, nil
}

// pluginPolicyNotFoundError is the single 404 for every "not visible to this
// plugin" condition, so a plugin cannot distinguish "does not exist" from
// "exists but is not yours".
func pluginPolicyNotFoundError(where string) *model.AppError {
	return model.NewAppError(where, "app.access_control.plugin.policy_not_found.app_error", nil, "", http.StatusNotFound)
}

// readStoredPolicyType returns the Type of the row stored under id, read
// straight from the store rather than through the enterprise PAP. Reading raw
// keeps the ownership gate ahead of normalization: a foreign policy that failed
// to normalize would otherwise surface a 400/500 and become distinguishable
// from the uniform 404. Absent rows get that same 404.
//
// Gating on the stored type is sound because Type is immutable: the store
// rejects type changes on an existing policy.
func (a *App) readStoredPolicyType(rctx request.CTX, where, id string) (string, *model.AppError) {
	policy, err := a.Srv().Store().AccessControlPolicy().Get(rctx, id)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return "", pluginPolicyNotFoundError(where)
		}
		return "", model.NewAppError(where, "app.pap.get_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	return policy.Type, nil
}

// readStoredPolicy returns the row stored under id when its type is owned by
// pluginID, read straight from the store. It is the ABAC-unavailable form of
// GetPluginAccessControlPolicy: no enterprise normalization, so CPA field
// references come back as stored. Absent, foreign-type and unreadable collapse
// into the same uniform 404 as the normal path.
func (a *App) readStoredPolicy(rctx request.CTX, where, pluginID, id string) (*model.AccessControlPolicy, error) {
	policy, err := a.Srv().Store().AccessControlPolicy().Get(rctx, id)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, pluginPolicyNotFoundError(where)
		}
		return nil, model.NewAppError(where, "app.pap.get_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	if !model.PluginOwnsAccessControlPolicyType(pluginID, policy.Type) {
		return nil, pluginPolicyNotFoundError(where)
	}
	return policy, nil
}

// GetPluginAccessControlPolicy returns the policy stored under id when its
// type is owned by the calling plugin. Absent and foreign-type collapse into
// one byte-identical 404.
//
// When the access control engine is unavailable (not registered, unlicensed,
// or disabled) the raw stored policy is returned instead, so a plugin can
// still show and manage its restrictions after a license lapse.
func (a *App) GetPluginAccessControlPolicy(rctx request.CTX, pluginID, id string) (*model.AccessControlPolicy, *model.AppError) {
	const where = "GetPluginAccessControlPolicy"

	if !model.IsValidId(id) {
		return nil, model.NewAppError(where, "app.access_control.plugin.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}

	acs := a.Srv().ch.AccessControl
	if acs == nil {
		policy, err := a.readStoredPolicy(rctx, where, pluginID, id)
		return policy, model.AsAppError(err)
	}

	storedType, appErr := a.readStoredPolicyType(rctx, where, id)
	if appErr != nil {
		return nil, appErr
	}
	if !model.PluginOwnsAccessControlPolicyType(pluginID, storedType) {
		return nil, pluginPolicyNotFoundError(where)
	}
	if available, _ := a.pluginAccessControlMode(rctx, storedType); !available {
		policy, err := a.readStoredPolicy(rctx, where, pluginID, id)
		return policy, model.AsAppError(err)
	}

	// This read is independent of the gate above, so neither its result nor its
	// failure is trusted without re-confirming ownership. In the
	// delete/recreate window the delete path documents, the row could have
	// turned foreign in between, and returning that policy — or surfacing its
	// normalization error — would disclose the collision. Reaching the window
	// needs a cross-plugin resource-ID collision plus an owner or admin
	// recreating mid-flight, so it is not adversary-reachable by the caller.
	policy, appErr := acs.GetPluginPolicy(rctx, storedType, id)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, pluginPolicyNotFoundError(where)
		}
		// Confirm-read, on this cold path only. Whatever cannot be confirmed as
		// still owned — absent, foreign, or unreadable — collapses into the
		// uniform 404; the legitimate owner still sees the real error.
		confirmedType, confirmErr := a.readStoredPolicyType(rctx, where, id)
		if confirmErr != nil || !model.PluginOwnsAccessControlPolicyType(pluginID, confirmedType) {
			return nil, pluginPolicyNotFoundError(where)
		}
		return nil, appErr
	}
	if !model.PluginOwnsAccessControlPolicyType(pluginID, policy.Type) {
		return nil, pluginPolicyNotFoundError(where)
	}

	return policy, nil
}

// DeletePluginAccessControlPolicy deletes the policy stored under id when its
// stored type equals resourceType; absent and type-mismatch fail closed with
// the same 404.
//
// When the access control engine does not serve the policy type (not
// registered, unlicensed, or disabled) the row is deleted straight from the
// store so a plugin can always clear a restriction; any registered engine then
// drops its caches. Saves have no such fallback.
func (a *App) DeletePluginAccessControlPolicy(rctx request.CTX, pluginID, actingUserID, resourceType, id string) *model.AppError {
	// Audit every attempt, including precondition failures.
	auditRec := a.MakeAuditRecord(rctx, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusFail)
	defer a.LogAuditRec(rctx, auditRec, nil)
	model.AddEventParameterToAuditRec(auditRec, "actor", actingUserID)
	model.AddEventParameterToAuditRec(auditRec, "plugin_id", pluginID)
	model.AddEventParameterToAuditRec(auditRec, "resource_type", resourceType)
	model.AddEventParameterToAuditRec(auditRec, "policy_id", id)
	model.AddEventParameterToAuditRec(auditRec, "operation", "delete")

	const where = "DeletePluginAccessControlPolicy"

	if err := a.pluginAccessControlScopeCheck(where, pluginID, resourceType); err != nil {
		return model.AsAppError(err)
	}
	if err := a.validatePluginActingUser(rctx, where, actingUserID); err != nil {
		return model.AsAppError(err)
	}
	if !model.IsValidId(id) {
		return model.NewAppError(where, "app.access_control.plugin.invalid_id.app_error", nil, "", http.StatusBadRequest)
	}

	storedType, appErr := a.readStoredPolicyType(rctx, where, id)
	if appErr != nil {
		return appErr
	}
	if storedType != resourceType {
		return pluginPolicyNotFoundError(where)
	}

	// The check and the delete are separate statements, so a row deleted and
	// re-created under the same ID with a foreign type in between would be
	// deleted on the caller's behalf. Reaching that needs a cross-plugin
	// resource-ID collision plus an owner or admin recreating mid-flight, so it
	// is not adversary-reachable by the calling plugin.
	acs := a.Srv().ch.AccessControl
	if available, _ := a.pluginAccessControlMode(rctx, resourceType); !available {
		// Mirrors enterprise DeletePluginPolicy (store delete, then cache
		// invalidation), with a broader purge instead of a per-ID one.
		if err := a.Srv().Store().AccessControlPolicy().Delete(rctx, id); err != nil {
			return model.NewAppError(where, "app.pap.delete_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
		}
		if acs != nil {
			acs.InvalidateAllPolicyCaches(rctx)
		}
	} else if appErr := acs.DeletePluginPolicy(rctx, resourceType, id); appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return pluginPolicyNotFoundError(where)
		}
		return appErr
	}

	auditRec.Success()

	return nil
}

// CheckPluginAccessControlExpression compiles and lints a CEL expression for
// a plugin-owned resource type; an empty slice means the expression is valid.
func (a *App) CheckPluginAccessControlExpression(rctx request.CTX, pluginID, actingUserID, resourceType, expression string) ([]model.CELExpressionError, *model.AppError) {
	if err := a.pluginAccessControlScopeCheck("CheckPluginAccessControlExpression", pluginID, resourceType); err != nil {
		return nil, model.AsAppError(err)
	}
	if err := a.validatePluginActingUser(rctx, "CheckPluginAccessControlExpression", actingUserID); err != nil {
		return nil, model.AsAppError(err)
	}

	return a.checkPluginExpression(rctx, "CheckPluginAccessControlExpression", actingUserID, resourceType, expression, false)
}

// checkPluginExpression runs the engine's plugin expression check as the
// acting user. Without an engine serving resourceType there is nothing to
// check against, so it answers 501 rather than guessing.
func (a *App) checkPluginExpression(rctx request.CTX, where, actingUserID, resourceType, expression string, forSearch bool) ([]model.CELExpressionError, *model.AppError) {
	if available, _ := a.pluginAccessControlMode(rctx, resourceType); !available {
		return nil, pluginAccessControlUnavailableError(where)
	}

	errs, appErr := a.Srv().ch.AccessControl.CheckPluginExpression(rctx.WithSession(&model.Session{UserId: actingUserID}), resourceType, expression, forSearch)
	if appErr != nil {
		return nil, appErr
	}
	return errs, nil
}

func pluginAccessControlUnavailableError(where string) *model.AppError {
	return model.NewAppError(where, "app.pap.plugin.unavailable", nil, "", http.StatusNotImplemented)
}

func pluginAccessControlConditionsRequireLicenseError(where string) *model.AppError {
	return model.NewAppError(where, "app.pap.plugin.conditions_require_license", nil, "", http.StatusNotImplemented)
}

// CheckPluginAccessControlExpressionForSearch is CheckPluginAccessControlExpression
// plus the search-lane constraints: the expression must also be translatable
// to a user search (no session attributes, no functions without a SQL form).
// Plugins whose policies drive "which users match" questions gate saves on it.
func (a *App) CheckPluginAccessControlExpressionForSearch(rctx request.CTX, pluginID, actingUserID, resourceType, expression string) ([]model.CELExpressionError, error) {
	if err := a.pluginAccessControlScopeCheck("CheckPluginAccessControlExpressionForSearch", pluginID, resourceType); err != nil {
		return nil, err
	}
	if err := a.validatePluginActingUser(rctx, "CheckPluginAccessControlExpressionForSearch", actingUserID); err != nil {
		return nil, err
	}

	errs, appErr := a.checkPluginExpression(rctx, "CheckPluginAccessControlExpressionForSearch", actingUserID, resourceType, expression, true)
	if appErr != nil {
		return nil, appErr
	}
	return errs, nil
}

// QueryUsersForPluginAccessControlExpression returns the users matching the
// expression (test-modal support for plugin policy editors). limit is clamped
// to (0, pluginAccessControlQueryLimitMax].
func (a *App) QueryUsersForPluginAccessControlExpression(rctx request.CTX, pluginID, actingUserID, resourceType, expression, term, cursorID string, limit int) (*model.AccessControlPolicyTestResponse, *model.AppError) {
	if err := a.pluginAccessControlScopeCheck("QueryUsersForPluginAccessControlExpression", pluginID, resourceType); err != nil {
		return nil, model.AsAppError(err)
	}
	if err := a.validatePluginActingUser(rctx, "QueryUsersForPluginAccessControlExpression", actingUserID); err != nil {
		return nil, model.AsAppError(err)
	}

	if limit <= 0 {
		limit = pluginAccessControlQueryLimitDefault
	}
	if limit > pluginAccessControlQueryLimitMax {
		limit = pluginAccessControlQueryLimitMax
	}

	if available, _ := a.pluginAccessControlMode(rctx, resourceType); !available {
		return nil, pluginAccessControlUnavailableError("QueryUsersForPluginAccessControlExpression")
	}

	users, total, appErr := a.Srv().ch.AccessControl.QueryUsersForPluginExpression(rctx.WithSession(&model.Session{UserId: actingUserID}), resourceType, expression, model.SubjectSearchOptions{
		Term:   term,
		Limit:  limit,
		Cursor: model.SubjectCursor{TargetID: cursorID},
	})
	if appErr != nil {
		return nil, appErr
	}
	// Normalize at the producer so gob/JSON never serialize Users as null.
	if users == nil {
		users = []*model.User{}
	}

	return &model.AccessControlPolicyTestResponse{Users: users, Total: total}, nil
}

// GetPluginAccessControlFieldsAutocomplete returns CPA fields for plugin
// policy editor autocomplete. No resourceType scope check — field visibility
// is attribute-level, enforced by the underlying method via the acting user.
// Attributes only matter to attribute conditions, so it needs the full
// attribute-based access control license and setting.
func (a *App) GetPluginAccessControlFieldsAutocomplete(rctx request.CTX, pluginID, actingUserID, after string, limit int) ([]*model.PropertyField, *model.AppError) {
	// The underlying method does not gate on the service itself.
	if a.Srv().ch.AccessControl == nil || !model.AttributeBasedAccessControlLicensed(a.Config(), a.License()) {
		return nil, pluginAccessControlConditionsRequireLicenseError("GetPluginAccessControlFieldsAutocomplete")
	}
	if err := a.validatePluginActingUser(rctx, "GetPluginAccessControlFieldsAutocomplete", actingUserID); err != nil {
		return nil, model.AsAppError(err)
	}

	if limit <= 0 {
		limit = pluginAccessControlQueryLimitDefault
	}
	if limit > pluginAccessControlQueryLimitMax {
		limit = pluginAccessControlQueryLimitMax
	}

	// Empty cursor means first page; map to the lowest sentinel like api4 does.
	if after == "" {
		after = strings.Repeat("0", 26)
	}

	// No channel scope and no opt-in to resource fields: a plugin policy is not
	// evaluated against a channel, so only user attributes are offered.
	return a.GetAccessControlFieldsAutocomplete(rctx, "", false, after, limit, actingUserID)
}

// GetPluginAccessControlVisualAST converts a CEL expression to the visual
// (table) AST for plugin policy editors.
func (a *App) GetPluginAccessControlVisualAST(rctx request.CTX, pluginID, actingUserID, resourceType, expression string) (*model.VisualExpression, *model.AppError) {
	if err := a.pluginAccessControlScopeCheck("GetPluginAccessControlVisualAST", pluginID, resourceType); err != nil {
		return nil, model.AsAppError(err)
	}
	if err := a.validatePluginActingUser(rctx, "GetPluginAccessControlVisualAST", actingUserID); err != nil {
		return nil, model.AsAppError(err)
	}
	if a.Srv().ch.AccessControl == nil || !model.AttributeBasedAccessControlLicensed(a.Config(), a.License()) {
		return nil, pluginAccessControlConditionsRequireLicenseError("GetPluginAccessControlVisualAST")
	}

	return a.ExpressionToVisualAST(rctx.WithSession(&model.Session{UserId: actingUserID}), expression)
}

// pluginAccessControlCapabilityResourceType is the resource type used to ask
// the engine for a plugin's capabilities. The mode depends only on the owning
// plugin, so any well-formed type works.
const pluginAccessControlCapabilityResourceType = "capabilities"

// GetPluginAccessControlCapabilities reports what pluginID may do with its
// access control policies right now. Both fields are false when the engine is
// not registered.
func (a *App) GetPluginAccessControlCapabilities(rctx request.CTX, pluginID string) *model.PluginAccessControlCapabilities {
	available, conditionsAllowed := a.pluginAccessControlMode(rctx, pluginID+model.PluginAccessControlPolicyTypeSeparator+pluginAccessControlCapabilityResourceType)
	return &model.PluginAccessControlCapabilities{
		PoliciesAvailable:   available,
		ConditionsAvailable: available && conditionsAllowed,
	}
}
