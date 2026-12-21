// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"encoding/json"
	"errors"
	"maps"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// unknownLabel replaces a caller-supplied target or action that isn't registered, so metric
// labels stay bounded.
const unknownLabel = "_unknown"

// preparedCall is an admitted, validated call ready for the target.
type preparedCall struct {
	action   model.ActionDescriptor
	call     *model.ActionCall
	timeout  time.Duration
	onBehalf bool
}

// ExecuteAction validates the request against the target's action descriptor, calls the target's
// OnActionCall hook, and returns only the declared results. An AppError from the target is
// returned unchanged. A call that doesn't return within the action's timeout fails with
// ErrActionTimeout.
func (b *Bus) ExecuteAction(callerID string, req *model.ActionRequest, cause model.EventCause) (*model.ActionResponse, error) {
	if !b.isEnabled() {
		return nil, model.ErrEventBusDisabled
	}
	if req == nil || req.PluginID == "" || req.Action == "" {
		return nil, model.ErrActionNotFound.Wrapf("a plugin ID and an action are required")
	}
	if err := b.causes.ready(); err != nil {
		return nil, err
	}

	prepared, err := b.prepareCall(callerID, req, cause)
	if err != nil {
		target, action := req.PluginID, req.Action
		if _, ok := b.registry.action(target, action); !ok {
			target, action = unknownLabel, unknownLabel
		}
		b.metrics.IncrementPluginEventActionCall(callerID, target, action, ActionResultRefused)
		return nil, err
	}

	start := time.Now()
	resp, result, err := b.invokeAction(req, prepared)
	duration := time.Since(start)
	b.metrics.IncrementPluginEventActionCall(callerID, req.PluginID, req.Action, result)
	b.metrics.ObservePluginEventActionCallDuration(req.PluginID, req.Action, duration.Seconds())

	call := prepared.call
	if prepared.onBehalf {
		b.hooks.AuditActionOnBehalf(callerID, req.PluginID, req.Action, call.ActingUserID, call.TraceID, result)
	}
	if b.tracing() {
		b.trace("Called plugin action",
			mlog.String("caller", callerID),
			mlog.String("target", req.PluginID),
			mlog.String("action", req.Action),
			mlog.String("acting_user_id", call.ActingUserID),
			mlog.String("trace_id", call.TraceID),
			mlog.Int("hop", call.Hop),
			mlog.String("result", result),
			mlog.Duration("duration", duration),
		)
	}
	return resp, err
}

