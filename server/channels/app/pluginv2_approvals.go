// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

// pluginV2Target is the version of a plugin that is installed or declared in the registry.
type pluginV2Target struct {
	snapshot  contract.PermissionSnapshot
	manifest  *model.Manifest // nil for a plugin that is only in the registry
	active    bool
	sha       string
	enabled   bool
	installed bool
}

// pluginV2SnapshotForReview returns the permissions an admin decides about. ok is false for a v1
// plugin, unless the Operator runs it.
func (ch *Channels) pluginV2SnapshotForReview(manifest *model.Manifest) (snapshot contract.PermissionSnapshot, ok bool) {
	snapshot = pluginV2SnapshotFromManifest(manifest)
	if permissions, needsApproval := ch.installedPluginV2Permissions(manifest); needsApproval {
		snapshot.Permissions = permissions
		return snapshot, true
	}
	if ch.pluginV2OperatorStore() == nil {
		return snapshot, false
	}
	snapshot.Permissions = ch.operatorPermissions(manifest)
	return snapshot, true
}

func (a *App) pluginV2Targets() (map[string]pluginV2Target, error) {
	out := make(map[string]pluginV2Target)
	plugins, appErr := a.GetPlugins()
	if appErr != nil {
		return nil, appErr
	}
	add := func(infos []*model.PluginInfo, active bool) {
		for _, info := range infos {
			if info == nil {
				continue
			}
			snapshot, ok := a.ch.pluginV2SnapshotForReview(&info.Manifest)
			if !ok {
				continue
			}
			out[info.Id] = pluginV2Target{
				snapshot:  snapshot,
				manifest:  &info.Manifest,
				active:    active,
				sha:       snapshot.Permissions.PermissionsSHA256(),
				enabled:   a.ch.isPluginDesiredEnabled(&info.Manifest),
				installed: true,
			}
		}
	}
	add(plugins.Active, true)
	add(plugins.Inactive, false)

	if reg := a.Srv().PluginV2Registry(); reg != nil {
		for _, entry := range reg.List() {
			if entry == nil {
				continue
			}
			if _, ok := out[entry.PluginID]; ok {
				continue
			}
			permissions := manifestPermissionsFromRegistryEntry(entry)
			out[entry.PluginID] = pluginV2Target{
				snapshot: contract.PermissionSnapshot{Name: entry.PluginID, Permissions: permissions},
				active:   len(entry.Endpoints) > 0,
				sha:      permissions.PermissionsSHA256(),
			}
		}
	}
	return out, nil
}

func (ch *Channels) isPluginDesiredEnabled(manifest *model.Manifest) bool {
	enabled := false
	if state := ch.cfgSvc.Config().PluginSettings.PluginStates[strings.ToLower(manifest.Id)]; state != nil {
		enabled = state.Enable
	}
	if hasOverride, val := ch.getPluginStateOverride(manifest); hasOverride {
		enabled = val
	}
	return enabled
}

