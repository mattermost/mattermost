// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func TestMetricsLabelEventsAndSubscribers(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	subs := []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}
	require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{}))

	release := make(chan struct{})
	tb.hooks.setOnEvent(func(string, *model.EventDelivery) error {
		<-release
		return nil
	})
	event := publisherID + "/item_created"
	for i := range 3 {
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
	}
	require.Eventually(t, func() bool {
		depth, ok := tb.metrics.gauge("depth:" + subscriberID)
		return ok && depth == 2
	}, 5*time.Second, 5*time.Millisecond, "one delivery is in progress and two are queued")

	close(release)
	waitForDeliveries(t, tb.hooks, subscriberID, 3)
	require.Eventually(t, func() bool {
		return len(tb.metrics.observed("latency:"+subscriberID+":"+event)) == 3
	}, 5*time.Second, 5*time.Millisecond)

	assert.Equal(t, 3, tb.metrics.count("emit:"+publisherID+":"+event))
	assert.Equal(t, 3, tb.metrics.count("delivery:"+subscriberID+":"+event))
	assert.Len(t, tb.metrics.observed("queue_wait:"+subscriberID), 3)
	for _, latency := range tb.metrics.observed("latency:" + subscriberID + ":" + event) {
		assert.GreaterOrEqual(t, latency, 0.0)
	}
	depth, _ := tb.metrics.gauge("depth:" + subscriberID)
	assert.Zero(t, depth)

	require.NoError(t, tb.SetSubscriptions(subscriberID, nil, model.SubscriptionOptions{}))
	_, ok := tb.metrics.gauge("depth:" + subscriberID)
	assert.False(t, ok, "a removed queue's gauges are reset")
	assert.Equal(t, 1, tb.metrics.count("reset:"+subscriberID))
}

func TestDropMetricsNameTheSubscriber(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	subs := []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}
	require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{QueueSize: 1}))

	release := make(chan struct{})
	defer close(release)
	tb.hooks.setOnEvent(func(string, *model.EventDelivery) error {
		<-release
		return nil
	})
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("busy"), "", nil))
	require.Eventually(t, func() bool {
		depth, ok := tb.metrics.gauge("depth:" + subscriberID)
		return ok && depth == 0
	}, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("queued"), "", nil))
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("dropped"), "", nil))

	assert.Equal(t, 1, tb.metrics.count("drop:"+subscriberID+":"+publisherID+"/item_created:"+dropQueueFull))
}

func TestStuckCallsGauge(t *testing.T) {
	tb := newTestBusWith(t, func(o *Options) {
		o.Limits = Limits{DeliveryTimeout: 20 * time.Millisecond}
	})
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))

	release := make(chan struct{})
	tb.hooks.setOnEvent(func(string, *model.EventDelivery) error {
		<-release
		return nil
	})
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("hang"), "", nil))
	require.Eventually(t, func() bool {
		stuck, _ := tb.metrics.gauge("stuck:" + subscriberID)
		return stuck == 1
	}, 5*time.Second, 5*time.Millisecond)

	close(release)
	require.Eventually(t, func() bool {
		stuck, _ := tb.metrics.gauge("stuck:" + subscriberID)
		return stuck == 0
	}, 5*time.Second, 5*time.Millisecond, "the gauge drops once the call returns")
}

func TestFanoutIsObservedAtDispatch(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	event := publisherID + "/item_created"
	for _, pluginID := range []string{subscriberID, publisher2ID} {
		require.NoError(t, tb.SetSubscriptions(pluginID, []model.EventSubscription{{ID: "s", Event: event}}, model.SubscriptionOptions{}))
	}

	release := make(chan struct{})
	defer close(release)
	tb.hooks.setOnEvent(func(string, *model.EventDelivery) error {
		<-release
		return nil
	})
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("a"), "", nil))
	require.NoError(t, tb.Emit(publisherID, "item_deleted", itemPayload("b"), "", nil))

	require.Eventually(t, func() bool {
		return len(tb.metrics.observed("fanout:"+publisherID+":"+event)) == 1 &&
			len(tb.metrics.observed("fanout:"+publisherID+":"+publisherID+"/item_deleted")) == 1
	}, 5*time.Second, 5*time.Millisecond, "fan-out is observed while the deliveries are still pending")
	assert.Equal(t, []float64{2}, tb.metrics.observed("fanout:"+publisherID+":"+event))
	assert.Equal(t, []float64{0}, tb.metrics.observed("fanout:"+publisherID+":"+publisherID+"/item_deleted"), "an event nobody subscribes to has no fan-out")
}

