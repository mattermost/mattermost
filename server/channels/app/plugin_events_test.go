// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/channels/app/eventbus"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

const (
	eventPublisherID  = "com.mattermost.test-event-publisher"
	eventSubscriberID = "com.mattermost.test-event-subscriber"
	eventOutsiderID   = "com.mattermost.test-event-outsider"

	disabledPublisherID  = "com.mattermost.test-event-disabled-publisher"
	disabledSubscriberID = "com.mattermost.test-event-disabled-subscriber"
)

// eventTestPluginWaiter blocks a hook until the test sets the item's release key.
const eventTestPluginWaiter = `
func (p *MyPlugin) waitForRelease(itemID string) {
	for range 500 {
		if data, _ := p.API.KVGet("release_" + itemID); data != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
`

// eventTestPluginRecorder is shared by the test plugins: they record what they receive and any
// errors in their KV store, so the test can read it back.
const eventTestPluginRecorder = `
func record(api plugin.API, key string, value any) {
	data, _ := json.Marshal(value)
	api.KVSet(key, data)
}

func recordError(api plugin.API, err error) {
	record(api, "activate_error", err.Error())
	record(api, "activate_error_disabled", errors.Is(err, model.ErrEventBusDisabled))
}

// recordBusError keeps the error's ID, so the test can match it with errors.Is.
func recordBusError(api plugin.API, key string, err error) {
	var busErr *model.EventBusError
	if !errors.As(err, &busErr) {
		busErr = &model.EventBusError{Message: err.Error()}
	}
	record(api, key, busErr)
}
`

var eventPublisherCode = `
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/mattermost/mattermost/server/public/pluginapi/actions"
)

type MyPlugin struct {
	plugin.MattermostPlugin
	client *pluginapi.Client
}
` + eventTestPluginRecorder + `
func (p *MyPlugin) OnActivate() error {
	p.client = pluginapi.NewClient(p.API, p.Driver)
	if err := p.register(); err != nil {
		recordError(p.API, err)
	}
	return nil
}

// OnConfigurationChange registers again, so the plugin joins the event bus when it is turned on.
// It also runs before OnActivate.
func (p *MyPlugin) OnConfigurationChange() error {
	if p.client == nil {
		p.client = pluginapi.NewClient(p.API, p.Driver)
	}
	_ = p.register()
	return nil
}

func (p *MyPlugin) register() error {
	if err := p.client.Events.RegisterGroup(model.EventGroup{Name: "items", Label: "Items"}); err != nil {
		return err
	}
	if err := p.client.Events.Register(model.EventDescriptor{
		Name:    "item_created",
		Group:   "items",
		Label:   "Item created",
		Version: 1,
		Fields:  []model.EventField{{Key: "item_id"}},
	}); err != nil {
		return err
	}
	return p.client.Actions.Register(model.ActionDescriptor{
		Type:           "create_item",
		Group:          "items",
		Label:          "Create item",
		Fields:         []model.EventField{{Key: "title"}},
		Results:        []model.EventField{{Key: "item_id"}},
		Emits:          []string{"item_created"},
		AllowedCallers: []string{"SUBSCRIBER_ID"},
	}, p.createItem)
}

func (p *MyPlugin) createItem(ctx *actions.Context, in actions.Fields) (actions.Fields, error) {
	title := in.Text("title")
	call := model.ActionCall{
		Action:         ctx.Action,
		Fields:         in,
		CallerPluginID: ctx.CallerPluginID,
		ActingUserID:    ctx.ActingUserID,
		TraceID:         ctx.TraceID,
		Hop:             ctx.Hop,
		ActingAs:        ctx.ActingAs,
		OriginUserID:    ctx.OriginUserID,
		OriginUserSetBy: ctx.OriginUserSetBy,
	}
	record(p.API, "action_call", call)
	record(p.API, "action_call_"+title, call)

	switch title {
	case "fail":
		return nil, model.NewAppError("OnActionCall", "test.publisher.create_item.failed", nil, "", http.StatusConflict)
	case "plain_error":
		return nil, errors.New("item store unavailable")
	case "hang":
		p.waitForRelease(title)
		return actions.Fields{"item_id": actions.Text("hang")}, nil
	case "loop":
		// The subscriber calls this action again on each loop event, so the chain only ends
		// when the server refuses an emit.
		if _, err := ctx.Emit("item_created", actions.Fields{"item_id": actions.Text("loop")}); err != nil {
			recordBusError(p.API, "loop_emit_error", err)
		}
		return actions.Fields{"item_id": actions.Text("loop")}, nil
	case "fanout":
		emitted := 0
		for range 100 {
			if _, err := ctx.Emit("item_created", actions.Fields{"item_id": actions.Text("fanout-child")}); err != nil {
				recordBusError(p.API, "fanout_emit_error", err)
				break
			}
			emitted++
		}
		record(p.API, "fanout_emitted", emitted)
		return actions.Fields{"item_id": actions.Text("fanout")}, nil
	}

	if _, err := ctx.Emit("item_created", actions.Fields{"item_id": actions.Text("created-by-action")}); err != nil {
		record(p.API, "emit_error", err.Error())
	}
	return actions.Fields{
		"item_id":    actions.Text("created-by-action"),
		"undeclared": actions.Text("dropped"),
	}, nil
}

func (p *MyPlugin) OnActionCall(c *plugin.Context, call *model.ActionCall) (*model.ActionResult, error) {
	if call.Fields["title"].Text == "nested" {
		_, err := p.API.ExecuteAction(&model.ActionRequest{
			PluginID: "PUBLISHER_ID",
			Action:   "create_item",
			Fields:   map[string]model.EventValue{"title": model.EventTextValue("from-call-token")},
		}, call.Cause)
		if err != nil {
			recordBusError(p.API, "nested_error", err)
		}
	}
	return p.client.Actions.ServeActionCall(c, call)
}
` + eventTestPluginWaiter + `
func main() {
	plugin.ClientMain(&MyPlugin{})
}
`

