// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	publisherID  = "com.example.publisher"
	publisher2ID = "com.example.publisher2"
	subscriberID = "com.example.subscriber"
	otherID      = "com.example.other"
)

// fakeHooks is a HookInvoker where every plugin is active and implements every hook unless told
// otherwise.
type fakeHooks struct {
	mu       sync.Mutex
	inactive map[string]bool
	starting map[string]bool
	// startingSeen counts IsStarting calls that returned true.
	startingSeen  map[string]int
	missingHooks  map[string]map[int]bool
	bots          map[string]string
	botErr        error
	inactiveUsers map[string]bool
	deliveries    map[string][]*model.EventDelivery
	calls         map[string][]*model.ActionCall
	// ungranted lists plugins without the right to act on behalf of a user; others have it.
	ungranted    map[string]bool
	audits       []string
	actionAudits []string

	// onEvent, if set, runs before the delivery is recorded. It may block.
	onEvent      func(pluginID string, d *model.EventDelivery) error
	onActionCall func(pluginID string, call *model.ActionCall) (*model.ActionResult, error)
	// onBotLookup, if set, runs at the start of BotUserID without the lock held.
	onBotLookup func()
}

func newFakeHooks() *fakeHooks {
	return &fakeHooks{
		inactive:      map[string]bool{},
		starting:      map[string]bool{},
		startingSeen:  map[string]int{},
		missingHooks:  map[string]map[int]bool{},
		bots:          map[string]string{},
		inactiveUsers: map[string]bool{},
		deliveries:    map[string][]*model.EventDelivery{},
		calls:         map[string][]*model.ActionCall{},
		ungranted:     map[string]bool{},
	}
}

func (f *fakeHooks) IsActive(pluginID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.inactive[pluginID]
}

func (f *fakeHooks) IsStarting(pluginID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.starting[pluginID] {
		f.startingSeen[pluginID]++
	}
	return f.starting[pluginID]
}

func (f *fakeHooks) startingObserved(pluginID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startingSeen[pluginID]
}

func (f *fakeHooks) setStarting(pluginID string, starting bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starting[pluginID] = starting
}

func (f *fakeHooks) Implements(pluginID string, hookID int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.inactive[pluginID] && !f.missingHooks[pluginID][hookID]
}

func (f *fakeHooks) OnEvent(pluginID string, d *model.EventDelivery) error {
	f.mu.Lock()
	onEvent := f.onEvent
	f.mu.Unlock()

	var err error
	if onEvent != nil {
		err = onEvent(pluginID, d)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.deliveries[pluginID] = append(f.deliveries[pluginID], d)
	return err
}

func (f *fakeHooks) OnActionCall(pluginID string, call *model.ActionCall) (*model.ActionResult, error) {
	f.mu.Lock()
	f.calls[pluginID] = append(f.calls[pluginID], call)
	onActionCall := f.onActionCall
	f.mu.Unlock()

	if onActionCall != nil {
		return onActionCall(pluginID, call)
	}
	return &model.ActionResult{}, nil
}

func (f *fakeHooks) BotUserID(pluginID string) (string, error) {
	if f.onBotLookup != nil {
		f.onBotLookup()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bots[pluginID], f.botErr
}

func (f *fakeHooks) UserIsActive(userID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.inactiveUsers[userID]
}

func (f *fakeHooks) CanActOnBehalf(pluginID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.ungranted[pluginID]
}

func (f *fakeHooks) AuditActOnBehalf(pluginID, event, userID, traceID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audits = append(f.audits, pluginID+"/"+event+" as "+userID+" in "+traceID)
}

func (f *fakeHooks) AuditActionOnBehalf(callerID, targetID, action, userID, traceID, result string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actionAudits = append(f.actionAudits, callerID+">"+targetID+"/"+action+" as "+userID+" in "+traceID+": "+result)
}

func (f *fakeHooks) actionAuditsRecorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.actionAudits...)
}

func (f *fakeHooks) setInactive(pluginID string, inactive bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inactive[pluginID] = inactive
}

func (f *fakeHooks) setMissingHook(pluginID string, hookID int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.missingHooks[pluginID] == nil {
		f.missingHooks[pluginID] = map[int]bool{}
	}
	f.missingHooks[pluginID][hookID] = true
}

func (f *fakeHooks) setOnEvent(fn func(pluginID string, d *model.EventDelivery) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onEvent = fn
}