func TestStuckActionCallsAreReported(t *testing.T) {
	tb := newActionBusWith(t, func(o *Options) {
		o.Limits = Limits{ActionTimeout: 20 * time.Millisecond}
	})
	release := make(chan struct{})
	tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
		<-release
		return &model.ActionResult{}, nil
	}
	_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
	require.ErrorIs(t, err, model.ErrActionTimeout)

	stuck, _ := tb.metrics.gauge("stuck_actions:" + publisherID)
	assert.Equal(t, 1, stuck)
	assert.Equal(t, map[string]int{publisherID: 1}, tb.Diagnostics().StuckActionCalls)
	durations := tb.metrics.observed("action_duration:" + publisherID + "/create_item")
	require.Len(t, durations, 1)
	assert.GreaterOrEqual(t, durations[0], 0.02, "a timed-out call is observed at its timeout")

	close(release)
	require.Eventually(t, func() bool {
		stuck, ok := tb.metrics.gauge("stuck_actions:" + publisherID)
		return ok && stuck == 0
	}, 5*time.Second, 5*time.Millisecond, "the gauge drops once the call returns")
	assert.Empty(t, tb.Diagnostics().StuckActionCalls)
}

func TestActionCallMetricsAndAudit(t *testing.T) {
	const originUserID = "originuserid0000000000000a"
	call := func(tb *testBus, req *model.ActionRequest, origin string) error {
		_, err := tb.ExecuteAction(subscriberID, req, tb.deliveryCause(t, subscriberID, 0, origin))
		return err
	}
	key := func(target, action, result string) string {
		return "action:" + subscriberID + ">" + target + "/" + action + ":" + result
	}

	t.Run("a successful call as the caller's bot is counted and not audited", func(t *testing.T) {
		tb := newActionBus(t)
		require.NoError(t, call(tb, createItemRequest(), ""))
		assert.Equal(t, 1, tb.metrics.count(key(publisherID, "create_item", ActionResultOK)))
		assert.Len(t, tb.metrics.observed("action_duration:"+publisherID+"/create_item"), 1)
		assert.Empty(t, tb.hooks.actionAuditsRecorded())
	})

	t.Run("a call as the origin user is audited with its result", func(t *testing.T) {
		tb := newActionBus(t)
		req := createItemRequest()
		req.ActingUserID = originUserID
		require.NoError(t, call(tb, req, originUserID))

		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			return nil, model.NewAppError("OnActionCall", "test.failed", nil, "", http.StatusConflict)
		}
		var appErr *model.AppError
		require.ErrorAs(t, call(tb, req, originUserID), &appErr)

		assert.Equal(t, 1, tb.metrics.count(key(publisherID, "create_item", ActionResultTargetError)))
		audits := tb.hooks.actionAuditsRecorded()
		require.Len(t, audits, 2)
		assert.Contains(t, audits[0], subscriberID+">"+publisherID+"/create_item as "+originUserID)
		assert.Contains(t, audits[0], ": "+ActionResultOK)
		assert.Contains(t, audits[1], ": "+ActionResultTargetError)
	})

	t.Run("a transport failure is counted as failed", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			return nil, errors.New("rpc broke")
		}
		require.ErrorIs(t, call(tb, createItemRequest(), ""), model.ErrActionCallFailed)
		assert.Equal(t, 1, tb.metrics.count(key(publisherID, "create_item", ActionResultFailed)))
	})

	t.Run("a refused call is counted, with unknown targets collapsed", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.ungranted[subscriberID] = true
		req := createItemRequest()
		req.ActingUserID = model.NewId()
		require.ErrorIs(t, call(tb, req, ""), model.ErrActingUserNotAllowed)
		assert.Equal(t, 1, tb.metrics.count(key(publisherID, "create_item", ActionResultRefused)))

		require.ErrorIs(t, call(tb, &model.ActionRequest{PluginID: "com.example.made-up", Action: "anything"}, ""), model.ErrActionNotFound)
		assert.Equal(t, 1, tb.metrics.count(key(unknownLabel, unknownLabel, ActionResultRefused)))
		assert.Empty(t, tb.hooks.actionAuditsRecorded(), "a refused call is never audited")
		assert.Empty(t, tb.metrics.observed("action_duration:"+publisherID+"/create_item"), "a refused call has no duration")
	})
}