var eventSubscriberCode = `
package main

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

type MyPlugin struct {
	plugin.MattermostPlugin
	client *pluginapi.Client
}
` + eventTestPluginRecorder + `
func (p *MyPlugin) OnActivate() error {
	p.client = pluginapi.NewClient(p.API, p.Driver)
	p.client.Events.Handle(p.onEvent)

	botID, err := p.API.EnsureBotUser(&model.Bot{Username: "event-subscriber", DisplayName: "Event subscriber"})
	if err != nil {
		return err
	}
	record(p.API, "bot_id", botID)

	if err := p.client.Events.SetSubscriptions([]model.EventSubscription{
		{ID: "created", Event: "PUBLISHER_ID/item_created"},
		{ID: "group", Event: "PUBLISHER_ID/items/*"},
	}, model.SubscriptionOptions{}); err != nil {
		recordError(p.API, err)
	}
	return nil
}

func (p *MyPlugin) OnEvent(c *plugin.Context, d *model.EventDelivery) error {
	return p.client.Events.ServeEvent(c, d)
}

func (p *MyPlugin) onEvent(ctx *events.Context, d *model.EventDelivery) error {
	itemID := d.Payload["item_id"].Text
	switch itemID {
	case "loop":
		record(p.API, "loop_hop_"+strconv.Itoa(d.Hop), d)
		p.callCreateItem(ctx, "loop")
		return nil
	case "busy", "slow":
		record(p.API, "delivery_"+itemID, d)
		p.waitForRelease(itemID)
		return nil
	}

	record(p.API, "delivery_"+itemID, d)
	switch itemID {
	case "fanout", "nested":
		p.callCreateItem(ctx, itemID)
	case "root":
		out, err := ctx.ExecuteAction(&model.ActionRequest{
			PluginID: "PUBLISHER_ID",
			Action:   "create_item",
			Fields:   map[string]model.EventValue{"title": model.EventTextValue("from subscriber")},
		})
		if err != nil {
			record(p.API, "action_error", err.Error())
			return err
		}
		record(p.API, "action_response", model.ActionResponse{Fields: out})
	}
	return nil
}

func (p *MyPlugin) callCreateItem(ctx *events.Context, title string) {
	_, err := ctx.ExecuteAction(&model.ActionRequest{
		PluginID: "PUBLISHER_ID",
		Action:   "create_item",
		Fields:   map[string]model.EventValue{"title": model.EventTextValue(title)},
	})
	if err != nil {
		recordBusError(p.API, title+"_call_error", err)
	}
}

` + eventTestPluginWaiter + `
func main() {
	plugin.ClientMain(&MyPlugin{})
}
`

// setupEventBusPlugins activates the publisher and subscriber test plugins in an environment
// wired to the event bus the way initPlugins wires it.
// Plugin KV data lives in the shared test database, so parallel tests need distinct plugin IDs.
func setupEventBusPlugins(t *testing.T, th *TestHelper, publisherID, subscriberID string) *plugin.Environment {
	t.Helper()
	pluginDir := t.TempDir()

	env, err := plugin.NewEnvironment(th.NewPluginAPI, NewDriverImpl(th.Server), pluginDir, t.TempDir(), th.App.Log(), nil,
		plugin.WithOnActivate(th.App.ch.eventBus.DropPlugin),
		plugin.WithOnDeactivate(th.App.ch.eventBus.DropPlugin),
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)

	replacer := strings.NewReplacer("PUBLISHER_ID", publisherID, "SUBSCRIBER_ID", subscriberID)
	for _, p := range []struct{ id, code string }{
		{publisherID, eventPublisherCode},
		{subscriberID, eventSubscriberCode},
	} {
		utils.CompileGo(t, replacer.Replace(p.code), filepath.Join(pluginDir, p.id, "backend.exe"))
		require.NoError(t, os.WriteFile(filepath.Join(pluginDir, p.id, "plugin.json"),
			[]byte(`{"id": "`+p.id+`", "server": {"executable": "backend.exe"}}`), 0600))
		_, _, err := env.Activate(p.id)
		require.NoError(t, err)
	}

	return env
}

func readPluginRecord[T any](t *testing.T, th *TestHelper, pluginID, key string) (T, bool) {
	t.Helper()
	var value T
	data, err := th.App.GetPluginKey(pluginID, key)
	require.NoError(t, err)
	if data == nil {
		return value, false
	}
	require.NoError(t, json.Unmarshal(data, &value))
	return value, true
}

func waitForPluginRecord[T any](t *testing.T, th *TestHelper, pluginID, key string) T {
	t.Helper()
	var value T
	require.Eventually(t, func() bool {
		var ok bool
		value, ok = readPluginRecord[T](t, th, pluginID, key)
		return ok
	}, 10*time.Second, 20*time.Millisecond, "plugin %s never recorded %s", pluginID, key)
	return value
}

func setupEventBus(t *testing.T, enabled bool) *TestHelper {
	return SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginEventBus = enabled
		cfg.PluginSettings.EventBusActOnBehalfPluginIds = []string{eventPublisherID, eventSubscriberID}
		// Any PluginSettings change syncs plugin states, which deactivates plugins without one.
		for _, id := range []string{eventPublisherID, eventSubscriberID, disabledPublisherID, disabledSubscriberID} {
			cfg.PluginSettings.PluginStates[id] = &model.PluginState{Enable: true}
		}
	}).InitBasic(t)
}

// Limits low enough that a handful of calls reaches each of them.
var eventBusTestLimits = eventbus.Limits{
	MaxDepth:            3,
	TraceEmitBudget:     5,
	TokenCallLimit:      10,
	TokenTTL:            time.Hour,
	DeliveryTimeout:     2 * time.Second,
	MaxStuckCalls:       1,
	ActionTimeout:       time.Second,
	MaxStuckActionCalls: 1,
}

// The bucket barely refills on its own, so the test controls it with the clock.
const (
	eventBusTestRootRate  = 0.001
	eventBusTestRootBurst = 40
)

// eventBusTestClock is real time plus an offset the test can advance.
type eventBusTestClock struct {
	offset atomic.Int64
}

func (c *eventBusTestClock) now() time.Time {
	return time.Now().Add(time.Duration(c.offset.Load()))
}

func (c *eventBusTestClock) advance(d time.Duration) {
	c.offset.Add(int64(d))
}

