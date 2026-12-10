// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// renderableActionConfig controls fallback behavior when ABAC is inactive or evaluation fails.
type renderableActionConfig struct {
	ResourceType        string
	DefaultWhenInactive bool
	// FailClosedOnError returns denied+evaluated on subject-build or PDP errors
	// rather than falling back to DefaultWhenInactive. Set for security-sensitive actions.
	FailClosedOnError bool
}

// renderableABACActions is the allowlist of ABAC actions that may be queried
// through the render-decision (Action Search) API. Any action not present here
// is rejected with 400 to prevent arbitrary action probing and to centralize the
// security posture for each renderable affordance.
var renderableABACActions = map[string]renderableActionConfig{
	model.AccessControlPolicyActionUploadFileAttachment: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
	model.AccessControlPolicyActionDownloadFileAttachment: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
	// Answered by its enforcement gate, which already allows while ABAC is inactive and
	// fails closed on errors, so DefaultWhenInactive and FailClosedOnError only record that.
	model.AccessControlPolicyActionChannelReadAccess: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
	model.AccessControlPolicyActionChannelWriteAccess: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
	model.AccessControlPolicyActionChannelManagementAccess: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
	model.AccessControlPolicyActionCreateBurnOnReadPost: {
		ResourceType:        model.AccessControlPolicyTypeChannel,
		DefaultWhenInactive: true,
		FailClosedOnError:   true,
	},
}

// SearchAllowedActionsForCurrentUser computes non-authoritative, render-time ABAC
// decisions for the current session user on a single resource. It mirrors the
// enforcement path (BuildAccessControlSubjectForSession + AccessEvaluation with
// the same Resource shape) so a render "allowed" can never disagree with what
// enforcement would decide. channel_read_access is answered by its enforcement
// gate outright, since that gate decides more than the PDP does. Results MUST NOT
// be used to authorize an action; the protected endpoints always re-evaluate the
// PDP live.
//
// When req.Actions is nil/empty the function operates in discovery mode: it
// evaluates all renderable actions registered for the resource type and returns
// the permitted set. When req.Actions is non-empty only those specific actions
// are evaluated (targeted mode).
func (a *App) SearchAllowedActionsForCurrentUser(rctx request.CTX, req model.ActionSearchRequest) (*model.ActionSearchResponse, *model.AppError) {
	if appErr := req.IsValid(); appErr != nil {
		return nil, appErr
	}

	// Subject reservation: any Subject whose ID != session user is rejected.
	// This gate exists to make Phase 3 (arbitrary-subject evaluation, Enterprise)
	// a non-breaking extension — the field is in the contract but gated here.
	if req.Subject != nil && req.Subject.ID != rctx.Session().UserId {
		return nil, model.NewAppError(
			"SearchAllowedActionsForCurrentUser",
			"app.access_control_decision.subject_mismatch.app_error",
			nil, "", http.StatusForbidden)
	}

	// Discovery mode: collect registry entries for the resource type, then sort for
	// deterministic wire output — Go map iteration is non-deterministic.
	// Targeted mode: validate each requested action against the registry.
	var candidates []string
	if len(req.Actions) == 0 {
		for action, cfg := range renderableABACActions {
			if cfg.ResourceType == req.Resource.Type {
				candidates = append(candidates, action)
			}
		}
		slices.Sort(candidates)
	} else {
		for _, action := range req.Actions {
			cfg, ok := renderableABACActions[action]
			if !ok || cfg.ResourceType != req.Resource.Type {
				return nil, model.NewAppError("SearchAllowedActionsForCurrentUser", "app.access_control_decision.unsupported_action.app_error", map[string]any{"Action": action}, "", http.StatusBadRequest)
			}
		}
		candidates = req.Actions
	}

	resp := &model.ActionSearchResponse{
		Resource:  req.Resource,
		Results:   []model.ActionSearchResult{},                                     // always non-nil so it serializes as []
		Decisions: make(map[string]model.RenderPermissionDecision, len(candidates)), // always non-nil so it serializes as {}
	}
	record := func(action string, d model.RenderPermissionDecision) {
		resp.Decisions[action] = d
		if d.Allowed {
			resp.Results = append(resp.Results, model.ActionSearchResult{Action: model.ActionSearchResultAction{Name: action}})
		}
	}

	acs := a.Srv().Channels().AccessControl
	active := acs != nil && a.attributeBasedAccessControlEnabled()

	channelID := ""
	if req.Resource.Type == model.AccessControlPolicyTypeChannel {
		channelID = req.Resource.ID
	}

	exempt := active && slices.ContainsFunc(candidates, isChannelAccessAction) && a.channelAccessExemptByID(rctx, req.Resource.ID)
	managementExempt := active && slices.Contains(candidates, model.AccessControlPolicyActionChannelManagementAccess) &&
		a.SessionHasPermissionTo(*rctx.Session(), model.PermissionManageSystem)
	recordIfExempt := func(action string) bool {
		if !(exempt && isChannelAccessAction(action)) &&
			!(managementExempt && action == model.AccessControlPolicyActionChannelManagementAccess) {
			return false
		}
		record(action, model.RenderPermissionDecision{Allowed: true, Evaluated: true})
		return true
	}

	var subject *model.Subject
	var subjectErr *model.AppError
	for _, action := range candidates {
		if action == model.AccessControlPolicyActionChannelReadAccess {
			// Its enforcement gate also exempts DMs and GMs, requires Enterprise Advanced,
			// and allows without evaluating when no policy governs the action, so a bare
			// PDP call would disagree with enforcement on each of those.
			record(action, model.RenderPermissionDecision{
				Allowed:   a.HasChannelReadAccessByID(rctx, rctx.Session().UserId, req.Resource.ID),
				Evaluated: true,
			})
			continue
		}

		// No active policy, or a channel permission action while its enforcement is off (the
		// flag, ABAC or an Enterprise Advanced license is missing, so enforcement allows
		// everything) — the per-action default.
		if !active || (model.IsChannelPermissionAction(action) && !a.ChannelAccessEnforcementActive()) {
			record(action, model.RenderPermissionDecision{
				Allowed:   renderableABACActions[action].DefaultWhenInactive,
				Evaluated: true,
			})
			continue
		}

		if recordIfExempt(action) {
			continue
		}

		// Built once, by the first action the PDP answers.
		if subject == nil && subjectErr == nil {
			subject, subjectErr = a.BuildAccessControlSubjectForSession(rctx, channelID)
			if subjectErr != nil {
				rctx.Logger().Info("Failed to build ABAC subject for render-decision search",
					mlog.String("resource_type", req.Resource.Type),
					mlog.String("resource_id", req.Resource.ID),
					mlog.Err(subjectErr),
				)
			}
		}
		if subjectErr != nil {
			record(action, renderDecisionOnError(action))
			continue
		}

		decision, evalErr := acs.AccessEvaluation(rctx, model.AccessRequest{
			Subject:  *subject,
			Resource: req.Resource,
			Action:   action,
		})
		if evalErr != nil {
			rctx.Logger().Debug("ABAC render-decision evaluation failed",
				mlog.String("action", action),
				mlog.String("resource_id", req.Resource.ID),
				mlog.Err(evalErr),
			)
			record(action, renderDecisionOnError(action))
			continue
		}
		record(action, model.RenderPermissionDecision{
			Allowed:   decision.Decision,
			Evaluated: true,
		})
	}

	return resp, nil
}

