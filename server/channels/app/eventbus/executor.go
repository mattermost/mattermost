// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"encoding/json"
	"errors"
	"maps"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

// ExecuteAction validates the request against the target's action descriptor, calls the target's
// OnActionCall hook, and returns only the declared results. An AppError from the target is
// returned unchanged.
func (b *Bus) ExecuteAction(callerID string, req *model.ActionRequest, cause model.EventCause) (*model.ActionResponse, error) {
	if !b.isEnabled() {
		return nil, model.ErrEventBusDisabled
	}
	if req == nil || req.PluginID == "" || req.Action == "" {
		return nil, model.ErrActionNotFound.Wrapf("a plugin ID and an action are required")
	}

	// The call is admitted and charged first, so an unauthorized or untracked call never reaches
	// the registry or the target.
	inherited, err := b.admitCall(callerID, req.PluginID, req.Action, cause)
	if err != nil {
		return nil, err
	}

	if _, err := b.callableAction(callerID, req); err != nil {
		return nil, err
	}
	actingUserID, err := b.resolveActingUser(callerID, req, inherited)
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

	callCause, err := b.causes.mint(causeClaims{
		Kind:         causeKindCall,
		ID:           model.NewId(),
		TraceID:      inherited.TraceID,
		Hop:          inherited.Hop,
		PluginID:     req.PluginID,
		OriginUserID: inherited.OriginUserID,
		ExpiresAt:    inherited.ExpiresAt,
		Path:         inherited.Path,
	})
	if err != nil {
		return nil, model.ErrActionCallFailed.Wrapf("%v", err)
	}

	call := &model.ActionCall{
		Action:         action.Type,
		Fields:         fields,
		CallerPluginID: callerID,
		ActingUserID:   actingUserID,
		Cause:          callCause,
		TraceID:        inherited.TraceID,
		Hop:            inherited.Hop,
		Attributes:     maps.Clone(req.Attributes),
	}
	encoded, err := json.Marshal(call)
	if err != nil {
		return nil, model.ErrActionFieldsInvalid.Wrapf("%v", err)
	}
	if len(encoded) > model.ActionMaxBytes {
		return nil, model.ErrActionFieldsInvalid.Wrapf("encoded request exceeds %d bytes", model.ActionMaxBytes)
	}

	result, err := b.hooks.OnActionCall(req.PluginID, call)
	if err != nil {
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			return nil, appErr
		}
		return nil, model.ErrActionCallFailed.Wrapf("%s/%s: %v", req.PluginID, req.Action, err)
	}

	var returned map[string]model.EventValue
	if result != nil {
		returned = result.Fields
	}
	filtered, err := model.FilterActionResults(action.Results, returned)
	if err != nil {
		return nil, model.ErrActionResultInvalid.Wrapf("%s/%s: %v", req.PluginID, req.Action, err)
	}

	resp := &model.ActionResponse{Fields: filtered}
	encoded, err = json.Marshal(resp)
	if err != nil {
		return nil, model.ErrActionResultInvalid.Wrapf("%v", err)
	}
	if len(encoded) > model.ActionMaxBytes {
		return nil, model.ErrActionResultInvalid.Wrapf("%s/%s: encoded response exceeds %d bytes", req.PluginID, req.Action, model.ActionMaxBytes)
	}
	return resp, nil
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
// request names the chain's origin user. The user must exist and be active.
func (b *Bus) resolveActingUser(callerID string, req *model.ActionRequest, claims causeClaims) (string, error) {
	botUserID, err := b.hooks.BotUserID(callerID)
	if err != nil {
		return "", model.ErrActingUserRequired.Wrapf("%s: %v", callerID, err)
	}

	actingUserID := req.ActingUserID
	switch {
	case actingUserID == "" || actingUserID == botUserID:
		actingUserID = botUserID
	case actingUserID == claims.OriginUserID:
	default:
		return "", model.ErrActingUserNotAllowed.Wrapf("%s may not act as %s", callerID, actingUserID)
	}

	if actingUserID == "" {
		return "", model.ErrActingUserRequired.Wrapf("%s has no bot", callerID)
	}
	if !b.hooks.UserIsActive(actingUserID) {
		return "", model.ErrActingUserInvalid.Wrapf("%s", actingUserID)
	}
	return actingUserID, nil
}
