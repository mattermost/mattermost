// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	broadcastTest       = "test_broadcast_hook"
	broadcastRejectTest = "test_reject_broadcast_hook"
)

type testBroadcastHook struct{}

func (h *testBroadcastHook) Process(msg *HookedWebSocketEvent, webConn *WebConn, args map[string]any) error {
	if args["makes_changes"].(bool) {
		changesMade, _ := msg.Get("changes_made").(int)
		msg.Add("changes_made", changesMade+1)
	}

	return nil
}

type testRejectBroadcastHook struct{}

func (h *testRejectBroadcastHook) Process(msg *HookedWebSocketEvent, webConn *WebConn, args map[string]any) error {
	if webConn.UserId == args["denied_user_id"] {
		msg.Reject()
	}

	return nil
}

func TestRunBroadcastHooks(t *testing.T) {
	mainHelper.Parallel(t)
	hub := &Hub{
		broadcastHooks: map[string]BroadcastHook{
			broadcastTest:       &testBroadcastHook{},
			broadcastRejectTest: &testRejectBroadcastHook{},
		},
	}
	webConn := &WebConn{}

	t.Run("should reject only for the connection the hook rejects", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		deniedConn := &WebConn{UserId: "denied"}
		allowedConn := &WebConn{UserId: "allowed"}

		hookIDs := []string{broadcastRejectTest}
		hookArgs := []map[string]any{{"denied_user_id": "denied"}}

		deniedResult := hub.runBroadcastHooks(event, deniedConn, hookIDs, hookArgs)
		allowedResult := hub.runBroadcastHooks(event, allowedConn, hookIDs, hookArgs)

		assert.NotSame(t, event, deniedResult)
		assert.True(t, deniedResult.IsRejected())
		assert.False(t, event.IsRejected())
		assert.Same(t, event, allowedResult)
		assert.False(t, allowedResult.IsRejected())
	})

	t.Run("should not run later hooks once the event is rejected", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		deniedConn := &WebConn{UserId: "denied"}

		hookIDs := []string{broadcastRejectTest, broadcastTest}
		hookArgs := []map[string]any{{"denied_user_id": "denied"}, {"makes_changes": true}}

		result := hub.runBroadcastHooks(event, deniedConn, hookIDs, hookArgs)

		assert.True(t, result.IsRejected())
		assert.Equal(t, map[string]any{}, result.GetData())
	})

	t.Run("should not allocate a new object when no hooks are passed", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		result := hub.runBroadcastHooks(event, webConn, nil, nil, nil)

		assert.Same(t, event, result)
	})

	t.Run("should not allocate a new object when a hook is not making changes", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		hookIDs := []string{
			broadcastTest,
		}
		hookArgs := []map[string]any{
			{
				"makes_changes": false,
			},
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		assert.Same(t, event, result)
	})

	t.Run("should allocate a new object and remove when a hook makes changes", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		hookIDs := []string{
			broadcastTest,
		}
		hookArgs := []map[string]any{
			{
				"makes_changes": true,
			},
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		assert.NotSame(t, event, result)
		model.AssertNotSameMap(t, event.GetData(), result.GetData())
		assert.Equal(t, map[string]any{}, event.GetData())
		assert.Equal(t, result.GetData(), map[string]any{
			"changes_made": 1,
		})
	})

	t.Run("should not allocate a new object when multiple hooks are not making changes", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		hookIDs := []string{
			broadcastTest,
			broadcastTest,
			broadcastTest,
		}
		hookArgs := []map[string]any{
			{
				"makes_changes": false,
			},
			{
				"makes_changes": false,
			},
			{
				"makes_changes": false,
			},
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		assert.Same(t, event, result)
	})

	t.Run("should be able to make changes from only one of make hooks", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		var hookIDs []string
		var hookArgs []map[string]any
		for i := range 10 {
			hookIDs = append(hookIDs, broadcastTest)
			hookArgs = append(hookArgs, map[string]any{
				"makes_changes": i == 6,
			})
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		assert.NotSame(t, event, result)
		model.AssertNotSameMap(t, event.GetData(), result.GetData())
		assert.Equal(t, event.GetData(), map[string]any{})
		assert.Equal(t, result.GetData(), map[string]any{
			"changes_made": 1,
		})
	})

	t.Run("should be able to make changes from multiple hooks", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")

		var hookIDs []string
		var hookArgs []map[string]any
		for range 10 {
			hookIDs = append(hookIDs, broadcastTest)
			hookArgs = append(hookArgs, map[string]any{
				"makes_changes": true,
			})
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		assert.NotSame(t, event, result)
		model.AssertNotSameMap(t, event.GetData(), result.GetData())
		assert.Equal(t, event.GetData(), map[string]any{})
		assert.Equal(t, result.GetData(), map[string]any{
			"changes_made": 10,
		})
	})

	t.Run("should not remove precomputed JSON when a hook doesn't make changes", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		event = event.PrecomputeJSON()

		// Ensure that the event has precomputed JSON because changes aren't included when ToJSON is called again
		originalJSON, _ := event.ToJSON()
		event.Add("data", 1234)
		eventJSON, _ := event.ToJSON()
		require.Equal(t, string(originalJSON), string(eventJSON))

		hookIDs := []string{
			broadcastTest,
		}
		hookArgs := []map[string]any{
			{
				"makes_changes": false,
			},
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		eventJSON, _ = event.ToJSON()
		assert.Equal(t, string(originalJSON), string(eventJSON))

		resultJSON, _ := result.ToJSON()
		assert.Equal(t, originalJSON, resultJSON)
	})

	t.Run("should remove precomputed JSON when a hook makes changes", func(t *testing.T) {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		event = event.PrecomputeJSON()

		// Ensure that the event has precomputed JSON because changes aren't included when ToJSON is called again
		originalJSON, _ := event.ToJSON()
		event.Add("data", 1234)
		eventJSON, _ := event.ToJSON()
		require.Equal(t, originalJSON, eventJSON)

		hookIDs := []string{
			broadcastTest,
		}
		hookArgs := []map[string]any{
			{
				"makes_changes": true,
			},
		}

		result := hub.runBroadcastHooks(event, webConn, hookIDs, hookArgs, nil)

		eventJSON, _ = event.ToJSON()
		assert.Equal(t, string(originalJSON), string(eventJSON))

		resultJSON, _ := result.ToJSON()
		assert.NotEqual(t, originalJSON, resultJSON)
	})
}