func TestRefusalsAreRecorded(t *testing.T) {
	tb := newTestBusWith(t, func(o *Options) { o.Limits = Limits{MaxDepth: 2} })
	tb.registerItemEvents(t)

	err := tb.Emit(publisherID, "item_created", itemPayload("deep"), tb.deliveryCause(t, publisherID, 1, ""), nil)
	require.ErrorIs(t, err, model.ErrEventDepthExceeded)
	assert.Equal(t, 1, tb.metrics.count("refusal:"+publisherID+":"+limitDepth))

	refusals := tb.Diagnostics().RecentRefusals
	require.Len(t, refusals, 1)
	assert.Equal(t, publisherID, refusals[0].PluginID)
	assert.Equal(t, limitDepth, refusals[0].Limit)
	assert.Equal(t, model.ErrEventDepthExceeded.ID, refusals[0].ErrorID)
	assert.NotEmpty(t, refusals[0].TraceID)
	assert.Equal(t, []string{"test/root", publisherID + "/item_created"}, refusals[0].Path)
	assert.Equal(t, tb.clock.Now().UnixMilli(), refusals[0].At)
}

func TestRefusalLogKeepsTheMostRecent(t *testing.T) {
	var log refusalLog
	for i := range maxRecentRefusals + 5 {
		log.add(Refusal{At: int64(i)})
	}
	refusals := log.list()
	require.Len(t, refusals, maxRecentRefusals)
	assert.Equal(t, int64(5), refusals[0].At, "the oldest are forgotten")
	assert.Equal(t, int64(maxRecentRefusals+4), refusals[maxRecentRefusals-1].At)
}

func TestDiagnostics(t *testing.T) {
	tb := newActionBus(t)
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{
		{ID: "a", Event: "*"},
		{ID: "b", Event: publisherID + "/*"},
	}, model.SubscriptionOptions{QueueSize: 10, Workers: 2}))

	d := tb.Diagnostics()
	assert.True(t, d.Enabled)
	assert.Equal(t, PluginRegistrations{Groups: 1, Events: 3, Actions: 1}, d.Registrations[publisherID])
	assert.Equal(t, PluginRegistrations{Events: 1}, d.Registrations[publisher2ID])
	assert.Equal(t, SubscriberStats{Subscriptions: 2, QueueSize: 10, Workers: 2}, d.Subscribers[subscriberID])
	assert.Empty(t, d.RecentRefusals)

	tb.enabled.Store(false)
	assert.False(t, tb.Diagnostics().Enabled, "diagnostics work while the bus is disabled")
}

func TestTraceLogging(t *testing.T) {
	newBus := func(t *testing.T, levels ...mlog.Level) (*testBus, *mlog.Buffer) {
		logger, err := mlog.NewLogger()
		require.NoError(t, err)
		buffer := &mlog.Buffer{}
		require.NoError(t, mlog.AddWriterTarget(logger, buffer, true, levels...))
		t.Cleanup(func() { require.NoError(t, logger.Shutdown()) })
		tb := newTestBusWith(t, func(o *Options) { o.Logger = logger })
		tb.registerItemEvents(t)
		tb.hooks.bots[subscriberID] = callerBotID
		require.NoError(t, tb.RegisterAction(publisherID, createItemAction()))
		require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))
		return tb, buffer
	}
	run := func(t *testing.T, tb *testBus) {
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("traced"), "", nil))
		waitForDeliveries(t, tb.hooks, subscriberID, 1)
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		require.NoError(t, err)
	}

	t.Run("the event bus trace level logs emits, deliveries and calls", func(t *testing.T) {
		tb, buffer := newBus(t, mlog.LvlPluginEventBusTrace)
		run(t, tb)
		require.Eventually(t, func() bool {
			out := buffer.String()
			for _, msg := range []string{"Emitted plugin event", "Queued plugin event delivery", "Delivering plugin event", "Delivered plugin event", "Called plugin action"} {
				if !strings.Contains(out, msg) {
					return false
				}
			}
			return true
		}, 5*time.Second, 10*time.Millisecond)
		assert.Contains(t, buffer.String(), `"trace_id"`)
	})

	t.Run("nothing is traced without the level", func(t *testing.T) {
		tb, buffer := newBus(t, mlog.LvlPluginEventBusWarn)
		run(t, tb)
		require.NoError(t, tb.logger.Flush())
		assert.NotContains(t, buffer.String(), "Emitted plugin event")
	})

	t.Run("loop refusals are warnings with the path", func(t *testing.T) {
		tb, buffer := newBus(t, mlog.LvlPluginEventBusWarn)
		err := tb.Emit(publisherID, "item_created", itemPayload("deep"), tb.deliveryCause(t, publisherID, DefaultMaxDepth-1, ""), nil)
		require.ErrorIs(t, err, model.ErrEventDepthExceeded)
		require.Eventually(t, func() bool { return strings.Contains(buffer.String(), "Refused a plugin event bus call") }, 5*time.Second, 10*time.Millisecond)
		assert.Contains(t, buffer.String(), "test/root -> "+publisherID+"/item_created")
	})
}
