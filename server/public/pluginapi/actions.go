// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi

import (
	"errors"
	"net/http"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi/actions"
)

// ActionService registers actions together with their handlers and dispatches calls to them.
type ActionService struct {
	api plugin.API

	mu       sync.RWMutex
	handlers map[string]actions.Handler
}

// Register registers an action with the server and, once that succeeds, its handler. Implement
// the plugin's OnActionCall hook with ServeActionCall.
//
// Minimum server version: 12.3
func (a *ActionService) Register(descriptor model.ActionDescriptor, handler actions.Handler) error {
	if handler == nil {
		return errors.New("an action handler is required")
	}
	if err := a.api.RegisterAction(descriptor); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.handlers == nil {
		a.handlers = map[string]actions.Handler{}
	}
	a.handlers[descriptor.Type] = handler
	return nil
}

// ServeActionCall dispatches a call to the handler registered for call.Action. Call it from the
// plugin's OnActionCall hook:
//
//	func (p *Plugin) OnActionCall(c *plugin.Context, call *model.ActionCall) (*model.ActionResult, *model.AppError) {
//		return p.client.Actions.ServeActionCall(c, call)
//	}
//
// An unknown action returns a 404 error. A *model.AppError from a handler is returned as is, and
// any other handler error becomes a 500.
func (a *ActionService) ServeActionCall(_ *plugin.Context, call *model.ActionCall) (*model.ActionResult, *model.AppError) {
	a.mu.RLock()
	handler := a.handlers[call.Action]
	a.mu.RUnlock()
	if handler == nil {
		return nil, &model.AppError{
			Where:         "ServeActionCall",
			Id:            "pluginapi.actions.unknown_action",
			Message:       "no handler is registered for action " + call.Action,
			DetailedError: "action " + call.Action,
			StatusCode:    http.StatusNotFound,
		}
	}

	out, err := handler(actions.NewContext(a.api, call), actions.Fields(call.Fields))
	if err != nil {
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			return nil, appErr
		}
		return nil, &model.AppError{
			Where:         "ServeActionCall",
			Id:            "pluginapi.actions.handler_failed",
			Message:       "action " + call.Action + " failed",
			DetailedError: err.Error(),
			StatusCode:    http.StatusInternalServerError,
		}
	}
	return &model.ActionResult{Fields: out}, nil
}
