// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/mattermost/mattermost/server/public/pluginapi/actions"
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

func newEventTestClient(t *testing.T) (*pluginapi.Client, *plugintest.API) {
	api := &plugintest.API{}
	t.Cleanup(func() { api.AssertExpectations(t) })
	api.On("ListEventContributions", (*model.EventCatalogOptions)(nil)).Return(&model.EventCatalog{}, nil).Maybe()
	return pluginapi.NewClient(api, &plugintest.Driver{}), api
}

func TestFieldsTypedAccess(t *testing.T) {
	f := events.Fields{
		"title":  events.Text("hi"),
		"body":   events.Textarea("long"),
		"on":     events.Bool(true),
		"n":      events.Int(7),
		"ratio":  events.Float(1.5),
		"legacy": {Text: "untyped"},
	}
	assert.Equal(t, "hi", f.Text("title"))
	assert.Equal(t, "untyped", f.Text("legacy"), "an omitted type is text")
	assert.Equal(t, "long", f.Textarea("body"))
	assert.True(t, f.Bool("on"))
	assert.Equal(t, int64(7), f.Int("n"))
	assert.Equal(t, 1.5, f.Float("ratio"))

	assert.Empty(t, f.Text("missing"))
	assert.Empty(t, f.Text("n"), "a mismatched type reads as the zero value")
	assert.Empty(t, f.Text("body"), "a textarea is not text")
	assert.Empty(t, f.Textarea("title"), "text is not a textarea")
	assert.Zero(t, f.Int("title"))
	assert.True(t, f.Has("title"))
	assert.False(t, f.Has("missing"))
}

func TestEventsEmitRootSendsNoCause(t *testing.T) {
	client, api := newEventTestClient(t)
	opts := &model.EmitOptions{OriginUserID: "u1"}
	api.On("EmitEvent", "created", map[string]model.EventValue{"id": events.Text("1")}, model.EventCause(""), opts).Return(&model.EmitResult{}, nil)

	_, err := client.Events.EmitRoot("created", events.Fields{"id": events.Text("1")}, opts)
	require.NoError(t, err)
}

func TestActionsExecuteRootSendsNoCause(t *testing.T) {
	client, api := newEventTestClient(t)
	req := &model.ActionRequest{PluginID: "other", Action: "do"}
	api.On("ExecuteAction", req, model.EventCause("")).
		Return(&model.ActionResponse{Fields: map[string]model.EventValue{"out": events.Text("x")}}, nil)

	out, err := client.Actions.ExecuteRoot(req)
	require.NoError(t, err)
	assert.Equal(t, "x", out.Text("out"))
}

func TestEventBusUnsupportedServer(t *testing.T) {
	api := &plugintest.API{}
	t.Cleanup(func() { api.AssertExpectations(t) })
	// A server without the event bus answers the new RPC methods with zero values.
	api.On("ListEventContributions", (*model.EventCatalogOptions)(nil)).Return(nil, nil)
	api.On("EmitEvent", "created", mock.Anything, model.EventCause(""), (*model.EmitOptions)(nil)).Return(nil, nil)
	api.On("ExecuteAction", mock.Anything, model.EventCause("")).Return(nil, nil)
	client := pluginapi.NewClient(api, &plugintest.Driver{})

	require.ErrorIs(t, client.Events.Register(model.EventDescriptor{Name: "created"}), pluginapi.ErrEventBusUnsupported)
	require.ErrorIs(t, client.Events.RegisterGroup(model.EventGroup{Name: "items"}), pluginapi.ErrEventBusUnsupported)
	require.ErrorIs(t, client.Events.SetSubscriptions(nil, model.SubscriptionOptions{}), pluginapi.ErrEventBusUnsupported)
	_, err := client.Events.Catalog()
	require.ErrorIs(t, err, pluginapi.ErrEventBusUnsupported)
	_, err = client.Events.EmitRoot("created", nil, nil)
	require.ErrorIs(t, err, pluginapi.ErrEventBusUnsupported)
	_, err = client.Actions.ExecuteRoot(&model.ActionRequest{PluginID: "other", Action: "do"})
	require.ErrorIs(t, err, pluginapi.ErrEventBusUnsupported)
	require.ErrorIs(t, client.Actions.Register(model.ActionDescriptor{Type: "do"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
		return nil, nil
	}), pluginapi.ErrEventBusUnsupported)
}

