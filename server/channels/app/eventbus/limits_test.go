// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// errorLog collects errors reported from hook callbacks.
type errorLog struct {
	mu   sync.Mutex
	errs []error
}

func (l *errorLog) add(err error) {
	if err == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, err)
}

func (l *errorLog) all() []error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]error(nil), l.errs...)
}

func (l *errorLog) waitFor(t *testing.T) error {
	t.Helper()
	require.Eventually(t, func() bool { return len(l.all()) > 0 }, 5*time.Second, 5*time.Millisecond)
	return l.all()[0]
}

func TestSelfLoopThroughAnActionIsRefusedAtDepthLimit(t *testing.T) {
	tb := newActionBus(t)
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}, model.SubscriptionOptions{}))

	var refused errorLog
	tb.hooks.setOnEvent(func(pluginID string, d *model.EventDelivery) error {
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), d.Cause)
		refused.add(err)
		return nil
	})
	tb.hooks.onActionCall = func(_ string, call *model.ActionCall) (*model.ActionResult, error) {
		refused.add(tb.Emit(publisherID, "item_created", itemPayload("loop"), call.Cause, nil))
		return &model.ActionResult{}, nil
	}

	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("root"), "", nil))
	err := refused.waitFor(t)
	require.ErrorIs(t, err, model.ErrEventDepthExceeded)
	assert.Contains(t, err.Error(), "max depth 8")
	assert.Contains(t, err.Error(), subscriberID+">"+publisherID+"/create_item -> "+publisherID+"/item_created")
	assert.Len(t, refused.all(), 1)

	require.Eventually(t, func() bool { return len(tb.hooks.delivered(subscriberID)) == 8 }, 5*time.Second, 5*time.Millisecond)
	deliveries := tb.hooks.delivered(subscriberID)
	assert.Equal(t, 7, deliveries[len(deliveries)-1].Hop, "the last delivery is hop 7; an emit creating hop 8 is refused")
	assert.Equal(t, 1, tb.metrics.count("refusal:depth"))
}

func TestCrossPluginCycleIsRefusedAtDepthLimit(t *testing.T) {
	tb := newTestBus(t, 0)
	ids := []string{publisherID, publisher2ID, otherID}
	for _, id := range ids {
		require.NoError(t, tb.RegisterEvent(id, itemEvent("tick", "")))
	}
	for i, id := range ids {
		prev := ids[(i+len(ids)-1)%len(ids)]
		require.NoError(t, tb.SetSubscriptions(id, []model.EventSubscription{{ID: "s", Event: prev + "/tick"}}, model.SubscriptionOptions{}))
	}

	var refused errorLog
	tb.hooks.setOnEvent(func(pluginID string, d *model.EventDelivery) error {
		refused.add(tb.Emit(pluginID, "tick", itemPayload("t"), d.Cause, nil))
		return nil
	})

	require.NoError(t, tb.Emit(publisherID, "tick", itemPayload("root"), "", nil))
	err := refused.waitFor(t)
	require.ErrorIs(t, err, model.ErrEventDepthExceeded)

	// The refusal is recorded inside the last OnEvent, before that delivery is counted.
	total := func() int {
		n := 0
		for _, id := range ids {
			n += len(tb.hooks.delivered(id))
		}
		return n
	}
	require.Eventually(t, func() bool { return total() == 8 }, 5*time.Second, 5*time.Millisecond, "hops 0 to 7 are delivered")
	assert.Never(t, func() bool { return total() > 8 }, 50*time.Millisecond, 5*time.Millisecond, "nothing past the depth limit is delivered")
}

func TestWideFanOutExhaustsTheTraceBudgetBeforeDepth(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	require.NoError(t, tb.RegisterEvent(subscriberID, itemEvent("reply", "")))
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}, model.SubscriptionOptions{}))

	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("root"), "", nil))
	root := waitForDeliveries(t, tb.hooks, subscriberID, 1)[0]

	succeeded := 0
	var err error
	for range 300 {
		if err = tb.Emit(subscriberID, "reply", itemPayload("r"), root.Cause, nil); err != nil {
			break
		}
		succeeded++
	}
	require.ErrorIs(t, err, model.ErrEventBudgetExhausted)
	assert.Equal(t, DefaultTraceEmitBudget-1, succeeded, "the root emit is charged too")
	assert.Contains(t, err.Error(), publisherID+"/item_created -> "+subscriberID+"/reply")
	assert.Equal(t, 1, tb.metrics.count("refusal:emit_budget"))

	err = tb.Emit(publisherID, "item_created", itemPayload("again"), "", nil)
	require.NoError(t, err, "a new trace has its own budget")
}