// prepareCall admits the call, checks the caller may make it as the requested user, and validates
// the inputs.
func (b *Bus) prepareCall(callerID string, req *model.ActionRequest, cause model.EventCause) (*preparedCall, error) {
	// The call is admitted and charged first, so an unauthorized or untracked call never reaches
	// the registry or the target.
	inherited, err := b.admitCall(callerID, req.PluginID, req.Action, cause)
	if err != nil {
		return nil, err
	}

	if _, err = b.callableAction(callerID, req); err != nil {
		return nil, err
	}
	actingUserID, actingAs, err := b.resolveActingUser(callerID, req, &inherited)
	if err != nil {
		return nil, err
	}
	// The target may have restarted during the lookup, so check again against what will get the call.
	action, err := b.callableAction(callerID, req)
	if err != nil {
		return nil, err
	}

	fields, err := model.ValidateActionInputs(action.Fields, req.Fields)
	if err != nil {
		return nil, model.ErrActionFieldsInvalid.Wrapf("%s/%s: %v", req.PluginID, req.Action, err)
	}
	if err = model.ValidateActionAttributes(req.Attributes); err != nil {
		return nil, model.ErrActionFieldsInvalid.Wrapf("%s/%s: %v", req.PluginID, req.Action, err)
	}
	if stuck := b.stuckActions.count(req.PluginID); stuck >= b.limits.MaxStuckActionCalls {
		return nil, b.refuse(callerID, limitTargetStuck, inherited.TraceID, inherited.Path, model.ErrActionTimeout.Wrapf("%s has %d calls past their timeout", req.PluginID, stuck))
	}

	callCause, err := b.causes.mint(causeClaims{
		Kind:         causeKindCall,
		ID:           model.NewId(),
		TraceID:      inherited.TraceID,
		Hop:          inherited.Hop,
		PluginID:     req.PluginID,
		OriginUserID: inherited.OriginUserID,
		OriginBy:     inherited.OriginBy,
		ExpiresAt:    inherited.ExpiresAt,
		Path:         inherited.Path,
	})
	if errors.Is(err, model.ErrEventCauseKeyUnavailable) {
		return nil, err
	} else if err != nil {
		return nil, model.ErrActionCallFailed.Wrapf("%v", err)
	}

	call := &model.ActionCall{
		Action:          action.Type,
		Fields:          fields,
		CallerPluginID:  callerID,
		ActingUserID:    actingUserID,
		Cause:           callCause,
		TraceID:         inherited.TraceID,
		Hop:             inherited.Hop,
		Attributes:      maps.Clone(req.Attributes),
		ActingAs:        actingAs,
		OriginUserID:    inherited.OriginUserID,
		OriginUserSetBy: inherited.OriginBy,
	}
	encoded, err := json.Marshal(call)
	if err != nil {
		return nil, model.ErrActionFieldsInvalid.Wrapf("%v", err)
	}
	if len(encoded) > model.ActionMaxBytes {
		return nil, model.ErrActionFieldsInvalid.Wrapf("encoded request exceeds %d bytes", model.ActionMaxBytes)
	}
	return &preparedCall{
		action:   action,
		call:     call,
		timeout:  b.actionTimeout(action, inherited),
		onBehalf: actingAs != model.ActingAsBot,
	}, nil
}

// invokeAction calls the target and filters its results. It returns the call's result for metrics.
func (b *Bus) invokeAction(req *model.ActionRequest, prepared *preparedCall) (*model.ActionResponse, string, error) {
	result, outcome, err := b.callOnActionCall(req.PluginID, prepared.call, prepared.timeout)
	if err != nil {
		return nil, outcome, err
	}

	var returned map[string]model.EventValue
	if result != nil {
		returned = result.Fields
	}
	filtered, err := model.FilterActionResults(prepared.action.Results, returned)
	if err != nil {
		return nil, ActionResultFailed, model.ErrActionResultInvalid.Wrapf("%s/%s: %v", req.PluginID, req.Action, err)
	}

	resp := &model.ActionResponse{Fields: filtered}
	encoded, err := json.Marshal(resp)
	if err != nil {
		return nil, ActionResultFailed, model.ErrActionResultInvalid.Wrapf("%v", err)
	}
	if len(encoded) > model.ActionMaxBytes {
		return nil, ActionResultFailed, model.ErrActionResultInvalid.Wrapf("%s/%s: encoded response exceeds %d bytes", req.PluginID, req.Action, model.ActionMaxBytes)
	}
	return resp, ActionResultOK, nil
}

// callableAction returns the target's action descriptor if the target can be called now and the
// caller is allowed to call it. A plugin may always call its own actions.
func (b *Bus) callableAction(callerID string, req *model.ActionRequest) (model.ActionDescriptor, error) {
	action, ok := b.registry.action(req.PluginID, req.Action)
	// A target still in OnActivate is listed but can't be called yet, so it counts as not active.
	if !ok || !b.hooks.IsActive(req.PluginID) || b.hooks.IsStarting(req.PluginID) || !b.hooks.Implements(req.PluginID, plugin.OnActionCallID) {
		return model.ActionDescriptor{}, model.ErrActionNotFound.Wrapf("%s/%s", req.PluginID, req.Action)
	}
	if callerID != req.PluginID && !action.IsCallerAllowed(callerID) {
		return model.ActionDescriptor{}, model.ErrActionCallerNotAllowed.Wrapf("%s may not call %s/%s", callerID, req.PluginID, req.Action)
	}
	return action, nil
}

