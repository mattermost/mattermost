// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/eventbus"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// newEventBus builds the server's event bus. Tests pass configure to override options such as
// the limits or the clock.
func newEventBus(ch *Channels, configure ...func(*eventbus.Options)) (*eventbus.Bus, error) {
	opts := eventbus.Options{
		Hooks:  &eventBusHooks{ch: ch},
		Logger: ch.srv.Log(),
		Enabled: func() bool {
			return ch.cfgSvc.Config().FeatureFlags.PluginEventBus
		},
		CauseKey: func() []byte {
			if key := ch.eventBusCauseKey.Load(); key != nil {
				return *key
			}
			return nil
		},
		Settings: func() eventbus.Settings {
			settings := ch.cfgSvc.Config().PluginSettings
			return eventbus.Settings{
				MaxQueueSize: model.SafeDereference(settings.EventBusMaxQueueSize),
				MaxWorkers:   model.SafeDereference(settings.EventBusMaxWorkers),
				RootRate:     float64(model.SafeDereference(settings.EventBusRootRate)),
				RootBurst:    model.SafeDereference(settings.EventBusRootBurst),
			}
		},
		Metrics: &eventBusMetrics{metrics: ch.srv.GetMetrics},
	}
	for _, fn := range configure {
		fn(&opts)
	}
	return eventbus.New(opts)
}

// eventBusHooks reaches plugins on behalf of the event bus.
type eventBusHooks struct {
	ch *Channels
}

func (h *eventBusHooks) IsActive(pluginID string) bool {
	env := h.ch.GetPluginsEnvironment()
	return env != nil && env.IsActive(pluginID)
}

func (h *eventBusHooks) IsStarting(pluginID string) bool {
	env := h.ch.GetPluginsEnvironment()
	return env != nil && env.IsStarting(pluginID)
}

func (h *eventBusHooks) Implements(pluginID string, hookID int) bool {
	env := h.ch.GetPluginsEnvironment()
	return env != nil && env.PluginImplements(pluginID, hookID)
}

func (h *eventBusHooks) OnEvent(pluginID string, d *model.EventDelivery) error {
	hooks, err := h.ch.HooksForPluginWithRPCErr(pluginID)
	if err != nil {
		return err
	}
	hookErr, err := hooks.OnEventWithRPCErr(&plugin.Context{}, d)
	if err != nil {
		return err
	}
	return hookErr
}

func (h *eventBusHooks) OnActionCall(pluginID string, call *model.ActionCall) (*model.ActionResult, error) {
	hooks, err := h.ch.HooksForPluginWithRPCErr(pluginID)
	if err != nil {
		return nil, err
	}
	// The generated client returns an empty result without calling a plugin that lacks the hook,
	// which would look like a successful call.
	if !h.Implements(pluginID, plugin.OnActionCallID) {
		return nil, fmt.Errorf("plugin %s does not implement OnActionCall", pluginID)
	}
	result, hookErr, err := hooks.OnActionCallWithRPCErr(&plugin.Context{}, call)
	if err != nil {
		return nil, err
	}
	if hookErr != nil {
		return nil, hookErr
	}
	return result, nil
}

// BotUserID returns the bot the plugin ensured through EnsureBot, or else a bot it owns. It
// returns an empty ID when the plugin has no bot.
func (h *eventBusHooks) BotUserID(pluginID string) (string, error) {
	// getPluginKey also finds keys written hashed, before 5.6, as EnsureBot does.
	botID, appErr := h.ch.srv.getPluginKey(pluginID, botUserKey)
	if appErr != nil {
		return "", fmt.Errorf("failed to look up the bot of plugin %s: %w", pluginID, appErr)
	}
	// The plugin can write this key itself, so trust it only if it names an existing bot the
	// plugin owns.
	if len(botID) > 0 {
		bot, err := h.ch.srv.Store().Bot().Get(string(botID), false)
		if err == nil && bot.OwnerId == pluginID {
			return bot.UserId, nil
		}
		if _, ok := errors.AsType[*store.ErrNotFound](err); err != nil && !ok {
			return "", fmt.Errorf("failed to look up bot %s of plugin %s: %w", botID, pluginID, err)
		}
	}

	bots, err := h.ch.srv.Store().Bot().GetAll(&model.BotGetOptions{OwnerId: pluginID, PerPage: 1})
	if err != nil {
		return "", fmt.Errorf("failed to look up the bots of plugin %s: %w", pluginID, err)
	}
	if len(bots) == 0 {
		return "", nil
	}
	return bots[0].UserId, nil
}

func (h *eventBusHooks) UserIsActive(userID string) bool {
	user, err := h.ch.srv.Store().User().Get(request.EmptyContext(h.ch.srv.Log()), userID)
	return err == nil && user.DeleteAt == 0
}

func (h *eventBusHooks) CanActOnBehalf(pluginID string) bool {
	allowed := h.ch.cfgSvc.Config().PluginSettings.EventBusActOnBehalfPluginIds
	return slices.Contains(allowed, pluginID) || slices.Contains(allowed, model.EventBusActOnBehalfAllPlugins)
}

func (h *eventBusHooks) AuditActOnBehalf(pluginID, event, userID, traceID string) {
	rctx := request.EmptyContext(h.ch.srv.Log())
	a := New(ServerConnector(h.ch))
	rec := a.MakeAuditRecord(rctx, model.AuditEventPluginEventBusActOnBehalf, model.AuditStatusSuccess)
	rec.EventData.Parameters = map[string]any{
		"plugin_id":      pluginID,
		"event":          event,
		"origin_user_id": userID,
		"trace_id":       traceID,
	}
	a.LogAuditRec(rctx, rec, nil)
}