func TestTraceExpiresWithItsRoot(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	require.NoError(t, tb.RegisterEvent(subscriberID, itemEvent("reply", "")))
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}, model.SubscriptionOptions{}))
	require.NoError(t, tb.SetSubscriptions(otherID, []model.EventSubscription{{ID: "s", Event: subscriberID + "/reply"}}, model.SubscriptionOptions{}))

	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("root"), "", nil))
	root := waitForDeliveries(t, tb.hooks, subscriberID, 1)[0]

	tb.clock.advance(DefaultTokenTTL / 2)
	require.NoError(t, tb.Emit(subscriberID, "reply", itemPayload("r"), root.Cause, nil))
	hop := waitForDeliveries(t, tb.hooks, otherID, 1)[0]

	rootClaims, err := tb.causes.parse(root.Cause)
	require.NoError(t, err)
	hopClaims, err := tb.causes.parse(hop.Cause)
	require.NoError(t, err)
	assert.Equal(t, rootClaims.ExpiresAt, hopClaims.ExpiresAt, "a later hop keeps the root's expiry")

	tb.clock.advance(DefaultTokenTTL / 2)
	_, err = tb.causes.parse(hop.Cause)
	require.ErrorIs(t, err, model.ErrEventCauseExpired)
}

func TestActionCallLimitPerDeliveryToken(t *testing.T) {
	tb := newActionBus(t)
	first := tb.deliveryCause(t, subscriberID, 0, "")
	second := tb.deliveryCause(t, subscriberID, 0, "")

	for range DefaultTokenCallLimit {
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), first)
		require.NoError(t, err)
	}
	_, err := tb.ExecuteAction(subscriberID, createItemRequest(), first)
	require.ErrorIs(t, err, model.ErrActionCallLimitExceeded)
	assert.Contains(t, err.Error(), subscriberID+">"+publisherID+"/create_item")
	assert.Len(t, tb.hooks.actionCalls(publisherID), DefaultTokenCallLimit)

	_, err = tb.ExecuteAction(subscriberID, createItemRequest(), second)
	require.NoError(t, err, "another delivery token has its own calls")
}

func TestExecuteActionCauses(t *testing.T) {
	tb := newActionBus(t)
	delivery := tb.deliveryCause(t, subscriberID, 0, "")

	callCause, err := tb.causes.mint(causeClaims{
		Kind: causeKindCall, ID: "k", TraceID: "t", PluginID: subscriberID,
		ExpiresAt: tb.clock.Now().Add(time.Hour).UnixMilli(),
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		cause   model.EventCause
		wantErr error
	}{
		{"call token", callCause, model.ErrActionCallTokenNotAllowed},
		{"token of another plugin", tb.deliveryCause(t, otherID, 0, ""), model.ErrEventCauseInvalid},
		{"garbage", "garbage", model.ErrEventCauseInvalid},
		{"delivery token", delivery, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := len(tb.hooks.actionCalls(publisherID))
			_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tc.cause)
			if tc.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.wantErr)
			assert.Len(t, tb.hooks.actionCalls(publisherID), before, "refused before reaching the target")
		})
	}

	t.Run("an expired token", func(t *testing.T) {
		expired := tb.deliveryCause(t, subscriberID, 0, "")
		tb.clock.advance(2 * time.Hour)
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), expired)
		require.ErrorIs(t, err, model.ErrEventCauseExpired)
	})
}