// resolveActingUser returns the user the target sees. That is the caller's bot, unless the
// request names the chain's origin user. A caller with the admin grant may instead name any user:
// on a call that starts a chain, that user becomes the chain's origin in claims; on a call that
// continues one, the chain keeps its origin. The user must exist and be active.
func (b *Bus) resolveActingUser(callerID string, req *model.ActionRequest, claims *causeClaims) (string, model.ActingUserKind, error) {
	botUserID, err := b.hooks.BotUserID(callerID)
	if err != nil {
		return "", "", model.ErrActingUserRequired.Wrapf("%s: %v", callerID, err)
	}

	actingUserID := req.ActingUserID
	actingAs := model.ActingAsOriginUser
	switch {
	case actingUserID == "" || actingUserID == botUserID:
		actingUserID = botUserID
		actingAs = model.ActingAsBot
	case actingUserID == claims.OriginUserID:
	default:
		if err := b.admitActOnBehalf(callerID, actingUserID, claims.Path); err != nil {
			return "", "", err
		}
		if claims.Kind == causeKindRoot {
			claims.OriginUserID = actingUserID
			claims.OriginBy = callerID
		} else {
			actingAs = model.ActingAsGrantedUser
		}
	}

	if actingUserID == "" {
		return "", "", model.ErrActingUserRequired.Wrapf("%s has no bot", callerID)
	}
	if !b.hooks.UserIsActive(actingUserID) {
		return "", "", model.ErrActingUserInvalid.Wrapf("%s", actingUserID)
	}
	return actingUserID, actingAs, nil
}

// actionTimeout is the action's declared timeout, or the default. A call made while its
// delivery's OnEvent is still running is capped at the default, so OnEvent can return before the
// delivery times out. A call made with the delivery's cause after OnEvent returned, such as from
// work the subscriber queued, gets the declared timeout.
func (b *Bus) actionTimeout(action model.ActionDescriptor, cause causeClaims) time.Duration {
	if action.TimeoutSeconds <= 0 {
		return b.limits.ActionTimeout
	}
	declared := time.Duration(action.TimeoutSeconds) * time.Second
	if cause.Kind == causeKindDelivery && b.handling.count(cause.ID) > 0 {
		return min(declared, b.limits.ActionTimeout)
	}
	return declared
}

// callOnActionCall calls the target and waits up to timeout. Plugin RPC calls can't be cancelled,
// so after the timeout the call keeps running and counts as stuck for the target until it returns.
// The target's AppError is returned as is; any other error becomes ErrActionCallFailed. It also
// returns the call's result for metrics.
func (b *Bus) callOnActionCall(targetID string, call *model.ActionCall, timeout time.Duration) (*model.ActionResult, string, error) {
	type reply struct {
		result *model.ActionResult
		err    error
	}
	replies := make(chan reply, 1)
	go func() {
		result, err := b.hooks.OnActionCall(targetID, call)
		replies <- reply{result, err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-replies:
		if r.err == nil {
			return r.result, ActionResultOK, nil
		}
		if appErr, ok := errors.AsType[*model.AppError](r.err); ok {
			return nil, ActionResultTargetError, appErr
		}
		return nil, ActionResultFailed, model.ErrActionCallFailed.Wrapf("%s/%s: %v", targetID, call.Action, r.err)
	case <-timer.C:
		b.stuckActions.add(targetID, 1)
		go func() {
			if r := <-replies; r.err != nil {
				b.logger.Debug("Timed-out OnActionCall call returned an error", mlog.String("target", targetID), mlog.Err(r.err))
			}
			b.stuckActions.add(targetID, -1)
		}()
		return nil, ActionResultTimeout, model.ErrActionTimeout.Wrapf("%s/%s did not return within %s", targetID, call.Action, timeout)
	}
}
