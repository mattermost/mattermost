// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const callerBotID = "callerbotuserid"

func newActionBus(t *testing.T) *testBus {
	t.Helper()
	return newActionBusWith(t, nil)
}

func newActionBusWith(t *testing.T, configure func(*Options)) *testBus {
	t.Helper()
	tb := newTestBusWith(t, configure)
	action := createItemAction()
	action.Fields = append(action.Fields, model.EventField{Key: "body", Type: model.EventTypeTextarea})
	action.Results = append(action.Results, model.EventField{Key: "count", Type: model.EventTypeInt})
	require.NoError(t, tb.RegisterAction(publisherID, action))
	tb.hooks.bots[subscriberID] = callerBotID
	return tb
}

func createItemRequest() *model.ActionRequest {
	return &model.ActionRequest{
		PluginID: publisherID,
		Action:   "create_item",
		Fields:   map[string]model.EventValue{"title": {Text: "Hello"}},
	}
}

func TestExecuteAction(t *testing.T) {
	t.Run("calls the target and returns only declared results", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			return &model.ActionResult{Fields: map[string]model.EventValue{
				"item_id":    {Text: "i1"},
				"count":      model.EventIntValue(7),
				"undeclared": model.EventTextValue("secret"),
			}}, nil
		}

		req := createItemRequest()
		req.ActingUserID = callerBotID
		req.Attributes = map[string]string{"run_as": "author"}
		resp, err := tb.ExecuteAction(subscriberID, req, tb.deliveryCause(t, subscriberID, 0, ""))
		require.NoError(t, err)
		assert.Equal(t, map[string]model.EventValue{
			"item_id": model.EventTextValue("i1"),
			"count":   model.EventIntValue(7),
		}, resp.Fields)

		calls := tb.hooks.actionCalls(publisherID)
		require.Len(t, calls, 1)
		assert.Equal(t, &model.ActionCall{
			Action:         "create_item",
			Fields:         map[string]model.EventValue{"title": model.EventTextValue("Hello")},
			CallerPluginID: subscriberID,
			ActingUserID:   callerBotID,
			ActingAs:       model.ActingAsBot,
			Cause:          calls[0].Cause,
			TraceID:        calls[0].TraceID,
			Attributes:     map[string]string{"run_as": "author"},
		}, calls[0])
		assert.NotEmpty(t, calls[0].TraceID)
		claims, err := tb.causes.parse(calls[0].Cause)
		require.NoError(t, err)
		assert.Equal(t, causeKindCall, claims.Kind)
		assert.Equal(t, calls[0].TraceID, claims.TraceID)
		assert.Equal(t, publisherID, claims.PluginID)
		assert.Equal(t, []string{"test/root", subscriberID + ">" + publisherID + "/create_item"}, claims.Path)

		req.Attributes["run_as"] = "changed"
		assert.Equal(t, "author", calls[0].Attributes["run_as"], "attributes are copied")
	})

	t.Run("a nil result returns no fields", func(t *testing.T) {
		tb := newActionBus(t)
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			return nil, nil
		}
		resp, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		require.NoError(t, err)
		assert.Empty(t, resp.Fields)
	})

	tests := []struct {
		name    string
		setup   func(tb *testBus)
		req     func() *model.ActionRequest
		wantErr error
		// reachesTarget marks failures that happen after the target's hook was called.
		reachesTarget bool
	}{
		{
			name:    "nil request",
			req:     func() *model.ActionRequest { return nil },
			wantErr: model.ErrActionNotFound,
		},
		{
			name: "unknown action",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Action = "missing"
				return r
			},
			wantErr: model.ErrActionNotFound,
		},
		{
			name: "unknown target",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.PluginID = otherID
				return r
			},
			wantErr: model.ErrActionNotFound,
		},
		{
			name:    "inactive target",
			setup:   func(tb *testBus) { tb.hooks.setInactive(publisherID, true) },
			wantErr: model.ErrActionNotFound,
		},
		{
			name:    "target still in OnActivate",
			setup:   func(tb *testBus) { tb.hooks.setStarting(publisherID, true) },
			wantErr: model.ErrActionNotFound,
		},
		{
			name:    "target lost OnActionCall",
			setup:   func(tb *testBus) { tb.hooks.setMissingHook(publisherID, plugin.OnActionCallID) },
			wantErr: model.ErrActionNotFound,
		},
		{
			name: "caller not allowed",
			setup: func(tb *testBus) {
				action := createItemAction()
				action.AllowedCallers = []string{otherID}
				require.NoError(t, tb.RegisterAction(publisherID, action))
			},
			wantErr: model.ErrActionCallerNotAllowed,
		},
		{
			name: "undeclared input",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Fields["undeclared"] = model.EventTextValue("x")
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name: "input with the wrong type",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Fields["title"] = model.EventIntValue(1)
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name: "input text over the cap",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Fields["title"] = model.EventTextValue(strings.Repeat("x", model.ActionTextMaxRunes+1))
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name: "attribute value over the cap",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Attributes = map[string]string{"big": strings.Repeat("x", model.ActionAttributeValueMaxBytes+1)}
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name: "too many attributes",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Attributes = map[string]string{}
				for i := range model.ActionAttributesMaxKeys + 1 {
					r.Attributes[fmt.Sprintf("k%d", i)] = "v"
				}
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name: "invalid attribute key",
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.Attributes = map[string]string{"Run-As": "author"}
				return r
			},
			wantErr: model.ErrActionFieldsInvalid,
		},
		{
			name:    "caller without a bot",
			setup:   func(tb *testBus) { delete(tb.hooks.bots, subscriberID) },
			wantErr: model.ErrActingUserRequired,
		},
		{
			name:    "bot lookup fails",
			setup:   func(tb *testBus) { tb.hooks.botErr = errors.New("store down") },
			wantErr: model.ErrActingUserRequired,
		},
		{
			name:    "inactive bot",
			setup:   func(tb *testBus) { tb.hooks.inactiveUsers[callerBotID] = true },
			wantErr: model.ErrActingUserInvalid,
		},
		{
			name:  "requested acting user other than the caller's bot without the grant",
			setup: func(tb *testBus) { tb.hooks.ungranted[subscriberID] = true },
			req: func() *model.ActionRequest {
				r := createItemRequest()
				r.ActingUserID = model.NewId()
				return r
			},
			wantErr: model.ErrActingUserNotAllowed,
		},
		{
			name: "transport error",
			setup: func(tb *testBus) {
				tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
					return nil, errors.New("connection closed")
				}
			},
			wantErr:       model.ErrActionCallFailed,
			reachesTarget: true,
		},
		{
			name: "invalid result",
			setup: func(tb *testBus) {
				tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
					return &model.ActionResult{Fields: map[string]model.EventValue{"count": model.EventTextValue("seven")}}, nil
				}
			},
			wantErr:       model.ErrActionResultInvalid,
			reachesTarget: true,
		},
		{
			name: "encoded response over 1 MiB",
			setup: func(tb *testBus) {
				action := createItemAction()
				action.Results = []model.EventField{{Key: "body", Type: model.EventTypeTextarea}}
				require.NoError(t, tb.RegisterAction(publisherID, action))

				// The results alone fit exactly; the response wrapper pushes it over.
				overhead, err := json.Marshal(map[string]model.EventValue{"body": model.EventTextareaValue("")})
				require.NoError(t, err)
				body := model.EventTextareaValue(strings.Repeat("x", model.ActionMaxBytes-len(overhead)))
				tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
					return &model.ActionResult{Fields: map[string]model.EventValue{"body": body}}, nil
				}
			},
			wantErr:       model.ErrActionResultInvalid,
			reachesTarget: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tb := newActionBus(t)
			if tc.setup != nil {
				tc.setup(tb)
			}
			req := createItemRequest()
			if tc.req != nil {
				req = tc.req()
			}
			resp, err := tb.ExecuteAction(subscriberID, req, tb.deliveryCause(t, subscriberID, 0, ""))
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, resp)
			if tc.reachesTarget {
				assert.Len(t, tb.hooks.actionCalls(publisherID), 1)
			} else {
				assert.Empty(t, tb.hooks.actionCalls(publisherID), "rejected before reaching the target")
			}
		})
	}

	t.Run("a disallowed caller without a bot is told it is not allowed", func(t *testing.T) {
		tb := newActionBus(t)
		action := createItemAction()
		action.AllowedCallers = []string{otherID}
		require.NoError(t, tb.RegisterAction(publisherID, action))
		delete(tb.hooks.bots, subscriberID)

		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		require.ErrorIs(t, err, model.ErrActionCallerNotAllowed)
	})

	t.Run("a plugin may call its own action outside its allowlist", func(t *testing.T) {
		tb := newActionBus(t)
		action := createItemAction()
		action.AllowedCallers = []string{otherID}
		require.NoError(t, tb.RegisterAction(publisherID, action))
		tb.hooks.bots[publisherID] = "publisherbotuserid"

		_, err := tb.ExecuteAction(publisherID, createItemRequest(), tb.deliveryCause(t, publisherID, 0, ""))
		require.NoError(t, err)
		assert.Len(t, tb.hooks.actionCalls(publisherID), 1)
	})

	t.Run("target changes during the bot lookup are enforced", func(t *testing.T) {
		tests := []struct {
			name    string
			change  func(tb *testBus)
			wantErr error
		}{
			{
				name: "caller removed from the allowlist",
				change: func(tb *testBus) {
					action := createItemAction()
					action.AllowedCallers = []string{otherID}
					require.NoError(t, tb.RegisterAction(publisherID, action))
				},
				wantErr: model.ErrActionCallerNotAllowed,
			},
			{
				name:    "target restarting",
				change:  func(tb *testBus) { tb.hooks.setStarting(publisherID, true) },
				wantErr: model.ErrActionNotFound,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tb := newActionBus(t)
				tb.hooks.onBotLookup = func() { tc.change(tb) }

				_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, tb.hooks.actionCalls(publisherID))
			})
		}
	})

	t.Run("an AppError from the target is returned unchanged", func(t *testing.T) {
		tb := newActionBus(t)
		appErr := model.NewAppError("createItem", "plugin.items.create.duplicate", nil, "already exists", http.StatusConflict)
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			return nil, appErr
		}
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		var got *model.AppError
		require.ErrorAs(t, err, &got)
		assert.Equal(t, "plugin.items.create.duplicate", got.Id)
		assert.Equal(t, http.StatusConflict, got.StatusCode)
	})
}