func TestRootEmitsAreRateLimitedPerPublisher(t *testing.T) {
	tb := newTestBus(t, 0)
	const events = 100
	for i := range events {
		require.NoError(t, tb.RegisterEvent(publisherID, itemEvent(fmt.Sprintf("event_%d", i), "")))
	}

	allowed := 0
	var err error
	for i := range events {
		if err = tb.Emit(publisherID, fmt.Sprintf("event_%d", i), itemPayload("x"), "", nil); err != nil {
			break
		}
		allowed++
	}
	require.ErrorIs(t, err, model.ErrEventRootRateLimited)
	assert.Equal(t, DefaultRootBurst, allowed, "rotating event names does not reset the limit")

	require.NoError(t, tb.RegisterEvent(publisher2ID, itemEvent("event_0", "")))
	require.NoError(t, tb.Emit(publisher2ID, "event_0", itemPayload("x"), "", nil), "limits are per publisher")

	tb.clock.advance(time.Second)
	require.NoError(t, tb.Emit(publisherID, "event_0", itemPayload("x"), "", nil), "tokens refill over time")
}

func TestRootRateFollowsSettings(t *testing.T) {
	var burst atomic.Int32
	burst.Store(2)
	tb := newTestBusWith(t, func(o *Options) {
		o.Settings = func() Settings { return Settings{RootRate: 1, RootBurst: int(burst.Load())} }
	})
	require.NoError(t, tb.RegisterEvent(publisherID, itemEvent("item_created", "")))
	emit := func() error { return tb.Emit(publisherID, "item_created", itemPayload("x"), "", nil) }

	require.NoError(t, emit())
	require.NoError(t, emit())
	err := emit()
	require.ErrorIs(t, err, model.ErrEventRootRateLimited)
	assert.Contains(t, err.Error(), "at most 1 traces per second")

	burst.Store(4)
	tb.clock.advance(10 * time.Second)
	for range 4 {
		require.NoError(t, emit(), "a higher burst applies at once")
	}
	require.ErrorIs(t, emit(), model.ErrEventRootRateLimited)
}

func TestRootActionCalls(t *testing.T) {
	const originID = "originuseridoriginuserid12"
	rootCall := func(tb *testBus, acting string) (*model.ActionCall, error) {
		req := createItemRequest()
		req.ActingUserID = acting
		if _, err := tb.ExecuteAction(subscriberID, req, ""); err != nil {
			return nil, err
		}
		calls := tb.hooks.actionCalls(publisherID)
		return calls[len(calls)-1], nil
	}

	t.Run("an empty cause starts a new trace", func(t *testing.T) {
		tb := newActionBus(t)
		first, err := rootCall(tb, "")
		require.NoError(t, err)
		second, err := rootCall(tb, "")
		require.NoError(t, err)

		assert.NotEmpty(t, first.TraceID)
		assert.NotEqual(t, first.TraceID, second.TraceID)
		assert.Zero(t, first.Hop)
		assert.Equal(t, model.ActingAsBot, first.ActingAs)
		assert.Empty(t, first.OriginUserID)
		claims, err := tb.causes.parse(first.Cause)
		require.NoError(t, err)
		assert.Equal(t, causeKindCall, claims.Kind)
		assert.Equal(t, []string{subscriberID + ">" + publisherID + "/create_item"}, claims.Path)
		assert.Empty(t, tb.hooks.audits)
	})

	t.Run("root calls share the rate limit of root emits", func(t *testing.T) {
		tb := newActionBusWith(t, func(o *Options) {
			o.Settings = func() Settings { return Settings{RootRate: 1, RootBurst: 2} }
		})
		require.NoError(t, tb.RegisterEvent(subscriberID, itemEvent("ping", "")))
		require.NoError(t, tb.Emit(subscriberID, "ping", itemPayload("x"), "", nil))
		_, err := rootCall(tb, "")
		require.NoError(t, err)

		_, err = rootCall(tb, "")
		require.ErrorIs(t, err, model.ErrEventRootRateLimited)
		require.ErrorIs(t, tb.Emit(subscriberID, "ping", itemPayload("x"), "", nil), model.ErrEventRootRateLimited)
		assert.Equal(t, 2, tb.metrics.count("refusal:root_rate"))

		_, err = tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		require.NoError(t, err, "calls that continue a chain are not rate limited")
	})

	t.Run("a granted caller may start the chain on behalf of a user", func(t *testing.T) {
		tb := newActionBus(t)
		call, err := rootCall(tb, originID)
		require.NoError(t, err)
		assert.Equal(t, originID, call.ActingUserID)
		assert.Equal(t, model.ActingAsOriginUser, call.ActingAs)
		assert.Equal(t, originID, call.OriginUserID)
		assert.Equal(t, subscriberID, call.OriginUserSetBy)
		assert.Equal(t, []string{subscriberID + ">" + publisherID + "/create_item as " + originID + " in " + call.TraceID + ": ok"}, tb.hooks.actionAuditsRecorded())
		assert.Empty(t, tb.hooks.audits, "the call is audited once, as an action on behalf of the user")

		claims, err := tb.causes.parse(call.Cause)
		require.NoError(t, err)
		assert.Equal(t, originID, claims.OriginUserID, "the target's emits keep the origin")
		assert.Equal(t, subscriberID, claims.OriginBy)
	})

	t.Run("a caller without the grant may not", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.ungranted[subscriberID] = true
		_, err := rootCall(tb, originID)
		require.ErrorIs(t, err, model.ErrActingUserNotAllowed)
		assert.Equal(t, 1, tb.metrics.count("refusal:origin_user"))
		assert.Empty(t, tb.hooks.actionCalls(publisherID))
		assert.Empty(t, tb.hooks.audits)

		_, err = rootCall(tb, callerBotID)
		require.NoError(t, err, "its own bot needs no grant")
	})

	t.Run("the user must be active", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.inactiveUsers[originID] = true
		_, err := rootCall(tb, originID)
		require.ErrorIs(t, err, model.ErrActingUserInvalid)
		assert.Empty(t, tb.hooks.audits)
	})
}