func (f *fakeHooks) delivered(pluginID string) []*model.EventDelivery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*model.EventDelivery(nil), f.deliveries[pluginID]...)
}

func (f *fakeHooks) actionCalls(pluginID string) []*model.ActionCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*model.ActionCall(nil), f.calls[pluginID]...)
}

// fakeMetrics counts what the bus reports, and keeps the last value of each gauge.
type fakeMetrics struct {
	mu           sync.Mutex
	counters     map[string]int
	gauges       map[string]int
	observations map[string][]float64
}

func (m *fakeMetrics) inc(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.counters == nil {
		m.counters = map[string]int{}
	}
	m.counters[key]++
}

func (m *fakeMetrics) count(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.counters[key]
}

func (m *fakeMetrics) setGauge(key string, value int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gauges == nil {
		m.gauges = map[string]int{}
	}
	m.gauges[key] = value
}

// gauge returns the gauge's last value, and false if it is unset or was reset.
func (m *fakeMetrics) gauge(key string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.gauges[key]
	return value, ok
}

func (m *fakeMetrics) observe(key string, value float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.observations == nil {
		m.observations = map[string][]float64{}
	}
	m.observations[key] = append(m.observations[key], value)
}

func (m *fakeMetrics) observed(key string) []float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]float64(nil), m.observations[key]...)
}

func (m *fakeMetrics) IncrementPluginEventEmit(publisher, event string) {
	m.inc("emit:" + publisher)
	m.inc("emit:" + publisher + ":" + event)
}

func (m *fakeMetrics) IncrementPluginEventDelivery(subscriber, event string) {
	m.inc("delivery:" + subscriber)
	m.inc("delivery:" + subscriber + ":" + event)
}

func (m *fakeMetrics) IncrementPluginEventDrop(subscriber, event, reason string) {
	m.inc("drop:" + reason)
	m.inc("drop:" + subscriber + ":" + reason)
	m.inc("drop:" + subscriber + ":" + event + ":" + reason)
}

func (m *fakeMetrics) IncrementPluginEventTimeout(subscriber, event string) {
	m.inc("timeout:" + subscriber)
}

func (m *fakeMetrics) IncrementPluginEventRefusal(pluginID, limit string) {
	m.inc("refusal:" + limit)
	m.inc("refusal:" + pluginID + ":" + limit)
}

func (m *fakeMetrics) IncrementPluginEventActionCall(caller, target, action, result string) {
	m.inc("action:" + caller + ">" + target + "/" + action + ":" + result)
}

func (m *fakeMetrics) ObservePluginEventActionCallDuration(target, action string, seconds float64) {
	m.observe("action_duration:"+target+"/"+action, seconds)
}

func (m *fakeMetrics) ObservePluginEventFanout(publisher, event string, subscribers int) {
	m.observe("fanout:"+publisher+":"+event, float64(subscribers))
}

func (m *fakeMetrics) ObservePluginEventQueueWait(subscriber string, seconds float64) {
	m.observe("queue_wait:"+subscriber, seconds)
}

func (m *fakeMetrics) ObservePluginEventDeliveryLatency(subscriber string, seconds float64) {
	m.observe("latency:"+subscriber, seconds)
}

func (m *fakeMetrics) SetPluginEventQueueDepth(subscriber string, depth int) {
	m.setGauge("depth:"+subscriber, depth)
}

func (m *fakeMetrics) SetPluginEventStuckCalls(subscriber string, calls int) {
	m.setGauge("stuck:"+subscriber, calls)
}

func (m *fakeMetrics) SetPluginEventStuckActionCalls(target string, calls int) {
	m.setGauge("stuck_actions:"+target, calls)
}

func (m *fakeMetrics) ResetPluginEventSubscriber(subscriber string) {
	m.mu.Lock()
	delete(m.gauges, "depth:"+subscriber)
	delete(m.gauges, "stuck:"+subscriber)
	m.mu.Unlock()
	m.inc("reset:" + subscriber)
}

// fakeClock is a settable clock.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type testBus struct {
	*Bus
	hooks   *fakeHooks
	enabled *atomic.Bool
	metrics *fakeMetrics
	clock   *fakeClock
}

func newTestBus(t testing.TB, queueSize int) *testBus {
	t.Helper()
	return newTestBusWith(t, func(o *Options) { o.QueueSize = queueSize })
}