func TestActionTimeout(t *testing.T) {
	newBus := func(t *testing.T) (*testBus, chan struct{}) {
		tb := newActionBusWith(t, func(o *Options) {
			o.Limits = Limits{ActionTimeout: 20 * time.Millisecond, MaxStuckActionCalls: 1}
		})
		release := make(chan struct{})
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
		})
		tb.hooks.onActionCall = func(pluginID string, _ *model.ActionCall) (*model.ActionResult, error) {
			if pluginID == publisherID {
				<-release
			}
			return &model.ActionResult{}, nil
		}
		return tb, release
	}
	execute := func(tb *testBus) error {
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), tb.deliveryCause(t, subscriberID, 0, ""))
		return err
	}

	t.Run("a call past its timeout fails and the target is refused until it returns", func(t *testing.T) {
		tb, release := newBus(t)
		err := execute(tb)
		require.ErrorIs(t, err, model.ErrActionTimeout)
		assert.Contains(t, err.Error(), publisherID+"/create_item")

		require.ErrorIs(t, execute(tb), model.ErrActionTimeout)
		require.Eventually(t, func() bool { return len(tb.hooks.actionCalls(publisherID)) == 1 }, 5*time.Second, 5*time.Millisecond)
		assert.Len(t, tb.hooks.actionCalls(publisherID), 1, "a stuck target gets no more calls")
		assert.Equal(t, 1, tb.metrics.count("refusal:target_stuck"))

		close(release)
		require.Eventually(t, func() bool { return tb.stuckActions.count(publisherID) == 0 }, 5*time.Second, 5*time.Millisecond)
		require.NoError(t, execute(tb))
	})

	t.Run("a stuck target does not block calls to other targets", func(t *testing.T) {
		tb, _ := newBus(t)
		require.ErrorIs(t, execute(tb), model.ErrActionTimeout)

		require.NoError(t, tb.RegisterAction(publisher2ID, createItemAction()))
		req := createItemRequest()
		req.PluginID = publisher2ID
		_, err := tb.ExecuteAction(subscriberID, req, tb.deliveryCause(t, subscriberID, 0, ""))
		require.NoError(t, err)
	})

	t.Run("a root call waits for the action's own timeout", func(t *testing.T) {
		tb, _ := newBus(t)
		action := createItemAction()
		action.TimeoutSeconds = 5
		require.NoError(t, tb.RegisterAction(publisherID, action))
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			time.Sleep(100 * time.Millisecond)
			return nil, nil
		}
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), "")
		require.NoError(t, err)
	})

	// deliverWithSlowAction registers create_item with a 5s timeout, subscribes subscriberID to
	// every event and emits one.
	deliverWithSlowAction := func(t *testing.T, tb *testBus) {
		t.Helper()
		action := createItemAction()
		action.TimeoutSeconds = 5
		require.NoError(t, tb.RegisterAction(publisherID, action))
		tb.registerItemEvents(t)
		require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload("x"), "", nil))
	}

	t.Run("a call made while OnEvent runs is capped at the default timeout", func(t *testing.T) {
		tb, _ := newBus(t)
		callErr := make(chan error, 1)
		tb.hooks.onEvent = func(_ string, d *model.EventDelivery) error {
			_, err := tb.ExecuteAction(subscriberID, createItemRequest(), d.Cause)
			callErr <- err
			return nil
		}
		deliverWithSlowAction(t, tb)

		select {
		case err := <-callErr:
			require.ErrorIs(t, err, model.ErrActionTimeout)
		case <-time.After(2 * time.Second):
			require.Fail(t, "the call was not capped at the default timeout")
		}
	})

	t.Run("a call made with the delivery's cause after OnEvent returned waits for the action's own timeout", func(t *testing.T) {
		tb, _ := newBus(t)
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			time.Sleep(100 * time.Millisecond)
			return nil, nil
		}
		deliverWithSlowAction(t, tb)

		cause := waitForDeliveries(t, tb.hooks, subscriberID, 1)[0].Cause
		claims, err := tb.causes.parse(cause)
		require.NoError(t, err)
		require.Eventually(t, func() bool { return tb.handling.count(claims.ID) == 0 }, 5*time.Second, 5*time.Millisecond)

		_, err = tb.ExecuteAction(subscriberID, createItemRequest(), cause)
		require.NoError(t, err)
	})

	t.Run("a call made after OnEvent timed out but before it returned is still capped", func(t *testing.T) {
		tb := newActionBusWith(t, func(o *Options) {
			o.Limits = Limits{ActionTimeout: 20 * time.Millisecond, DeliveryTimeout: 20 * time.Millisecond}
		})
		releaseEvent := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseEvent) }) }
		t.Cleanup(release)
		causes := make(chan model.EventCause, 1)
		tb.hooks.onEvent = func(_ string, d *model.EventDelivery) error {
			causes <- d.Cause
			<-releaseEvent
			return nil
		}
		tb.hooks.onActionCall = func(string, *model.ActionCall) (*model.ActionResult, error) {
			time.Sleep(100 * time.Millisecond)
			return nil, nil
		}
		deliverWithSlowAction(t, tb)

		var cause model.EventCause
		select {
		case cause = <-causes:
		case <-time.After(5 * time.Second):
			require.Fail(t, "the delivery never reached OnEvent")
		}
		require.Eventually(t, func() bool { return tb.metrics.count("timeout:"+subscriberID) == 1 }, 5*time.Second, 5*time.Millisecond)
		_, err := tb.ExecuteAction(subscriberID, createItemRequest(), cause)
		require.ErrorIs(t, err, model.ErrActionTimeout, "OnEvent is past its timeout but still running")

		release()
		claims, err := tb.causes.parse(cause)
		require.NoError(t, err)
		require.Eventually(t, func() bool { return tb.handling.count(claims.ID) == 0 }, 5*time.Second, 5*time.Millisecond)
		_, err = tb.ExecuteAction(subscriberID, createItemRequest(), cause)
		require.NoError(t, err, "once OnEvent returns, the call waits for the action's own timeout")
	})
}