func TestCausesVerifyAcrossNodes(t *testing.T) {
	key := func() []byte { return []byte("shared") }
	nodeA := newTestBusWith(t, func(o *Options) { o.CauseKey = key })
	nodeB := newTestBusWith(t, func(o *Options) { o.CauseKey = key })
	other := newTestBusWith(t, func(o *Options) { o.CauseKey = func() []byte { return []byte("different") } })

	cause := nodeA.deliveryCause(t, subscriberID, 2, "u")
	claims, err := nodeB.verifyCause(subscriberID, cause)
	require.NoError(t, err)
	assert.Equal(t, 2, claims.Hop)

	_, err = other.verifyCause(subscriberID, cause)
	require.ErrorIs(t, err, model.ErrEventCauseInvalid)
}

func TestActingUserRules(t *testing.T) {
	const (
		originID = "originuseridoriginuserid12"
		otherID  = "otheruseridotheruserid1234"
	)
	call := func(tb *testBus, acting string) error {
		req := createItemRequest()
		req.ActingUserID = acting
		_, err := tb.ExecuteAction(subscriberID, req, tb.deliveryCause(t, subscriberID, 0, originID))
		return err
	}
	acting := func(tb *testBus) string {
		calls := tb.hooks.actionCalls(publisherID)
		return calls[len(calls)-1].ActingUserID
	}

	t.Run("defaults to the caller's bot", func(t *testing.T) {
		tb := newActionBus(t)
		require.NoError(t, call(tb, ""))
		assert.Equal(t, callerBotID, acting(tb))
		require.NoError(t, call(tb, callerBotID))
		assert.Equal(t, callerBotID, acting(tb))
	})

	t.Run("the chain's origin user is allowed", func(t *testing.T) {
		tb := newActionBus(t)
		require.NoError(t, call(tb, originID))
		assert.Equal(t, originID, acting(tb))
		assert.Equal(t, model.ActingAsOriginUser, tb.hooks.actionCalls(publisherID)[0].ActingAs)
		assert.Equal(t, originID, tb.hooks.actionCalls(publisherID)[0].OriginUserID)
	})

	t.Run("a granted caller may act as any other user and the chain keeps its origin", func(t *testing.T) {
		tb := newActionBus(t)
		require.NoError(t, call(tb, otherID))

		c := tb.hooks.actionCalls(publisherID)[0]
		assert.Equal(t, otherID, c.ActingUserID)
		assert.Equal(t, model.ActingAsGrantedUser, c.ActingAs)
		assert.Equal(t, originID, c.OriginUserID)
		assert.Equal(t, []string{subscriberID + ">" + publisherID + "/create_item as " + otherID + " in " + c.TraceID + ": ok"}, tb.hooks.actionAuditsRecorded())
		assert.Empty(t, tb.hooks.audits, "the call is audited once, as an action on behalf of the user")

		claims, err := tb.causes.parse(c.Cause)
		require.NoError(t, err)
		assert.Equal(t, originID, claims.OriginUserID, "the target's emits keep the origin, not the granted user")
	})

	t.Run("a caller without the grant may not act as any other user", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.ungranted[subscriberID] = true
		err := call(tb, otherID)
		require.ErrorIs(t, err, model.ErrActingUserNotAllowed)
		assert.Equal(t, 1, tb.metrics.count("refusal:origin_user"))
		assert.Empty(t, tb.hooks.actionCalls(publisherID))
		assert.Empty(t, tb.hooks.actionAuditsRecorded())
	})

	t.Run("a granted user must be active", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.inactiveUsers[otherID] = true
		require.ErrorIs(t, call(tb, otherID), model.ErrActingUserInvalid)
		assert.Empty(t, tb.hooks.actionCalls(publisherID))
		assert.Empty(t, tb.hooks.actionAuditsRecorded())
	})

	t.Run("an origin user deactivated mid-chain is refused", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.inactiveUsers[originID] = true
		require.ErrorIs(t, call(tb, originID), model.ErrActingUserInvalid)
	})
}