func (a *App) channelAccessExemptByID(rctx request.CTX, channelID string) bool {
	channel, appErr := a.GetChannel(rctx, channelID)
	if appErr != nil {
		return false
	}
	return channelAccessExempt(channel)
}

// renderDecisionOnError returns the conservative decision for an action whose
// subject build or PDP evaluation failed: fail closed (deny + generic reason)
// for security-sensitive actions, otherwise fall back to the inactive default.
func renderDecisionOnError(action string) model.RenderPermissionDecision {
	cfg := renderableABACActions[action]
	if cfg.FailClosedOnError {
		return model.RenderPermissionDecision{
			Allowed:   false,
			Evaluated: true,
			Reason:    model.RenderDecisionReasonRestrictedByPolicy,
		}
	}
	return model.RenderPermissionDecision{
		Allowed:   cfg.DefaultWhenInactive,
		Evaluated: true,
	}
}

// GetDelegatedAdminActionsForCurrentUser returns the registered admin actions
// the current session user is permitted to exercise, checking role grants in
// memory first and only consulting policy state for governed actions.
func (a *App) GetDelegatedAdminActionsForCurrentUser(rctx request.CTX) *model.DelegatedActionsResponse {
	resp := &model.DelegatedActionsResponse{
		Resource: model.Resource{
			Type: model.AccessControlPolicyTypePermission,
			ID:   "",
		},
		Results: []model.DelegatedAction{},
	}

	session := *rctx.Session()
	if session.IsUnrestricted() {
		for _, entry := range model.AccessControlActions {
			if !entry.Admin || entry.ResourceType != model.AccessControlPolicyTypePermission || len(entry.Permissions) == 0 {
				continue
			}
			resp.Results = append(resp.Results, model.DelegatedAction{
				Name:        entry.Name,
				Permissions: slices.Clone(entry.Permissions),
			})
		}
		return resp
	}

	type candidate struct {
		name            string
		rbacPermissions []string
		allPermissions  []string
	}

	var candidates []candidate
	var rbacActionNames []string
	for _, entry := range model.AccessControlActions {
		if !entry.Admin || entry.ResourceType != model.AccessControlPolicyTypePermission {
			continue
		}

		c := candidate{name: entry.Name}
		for _, permID := range entry.Permissions {
			granted, err := a.sessionHasPermissionToWithError(session, permID)
			if err != nil {
				rctx.Logger().Warn("Failed to evaluate role permissions for delegated admin action; treating as denied",
					mlog.String("action", entry.Name),
					mlog.String("permission", permID),
					mlog.Err(err),
				)
				continue
			}
			if granted {
				c.rbacPermissions = append(c.rbacPermissions, permID)
				c.allPermissions = append(c.allPermissions, permID)
			} else if entry.Grantable && permID != model.PermissionManageSystem.Id {
				c.allPermissions = append(c.allPermissions, permID)
			}
		}

		if len(c.allPermissions) == 0 {
			continue
		}
		candidates = append(candidates, c)
		if len(c.rbacPermissions) > 0 {
			rbacActionNames = append(rbacActionNames, c.name)
		}
	}

	if len(candidates) == 0 {
		return resp
	}

	if !a.AttributeBasedAccessControlActive() {
		if len(rbacActionNames) == 0 {
			return resp
		}

		const searchLimit = 1000
		governed := make(map[string]bool, len(rbacActionNames))
		remaining := slices.Clone(rbacActionNames)
		var cursor model.AccessControlPolicyCursor
		for len(remaining) > 0 {
			policies, total, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
				Type:    model.AccessControlPolicyTypePermission,
				Actions: remaining,
				Cursor:  cursor,
				Limit:   searchLimit,
			})
			if err != nil {
				rctx.Logger().Warn("Failed to check stored permission policies for delegated admin actions; treating as denied",
					mlog.Err(err),
				)
				return resp
			}
			for _, policy := range policies {
				for _, rule := range policy.Rules {
					if rule.Expression == "" {
						continue
					}
					for _, act := range rule.Actions {
						governed[act] = true
					}
				}
			}
			if len(policies) < searchLimit || int64(len(policies)) >= total {
				break
			}
			prevLen := len(remaining)
			remaining = slices.DeleteFunc(remaining, func(act string) bool {
				return governed[act]
			})
			if len(remaining) < prevLen {
				cursor = model.AccessControlPolicyCursor{}
				continue
			}
			lastID := policies[len(policies)-1].ID
			if lastID == cursor.ID {
				break
			}
			cursor.ID = lastID
		}

		for _, c := range candidates {
			if len(c.rbacPermissions) > 0 && !governed[c.name] {
				resp.Results = append(resp.Results, model.DelegatedAction{
					Name:        c.name,
					Permissions: c.rbacPermissions,
				})
			}
		}
		return resp
	}

	ctxSubject := rctx.Subject()
	if ctxSubject == nil {
		rctx.Logger().Warn("Missing request subject for delegated admin actions; treating as denied")
		return resp
	}
	if ctxSubject.ID != session.UserId {
		return resp
	}

	acs := a.Srv().Channels().AccessControl
	var subject model.Subject
	var subjectBuilt bool
	for _, c := range candidates {
		governed, appErr := acs.ActionHasPermissionPolicy(rctx, c.name)
		if appErr != nil {
			rctx.Logger().Warn("Failed to check permission policy for delegated admin action; treating as denied",
				mlog.String("action", c.name),
				mlog.Err(appErr),
			)
			continue
		}
		if !governed {
			if len(c.rbacPermissions) > 0 {
				resp.Results = append(resp.Results, model.DelegatedAction{
					Name:        c.name,
					Permissions: c.rbacPermissions,
				})
			}
			continue
		}

		if !subjectBuilt {
			subject = ctxSubject.WithResourceScope(nil)
			subjectBuilt = true
		}

		abac, evalErr := acs.AccessEvaluation(rctx, model.AccessRequest{
			Subject:  subject,
			Resource: resp.Resource,
			Action:   c.name,
		})
		if evalErr != nil {
			rctx.Logger().Warn("Failed to evaluate delegated admin action; treating as denied",
				mlog.String("action", c.name),
				mlog.Err(evalErr),
			)
			continue
		}
		if !abac.Decision {
			continue
		}

		allowed := c.allPermissions
		if abac.IsNoPolicy() {
			allowed = c.rbacPermissions
		}
		if len(allowed) > 0 {
			resp.Results = append(resp.Results, model.DelegatedAction{
				Name:        c.name,
				Permissions: allowed,
			})
		}
	}

	return resp
}