func TestEventBusSupportDetection(t *testing.T) {
	t.Run("a failed probe is asked again", func(t *testing.T) {
		api := &plugintest.API{}
		t.Cleanup(func() { api.AssertExpectations(t) })
		// A failed RPC call answers with zero values, like a server without the event bus.
		api.On("ListEventContributions", (*model.EventCatalogOptions)(nil)).Return(nil, nil).Once()
		api.On("ListEventContributions", (*model.EventCatalogOptions)(nil)).Return(&model.EventCatalog{}, nil).Once()
		api.On("RegisterEvent", mock.Anything).Return(nil).Twice()
		client := pluginapi.NewClient(api, &plugintest.Driver{})

		require.ErrorIs(t, client.Events.Register(model.EventDescriptor{Name: "created"}), pluginapi.ErrEventBusUnsupported)
		require.NoError(t, client.Events.Register(model.EventDescriptor{Name: "created"}))
		require.NoError(t, client.Events.Register(model.EventDescriptor{Name: "created"}), "support is remembered once proven")
	})

	t.Run("calls that return a value are not probed", func(t *testing.T) {
		api := &plugintest.API{}
		t.Cleanup(func() { api.AssertExpectations(t) })
		api.On("ListEventContributions", (*model.EventCatalogOptions)(nil)).Return(&model.EventCatalog{}, nil).Once()
		api.On("EmitEvent", "created", mock.Anything, model.EventCause(""), (*model.EmitOptions)(nil)).Return(&model.EmitResult{}, nil).Once()
		api.On("ExecuteAction", mock.Anything, model.EventCause("")).Return(&model.ActionResponse{}, nil).Once()
		client := pluginapi.NewClient(api, &plugintest.Driver{})

		_, err := client.Events.Catalog()
		require.NoError(t, err)
		_, err = client.Events.EmitRoot("created", nil, nil)
		require.NoError(t, err)
		_, err = client.Actions.ExecuteRoot(&model.ActionRequest{PluginID: "other", Action: "do"})
		require.NoError(t, err)
	})

	t.Run("a server error proves support", func(t *testing.T) {
		api := &plugintest.API{}
		t.Cleanup(func() { api.AssertExpectations(t) })
		api.On("EmitEvent", "created", mock.Anything, model.EventCause(""), (*model.EmitOptions)(nil)).Return(nil, model.ErrEventBusDisabled).Once()
		api.On("RegisterEvent", mock.Anything).Return(nil).Once()
		client := pluginapi.NewClient(api, &plugintest.Driver{})

		_, err := client.Events.EmitRoot("created", nil, nil)
		require.ErrorIs(t, err, model.ErrEventBusDisabled)
		require.NoError(t, client.Events.Register(model.EventDescriptor{Name: "created"}), "no probe is needed")
	})
}