func TestExpiringCounterCapacity(t *testing.T) {
	const limit = 3
	newCounter := func() (*expiringCounter, *fakeClock) {
		clock := &fakeClock{now: time.Unix(0, 0)}
		c := newExpiringCounter(clock.Now)
		c.maxKeys = 100
		return c, clock
	}
	spend := func(c *expiringCounter, key string) {
		for range limit {
			require.True(t, c.charge(key, limit, time.Hour))
		}
	}

	t.Run("a full counter forgets the least charged live keys first", func(t *testing.T) {
		c, _ := newCounter()
		spend(c, "spent")
		for i := range c.maxKeys - 1 {
			require.True(t, c.charge(fmt.Sprint(i), limit, time.Hour))
		}

		for i := range 10 * c.maxKeys {
			require.True(t, c.charge(fmt.Sprint("new", i), limit, time.Hour))
		}
		assert.LessOrEqual(t, len(c.entries), c.maxKeys)
		assert.False(t, c.charge("spent", limit, time.Hour), "a spent key keeps its count")
	})

	t.Run("expired keys go before live ones", func(t *testing.T) {
		c, clock := newCounter()
		for i := range c.maxKeys - 1 {
			require.True(t, c.charge(fmt.Sprint(i), limit, time.Minute))
		}
		clock.advance(30 * time.Second)
		require.True(t, c.charge("fresh", limit, time.Hour))
		clock.advance(time.Minute)

		require.True(t, c.charge("new", limit, time.Hour))
		assert.Len(t, c.entries, 2)
		assert.Contains(t, c.entries, "fresh")
	})
}

