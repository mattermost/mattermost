// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/exchange"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/owners"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/policy"
)

const (
	wiPolicyUsageWindow     = 7 * 24 * time.Hour
	wiPolicyPositionStep    = 10
	wiMaxPolicyLifetimeSecs = 3600
	wiDraftPolicyID         = "draft"
)

type workloadPolicyView struct {
	*model.WorkloadPolicy
	ReportOnlyRefusals int64 `json:"report_only_refusals"`
}

type workloadPolicyTestRequest struct {
	Policy      *model.WorkloadPolicy `json:"policy"`
	IdentityIDs []string              `json:"identity_ids"`
	TargetKind  model.TargetKind      `json:"target_kind"`
}

type workloadPolicyTestRow struct {
	IdentityID      string                       `json:"identity_id"`
	IdentityName    string                       `json:"identity_name"`
	Status          model.WorkloadIdentityStatus `json:"status"`
	ProjectedStatus model.WorkloadIdentityStatus `json:"projected_status,omitempty"`
	ProjectedReason string                       `json:"projected_reason,omitempty"`
	MethodWarnings  []string                     `json:"method_warnings,omitempty"`
	PolicyID        string                       `json:"policy_id,omitempty"`
	PolicyName      string                       `json:"policy_name,omitempty"`
	PolicyMode      model.WorkloadPolicyMode     `json:"policy_mode,omitempty"`
	IsDraft         bool                         `json:"is_draft"`
}

func nextWorkloadPolicyPosition(policies []*model.WorkloadPolicy) int {
	next := wiPolicyPositionStep
	for _, pol := range policies {
		if !pol.BuiltIn && pol.Position >= next {
			next = pol.Position + wiPolicyPositionStep
		}
	}
	return next
}

func withDraftWorkloadPolicy(policies []*model.WorkloadPolicy, draft *model.WorkloadPolicy) []*model.WorkloadPolicy {
	out := make([]*model.WorkloadPolicy, 0, len(policies)+1)
	replaced := false
	for _, pol := range policies {
		if draft.ID != "" && pol.ID == draft.ID {
			out = append(out, draft)
			replaced = true
			continue
		}
		out = append(out, pol)
	}
	if !replaced {
		if draft.ID == "" {
			draft.ID = wiDraftPolicyID
			draft.Position = nextWorkloadPolicyPosition(policies)
		}
		out = append(out, draft)
	}
	return out
}

func validateWorkloadPolicy(pol *model.WorkloadPolicy) error {
	if strings.TrimSpace(pol.Name) == "" {
		return fmt.Errorf("name is required")
	}
	switch pol.Mode {
	case model.WorkloadPolicyModeEnforce, model.WorkloadPolicyModeReportOnly, model.WorkloadPolicyModeOff:
	default:
		return fmt.Errorf("mode must be enforce, report_only or off")
	}

	sel := pol.AppliesTo
	if !sel.All && len(sel.Labels) == 0 && len(sel.OwnerGroups) == 0 && len(sel.TargetKinds) == 0 {
		return fmt.Errorf("choose which identities this policy applies to")
	}
	for _, k := range sel.TargetKinds {
		if !k.Valid() {
			return fmt.Errorf("unknown target kind %q", k)
		}
	}

	if len(pol.AllowedMethodTypes) == 0 {
		return fmt.Errorf("allow at least one authentication method")
	}
	for _, m := range pol.AllowedMethodTypes {
		switch m {
		case model.WorkloadAuthMethodOIDCFederation,
			model.WorkloadAuthMethodClientCredentials,
			model.WorkloadAuthMethodStaticToken,
			model.WorkloadAuthMethodWebhookSecret:
		default:
			return fmt.Errorf("unknown method type %q", m)
		}
	}
	if err := policy.ValidateCIDRs(pol.AllowedCIDRs); err != nil {
		return err
	}

	if len(pol.AllowedTargetKinds) == 0 {
		return fmt.Errorf("allow at least one target")
	}
	for _, k := range pol.AllowedTargetKinds {
		if !k.Valid() {
			return fmt.Errorf("unknown target kind %q", k)
		}
	}

	if pol.StaticRules.MaxAgeDays < 0 {
		return fmt.Errorf("maximum credential age cannot be negative")
	}

	tr := pol.TokenRules
	if tr.DefaultLifetimeSecs < int(exchange.MinTokenLifetime.Seconds()) {
		return fmt.Errorf("default token lifetime must be at least %d seconds", int(exchange.MinTokenLifetime.Seconds()))
	}
	if tr.MaxLifetimeSecs > wiMaxPolicyLifetimeSecs {
		return fmt.Errorf("maximum token lifetime cannot exceed %d seconds", wiMaxPolicyLifetimeSecs)
	}
	if tr.MaxLifetimeSecs < tr.DefaultLifetimeSecs {
		return fmt.Errorf("maximum token lifetime must not be shorter than the default")
	}
	if tr.MaxConcurrentTokens < 0 {
		return fmt.Errorf("concurrent tokens cannot be negative")
	}

	if pol.OwnerRules.MinOwners < 1 {
		return fmt.Errorf("minimum owners must be at least 1")
	}
	if pol.OwnerRules.GracePeriodDays < 0 {
		return fmt.Errorf("grace period cannot be negative")
	}
	return nil
}