// eventBusTestMetrics is a metrics mock that counts the event bus calls by their string arguments.
type eventBusTestMetrics struct {
	mock   *mocks.MetricsInterface
	mu     sync.Mutex
	counts map[string]int
}

// eventBusMetricMethods are the event bus methods of einterfaces.MetricsInterface and their
// argument counts.
var eventBusMetricMethods = map[string]int{
	"IncrementPluginEventEmit":             2,
	"IncrementPluginEventDelivery":         2,
	"IncrementPluginEventDrop":             3,
	"IncrementPluginEventTimeout":          2,
	"IncrementPluginEventRefusal":          2,
	"IncrementPluginEventActionCall":       4,
	"ObservePluginEventActionCallDuration": 3,
	"ObservePluginEventFanout":             3,
	"ObservePluginEventQueueWait":          2,
	"ObservePluginEventDeliveryLatency":    3,
	"SetPluginEventQueueDepth":             2,
	"SetPluginEventStuckCalls":             2,
	"SetPluginEventStuckActionCalls":       2,
	"ResetPluginEventSubscriber":           1,
}

func newEventBusTestMetrics() *eventBusTestMetrics {
	m := &eventBusTestMetrics{mock: &mocks.MetricsInterface{}, counts: map[string]int{}}
	for method, args := range eventBusMetricMethods {
		matchers := make([]any, args)
		for i := range matchers {
			matchers[i] = mock.Anything
		}
		m.mock.On(method, matchers...).Run(func(call mock.Arguments) {
			key := method
			for _, arg := range call {
				if s, ok := arg.(string); ok {
					key += ":" + s
				}
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			m.counts[key]++
		}).Maybe()
	}
	return m
}

// count returns how often method was called with args.
func (m *eventBusTestMetrics) count(method string, args ...string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.counts[strings.Join(append([]string{method}, args...), ":")]
}

// replaceEventBus swaps the server's event bus for one built with configure. Call it before the
// plugins activate, since they bind to the bus when they do.
func replaceEventBus(t *testing.T, th *TestHelper, configure func(*eventbus.Options)) {
	t.Helper()
	th.App.ch.eventBus.Close()
	bus, err := newEventBus(th.App.ch, configure)
	require.NoError(t, err)
	th.App.ch.eventBus = bus
}

func TestPluginEventBus(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupEventBus(t, true)
	clock := &eventBusTestClock{}
	metrics := newEventBusTestMetrics()
	replaceEventBus(t, th, func(o *eventbus.Options) {
		o.Limits = eventBusTestLimits
		configured := o.Settings
		o.Settings = func() eventbus.Settings {
			settings := configured()
			settings.RootRate = eventBusTestRootRate
			settings.RootBurst = eventBusTestRootBurst
			return settings
		}
		o.Now = clock.now
		o.Metrics = &eventBusMetrics{metrics: func() einterfaces.MetricsInterface { return metrics.mock }}
	})
	audits := startPluginAuditCapture(t, th)
	env := setupEventBusPlugins(t, th, eventPublisherID, eventSubscriberID)

	publisherAPI := th.NewPluginAPI(&model.Manifest{Id: eventPublisherID})
	subscriberAPI := th.NewPluginAPI(&model.Manifest{Id: eventSubscriberID})
	outsiderAPI := th.NewPluginAPI(&model.Manifest{Id: eventOutsiderID})

	for _, pluginID := range []string{eventPublisherID, eventSubscriberID} {
		activateErr, failed := readPluginRecord[string](t, th, pluginID, "activate_error")
		require.False(t, failed, "plugin %s failed to set up the event bus: %s", pluginID, activateErr)
	}

	itemEvent := eventPublisherID + "/item_created"
	emitItem := func(t *testing.T, itemID string, opts *model.EmitOptions) error {
		t.Helper()
		_, err := publisherAPI.EmitEvent("item_created", map[string]model.EventValue{"item_id": model.EventTextValue(itemID)}, "", opts)
		return err
	}
	// deliveryCause emits a root event and returns the cause of its delivery to the subscriber.
	deliveryCause := func(t *testing.T, itemID string, opts *model.EmitOptions) model.EventCause {
		t.Helper()
		require.NoError(t, emitItem(t, itemID, opts))
		return waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_"+itemID).Cause
	}
	createItem := func(title, actingUserID string) *model.ActionRequest {
		return &model.ActionRequest{
			PluginID:     eventPublisherID,
			Action:       "create_item",
			Fields:       map[string]model.EventValue{"title": model.EventTextValue(title)},
			ActingUserID: actingUserID,
		}
	}
	actOnBehalfAudits := func() []map[string]any {
		return audits.recordsFor(model.AuditEventPluginEventBusActOnBehalf)
	}
	actionAudits := func() []map[string]any {
		return audits.recordsFor(model.AuditEventPluginEventBusActionOnBehalf)
	}
	grantActOnBehalf := func(pluginIDs ...string) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.EventBusActOnBehalfPluginIds = pluginIDs
		})
	}

	t.Run("catalog lists the publisher's contributions", func(t *testing.T) {
		catalog, err := subscriberAPI.ListEventContributions(nil)
		require.NoError(t, err)
		require.Len(t, catalog.Groups, 1)
		assert.Equal(t, model.EventGroup{PublisherID: eventPublisherID, Name: "items", Label: "Items"}, catalog.Groups[0])
		require.Len(t, catalog.Events, 1)
		assert.Equal(t, eventPublisherID, catalog.Events[0].PublisherID)
		assert.Equal(t, "item_created", catalog.Events[0].Name)
		assert.Equal(t, model.EventVisibilityAny, catalog.Events[0].Visibility)
		require.Len(t, catalog.Actions, 1)
		assert.Equal(t, "create_item", catalog.Actions[0].Type)
		assert.Equal(t, []string{eventSubscriberID}, catalog.Actions[0].AllowedCallers)
		assert.Len(t, catalog.Hash, 64)
	})

	t.Run("catalog hides actions the caller may not call", func(t *testing.T) {
		catalog, err := outsiderAPI.ListEventContributions(nil)
		require.NoError(t, err)
		assert.Len(t, catalog.Events, 1)
		assert.Empty(t, catalog.Actions)
	})

	t.Run("root emit, delivery, action call and chained emit", func(t *testing.T) {
		grantActOnBehalf()
		err := emitItem(t, "ungranted", &model.EmitOptions{OriginUserID: th.BasicUser.Id})
		require.ErrorIs(t, err, model.ErrActingUserNotAllowed, "naming an origin user needs the admin grant")
		assert.Equal(t, 1, metrics.count("IncrementPluginEventRefusal", eventPublisherID, "origin_user"))
		assert.Empty(t, actOnBehalfAudits(), "a refused emit is not audited")

		grantActOnBehalf(eventPublisherID, eventSubscriberID)
		require.NoError(t, emitItem(t, "root", &model.EmitOptions{OriginUserID: th.BasicUser.Id}))

		root := waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_root")
		assert.Equal(t, root.EnvelopeID+":"+eventSubscriberID, root.ID)
		assert.Equal(t, eventPublisherID+"/item_created", root.Event)
		assert.Equal(t, eventPublisherID, root.PublisherID)
		assert.Equal(t, 1, root.Version)
		assert.Equal(t, []string{"created", "group"}, root.SubscriptionIDs, "overlapping subscriptions produce one delivery")
		assert.Equal(t, th.BasicUser.Id, root.OriginUserID)
		assert.Equal(t, eventPublisherID, root.OriginUserSetBy)
		assert.NotEmpty(t, root.Cause)
		assert.NotEmpty(t, root.TraceID)
		assert.Equal(t, 0, root.Hop)

		records := actOnBehalfAudits()
		require.Len(t, records, 1, "starting a chain on behalf of a user is audited")
		assert.Equal(t, model.AuditStatusSuccess, records[0][model.AuditKeyStatus])
		assert.Equal(t, eventPublisherID, auditParam(t, records[0], "plugin_id"))
		assert.Equal(t, "item_created", auditParam(t, records[0], "event"))
		assert.Equal(t, th.BasicUser.Id, auditParam(t, records[0], "origin_user_id"))
		assert.Equal(t, root.TraceID, auditParam(t, records[0], "trace_id"))

		botID := waitForPluginRecord[string](t, th, eventSubscriberID, "bot_id")
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call")
		assert.Equal(t, "create_item", call.Action)
		assert.Equal(t, eventSubscriberID, call.CallerPluginID)
		assert.Equal(t, botID, call.ActingUserID, "the acting user is the caller's bot, not the requested user")
		assert.Equal(t, model.ActingAsBot, call.ActingAs)
		assert.Equal(t, th.BasicUser.Id, call.OriginUserID)
		assert.Equal(t, eventPublisherID, call.OriginUserSetBy)
		assert.Equal(t, root.TraceID, call.TraceID, "the call continues the delivery's trace")
		assert.Equal(t, 0, call.Hop)
		assert.Equal(t, map[string]model.EventValue{"title": model.EventTextValue("from subscriber")}, call.Fields)

		resp := waitForPluginRecord[model.ActionResponse](t, th, eventSubscriberID, "action_response")
		assert.Equal(t, map[string]model.EventValue{"item_id": model.EventTextValue("created-by-action")}, resp.Fields,
			"undeclared results are dropped")

		chained := waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_created-by-action")
		assert.NotEqual(t, root.EnvelopeID, chained.EnvelopeID)
		assert.Equal(t, root.TraceID, chained.TraceID, "the emit from the action handler stays on the trace")
		assert.Equal(t, 1, chained.Hop)
		assert.Equal(t, th.BasicUser.Id, chained.OriginUserID)
		assert.NotEqual(t, root.Cause, chained.Cause)
		assert.Equal(t, []string{"created", "group"}, chained.SubscriptionIDs)

		_, emitFailed := readPluginRecord[string](t, th, eventPublisherID, "emit_error")
		assert.False(t, emitFailed)
	})

	t.Run("plugins can only emit their own registered events", func(t *testing.T) {
		_, err := subscriberAPI.EmitEvent("item_created", nil, "", nil)
		require.ErrorIs(t, err, model.ErrEventNotRegistered)

		_, err = publisherAPI.EmitEvent("item_created", map[string]model.EventValue{"undeclared": model.EventTextValue("x")}, "", nil)
		require.ErrorIs(t, err, model.ErrEventPayloadInvalid)
	})

	rootCause := func() model.EventCause {
		return waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_root").Cause
	}

	t.Run("a delivery cause is bound to the plugin it was issued to", func(t *testing.T) {
		_, err := outsiderAPI.ExecuteAction(createItem("x", ""), rootCause())
		require.ErrorIs(t, err, model.ErrEventCauseInvalid)

		_, err = subscriberAPI.ExecuteAction(createItem("x", ""), rootCause())
		require.NoError(t, err)
	})

	t.Run("a call without a cause starts a new chain", func(t *testing.T) {
		_, err := subscriberAPI.ExecuteAction(createItem("root-call", ""), "")
		require.NoError(t, err)
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_root-call")
		root := waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_root")
		assert.NotEmpty(t, call.TraceID)
		assert.NotEqual(t, root.TraceID, call.TraceID)
		assert.Zero(t, call.Hop)
		assert.Equal(t, model.ActingAsBot, call.ActingAs)
		assert.Empty(t, call.OriginUserID)
	})

	t.Run("a call that starts a chain may act as a user with the admin grant", func(t *testing.T) {
		before := len(actionAudits())
		_, err := subscriberAPI.ExecuteAction(createItem("root-as-user", th.BasicUser.Id), "")
		require.NoError(t, err)
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_root-as-user")
		assert.Equal(t, th.BasicUser.Id, call.ActingUserID)
		assert.Equal(t, model.ActingAsOriginUser, call.ActingAs)
		assert.Equal(t, th.BasicUser.Id, call.OriginUserID)
		assert.Equal(t, eventSubscriberID, call.OriginUserSetBy)

		records := actionAudits()
		require.Len(t, records, before+1, "a call that starts a chain on behalf of a user is audited")
		assert.Equal(t, eventSubscriberID, auditParam(t, records[before], "caller_plugin_id"))
		assert.Equal(t, eventPublisherID, auditParam(t, records[before], "target_plugin_id"))
		assert.Equal(t, "create_item", auditParam(t, records[before], "action"))
		assert.Equal(t, th.BasicUser.Id, auditParam(t, records[before], "acting_user_id"))
		assert.Equal(t, call.TraceID, auditParam(t, records[before], "trace_id"))

		grantActOnBehalf(eventPublisherID)
		t.Cleanup(func() { grantActOnBehalf(eventPublisherID, eventSubscriberID) })
		_, err = subscriberAPI.ExecuteAction(createItem("x", th.BasicUser.Id), "")
		require.ErrorIs(t, err, model.ErrActingUserNotAllowed, "a plugin without the grant may not")
		assert.Len(t, actionAudits(), before+1)
	})

	t.Run("the wildcard grant lets any plugin act on behalf of users", func(t *testing.T) {
		grantActOnBehalf(model.EventBusActOnBehalfAllPlugins)
		t.Cleanup(func() { grantActOnBehalf(eventPublisherID, eventSubscriberID) })

		_, err := subscriberAPI.ExecuteAction(createItem("root-as-user-wildcard", th.BasicUser.Id), "")
		require.NoError(t, err)
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_root-as-user-wildcard")
		assert.Equal(t, th.BasicUser.Id, call.ActingUserID)
		assert.Equal(t, model.ActingAsOriginUser, call.ActingAs)
	})

	t.Run("ExecuteAction does not let a plugin act as an arbitrary user without the admin grant", func(t *testing.T) {
		grantActOnBehalf(eventPublisherID)
		t.Cleanup(func() { grantActOnBehalf(eventPublisherID, eventSubscriberID) })
		before := len(actionAudits())
		_, err := subscriberAPI.ExecuteAction(createItem("x", th.BasicUser2.Id), rootCause())
		require.ErrorIs(t, err, model.ErrActingUserNotAllowed)
		assert.Len(t, actionAudits(), before)
	})

	t.Run("a call that continues a chain may act as another user with the admin grant", func(t *testing.T) {
		before := len(actionAudits())
		root := waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_root")
		_, err := subscriberAPI.ExecuteAction(createItem("granted", th.BasicUser2.Id), root.Cause)
		require.NoError(t, err)

		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_granted")
		assert.Equal(t, th.BasicUser2.Id, call.ActingUserID)
		assert.Equal(t, model.ActingAsGrantedUser, call.ActingAs)
		assert.Equal(t, th.BasicUser.Id, call.OriginUserID, "the chain keeps its origin")
		assert.Equal(t, eventPublisherID, call.OriginUserSetBy)
		assert.Equal(t, root.TraceID, call.TraceID, "the call continues the delivery's trace")

		records := actionAudits()
		require.Len(t, records, before+1)
		assert.Equal(t, model.AuditStatusSuccess, records[before][model.AuditKeyStatus])
		assert.Equal(t, eventSubscriberID, auditParam(t, records[before], "caller_plugin_id"))
		assert.Equal(t, eventPublisherID, auditParam(t, records[before], "target_plugin_id"))
		assert.Equal(t, "create_item", auditParam(t, records[before], "action"))
		assert.Equal(t, th.BasicUser2.Id, auditParam(t, records[before], "acting_user_id"))
		assert.Equal(t, root.TraceID, auditParam(t, records[before], "trace_id"))
	})

	t.Run("ExecuteAction validates inputs", func(t *testing.T) {
		_, err := subscriberAPI.ExecuteAction(&model.ActionRequest{
			PluginID: eventPublisherID,
			Action:   "create_item",
			Fields:   map[string]model.EventValue{"title": model.EventIntValue(1)},
		}, rootCause())
		require.ErrorIs(t, err, model.ErrActionFieldsInvalid)
	})

	t.Run("an AppError from the target reaches the caller", func(t *testing.T) {
		_, err := subscriberAPI.ExecuteAction(&model.ActionRequest{
			PluginID: eventPublisherID,
			Action:   "create_item",
			Fields:   map[string]model.EventValue{"title": model.EventTextValue("fail")},
		}, rootCause())
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "test.publisher.create_item.failed", appErr.Id)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	})

	t.Run("a plain error from the target is a failed call", func(t *testing.T) {
		_, err := subscriberAPI.ExecuteAction(createItem("plain_error", ""), rootCause())
		require.ErrorIs(t, err, model.ErrActionCallFailed)
		assert.Contains(t, err.Error(), "item store unavailable")
	})

	t.Run("a hung target times out and is refused until it returns", func(t *testing.T) {
		cause := deliveryCause(t, "hang", nil)
		_, err := subscriberAPI.ExecuteAction(createItem("hang", ""), cause)
		require.ErrorIs(t, err, model.ErrActionTimeout)

		_, err = subscriberAPI.ExecuteAction(createItem("x", ""), cause)
		require.ErrorIs(t, err, model.ErrActionTimeout)
		assert.Equal(t, 1, metrics.count("IncrementPluginEventActionCall", eventSubscriberID, eventPublisherID, "create_item", eventbus.ActionResultTimeout))
		assert.Equal(t, 1, metrics.count("IncrementPluginEventRefusal", eventSubscriberID, "target_stuck"))

		require.Nil(t, th.App.SetPluginKey(eventPublisherID, "release_hang", []byte("1")))
		require.Eventually(t, func() bool {
			_, err := subscriberAPI.ExecuteAction(createItem("x", ""), cause)
			return err == nil
		}, 5*time.Second, 200*time.Millisecond)
	})

	t.Run("a tampered cause is refused", func(t *testing.T) {
		_, err := subscriberAPI.ExecuteAction(createItem("x", ""), "x"+rootCause())
		require.ErrorIs(t, err, model.ErrEventCauseInvalid)
		assert.Positive(t, metrics.count("IncrementPluginEventRefusal", eventSubscriberID, "cause"))
	})

	t.Run("a loop between two plugins stops at the depth limit", func(t *testing.T) {
		require.NoError(t, emitItem(t, "loop", nil))

		emitErr := waitForPluginRecord[model.EventBusError](t, th, eventPublisherID, "loop_emit_error")
		require.ErrorIs(t, &emitErr, model.ErrEventDepthExceeded)
		assert.Contains(t, emitErr.Message, eventSubscriberID+">"+eventPublisherID+"/create_item", "the error names the path")

		for hop := range eventBusTestLimits.MaxDepth {
			d := waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, fmt.Sprintf("loop_hop_%d", hop))
			assert.Equal(t, hop, d.Hop)
		}
		_, beyond := readPluginRecord[model.EventDelivery](t, th, eventSubscriberID, fmt.Sprintf("loop_hop_%d", eventBusTestLimits.MaxDepth))
		assert.False(t, beyond, "no delivery is made past the depth limit")
		assert.Equal(t, 1, metrics.count("IncrementPluginEventRefusal", eventPublisherID, "depth"))
	})

	t.Run("a fan-out stops when the trace emit budget is spent", func(t *testing.T) {
		require.NoError(t, emitItem(t, "fanout", nil))

		emitted := waitForPluginRecord[int](t, th, eventPublisherID, "fanout_emitted")
		assert.Equal(t, eventBusTestLimits.TraceEmitBudget-1, emitted, "the root emit counts against the budget")
		emitErr := waitForPluginRecord[model.EventBusError](t, th, eventPublisherID, "fanout_emit_error")
		require.ErrorIs(t, &emitErr, model.ErrEventBudgetExhausted)
		assert.Positive(t, metrics.count("IncrementPluginEventRefusal", eventPublisherID, "emit_budget"))
	})

	t.Run("an action handler cannot call another action with its call token", func(t *testing.T) {
		require.NoError(t, emitItem(t, "nested", nil))

		nestedErr := waitForPluginRecord[model.EventBusError](t, th, eventPublisherID, "nested_error")
		require.ErrorIs(t, &nestedErr, model.ErrActionCallTokenNotAllowed)
		_, called := readPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_from-call-token")
		assert.False(t, called)
		waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_nested")
		assert.Positive(t, metrics.count("IncrementPluginEventRefusal", eventPublisherID, "call_token"))
	})

	t.Run("a delivery cause allows a limited number of action calls", func(t *testing.T) {
		cause := deliveryCause(t, "call-limit", nil)
		for i := range eventBusTestLimits.TokenCallLimit {
			_, err := subscriberAPI.ExecuteAction(createItem("limit", ""), cause)
			require.NoError(t, err, "call %d", i+1)
		}
		_, err := subscriberAPI.ExecuteAction(createItem("limit", ""), cause)
		require.ErrorIs(t, err, model.ErrActionCallLimitExceeded)
		assert.Equal(t, 1, metrics.count("IncrementPluginEventRefusal", eventSubscriberID, "call_limit"))

		_, err = subscriberAPI.ExecuteAction(createItem("limit", ""), deliveryCause(t, "call-limit-next", nil))
		require.NoError(t, err, "each delivery has its own limit")
	})

	t.Run("actions run as the chain's origin user while that user is active", func(t *testing.T) {
		before := len(actOnBehalfAudits())
		actionsBefore := len(actionAudits())

		_, err := subscriberAPI.ExecuteAction(createItem("as-origin", th.BasicUser.Id),
			deliveryCause(t, "as-origin", &model.EmitOptions{OriginUserID: th.BasicUser.Id}))
		require.NoError(t, err)
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_as-origin")
		assert.Equal(t, th.BasicUser.Id, call.ActingUserID)
		assert.Equal(t, model.ActingAsOriginUser, call.ActingAs)
		assert.Len(t, actOnBehalfAudits(), before+1)

		records := actionAudits()
		require.Len(t, records, actionsBefore+1, "an action run as the origin user is audited")
		record := records[actionsBefore]
		assert.Equal(t, model.AuditStatusSuccess, record[model.AuditKeyStatus])
		assert.Equal(t, eventSubscriberID, auditParam(t, record, "caller_plugin_id"))
		assert.Equal(t, eventPublisherID, auditParam(t, record, "target_plugin_id"))
		assert.Equal(t, "create_item", auditParam(t, record, "action"))
		assert.Equal(t, th.BasicUser.Id, auditParam(t, record, "acting_user_id"))
		assert.Equal(t, call.TraceID, auditParam(t, record, "trace_id"))
		assert.Equal(t, eventbus.ActionResultOK, auditParam(t, record, "result"))

		user := th.CreateUser(t)
		cause := deliveryCause(t, "gone-origin", &model.EmitOptions{OriginUserID: user.Id})
		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)
		_, err = subscriberAPI.ExecuteAction(createItem("gone-origin", user.Id), cause)
		require.ErrorIs(t, err, model.ErrActingUserInvalid, "an origin user deactivated mid-chain can't be acted as")
		require.ErrorIs(t, emitItem(t, "gone-origin-again", &model.EmitOptions{OriginUserID: user.Id}), model.ErrActingUserInvalid)
		assert.Len(t, actOnBehalfAudits(), before+2, "only chains that start are audited")
		assert.Len(t, actionAudits(), actionsBefore+1, "a refused action call is not audited")

		grantActOnBehalf()
		t.Cleanup(func() { grantActOnBehalf(eventPublisherID, eventSubscriberID) })
		require.ErrorIs(t, emitItem(t, "revoked", &model.EmitOptions{OriginUserID: th.BasicUser.Id}), model.ErrActingUserNotAllowed)
		assert.Len(t, actOnBehalfAudits(), before+2)
	})

	t.Run("an expired cause is refused", func(t *testing.T) {
		cause := deliveryCause(t, "expiring", nil)
		clock.advance(eventBusTestLimits.TokenTTL + time.Minute)
		_, err := subscriberAPI.ExecuteAction(createItem("x", ""), cause)
		require.ErrorIs(t, err, model.ErrEventCauseExpired)
	})

	t.Run("a slow subscriber never blocks the publisher", func(t *testing.T) {
		subs := []model.EventSubscription{
			{ID: "created", Event: eventPublisherID + "/item_created"},
			{ID: "group", Event: eventPublisherID + "/items/*"},
		}
		// The admin maximums cap what the subscriber asks for: one worker and one queued delivery.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.EventBusMaxQueueSize = model.NewPointer(1)
			cfg.PluginSettings.EventBusMaxWorkers = model.NewPointer(1)
		})
		require.NoError(t, subscriberAPI.SetSubscriptions(subs, model.SubscriptionOptions{QueueSize: 100, Workers: 4}))
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.PluginSettings.EventBusMaxQueueSize = model.NewPointer(eventbus.DefaultMaxQueueSize)
				cfg.PluginSettings.EventBusMaxWorkers = model.NewPointer(eventbus.DefaultMaxWorkers)
			})
			require.NoError(t, subscriberAPI.SetSubscriptions(subs, model.SubscriptionOptions{}))
		})

		emit := func(t *testing.T, itemID string) {
			t.Helper()
			start := time.Now()
			require.NoError(t, emitItem(t, itemID, nil))
			assert.Less(t, time.Since(start), eventBusTestLimits.DeliveryTimeout/2, "emitting doesn't wait on subscribers")
		}
		release := func(t *testing.T, itemID string) {
			t.Helper()
			require.Nil(t, th.App.SetPluginKey(eventSubscriberID, "release_"+itemID, []byte("1")))
		}

		t.Run("a full queue drops new deliveries", func(t *testing.T) {
			emit(t, "busy")
			waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_busy")
			emit(t, "fill")
			emit(t, "overflow")
			// A test paused past the delivery timeout reports the same drop as stuck.
			drops := metrics.count("IncrementPluginEventDrop", eventSubscriberID, itemEvent, "queue_full") + metrics.count("IncrementPluginEventDrop", eventSubscriberID, itemEvent, "stuck")
			assert.Equal(t, 1, drops)

			release(t, "busy")
			waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_fill")
			_, delivered := readPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_overflow")
			assert.False(t, delivered)
		})

		t.Run("a call past its timeout pauses the subscriber until it returns", func(t *testing.T) {
			timeoutsBefore := metrics.count("IncrementPluginEventTimeout", eventSubscriberID, itemEvent)
			stuckBefore := metrics.count("IncrementPluginEventDrop", eventSubscriberID, itemEvent, "stuck")
			emit(t, "slow")
			waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_slow")
			require.Eventually(t, func() bool {
				return metrics.count("IncrementPluginEventTimeout", eventSubscriberID, itemEvent) > timeoutsBefore
			}, 3*eventBusTestLimits.DeliveryTimeout, 20*time.Millisecond)

			emit(t, "queued")
			emit(t, "dropped")
			assert.Equal(t, stuckBefore+1, metrics.count("IncrementPluginEventDrop", eventSubscriberID, itemEvent, "stuck"))
			_, delivered := readPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_queued")
			assert.False(t, delivered, "the paused worker holds queued deliveries until the call returns")

			release(t, "slow")
			waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_queued")
			_, delivered = readPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_dropped")
			assert.False(t, delivered)
		})
	})

	t.Run("emits and deliveries are counted", func(t *testing.T) {
		assert.Positive(t, metrics.count("IncrementPluginEventEmit", eventPublisherID, itemEvent))
		assert.Positive(t, metrics.count("IncrementPluginEventDelivery", eventSubscriberID, itemEvent))
	})

	t.Run("a bot ID rewritten in the caller's KV store is not trusted", func(t *testing.T) {
		botID := waitForPluginRecord[string](t, th, eventSubscriberID, "bot_id")
		require.Nil(t, th.App.SetPluginKey(eventSubscriberID, botUserKey, []byte(th.SystemAdminUser.Id)))
		t.Cleanup(func() { require.Nil(t, th.App.SetPluginKey(eventSubscriberID, botUserKey, []byte(botID))) })

		_, err := subscriberAPI.ExecuteAction(createItem("tampered-bot", ""), deliveryCause(t, "tampered-bot", nil))
		require.NoError(t, err)
		call := waitForPluginRecord[model.ActionCall](t, th, eventPublisherID, "action_call_tampered-bot")
		assert.Equal(t, botID, call.ActingUserID)
	})

	t.Run("calling a plugin without OnActionCall fails", func(t *testing.T) {
		_, err := (&eventBusHooks{ch: th.App.ch}).OnActionCall(eventSubscriberID, &model.ActionCall{})
		require.Error(t, err)
	})

	t.Run("SetSubscriptions requires OnEvent", func(t *testing.T) {
		err := publisherAPI.SetSubscriptions([]model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{})
		require.ErrorIs(t, err, model.ErrSubscriberHookMissing)
	})

	t.Run("RegisterAction requires OnActionCall", func(t *testing.T) {
		err := subscriberAPI.RegisterAction(model.ActionDescriptor{Type: "noop", Label: "Noop"})
		require.ErrorIs(t, err, model.ErrActionHookMissing)
	})

	t.Run("deactivating the publisher removes its contributions", func(t *testing.T) {
		before, err := publisherAPI.ListEventContributions(nil)
		require.NoError(t, err)

		require.True(t, env.Deactivate(eventPublisherID))
		catalog, err := publisherAPI.ListEventContributions(nil)
		require.NoError(t, err)
		assert.Empty(t, catalog.Groups)
		assert.Empty(t, catalog.Events)
		assert.Empty(t, catalog.Actions)
		_, err = publisherAPI.EmitEvent("item_created", nil, "", nil)
		require.ErrorIs(t, err, model.ErrEventNotRegistered)

		_, _, err = env.Activate(eventPublisherID)
		require.NoError(t, err)
		after, err := publisherAPI.ListEventContributions(nil)
		require.NoError(t, err)
		assert.Equal(t, before.Hash, after.Hash)
	})

	t.Run("restarting the publisher re-registers the same contributions", func(t *testing.T) {
		before, err := publisherAPI.ListEventContributions(nil)
		require.NoError(t, err)

		require.NoError(t, env.RestartPlugin(eventPublisherID))
		after, err := publisherAPI.ListEventContributions(nil)
		require.NoError(t, err)
		assert.Equal(t, before.Hash, after.Hash)
		assert.Len(t, after.Events, 1)
	})

	t.Run("deactivating the subscriber removes its subscriptions", func(t *testing.T) {
		require.True(t, env.Deactivate(eventSubscriberID))
		require.NoError(t, emitItem(t, "while-inactive", nil))

		_, _, err := env.Activate(eventSubscriberID)
		require.NoError(t, err)
		require.NoError(t, emitItem(t, "after-reactivation", nil))

		waitForPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_after-reactivation")
		_, delivered := readPluginRecord[model.EventDelivery](t, th, eventSubscriberID, "delivery_while-inactive")
		assert.False(t, delivered, "an event emitted while the subscriber was inactive is never delivered")
	})

	// This runs last: the subscriber's event would otherwise show up in the catalog checks above.
	t.Run("starting chains is rate limited per plugin", func(t *testing.T) {
		require.NoError(t, subscriberAPI.RegisterEvent(model.EventDescriptor{Name: "ping", Label: "Ping", Version: 1}))
		ping := func() error {
			_, err := subscriberAPI.EmitEvent("ping", nil, "", nil)
			return err
		}

		// Refill the bucket the calls above spent when they started chains.
		clock.advance(time.Duration(eventBusTestRootBurst / eventBusTestRootRate * float64(time.Second)))
		for i := range eventBusTestRootBurst {
			require.NoError(t, ping(), "emit %d", i+1)
		}
		require.ErrorIs(t, ping(), model.ErrEventRootRateLimited)
		_, err := subscriberAPI.ExecuteAction(createItem("x", ""), "")
		require.ErrorIs(t, err, model.ErrEventRootRateLimited, "calls that start a chain share the limit")
		assert.Equal(t, 2, metrics.count("IncrementPluginEventRefusal", eventSubscriberID, "root_rate"))
		require.NoError(t, emitItem(t, "another-publisher", nil), "each plugin has its own limit")

		clock.advance(time.Duration(float64(time.Second) / eventBusTestRootRate))
		require.NoError(t, ping(), "the limit refills over time")
		require.ErrorIs(t, ping(), model.ErrEventRootRateLimited)
	})

	t.Run("the support packet carries the bus diagnostics", func(t *testing.T) {
		file, err := th.App.getSupportPacketPluginEventBus(th.Context)
		require.NoError(t, err)
		assert.Equal(t, "plugin_event_bus.yaml", file.Filename)

		var diagnostics eventbus.Diagnostics
		require.NoError(t, yaml.Unmarshal(file.Body, &diagnostics))
		assert.True(t, diagnostics.Enabled)
		assert.Equal(t, eventbus.PluginRegistrations{Groups: 1, Events: 1, Actions: 1}, diagnostics.Registrations[eventPublisherID])
		assert.Positive(t, diagnostics.Subscribers[eventSubscriberID].Subscriptions)
		require.NotEmpty(t, diagnostics.RecentRefusals)
		last := diagnostics.RecentRefusals[len(diagnostics.RecentRefusals)-1]
		assert.Equal(t, eventSubscriberID, last.PluginID)
		assert.Equal(t, "root_rate", last.Limit)
	})
}
func TestPluginEventBusDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupEventBus(t, false)
	setupEventBusPlugins(t, th, disabledPublisherID, disabledSubscriberID)

	for _, pluginID := range []string{disabledPublisherID, disabledSubscriberID} {
		isDisabled := waitForPluginRecord[bool](t, th, pluginID, "activate_error_disabled")
		assert.True(t, isDisabled, "plugin %s sees ErrEventBusDisabled across RPC", pluginID)
	}

	api := th.NewPluginAPI(&model.Manifest{Id: disabledPublisherID})
	require.ErrorIs(t, api.RegisterEventGroup(model.EventGroup{Name: "items", Label: "Items"}), model.ErrEventBusDisabled)
	require.ErrorIs(t, api.RegisterEvent(model.EventDescriptor{Name: "item_created", Label: "Item created", Version: 1}), model.ErrEventBusDisabled)
	require.ErrorIs(t, api.RegisterAction(model.ActionDescriptor{Type: "create_item", Label: "Create item"}), model.ErrEventBusDisabled)
	require.ErrorIs(t, api.SetSubscriptions(nil, model.SubscriptionOptions{}), model.ErrEventBusDisabled)
	_, err := api.EmitEvent("item_created", nil, "", nil)
	require.ErrorIs(t, err, model.ErrEventBusDisabled)
	_, err = api.ExecuteAction(&model.ActionRequest{PluginID: disabledPublisherID, Action: "create_item"}, "")
	require.ErrorIs(t, err, model.ErrEventBusDisabled)
	_, err = api.ListEventContributions(nil)
	require.ErrorIs(t, err, model.ErrEventBusDisabled)

	_, called := readPluginRecord[model.ActionCall](t, th, disabledPublisherID, "action_call")
	assert.False(t, called)

	t.Run("turning the bus on reaches plugins that register in OnConfigurationChange", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PluginEventBus = true
		})
		require.True(t, th.App.GetPluginsEnvironment().IsActive(disabledPublisherID))

		catalog, err := api.ListEventContributions(nil)
		require.NoError(t, err)
		require.Len(t, catalog.Events, 1)
		assert.Equal(t, disabledPublisherID+"/item_created", catalog.Events[0].FullName())
	})
}

func TestPluginEventBusCauseKey(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupEventBus(t, true)

	key := th.App.ch.eventBusCauseKey.Load()
	require.NotNil(t, key)
	assert.Len(t, *key, 32)

	th.App.ch.eventBusCauseKey.Store(nil)
	require.NoError(t, th.App.ch.ensurePluginEventBusCauseKey())
	assert.Equal(t, *key, *th.App.ch.eventBusCauseKey.Load(), "every node loads the same stored key")

	for _, stored := range []string{"", "not hex"} {
		t.Run("an unusable stored key is replaced: "+strconv.Quote(stored), func(t *testing.T) {
			require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{Name: model.SystemPluginEventBusCauseKey, Value: stored}))
			th.App.ch.eventBusCauseKey.Store(nil)
			require.NoError(t, th.App.ch.ensurePluginEventBusCauseKey())

			replaced := th.App.ch.eventBusCauseKey.Load()
			require.NotNil(t, replaced)
			assert.Len(t, *replaced, 32)
			saved, err := th.App.Srv().Store().System().GetByName(model.SystemPluginEventBusCauseKey)
			require.NoError(t, err)
			assert.Equal(t, hex.EncodeToString(*replaced), saved.Value, "other nodes load the replacement")
		})
	}
}