func TestActionTimeoutCap(t *testing.T) {
	tb := newActionBusWith(t, func(o *Options) {
		o.Limits = Limits{ActionTimeout: 10 * time.Second}
	})
	handled := causeClaims{Kind: causeKindDelivery, ID: model.NewId()}
	tb.handling.add(handled.ID, 1)
	finished := causeClaims{Kind: causeKindDelivery, ID: model.NewId()}
	root := causeClaims{Kind: causeKindRoot}
	declare := func(seconds int) model.ActionDescriptor {
		action := createItemAction()
		action.TimeoutSeconds = seconds
		return action
	}

	for _, tc := range []struct {
		name   string
		action model.ActionDescriptor
		cause  causeClaims
		want   time.Duration
	}{
		{"no declared timeout takes the default", declare(0), handled, 10 * time.Second},
		{"a longer declared timeout is capped while OnEvent runs", declare(60), handled, 10 * time.Second},
		{"a shorter declared timeout is kept while OnEvent runs", declare(3), handled, 3 * time.Second},
		{"a declared timeout applies once OnEvent returned", declare(60), finished, 60 * time.Second},
		{"a declared timeout applies to a root call", declare(60), root, 60 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tb.actionTimeout(tc.action, tc.cause))
		})
	}
}

func TestDeliveriesAreForgottenOnceHandled(t *testing.T) {
	tb := newActionBusWith(t, func(o *Options) {
		o.Limits = Limits{DeliveryTimeout: 20 * time.Millisecond}
	})
	releaseEvent := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseEvent) }) }
	t.Cleanup(release)

	var n atomic.Int32
	tb.hooks.onEvent = func(string, *model.EventDelivery) error {
		switch n.Add(1) {
		case 1:
			<-releaseEvent
			return nil
		case 2:
			return errors.New("handler failed")
		default:
			return nil
		}
	}
	tb.registerItemEvents(t)
	require.NoError(t, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "s", Event: "*"}}, model.SubscriptionOptions{}))
	for _, id := range []string{"slow", "failing", "ok"} {
		require.NoError(t, tb.Emit(publisherID, "item_created", itemPayload(id), "", nil))
	}

	require.Eventually(t, func() bool { return tb.metrics.count("timeout:"+subscriberID) == 1 }, 5*time.Second, 5*time.Millisecond)
	waitForDeliveries(t, tb.hooks, subscriberID, 2)
	release()
	waitForDeliveries(t, tb.hooks, subscriberID, 3)

	require.Eventually(t, func() bool {
		tb.handling.mu.Lock()
		defer tb.handling.mu.Unlock()
		return len(tb.handling.counts) == 0
	}, 5*time.Second, 5*time.Millisecond, "every delivery is forgotten once its OnEvent returns, including timed-out and failed ones")
}