func listWorkloadPolicies(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	if err := c.App.EnsureWorkloadIdentityDefaultPolicy(c.AppContext); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	policies, err := ws.ListPolicies(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	counts, err := ws.CountReportOnlyRefusalsByPolicy(c.AppContext, time.Now().Add(-wiPolicyUsageWindow).UnixMilli())
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]workloadPolicyView, 0, len(policies))
	for _, pol := range policies {
		out = append(out, workloadPolicyView{WorkloadPolicy: pol, ReportOnlyRefusals: counts[pol.ID]})
	}
	writeWIJSON(w, http.StatusOK, out)
}

func createWorkloadPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	var in model.WorkloadPolicy
	if !decodeWIJSON(w, r, &in) {
		return
	}
	if err := c.App.EnsureWorkloadIdentityDefaultPolicy(c.AppContext); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	policies, err := ws.ListPolicies(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := model.GetMillis()
	in.ID = model.NewId()
	in.BuiltIn = false
	in.Position = nextWorkloadPolicyPosition(policies)
	in.CreatedBy = c.AppContext.Session().UserId
	in.CreatedAt = now
	in.UpdatedAt = now
	if err := validateWorkloadPolicy(&in); err != nil {
		writeWIErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ws.CreatePolicy(c.AppContext, &in); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c.App.WorkloadIdentityInvalidateAllBotSessions(c.AppContext)
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadPolicyCreate, c.AppContext.Session().UserId, map[string]any{
		"policy_id": in.ID,
	})
	writeWIJSON(w, http.StatusCreated, &in)
}

func getWorkloadPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	_ = c.App.EnsureWorkloadIdentityDefaultPolicy(c.AppContext)
	pol, err := c.App.Srv().Store().WorkloadIdentity().GetPolicy(c.AppContext, mux.Vars(r)["policy_id"])
	if err != nil {
		writeWIStoreErr(w, err, "policy not found")
		return
	}
	writeWIJSON(w, http.StatusOK, pol)
}

func updateWorkloadPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	_ = c.App.EnsureWorkloadIdentityDefaultPolicy(c.AppContext)
	ws := c.App.Srv().Store().WorkloadIdentity()
	existing, err := ws.GetPolicy(c.AppContext, mux.Vars(r)["policy_id"])
	if err != nil {
		writeWIStoreErr(w, err, "policy not found")
		return
	}
	var in model.WorkloadPolicy
	if !decodeWIJSON(w, r, &in) {
		return
	}
	in.ID = existing.ID
	in.BuiltIn = existing.BuiltIn
	if existing.BuiltIn || in.Position <= 0 {
		in.Position = existing.Position
	}
	in.CreatedBy = existing.CreatedBy
	in.CreatedAt = existing.CreatedAt
	in.UpdatedAt = model.GetMillis()
	if existing.BuiltIn {
		in.Name = existing.Name
		in.AppliesTo = existing.AppliesTo
	}
	if err := validateWorkloadPolicy(&in); err != nil {
		writeWIErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ws.UpdatePolicy(c.AppContext, &in); err != nil {
		writeWIStoreErr(w, err, "policy not found")
		return
	}
	c.App.WorkloadIdentityInvalidateAllBotSessions(c.AppContext)
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadPolicyUpdate, c.AppContext.Session().UserId, map[string]any{
		"policy_id": in.ID,
	})
	writeWIJSON(w, http.StatusOK, &in)
}

func deleteWorkloadPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	id := mux.Vars(r)["policy_id"]
	ws := c.App.Srv().Store().WorkloadIdentity()
	existing, err := ws.GetPolicy(c.AppContext, id)
	if err != nil {
		writeWIStoreErr(w, err, "policy not found")
		return
	}
	if existing.BuiltIn {
		writeWIErr(w, http.StatusConflict, "the built-in Default policy cannot be deleted")
		return
	}
	if err := ws.DeletePolicy(c.AppContext, id); err != nil {
		writeWIStoreErr(w, err, "policy not found")
		return
	}
	c.App.WorkloadIdentityInvalidateAllBotSessions(c.AppContext)
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadPolicyDelete, c.AppContext.Session().UserId, map[string]any{
		"policy_id": id,
	})
	w.WriteHeader(http.StatusNoContent)
}

func testWorkloadPolicies(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	var req workloadPolicyTestRequest
	if !decodeWIJSON(w, r, &req) {
		return
	}
	_ = c.App.EnsureWorkloadIdentityDefaultPolicy(c.AppContext)
	ws := c.App.Srv().Store().WorkloadIdentity()
	policies, err := ws.ListPolicies(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Policy != nil {
		policies = withDraftWorkloadPolicy(policies, req.Policy)
	}

	var identities []*model.WorkloadIdentity
	if len(req.IdentityIDs) == 0 {
		identities, err = ws.ListIdentities(c.AppContext)
	} else {
		identities = make([]*model.WorkloadIdentity, 0, len(req.IdentityIDs))
		for _, id := range req.IdentityIDs {
			ident, gErr := ws.GetIdentity(c.AppContext, id)
			if gErr != nil {
				err = gErr
				break
			}
			identities = append(identities, ident)
		}
	}
	if err != nil {
		writeWIStoreErr(w, err, "identity not found")
		return
	}

	target := req.TargetKind
	if target == "" {
		target = model.TargetKindBotLogin
	}
	now := model.GetMillis()
	rows := make([]workloadPolicyTestRow, 0, len(identities))
	for _, id := range identities {
		pol, pErr := c.App.WorkloadIdentityDecidingPolicy(c.AppContext, policies, id, target)
		if pErr != nil {
			writeWIErr(w, http.StatusInternalServerError, pErr.Error())
			return
		}
		row := workloadPolicyTestRow{IdentityID: id.ID, IdentityName: id.Name, Status: id.Status, ProjectedStatus: id.Status}
		if pol != nil {
			row.PolicyID = pol.ID
			row.PolicyName = pol.Name
			row.PolicyMode = pol.Mode
			row.IsDraft = req.Policy != nil && pol.ID == req.Policy.ID

			// Project owner liveness impact under the deciding policy.
			if idOwners, oErr := ws.ListOwners(c.AppContext, id.ID); oErr == nil {
				activeOwners := 0
				for _, o := range idOwners {
					if u, uErr := c.App.GetUser(c.AppContext, o.UserID); uErr == nil && u != nil && u.DeleteAt == 0 {
						activeOwners++
					}
				}
				proj := owners.Evaluate(owners.Input{
					Status:           id.Status,
					StatusReason:     id.StatusReason,
					SuspendedByAdmin: id.SuspendedByAdmin,
					DegradedSince:    id.DegradedSince,
					ActiveOwners:     activeOwners,
					TotalOwners:      len(idOwners),
					Rules:            pol.OwnerRules,
					NowMillis:        now,
				})
				row.ProjectedStatus = proj.Status
				row.ProjectedReason = proj.Reason
			}

			// Check if any enabled auth methods would be disallowed under this policy.
			if len(pol.AllowedMethodTypes) > 0 {
				allowed := make(map[model.WorkloadAuthMethodType]struct{}, len(pol.AllowedMethodTypes))
				for _, mt := range pol.AllowedMethodTypes {
					allowed[mt] = struct{}{}
				}
				if methods, mErr := ws.ListMethodsByIdentity(c.AppContext, id.ID); mErr == nil {
					for _, m := range methods {
						if !m.Enabled {
							continue
						}
						if _, ok := allowed[m.Type]; !ok {
							row.MethodWarnings = append(row.MethodWarnings, fmt.Sprintf("%s (%s) not allowed", m.Name, m.Type))
						}
					}
				}
			}
		}
		rows = append(rows, row)
	}
	writeWIJSON(w, http.StatusOK, rows)
}