func TestServeEvent(t *testing.T) {
	t.Run("forwards the delivery cause when emitting and executing", func(t *testing.T) {
		client, api := newEventTestClient(t)
		d := &model.EventDelivery{ID: "d1", TraceID: "trace", Hop: 2, OriginUserID: "u1", OriginUserSetBy: "starter", Cause: "delivery-cause"}
		api.On("EmitEvent", "reaction", mock.Anything, model.EventCause("delivery-cause"), (*model.EmitOptions)(nil)).Return(&model.EmitResult{}, nil)
		req := &model.ActionRequest{PluginID: "other", Action: "do"}
		api.On("ExecuteAction", req, model.EventCause("delivery-cause")).
			Return(&model.ActionResponse{Fields: map[string]model.EventValue{"out": events.Text("x")}}, nil)

		var served bool
		client.Events.Handle(func(ctx *events.Context, got *model.EventDelivery) error {
			served = true
			assert.Same(t, d, got)
			assert.Same(t, d, ctx.Delivery)
			assert.Equal(t, "trace", ctx.TraceID)
			assert.Equal(t, 2, ctx.Hop)
			assert.Equal(t, "u1", ctx.OriginUserID)
			assert.Equal(t, "starter", ctx.OriginUserSetBy)
			_, err := ctx.Emit("reaction", events.Fields{"id": events.Text("1")})
			require.NoError(t, err)
			out, err := ctx.ExecuteAction(req)
			require.NoError(t, err)
			assert.Equal(t, "x", out.Text("out"))
			return nil
		})
		require.NoError(t, client.Events.ServeEvent(&plugin.Context{}, d))
		assert.True(t, served)
	})

	t.Run("a handler error is returned", func(t *testing.T) {
		client, _ := newEventTestClient(t)
		failed := errors.New("failed")
		client.Events.Handle(func(*events.Context, *model.EventDelivery) error { return failed })
		require.ErrorIs(t, client.Events.ServeEvent(&plugin.Context{}, &model.EventDelivery{}), failed)
	})

	t.Run("an action call without a response is unsupported", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("ExecuteAction", mock.Anything, model.EventCause("delivery-cause")).Return(nil, nil)
		client.Events.Handle(func(ctx *events.Context, _ *model.EventDelivery) error {
			_, err := ctx.ExecuteAction(&model.ActionRequest{PluginID: "other", Action: "do"})
			return err
		})
		err := client.Events.ServeEvent(&plugin.Context{}, &model.EventDelivery{Cause: "delivery-cause"})
		require.ErrorIs(t, err, events.ErrUnsupported)
	})

	t.Run("a delivery without a handler is dropped", func(t *testing.T) {
		client, _ := newEventTestClient(t)
		require.NoError(t, client.Events.ServeEvent(&plugin.Context{}, &model.EventDelivery{}))
	})
}