func TestRootOriginUser(t *testing.T) {
	const originID = "originuseridoriginuserid12"
	setup := func(t *testing.T) *testBus {
		tb := newTestBus(t, 0)
		tb.registerItemEvents(t)
		require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))
		return tb
	}
	emit := func(tb *testBus, origin string, cause model.EventCause) error {
		return tb.Emit(publisherID, "item_created", itemPayload("x"), cause, &model.EmitOptions{OriginUserID: origin})
	}

	t.Run("a chain may start without one", func(t *testing.T) {
		tb := setup(t)
		require.NoError(t, emit(tb, "", ""))
		assert.Empty(t, waitForDeliveries(t, tb.hooks, subscriberID, 1)[0].OriginUserID)
		assert.Empty(t, tb.hooks.audits)
	})

	t.Run("the chain carries the origin user and is audited", func(t *testing.T) {
		tb := setup(t)
		require.NoError(t, emit(tb, originID, ""))
		d := waitForDeliveries(t, tb.hooks, subscriberID, 1)[0]
		assert.Equal(t, originID, d.OriginUserID)
		assert.Equal(t, publisherID, d.OriginUserSetBy)
		assert.Equal(t, []string{publisherID + "/item_created as " + originID + " in " + d.TraceID}, tb.hooks.audits)
	})

	t.Run("only a plugin with the admin grant may name one", func(t *testing.T) {
		tb := setup(t)
		tb.hooks.ungranted[publisherID] = true
		require.ErrorIs(t, emit(tb, originID, ""), model.ErrActingUserNotAllowed)
		assert.Empty(t, tb.hooks.audits)
		assert.Equal(t, 1, tb.metrics.count("refusal:origin_user"))
	})

	t.Run("the origin user must be active", func(t *testing.T) {
		tb := setup(t)
		tb.hooks.inactiveUsers[originID] = true
		require.ErrorIs(t, emit(tb, originID, ""), model.ErrActingUserInvalid)
		assert.Empty(t, tb.hooks.audits)
		assert.Equal(t, 1, tb.metrics.count("refusal:origin_user"))
	})

	t.Run("a continued chain keeps its origin and ignores the option", func(t *testing.T) {
		tb := setup(t)
		require.NoError(t, emit(tb, "intruder", tb.deliveryCause(t, publisherID, 0, originID)))
		d := waitForDeliveries(t, tb.hooks, subscriberID, 1)[0]
		assert.Equal(t, originID, d.OriginUserID)
		assert.Empty(t, tb.hooks.audits)
	})
}

// blockingSubscriber subscribes subscriberID to publisher events and makes OnEvent block until
// release is closed. calls counts the OnEvent calls that started.
func blockingSubscriber(t *testing.T, tb *testBus, opts model.SubscriptionOptions) (calls *atomic.Int32, release func()) {
	t.Helper()
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}, opts))
	calls = &atomic.Int32{}
	released := make(chan struct{})
	var once sync.Once
	release = func() { once.Do(func() { close(released) }) }
	t.Cleanup(release)
	tb.hooks.setOnEvent(func(pluginID string, d *model.EventDelivery) error {
		if pluginID == subscriberID {
			calls.Add(1)
			<-released
		}
		return nil
	})
	return calls, release
}

func TestSlowSubscriberDoesNotDelayOthers(t *testing.T) {
	tb := newTestBus(t, 0)
	calls, _ := blockingSubscriber(t, tb, model.SubscriptionOptions{})
	require.NoError(t, tb.SetSubscriptions(otherID, []model.EventSubscription{{ID: "s", Event: publisherID + "/item_created"}}, model.SubscriptionOptions{}))

	start := time.Now()
	for i := range 3 {
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
	}
	assert.Less(t, time.Since(start), time.Second, "emitting never waits on a subscriber")
	waitForDeliveries(t, tb.hooks, otherID, 3)
	require.Eventually(t, func() bool { return calls.Load() == 1 }, 5*time.Second, 5*time.Millisecond)
}

func TestQueueDropsAreCounted(t *testing.T) {
	t.Run("by entries", func(t *testing.T) {
		tb := newTestBus(t, 2)
		calls, _ := blockingSubscriber(t, tb, model.SubscriptionOptions{})
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("first"), "", nil))
		require.Eventually(t, func() bool { return calls.Load() == 1 }, 5*time.Second, 5*time.Millisecond)

		for i := range 6 {
			require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
		}
		assert.Equal(t, 4, tb.metrics.count("drop:queue_full"))
		assert.Equal(t, 4, tb.metrics.count("drop:"+subscriberID+":queue_full"), "drops name the subscriber")
	})

	t.Run("by bytes", func(t *testing.T) {
		tb := newTestBusWith(t, func(o *Options) { o.Limits.MaxQueueBytes = 100 })
		calls, _ := blockingSubscriber(t, tb, model.SubscriptionOptions{})
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("first"), "", nil))
		require.Eventually(t, func() bool { return calls.Load() == 1 }, 5*time.Second, 5*time.Millisecond)

		for i := range 6 {
			require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
		}
		assert.Positive(t, tb.metrics.count("drop:queue_bytes"))
		assert.Zero(t, tb.metrics.count("drop:queue_full"))
	})
}

