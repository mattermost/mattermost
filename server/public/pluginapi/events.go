// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi

import (
	"sync"
	"sync/atomic"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

// ErrEventBusUnsupported is returned by the event and action helpers when the server the
// plugin runs on has no plugin event bus.
var ErrEventBusUnsupported = events.ErrUnsupported

// eventBusSupport detects a server without the event bus API. Such a server answers the new RPC
// methods with zero values, so registrations would silently look successful. A failed RPC call
// answers the same way, so only proof of support is remembered and anything else is asked again.
type eventBusSupport struct {
	supported atomic.Bool
}

// check probes the server, for methods whose answer can't show whether the server has the API.
func (s *eventBusSupport) check(api plugin.API) error {
	if s.supported.Load() {
		return nil
	}
	catalog, err := api.ListEventContributions(nil)
	return s.answered(catalog != nil || err != nil)
}

// answered records whether a call got a real answer, which only a server with the API gives.
func (s *eventBusSupport) answered(ok bool) error {
	if !ok {
		return ErrEventBusUnsupported
	}
	s.supported.Store(true)
	return nil
}

// EventHandler handles a delivery received through OnEvent. A returned error is reported as a
// failed delivery.
type EventHandler func(ctx *events.Context, d *model.EventDelivery) error

// EventService exposes the plugin event bus: registering and subscribing to events, and
// emitting events that start a chain. Events that continue a chain are emitted through the
// Emit method of the context passed to an event or action handler.
type EventService struct {
	api     plugin.API
	support *eventBusSupport

	mu      sync.RWMutex
	handler EventHandler
}

// RegisterGroup registers a group that holds this plugin's events and actions.
//
// Minimum server version: 12.3
func (e *EventService) RegisterGroup(group model.EventGroup) error {
	if err := e.support.check(e.api); err != nil {
		return err
	}
	return e.api.RegisterEventGroup(group)
}

// Register registers an event this plugin can emit.
//
// Minimum server version: 12.3
func (e *EventService) Register(event model.EventDescriptor) error {
	if err := e.support.check(e.api); err != nil {
		return err
	}
	return e.api.RegisterEvent(event)
}

// SetSubscriptions replaces this plugin's subscriptions. Call Handle and implement OnEvent
// with ServeEvent so deliveries reach the handler.
//
// Minimum server version: 12.3
func (e *EventService) SetSubscriptions(subs []model.EventSubscription, opts model.SubscriptionOptions) error {
	if err := e.support.check(e.api); err != nil {
		return err
	}
	return e.api.SetSubscriptions(subs, opts)
}

// Catalog returns the events and actions this plugin may subscribe to or call.
//
// Minimum server version: 12.3
func (e *EventService) Catalog() (*model.EventCatalog, error) {
	catalog, err := e.api.ListEventContributions(nil)
	if supportErr := e.support.answered(catalog != nil || err != nil); supportErr != nil {
		return nil, supportErr
	}
	return catalog, err
}

// EmitRoot emits an event that starts a new chain. Use it only for events that originate
// outside the bus: a user request, webhook, timer or native plugin hook. The server rate-limits
// it per publisher. Setting opts.OriginUserID is audited.
//
// Inside an OnEvent or action handler, use ctx.Emit instead. It continues the current chain so
// the server can enforce loop limits, whereas EmitRoot would restart them.
//
// Minimum server version: 12.3
func (e *EventService) EmitRoot(name string, payload events.Fields, opts *model.EmitOptions) (*model.EmitResult, error) {
	result, err := e.api.EmitEvent(name, payload, "", opts)
	if supportErr := e.support.answered(result != nil || err != nil); supportErr != nil {
		return nil, supportErr
	}
	return result, err
}

// Handle sets the handler ServeEvent calls, replacing any previous one.
func (e *EventService) Handle(handler EventHandler) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handler = handler
}

// ServeEvent runs the handler for a delivery. Call it from the plugin's OnEvent hook:
//
//	func (p *Plugin) OnEvent(c *plugin.Context, d *model.EventDelivery) error {
//		return p.client.Events.ServeEvent(c, d)
//	}
//
// Deliveries may repeat, so dedupe on d.ID. Deliveries are dropped when no handler is set.
func (e *EventService) ServeEvent(_ *plugin.Context, d *model.EventDelivery) error {
	e.mu.RLock()
	handler := e.handler
	e.mu.RUnlock()
	if handler == nil {
		return nil
	}
	return handler(events.NewContext(e.api, d), d)
}