func TestHookedWebSocketEventReject(t *testing.T) {
	mainHelper.Parallel(t)

	// The hub hands one event to every connection, so a rejection for one recipient must
	// land on that recipient's copy.
	event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
	denied := MakeHookedWebSocketEvent(event)
	allowed := MakeHookedWebSocketEvent(event)

	denied.Reject()

	assert.True(t, denied.Event().IsRejected())
	assert.False(t, allowed.Event().IsRejected())
	assert.False(t, event.IsRejected())
}

// cachingBroadcastHook adds a value it computes through the broadcast's hook cache, counting
// how often it had to compute one.
type cachingBroadcastHook struct {
	computed int
}

func (h *cachingBroadcastHook) Process(msg *HookedWebSocketEvent, webConn *WebConn, args map[string]any) error {
	value := GetOrCompute(msg.Cache(), "value", func() int {
		h.computed++
		return h.computed
	})
	msg.Add("value", value)
	return nil
}

func TestHubSharesBroadcastHookCachePerEvent(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	const hookID = "caching"
	hook := &cachingBroadcastHook{}
	hub := newWebHub(th.Service)
	hub.broadcastHooks = map[string]BroadcastHook{hookID: hook}
	hub.Start()
	t.Cleanup(hub.Stop)

	userID := th.BasicUser.Id
	newConn := func() *WebConn {
		wc := &WebConn{
			Platform: th.Service,
			Suite:    th.Suite,
			UserId:   userID,
			send:     make(chan model.WebSocketMessage, 4),
		}
		wc.SetConnectionID(model.NewId())
		wc.SetSession(&model.Session{Id: model.NewId(), UserId: userID})
		wc.SetSessionExpiresAt(model.GetMillis() + 100000)
		hub.register <- &webConnRegisterMessage{conn: wc, loadedChannels: channelList{}}
		return wc
	}
	conns := []*WebConn{newConn(), newConn()}

	nextValue := func(t *testing.T, wc *WebConn) int {
		t.Helper()
		for {
			select {
			case msg := <-wc.send:
				ev, ok := msg.(*model.WebSocketEvent)
				if !ok || ev.EventType() != model.WebsocketEventPosted {
					continue
				}
				value, ok := ev.GetData()["value"].(int)
				require.True(t, ok)
				return value
			case <-time.After(5 * time.Second):
				require.FailNow(t, "timed out waiting for the event")
			}
		}
	}

	for event := 1; event <= 2; event++ {
		ev := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", userID, nil, "")
		ev.GetBroadcast().AddHook(hookID, map[string]any{})
		hub.Broadcast(ev)

		for _, wc := range conns {
			assert.Equal(t, event, nextValue(t, wc), "every connection shares the value computed for this event")
		}
	}
	assert.Equal(t, 2, hook.computed, "the value is computed once per event, not once per connection")
}

func TestGetOrComputeWithoutCache(t *testing.T) {
	mainHelper.Parallel(t)

	computed := 0
	compute := func() int {
		computed++
		return computed
	}

	assert.Equal(t, 1, GetOrCompute(nil, "key", compute))
	assert.Equal(t, 2, GetOrCompute(nil, "key", compute), "without a cache every call computes")
}