func TestActionsRegisterAndServe(t *testing.T) {
	descriptor := model.ActionDescriptor{Type: "create_page", Label: "Create page"}

	t.Run("dispatches by action name with typed fields and identity", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Return(nil)
		api.On("EmitEvent", "page_created", map[string]model.EventValue{"page_id": events.Text("p1")},
			model.EventCause("call-cause"), (*model.EmitOptions)(nil)).Return(&model.EmitResult{}, nil)

		require.NoError(t, client.Actions.Register(descriptor, func(ctx *actions.Context, in actions.Fields) (actions.Fields, error) {
			assert.Equal(t, "create_page", ctx.Action)
			assert.Equal(t, "acting", ctx.ActingUserID)
			assert.Equal(t, "caller", ctx.CallerPluginID)
			assert.Equal(t, map[string]string{"run_as": "x"}, ctx.Attributes)
			assert.Equal(t, "trace", ctx.TraceID)
			assert.Equal(t, 1, ctx.Hop)
			assert.Equal(t, model.ActingAsOriginUser, ctx.ActingAs)
			assert.Equal(t, "origin", ctx.OriginUserID)
			assert.Equal(t, "starter", ctx.OriginUserSetBy)
			_, err := ctx.Emit("page_created", actions.Fields{"page_id": actions.Text("p1")})
			require.NoError(t, err)
			return actions.Fields{"page_id": actions.Text("p1"), "title": actions.Text(in.Text("title"))}, nil
		}))

		result, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{
			Action:          "create_page",
			Fields:          map[string]model.EventValue{"title": events.Text("Hello")},
			CallerPluginID:  "caller",
			ActingUserID:    "acting",
			Cause:           "call-cause",
			TraceID:         "trace",
			Hop:             1,
			Attributes:      map[string]string{"run_as": "x"},
			ActingAs:        model.ActingAsOriginUser,
			OriginUserID:    "origin",
			OriginUserSetBy: "starter",
		})
		require.NoError(t, err)
		assert.Equal(t, map[string]model.EventValue{"page_id": events.Text("p1"), "title": events.Text("Hello")}, result.Fields)
	})

	t.Run("an unknown action is a 404", func(t *testing.T) {
		client, _ := newEventTestClient(t)
		result, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "missing"})
		assert.Nil(t, result)
		appErr, ok := errors.AsType[*model.AppError](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
		assert.Contains(t, appErr.Message, "missing")
	})

	t.Run("handler errors are returned as is", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", mock.Anything).Return(nil)
		conflict := &model.AppError{Id: "conflict", StatusCode: http.StatusConflict}
		require.NoError(t, client.Actions.Register(model.ActionDescriptor{Type: "conflict"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, conflict
		}))
		require.NoError(t, client.Actions.Register(model.ActionDescriptor{Type: "boom"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, errors.New("boom")
		}))
		require.NoError(t, client.Actions.Register(model.ActionDescriptor{Type: "wrapped"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, fmt.Errorf("saving page: %w", conflict)
		}))

		_, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "conflict"})
		assert.Same(t, conflict, err)
		_, err = client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "wrapped"})
		assert.Same(t, conflict, err, "a wrapped AppError is unwrapped so the RPC layer keeps its ID and status")
		_, err = client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "boom"})
		assert.EqualError(t, err, "boom")
	})

	t.Run("a failed registration does not store the handler", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Return(errors.New("rejected"))
		require.Error(t, client.Actions.Register(descriptor, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, nil
		}))
		_, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "create_page"})
		appErr, ok := errors.AsType[*model.AppError](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
	})

	t.Run("the handler is ready before the server can call it", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Run(func(mock.Arguments) {
			_, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "create_page"})
			assert.NoError(t, err, "a call that arrives during registration finds its handler")
		}).Return(nil)
		require.NoError(t, client.Actions.Register(descriptor, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, nil
		}))
	})

	t.Run("a failed re-registration keeps the previous handler", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Return(nil).Once()
		api.On("RegisterAction", descriptor).Return(errors.New("rejected")).Once()
		require.NoError(t, client.Actions.Register(descriptor, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return actions.Fields{"v": actions.Text("first")}, nil
		}))
		require.Error(t, client.Actions.Register(descriptor, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return actions.Fields{"v": actions.Text("second")}, nil
		}))

		result, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "create_page"})
		require.NoError(t, err)
		assert.Equal(t, "first", actions.Fields(result.Fields).Text("v"))
	})

	t.Run("a failed registration does not undo a later one", func(t *testing.T) {
		client, api := newEventTestClient(t)
		started, release := make(chan struct{}), make(chan struct{})
		api.On("RegisterAction", descriptor).Run(func(mock.Arguments) {
			close(started)
			<-release
		}).Return(errors.New("rejected")).Once()
		api.On("RegisterAction", descriptor).Return(nil).Once()
		handler := func(v string) actions.Handler {
			return func(*actions.Context, actions.Fields) (actions.Fields, error) {
				return actions.Fields{"v": actions.Text(v)}, nil
			}
		}

		first := make(chan error)
		go func() { first <- client.Actions.Register(descriptor, handler("first")) }()
		<-started
		second := make(chan error)
		go func() { second <- client.Actions.Register(descriptor, handler("second")) }()
		// Gives the second call time to overlap the first; it can't be observed while it waits.
		time.Sleep(50 * time.Millisecond)
		close(release)
		require.Error(t, <-first)
		require.NoError(t, <-second)

		result, err := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "create_page"})
		require.NoError(t, err)
		assert.Equal(t, "second", actions.Fields(result.Fields).Text("v"))
	})
}