func newTestBusWith(t testing.TB, configure func(*Options)) *testBus {
	t.Helper()
	hooks := newFakeHooks()
	enabled := &atomic.Bool{}
	enabled.Store(true)
	metrics := &fakeMetrics{}
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0)}
	opts := Options{
		Hooks:    hooks,
		Logger:   mlog.CreateConsoleTestLogger(t),
		Enabled:  enabled.Load,
		Metrics:  metrics,
		Now:      clock.Now,
		CauseKey: func() []byte { return []byte("test-cause-key") },
	}
	if configure != nil {
		configure(&opts)
	}
	b, err := New(opts)
	require.NoError(t, err)
	t.Cleanup(b.Close)
	return &testBus{Bus: b, hooks: hooks, enabled: enabled, metrics: metrics, clock: clock}
}

// deliveryCause mints a delivery cause for pluginID at the given hop, as a delivery would carry.
func (tb *testBus) deliveryCause(t *testing.T, pluginID string, hop int, originUserID string) model.EventCause {
	t.Helper()
	cause, err := tb.causes.mint(causeClaims{
		Kind:         causeKindDelivery,
		ID:           model.NewId(),
		TraceID:      model.NewId(),
		Hop:          hop,
		PluginID:     pluginID,
		OriginUserID: originUserID,
		ExpiresAt:    tb.clock.Now().Add(time.Hour).UnixMilli(),
		Path:         []string{"test/root"},
	})
	require.NoError(t, err)
	return cause
}

// registerItemEvents registers the items group with item_created and item_deleted for
// publisherID, an ungrouped publisherID/other, and publisher2ID/item_created.
func (tb *testBus) registerItemEvents(t testing.TB) {
	t.Helper()
	require.NoError(t, tb.RegisterGroup(publisherID, model.EventGroup{Name: "items", Label: "Items"}))
	for _, name := range []string{"item_created", "item_deleted"} {
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent(name, "items")))
	}
	require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("other", "")))
	require.NoError(t, tb.RegisterEvent(publisher2ID, itemEvent("item_created", "")))
}

func itemEvent(name, group string) model.EventDescriptor {
	return model.EventDescriptor{
		Name:    name,
		Group:   group,
		Label:   name,
		Version: 1,
		Fields: []model.EventField{
			{Key: "item_id"},
			{Key: "count", Type: model.EventTypeInt},
			{Key: "urgent", Type: model.EventTypeBool},
			{Key: "description", Type: model.EventTypeTextarea},
		},
	}
}

func itemPayload(itemID string) map[string]model.EventValue {
	return map[string]model.EventValue{"item_id": model.EventTextValue(itemID)}
}

// waitForDeliveries waits until pluginID has received n deliveries.
func waitForDeliveries(t *testing.T, hooks *fakeHooks, pluginID string, n int) []*model.EventDelivery {
	t.Helper()
	require.Eventually(t, func() bool {
		return len(hooks.delivered(pluginID)) >= n
	}, 5*time.Second, 5*time.Millisecond)
	return hooks.delivered(pluginID)
}

// flush waits until every delivery queued so far for pluginID has been handled, by emitting a
// marker event the plugin is subscribed to through flushSubscription.
func (tb *testBus) flush(t *testing.T, pluginID string) {
	t.Helper()
	marker := model.NewId()
	require.NoError(t, tb.Emit(flushPublisherID, "flush", itemPayload(marker), "", nil))
	require.Eventually(t, func() bool {
		for _, d := range tb.hooks.delivered(pluginID) {
			if d.PublisherID == flushPublisherID && d.Payload["item_id"].Text == marker {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
}

const flushPublisherID = "com.example.flush"

func (tb *testBus) registerFlush(t *testing.T) {
	t.Helper()
	require.NoError(t, tb.RegisterEvent(flushPublisherID, itemEvent("flush", "")))
}

var flushSubscription = model.EventSubscription{ID: "flush", Event: flushPublisherID + "/flush"}

// nonFlush filters out flush markers.
func nonFlush(deliveries []*model.EventDelivery) []*model.EventDelivery {
	var out []*model.EventDelivery
	for _, d := range deliveries {
		if d.PublisherID != flushPublisherID {
			out = append(out, d)
		}
	}
	return out
}

var _ HookInvoker = (*fakeHooks)(nil)