func (a *App) pluginV2ApprovalEvaluator(where string) (*contract.ConsentEvaluator, error) {
	if err := a.Srv().ensurePluginV2Services(); err != nil {
		return nil, model.NewAppError(where, "app.plugin.approvals.unavailable.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	eval := a.Srv().PluginV2ConsentEvaluator()
	if eval == nil {
		return nil, model.NewAppError(where, "app.plugin.approvals.unavailable.app_error", nil, "consent evaluator not initialized", http.StatusInternalServerError)
	}
	return eval, nil
}

// isWaiting reports whether an admin has to decide about a version that is not installed.
func isWaiting(rec contract.ApprovalRecord) bool {
	return rec.State == contract.ApprovalStatePending || !rec.RequestedAt.IsZero() ||
		(rec.State == contract.ApprovalStateApproved && isPrivilegedTier(rec.Tier) && !rec.PrivilegedAcknowledged)
}

// isPrivilegedTier counts a tier it does not know as Privileged.
func isPrivilegedTier(tier contract.RiskTier) bool {
	return tier != contract.TierStandard && tier != contract.TierElevated
}

// ListPluginV2Approvals returns each plugin's installed version, and other versions that are
// approved or waiting for approval. It does not change any approval.
func (a *App) ListPluginV2Approvals(ctx context.Context) ([]*model.PluginV2ApprovalStatus, error) {
	eval, err := a.pluginV2ApprovalEvaluator("ListPluginV2Approvals")
	if err != nil {
		return nil, err
	}
	listErr := func(err error) error {
		return model.NewAppError("ListPluginV2Approvals", "app.plugin.approvals.list.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	targets, err := a.pluginV2Targets()
	if err != nil {
		return nil, err
	}
	records, err := eval.ListAllApprovals(ctx)
	if err != nil {
		return nil, listErr(err)
	}
	latest, err := eval.Store().ListLatestEvents(ctx)
	if err != nil {
		return nil, listErr(err)
	}
	counts, err := eval.Store().CountEvents(ctx)
	if err != nil {
		return nil, listErr(err)
	}

	b := pluginV2StatusBuilder{
		eval:              eval,
		now:               time.Now().UTC(),
		allowPrivileged:   model.SafeDereference(a.Config().PluginSettings.AllowPrivilegedPlugins),
		historyCounts:     counts,
		latest:            make(map[[3]string]contract.ApprovalEvent, len(latest)),
		recordsByPluginID: make(map[string][]contract.ApprovalRecord),
	}
	for _, ev := range latest {
		b.latest[[3]string{ev.PluginID, ev.PermissionsSHA256, ev.Event}] = ev
	}
	for _, rec := range records {
		b.recordsByPluginID[rec.PluginID] = append(b.recordsByPluginID[rec.PluginID], rec)
	}

	out := []*model.PluginV2ApprovalStatus{}
	for pluginID, target := range targets {
		out = append(out, b.installed(pluginID, target))
	}
	for pluginID, recs := range b.recordsByPluginID {
		target, hasTarget := targets[pluginID]
		shown := hasTarget
		for _, rec := range recs {
			if (hasTarget && rec.PermissionsSHA256 == target.sha) || (!isWaiting(rec) && !rec.IsValidAt(b.now)) {
				continue
			}
			out = append(out, b.other(rec, target))
			shown = true
		}
		// Keep the history of a removed plugin reachable.
		if !shown {
			newest := slices.MaxFunc(recs, func(x, y contract.ApprovalRecord) int { return x.ApprovedAt.Compare(y.ApprovedAt) })
			out = append(out, b.other(newest, target))
		}
	}

	slices.SortFunc(out, func(x, y *model.PluginV2ApprovalStatus) int {
		installedFirst := 0
		if x.Installed != y.Installed {
			installedFirst = 1
			if x.Installed {
				installedFirst = -1
			}
		}
		return cmp.Or(
			strings.Compare(x.PluginID, y.PluginID),
			installedFirst,
			cmp.Compare(y.ApprovedAt, x.ApprovedAt),
			strings.Compare(x.PermissionsSHA256, y.PermissionsSHA256),
		)
	})
	return out, nil
}

type pluginV2StatusBuilder struct {
	eval              *contract.ConsentEvaluator
	now               time.Time
	allowPrivileged   bool
	historyCounts     map[string]int
	latest            map[[3]string]contract.ApprovalEvent // plugin ID, hash, event
	recordsByPluginID map[string][]contract.ApprovalRecord
}

func (b *pluginV2StatusBuilder) installed(pluginID string, target pluginV2Target) *model.PluginV2ApprovalStatus {
	var rec *contract.ApprovalRecord
	for _, r := range b.recordsByPluginID[pluginID] {
		if r.PermissionsSHA256 == target.sha {
			rec = &r
			break
		}
	}

	st := b.status(pluginID, target.sha, target.snapshot, rec)
	st.Installed = target.installed
	st.Enabled = target.enabled
	st.Active = target.active
	if target.manifest != nil && target.manifest.Permissions != nil {
		st.QPSLimit = target.manifest.Permissions.QPSLimit
	}
	decision := b.eval.Preview(target.snapshot.Permissions)
	st.Allowed = decision.Allowed
	switch {
	case st.Allowed && st.State == model.PluginV2ApprovalStatePending:
		st.State = model.PluginV2ApprovalStateApproved
		st.StateSource = contract.ApprovalSourceAutomatic
	case !st.Allowed && st.State == model.PluginV2ApprovalStateApproved && decision.Reason != contract.ReasonPrivilegedDisabled:
		st.State = model.PluginV2ApprovalStatePending
	}

	switch {
	case st.State == model.PluginV2ApprovalStatePending:
		b.compare(st, target.snapshot, target)
	case rec != nil:
		if rec.PluginVersion != "" && rec.PluginVersion != target.snapshot.Version {
			st.ApprovedVersion = rec.PluginVersion
		}
		for _, p := range st.Permissions {
			if approved := rec.Justifications[p.Key]; approved != "" && approved != p.Justification {
				p.ApprovedJustification = approved
			}
		}
	}
	return st
}

// other describes a version that is not installed.
func (b *pluginV2StatusBuilder) other(rec contract.ApprovalRecord, target pluginV2Target) *model.PluginV2ApprovalStatus {
	st := b.status(rec.PluginID, rec.PermissionsSHA256, rec.Snapshot(), &rec)
	if isWaiting(rec) {
		st.State = model.PluginV2ApprovalStatePending
		b.compare(st, rec.Snapshot(), target)
	}
	st.Allowed = st.State == model.PluginV2ApprovalStateApproved && st.BlockedReason == ""
	return st
}

func (b *pluginV2StatusBuilder) status(pluginID, sha string, snapshot contract.PermissionSnapshot, rec *contract.ApprovalRecord) *model.PluginV2ApprovalStatus {
	tier := contract.ClassifyRiskTier(snapshot.Permissions)
	if rec != nil && snapshot.Permissions.PluginID == "" {
		tier = rec.Tier
	}
	st := &model.PluginV2ApprovalStatus{
		PluginID:          pluginID,
		Name:              cmp.Or(snapshot.Name, pluginID),
		Version:           snapshot.Version,
		RiskTier:          string(tier),
		PermissionsSHA256: sha,
		IsolationLevel:    string(snapshot.Permissions.IsolationLevel),
		Permissions:       pluginV2PermissionsToModel(snapshot),
		State:             model.PluginV2ApprovalStatePending,
		ReviewDigest:      snapshot.ReviewDigest(),
		HistoryCount:      b.historyCounts[pluginID],
	}
	if isPrivilegedTier(tier) && !b.allowPrivileged {
		st.BlockedReason = model.PluginV2BlockedPrivilegedDisabled
	}
	if rec == nil {
		return st
	}

	switch {
	case rec.Revoked:
		st.State = model.PluginV2ApprovalStateRevoked
	case rec.State == contract.ApprovalStatePending:
		return st
	case !rec.IsValidAt(b.now):
		st.State = model.PluginV2ApprovalStateExpired
	case isPrivilegedTier(tier) && !rec.PrivilegedAcknowledged:
		return st
	default:
		st.State = model.PluginV2ApprovalStateApproved
	}
	st.StateSource = rec.ApprovalSource
	st.ApprovedBy = rec.ApprovedBy
	st.ApprovedByUsername = b.latest[[3]string{pluginID, sha, contract.ApprovalEventApproved}].ActorUsername
	st.ApprovedAt = unixMilli(rec.ApprovedAt)
	st.ExpiresAt = unixMilli(rec.ExpiresAt)
	if rec.Revoked {
		if ev, ok := b.latest[[3]string{pluginID, sha, contract.ApprovalEventRevoked}]; ok {
			st.RevokedBy = ev.ActorID
			st.RevokedByUsername = ev.ActorUsername
			st.RevokedSource = ev.Source
			st.RevokedAt = unixMilli(ev.CreatedAt)
		}
	}
	return st
}

// compare marks what a version adds and removes. It compares to the installed version when that
// one is approved, because it is what runs now, and otherwise to the last approved version.
func (b *pluginV2StatusBuilder) compare(st *model.PluginV2ApprovalStatus, snapshot contract.PermissionSnapshot, target pluginV2Target) {
	var base *contract.PermissionSnapshot
	var newest time.Time
	for _, rec := range b.recordsByPluginID[st.PluginID] {
		if rec.PermissionsSHA256 == st.PermissionsSHA256 || !rec.IsValidAt(b.now) || rec.Permissions.PluginID == "" {
			continue
		}
		if rec.PermissionsSHA256 == target.sha {
			base = &target.snapshot
			break
		}
		if base == nil || rec.ApprovedAt.After(newest) {
			approved := rec.Snapshot()
			base, newest = &approved, rec.ApprovedAt
		}
	}
	if base == nil {
		return
	}
	st.ComparedToVersion = base.Version
	st.Permissions = comparePluginV2Permissions(pluginV2PermissionsToModel(*base), pluginV2PermissionsToModel(snapshot))
}

func comparePluginV2Permissions(before, after []*model.PluginV2Permission) []*model.PluginV2Permission {
	previous := make(map[string]*model.PluginV2Permission, len(before))
	for _, p := range before {
		previous[p.Key] = p
	}
	out := slices.Clone(after)
	for _, p := range after {
		old, ok := previous[p.Key]
		if !ok {
			p.Change = model.PluginV2PermissionAdded
			continue
		}
		delete(previous, p.Key)
		p.Change = model.PluginV2PermissionUnchanged
		p.AddedValues = valuesNotIn(p.Values, old.Values)
		p.RemovedValues = valuesNotIn(old.Values, p.Values)
		if len(p.AddedValues) > 0 || len(p.RemovedValues) > 0 {
			p.Change = model.PluginV2PermissionChanged
		}
		if old.Justification != p.Justification {
			p.ApprovedJustification = old.Justification
		}
	}
	for _, p := range before {
		if _, removed := previous[p.Key]; removed {
			p.Change = model.PluginV2PermissionRemoved
			out = append(out, p)
		}
	}
	return out
}

func valuesNotIn(values, other []string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool { return slices.Contains(other, v) })
}

func pluginV2PermissionsToModel(snapshot contract.PermissionSnapshot) []*model.PluginV2Permission {
	out := []*model.PluginV2Permission{}
	for _, p := range contract.ListPermissions(snapshot.Permissions) {
		out = append(out, &model.PluginV2Permission{
			Key:           p.Key,
			Tier:          string(p.Tier),
			Values:        p.Values,
			Justification: snapshot.Justifications[p.Key],
		})
	}
	return out
}

func unixMilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// ApprovePluginV2PermissionsFromAPI approves one plugin version after checking that it is still
// what the admin reviewed. The event is nil when the version was already approved.
func (a *App) ApprovePluginV2PermissionsFromAPI(ctx context.Context, pluginID string, actor contract.ApprovalActor, req *model.PluginV2ApproveRequest) (*model.PluginV2ApprovalStatus, *model.PluginV2ApprovalEvent, error) {
	const where = "ApprovePluginV2PermissionsFromAPI"
	eval, err := a.pluginV2ApprovalEvaluator(where)
	if err != nil {
		return nil, nil, err
	}
	sha := strings.ToLower(strings.TrimSpace(req.PermissionsSHA256))
	if !isValidSHA256Hex(sha) {
		return nil, nil, model.NewAppError(where, "api.plugin.approval.invalid_sha.app_error", nil, "", http.StatusBadRequest)
	}
	if req.ReviewDigest == "" {
		return nil, nil, model.NewAppError(where, "api.plugin.approval.missing_review_digest.app_error", nil, "", http.StatusBadRequest)
	}
	now := time.Now().UTC()
	var expiresAt time.Time
	if req.ExpiresAt != 0 {
		expiresAt = time.UnixMilli(req.ExpiresAt).UTC()
		if !expiresAt.After(now) {
			return nil, nil, model.NewAppError(where, "api.plugin.approval.invalid_expiry.app_error", nil, "", http.StatusBadRequest)
		}
	}

	_, event, err := eval.UpdateApproval(ctx, pluginID, sha, func(current *contract.ApprovalRecord) (contract.ApprovalRecord, error) {
		// Read the installed version here, inside the transaction, so nothing can replace it after the checks.
		targets, targetsErr := a.pluginV2Targets()
		if targetsErr != nil {
			return contract.ApprovalRecord{}, targetsErr
		}
		target, ok := targets[pluginID]
		snapshot := target.snapshot
		if !ok || target.sha != sha {
			if current == nil || !isWaiting(*current) {
				if current != nil && current.IsValidAt(now) {
					return *current, nil
				}
				return contract.ApprovalRecord{}, model.NewAppError(where, "api.plugin.approval.not_waiting.app_error", nil, "", http.StatusNotFound)
			}
			target = pluginV2Target{}
			snapshot = current.Snapshot()
		}
		if snapshot.Permissions.PermissionsSHA256() != sha || snapshot.ReviewDigest() != req.ReviewDigest {
			return contract.ApprovalRecord{}, model.NewAppError(where, "api.plugin.approval.changed.app_error", nil, "", http.StatusConflict)
		}

		tier := contract.ClassifyRiskTier(snapshot.Permissions)
		privileged := isPrivilegedTier(tier)
		signOff := contract.SignOffConfirmed
		if privileged {
			if !model.SafeDereference(a.Config().PluginSettings.AllowPrivilegedPlugins) {
				return contract.ApprovalRecord{}, model.NewAppError(where, "api.plugin.approval.privileged_disabled.app_error", nil, "", http.StatusForbidden)
			}
			if req.ConfirmPluginID != pluginID {
				return contract.ApprovalRecord{}, model.NewAppError(where, "api.plugin.approval.confirm_mismatch.app_error", map[string]any{"Id": pluginID}, "", http.StatusBadRequest)
			}
			signOff = contract.SignOffTypedPluginID
		}
		// Installs check this too, but a plugin may have been installed before the rule existed.
		if target.manifest != nil && target.manifest.IsV2() {
			if missing := contract.MissingJustifications(snapshot.Permissions, snapshot.Justifications); len(missing) > 0 {
				return contract.ApprovalRecord{}, model.NewAppError(where, "api.plugin.approval.justification_missing.app_error", map[string]any{
					"Name": cmp.Or(snapshot.Name, pluginID),
					"Keys": strings.Join(missing, ", "),
				}, "", http.StatusBadRequest)
			}
		}

		if current != nil && current.IsValidAt(now) && current.Tier == tier && current.ExpiresAt.Equal(expiresAt) && (current.PrivilegedAcknowledged || !privileged) {
			return *current, nil
		}
		return contract.ApprovalRecord{
			PluginID:               pluginID,
			PermissionsSHA256:      sha,
			State:                  contract.ApprovalStateApproved,
			Tier:                   tier,
			IsolationLevel:         snapshot.Permissions.IsolationLevel,
			ApprovedBy:             actor.ID,
			ApprovedByUsername:     actor.Username,
			ApprovedAt:             now,
			ExpiresAt:              expiresAt,
			PrivilegedAcknowledged: privileged,
			ApprovalSource:         actor.Source,
			SignOff:                signOff,
			PluginName:             snapshot.Name,
			PluginVersion:          snapshot.Version,
			Permissions:            snapshot.Permissions,
			Justifications:         snapshot.Justifications,
		}, nil
	})
	if err != nil {
		if refusal, ok := errors.AsType[*model.AppError](err); ok {
			return nil, nil, refusal
		}
		return nil, nil, model.NewAppError(where, "app.plugin.approvals.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if event != nil {
		a.Srv().pluginV2ApprovalChanged(pluginID, sha, contract.ApprovalEventApproved)
	}
	if rt := a.ch.GetPluginRuntime(); rt != nil {
		rt.V2().runners.allowAnotherSwitch(pluginID)
	}

	statuses, err := a.ListPluginV2Approvals(ctx)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(statuses, func(st *model.PluginV2ApprovalStatus) bool {
		return st.PluginID == pluginID && st.PermissionsSHA256 == sha
	})
	if i < 0 {
		return nil, nil, model.NewAppError(where, "api.plugin.approval.not_waiting.app_error", nil, "", http.StatusNotFound)
	}
	return statuses[i], pluginV2EventToModel(event), nil
}

// RevokePluginV2Permissions revokes one version, or all versions when sha is empty, and stops the
// plugin on every node if the installed version is affected.
func (s *Server) RevokePluginV2Permissions(ctx context.Context, pluginID, sha string, actor contract.ApprovalActor) ([]*model.PluginV2ApprovalEvent, error) {
	if err := s.ensurePluginV2Services(); err != nil {
		return nil, err
	}
	events, err := s.PluginV2ConsentEvaluator().RevokeApprovalBy(ctx, pluginID, sha, actor)
	if err != nil {
		return nil, err
	}
	if len(events) > 0 {
		s.pluginV2ApprovalChanged(pluginID, sha, contract.ApprovalEventRevoked)
	}
	out := make([]*model.PluginV2ApprovalEvent, 0, len(events))
	for i := range events {
		out = append(out, pluginV2EventToModel(&events[i]))
	}
	return out, nil
}

// GetPluginV2ApprovalHistory returns a page of a plugin's approval history, newest first.
func (a *App) GetPluginV2ApprovalHistory(ctx context.Context, pluginID, before string, limit int) ([]*model.PluginV2ApprovalEvent, error) {
	eval, err := a.pluginV2ApprovalEvaluator("GetPluginV2ApprovalHistory")
	if err != nil {
		return nil, err
	}
	events, err := eval.Store().ListEvents(ctx, pluginID, before, limit)
	if err != nil {
		return nil, model.NewAppError("GetPluginV2ApprovalHistory", "app.plugin.approvals.history.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	out := make([]*model.PluginV2ApprovalEvent, 0, len(events))
	for i := range events {
		out = append(out, pluginV2EventToModel(&events[i]))
	}
	return out, nil
}

func pluginV2EventToModel(ev *contract.ApprovalEvent) *model.PluginV2ApprovalEvent {
	if ev == nil {
		return nil
	}
	return &model.PluginV2ApprovalEvent{
		ID:                ev.ID,
		PluginID:          ev.PluginID,
		Name:              cmp.Or(ev.PluginName, ev.PluginID),
		Version:           ev.PluginVersion,
		PermissionsSHA256: ev.PermissionsSHA256,
		Event:             ev.Event,
		Source:            ev.Source,
		SignOff:           ev.SignOff,
		ActorID:           ev.ActorID,
		ActorUsername:     ev.ActorUsername,
		CreatedAt:         unixMilli(ev.CreatedAt),
		ExpiresAt:         unixMilli(ev.ExpiresAt),
		RiskTier:          string(ev.Tier),
		Permissions:       pluginV2PermissionsToModel(contract.PermissionSnapshot{Permissions: ev.Permissions, Justifications: ev.Justifications}),
	}
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