func TestDeliveryTimeoutPausesAStuckSubscriber(t *testing.T) {
	tb := newTestBusWith(t, func(o *Options) {
		o.Limits.DeliveryTimeout = 50 * time.Millisecond
		o.Limits.MaxStuckCalls = 1
	})
	calls, release := blockingSubscriber(t, tb, model.SubscriptionOptions{})

	for i := range 3 {
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
	}
	require.Eventually(t, func() bool { return tb.metrics.count("timeout:"+subscriberID) == 1 }, 5*time.Second, 5*time.Millisecond)

	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, int32(1), calls.Load(), "the subscriber is paused while its call is stuck")

	release()
	require.Eventually(t, func() bool { return calls.Load() == 3 }, 5*time.Second, 5*time.Millisecond)
}

func TestSubscriberWorkers(t *testing.T) {
	t.Run("workers deliver in parallel", func(t *testing.T) {
		tb := newTestBus(t, 0)
		calls, _ := blockingSubscriber(t, tb, model.SubscriptionOptions{Workers: 2})
		for i := range 2 {
			require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(fmt.Sprint(i)), "", nil))
		}
		require.Eventually(t, func() bool { return calls.Load() == 2 }, 5*time.Second, 5*time.Millisecond)
	})

	t.Run("options are clamped to the admin maximums", func(t *testing.T) {
		tb := newTestBusWith(t, func(o *Options) {
			o.Settings = func() Settings { return Settings{MaxWorkers: 3, MaxQueueSize: 50} }
		})
		tb.registerItemEvents(t)
		subs := []model.EventSubscription{{ID: "s", Event: "*"}}
		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{Workers: 8, QueueSize: 500}))
		assert.Equal(t, queueOptions{size: 50, workers: 3}, tb.subs.subscribers[subscriberID].opts)

		first := tb.subs.subscribers[subscriberID].queue
		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{Workers: 8, QueueSize: 500}))
		assert.Same(t, first, tb.subs.subscribers[subscriberID].queue, "unchanged options keep the queue")

		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{Workers: 2}))
		assert.NotSame(t, first, tb.subs.subscribers[subscriberID].queue, "new options replace the queue")
		assert.Equal(t, queueOptions{size: 50, workers: 2}, tb.subs.subscribers[subscriberID].opts)
	})

	t.Run("a larger queue needs the admin to raise the default maximum", func(t *testing.T) {
		var settings Settings
		tb := newTestBusWith(t, func(o *Options) {
			o.Settings = func() Settings { return settings }
		})
		tb.registerItemEvents(t)
		subs := []model.EventSubscription{{ID: "s", Event: "*"}}
		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{QueueSize: 5000}))
		assert.Equal(t, DefaultMaxQueueSize, tb.subs.subscribers[subscriberID].opts.size)

		settings.MaxQueueSize = model.SubscriptionQueueSizeMax
		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, model.SubscriptionOptions{QueueSize: 5000}))
		assert.Equal(t, 5000, tb.subs.subscribers[subscriberID].opts.size)
	})

	t.Run("more workers than the default need the admin to raise the maximum", func(t *testing.T) {
		maxWorkers := 0
		tb := newTestBusWith(t, func(o *Options) {
			o.Settings = func() Settings { return Settings{MaxWorkers: maxWorkers} }
		})
		tb.registerItemEvents(t)
		subs := []model.EventSubscription{{ID: "s", Event: "*"}}
		opts := model.SubscriptionOptions{Workers: model.SubscriptionWorkersMax}

		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, opts))
		assert.Equal(t, DefaultMaxWorkers, tb.subs.subscribers[subscriberID].opts.workers)

		maxWorkers = model.SubscriptionWorkersMax
		require.NoError(t, tb.SetSubscriptions(subscriberID, subs, opts))
		assert.Equal(t, model.SubscriptionWorkersMax, tb.subs.subscribers[subscriberID].opts.workers)
	})
}

func TestMetricsCountEmitsAndDeliveries(t *testing.T) {
	tb := newTestBus(t, 0)
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))
	require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("x"), "", nil))
	waitForDeliveries(t, tb.hooks, subscriberID, 1)
	assert.Equal(t, 1, tb.metrics.count("emit:"+publisherID))
	assert.Equal(t, 1, tb.metrics.count("delivery:"+subscriberID))
}