func (h *eventBusHooks) AuditActionOnBehalf(callerID, targetID, action, userID, traceID, result string) {
	rctx := request.EmptyContext(h.ch.srv.Log())
	a := New(ServerConnector(h.ch))
	status := model.AuditStatusSuccess
	if result != eventbus.ActionResultOK {
		status = model.AuditStatusFail
	}
	rec := a.MakeAuditRecord(rctx, model.AuditEventPluginEventBusActionOnBehalf, status)
	rec.EventData.Parameters = map[string]any{
		"caller_plugin_id": callerID,
		"target_plugin_id": targetID,
		"action":           action,
		"acting_user_id":   userID,
		"trace_id":         traceID,
		"result":           result,
	}
	a.LogAuditRec(rctx, rec, nil)
}

// eventBusMetrics reports to the server's metrics, which may not exist or may start later.
type eventBusMetrics struct {
	metrics func() einterfaces.MetricsInterface
}

func (m *eventBusMetrics) IncrementPluginEventEmit(publisher, event string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventEmit(publisher, event)
	}
}

func (m *eventBusMetrics) IncrementPluginEventDelivery(subscriber, event string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventDelivery(subscriber, event)
	}
}

func (m *eventBusMetrics) IncrementPluginEventDrop(subscriber, event, reason string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventDrop(subscriber, event, reason)
	}
}

func (m *eventBusMetrics) IncrementPluginEventTimeout(subscriber, event string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventTimeout(subscriber, event)
	}
}

func (m *eventBusMetrics) IncrementPluginEventRefusal(pluginID, limit string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventRefusal(pluginID, limit)
	}
}

func (m *eventBusMetrics) IncrementPluginEventActionCall(caller, target, action, result string) {
	if mi := m.metrics(); mi != nil {
		mi.IncrementPluginEventActionCall(caller, target, action, result)
	}
}

func (m *eventBusMetrics) ObservePluginEventActionCallDuration(target, action string, seconds float64) {
	if mi := m.metrics(); mi != nil {
		mi.ObservePluginEventActionCallDuration(target, action, seconds)
	}
}

func (m *eventBusMetrics) ObservePluginEventFanout(publisher, event string, subscribers int) {
	if mi := m.metrics(); mi != nil {
		mi.ObservePluginEventFanout(publisher, event, float64(subscribers))
	}
}

func (m *eventBusMetrics) ObservePluginEventQueueWait(subscriber string, seconds float64) {
	if mi := m.metrics(); mi != nil {
		mi.ObservePluginEventQueueWait(subscriber, seconds)
	}
}

func (m *eventBusMetrics) ObservePluginEventDeliveryLatency(subscriber, event string, seconds float64) {
	if mi := m.metrics(); mi != nil {
		mi.ObservePluginEventDeliveryLatency(subscriber, event, seconds)
	}
}

func (m *eventBusMetrics) SetPluginEventQueueDepth(subscriber string, depth int) {
	if mi := m.metrics(); mi != nil {
		mi.SetPluginEventQueueDepth(subscriber, float64(depth))
	}
}

func (m *eventBusMetrics) SetPluginEventStuckCalls(subscriber string, calls int) {
	if mi := m.metrics(); mi != nil {
		mi.SetPluginEventStuckCalls(subscriber, float64(calls))
	}
}

func (m *eventBusMetrics) SetPluginEventStuckActionCalls(target string, calls int) {
	if mi := m.metrics(); mi != nil {
		mi.SetPluginEventStuckActionCalls(target, float64(calls))
	}
}

func (m *eventBusMetrics) ResetPluginEventSubscriber(subscriber string) {
	if mi := m.metrics(); mi != nil {
		mi.ResetPluginEventSubscriber(subscriber)
	}
}

func (api *PluginAPI) eventBus() *eventbus.Bus {
	return api.app.Channels().eventBus
}

func (api *PluginAPI) RegisterEventGroup(group model.EventGroup) error {
	return api.eventBus().RegisterGroup(api.id, group)
}

func (api *PluginAPI) RegisterEvent(event model.EventDescriptor) error {
	return api.eventBus().RegisterEvent(api.id, event)
}

func (api *PluginAPI) RegisterAction(action model.ActionDescriptor) error {
	return api.eventBus().RegisterAction(api.id, action)
}

func (api *PluginAPI) SetSubscriptions(subs []model.EventSubscription, opts model.SubscriptionOptions) error {
	return api.eventBus().SetSubscriptions(api.id, subs, opts)
}

func (api *PluginAPI) EmitEvent(name string, payload map[string]model.EventValue, cause model.EventCause, opts *model.EmitOptions) (*model.EmitResult, error) {
	if err := api.eventBus().Emit(api.id, name, payload, cause, opts); err != nil {
		return nil, err
	}
	return &model.EmitResult{}, nil
}

func (api *PluginAPI) ExecuteAction(req *model.ActionRequest, cause model.EventCause) (*model.ActionResponse, error) {
	resp, err := api.eventBus().ExecuteAction(api.id, req, cause)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (api *PluginAPI) ListEventContributions(_ *model.EventCatalogOptions) (*model.EventCatalog, error) {
	return api.eventBus().Catalog(api.id)
}
