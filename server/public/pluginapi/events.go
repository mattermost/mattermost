// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi

import (
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

// EventHandler handles a delivery received through OnEvent.
type EventHandler func(ctx *events.Context, d *model.EventDelivery)

// EventService exposes the plugin event bus: registering and subscribing to events, and
// emitting events that start a chain. Events that continue a chain are emitted through the
// Emit method of the context passed to an event or action handler.
type EventService struct {
	api plugin.API

	mu      sync.RWMutex
	handler EventHandler
}

// RegisterGroup registers a group that holds this plugin's events and actions.
//
// Minimum server version: 12.3
func (e *EventService) RegisterGroup(group model.EventGroup) error {
	return e.api.RegisterEventGroup(group)
}

// Register registers an event this plugin can emit.
//
// Minimum server version: 12.3
func (e *EventService) Register(event model.EventDescriptor) error {
	return e.api.RegisterEvent(event)
}

// SetSubscriptions replaces this plugin's subscriptions. Call Handle and implement OnEvent
// with ServeEvent so deliveries reach the handler.
//
// Minimum server version: 12.3
func (e *EventService) SetSubscriptions(subs []model.EventSubscription, opts model.SubscriptionOptions) error {
	return e.api.SetSubscriptions(subs, opts)
}

// Catalog returns the events and actions this plugin may subscribe to or call.
//
// Minimum server version: 12.3
func (e *EventService) Catalog() (*model.EventCatalog, error) {
	return e.api.ListEventContributions()
}

// EmitRoot emits an event that starts a new chain. Use it only for events that originate
// outside the bus: a user request, webhook, timer or native plugin hook. The server rate-limits
// it per publisher. Setting opts.OriginUserID requires the admin grant in
// PluginSettings.EventBusActOnBehalfPluginIds.
//
// Inside an OnEvent or action handler, use ctx.Emit instead. It continues the current chain so
// the server can enforce loop limits, whereas EmitRoot would restart them.
//
// To call an action from outside the bus, emit a root event the plugin subscribes to with
// IncludeOwn, and call the action from that delivery with ctx.ExecuteAction.
//
// Minimum server version: 12.3
func (e *EventService) EmitRoot(name string, payload events.Fields, opts *model.EmitOptions) error {
	return e.api.EmitEvent(name, payload, "", opts)
}

// Handle sets the handler ServeEvent calls, replacing any previous one.
func (e *EventService) Handle(handler EventHandler) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handler = handler
}

// ServeEvent runs the handler for a delivery. Call it from the plugin's OnEvent hook:
//
//	func (p *Plugin) OnEvent(c *plugin.Context, d *model.EventDelivery) {
//		p.client.Events.ServeEvent(c, d)
//	}
//
// Deliveries may repeat, so dedupe on d.ID. Deliveries are dropped when no handler is set.
func (e *EventService) ServeEvent(_ *plugin.Context, d *model.EventDelivery) {
	e.mu.RLock()
	handler := e.handler
	e.mu.RUnlock()
	if handler == nil {
		return
	}
	handler(events.NewContext(e.api, d), d)
}
