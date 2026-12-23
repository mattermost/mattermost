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
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

// ActionService registers actions together with their handlers and dispatches calls to them.
type ActionService struct {
	api     plugin.API
	support *eventBusSupport

	// registerMu serializes Register, so a failed registration can't roll back a newer handler.
	// ServeActionCall only takes mu, so calls are still dispatched during registration.
	registerMu sync.Mutex

	mu       sync.RWMutex
	handlers map[string]actions.Handler
}

// Register registers an action and its handler with the server. Implement the plugin's
// OnActionCall hook with ServeActionCall.
//
// Minimum server version: 12.3
func (a *ActionService) Register(descriptor model.ActionDescriptor, handler actions.Handler) error {
	if handler == nil {
		return errors.New("an action handler is required")
	}
	if err := a.support.check(a.api); err != nil {
		return err
	}
	a.registerMu.Lock()
	defer a.registerMu.Unlock()

	// The handler is stored first, since calls can arrive as soon as the server has the action.
	a.mu.Lock()
	if a.handlers == nil {
		a.handlers = map[string]actions.Handler{}
	}
	previous, hadPrevious := a.handlers[descriptor.Type]
	a.handlers[descriptor.Type] = handler
	a.mu.Unlock()

	if err := a.api.RegisterAction(descriptor); err != nil {
		a.mu.Lock()
		if hadPrevious {
			a.handlers[descriptor.Type] = previous
		} else {
			delete(a.handlers, descriptor.Type)
		}
		a.mu.Unlock()
		return err
	}
	return nil
}

// ExecuteRoot calls another plugin's action as the start of a new chain and returns its declared
// results. Use it only for calls that originate outside the bus: a slash command, HTTP handler,
// timer or native plugin hook. The server rate-limits it together with EmitRoot.
//
// Inside an OnEvent handler, use ctx.ExecuteAction instead. It continues the current chain so
// the server can enforce loop limits, whereas ExecuteRoot would restart them.
//
// Minimum server version: 12.3
func (a *ActionService) ExecuteRoot(req *model.ActionRequest) (actions.Fields, error) {
	out, err := events.ExecuteAction(a.api, req, "")
	if supportErr := a.support.answered(!errors.Is(err, events.ErrUnsupported)); supportErr != nil {
		return nil, supportErr
	}
	return out, err
}

// ServeActionCall dispatches a call to the handler registered for call.Action. Call it from the
// plugin's OnActionCall hook:
//
//	func (p *Plugin) OnActionCall(c *plugin.Context, call *model.ActionCall) (*model.ActionResult, error) {
//		return p.client.Actions.ServeActionCall(c, call)
//	}
//
// An unknown action returns a 404 error. Handler errors are returned as is; return a
// *model.AppError, wrapped or not, to control the ID and status code the caller sees.
func (a *ActionService) ServeActionCall(_ *plugin.Context, call *model.ActionCall) (*model.ActionResult, error) {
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
		// The RPC layer only keeps an AppError's ID and status when it isn't wrapped.
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			return nil, appErr
		}
		return nil, err
	}
	return &model.ActionResult{Fields: out}, nil
}
