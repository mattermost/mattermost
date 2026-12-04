// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi_test

import (
	"errors"
	"net/http"
	"testing"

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
	api.On("EmitEvent", "created", map[string]model.EventValue{"id": events.Text("1")}, model.EventCause(""), opts).Return(nil)

	require.NoError(t, client.Events.EmitRoot("created", events.Fields{"id": events.Text("1")}, opts))
}

func TestServeEvent(t *testing.T) {
	t.Run("forwards the delivery cause when emitting and executing", func(t *testing.T) {
		client, api := newEventTestClient(t)
		d := &model.EventDelivery{ID: "d1", TraceID: "trace", Hop: 2, OriginUserID: "u1", Cause: "delivery-cause"}
		api.On("EmitEvent", "reaction", mock.Anything, model.EventCause("delivery-cause"), (*model.EmitOptions)(nil)).Return(nil)
		req := &model.ActionRequest{PluginID: "other", Action: "do"}
		api.On("ExecuteAction", req, model.EventCause("delivery-cause")).
			Return(&model.ActionResponse{Fields: map[string]model.EventValue{"out": events.Text("x")}}, nil)

		var served bool
		client.Events.Handle(func(ctx *events.Context, got *model.EventDelivery) {
			served = true
			assert.Same(t, d, got)
			assert.Same(t, d, ctx.Delivery)
			assert.Equal(t, "trace", ctx.TraceID)
			assert.Equal(t, 2, ctx.Hop)
			assert.Equal(t, "u1", ctx.OriginUserID)
			require.NoError(t, ctx.Emit("reaction", events.Fields{"id": events.Text("1")}))
			out, err := ctx.ExecuteAction(req)
			require.NoError(t, err)
			assert.Equal(t, "x", out.Text("out"))
		})
		client.Events.ServeEvent(&plugin.Context{}, d)
		assert.True(t, served)
	})

	t.Run("a delivery without a handler is dropped", func(t *testing.T) {
		client, _ := newEventTestClient(t)
		client.Events.ServeEvent(&plugin.Context{}, &model.EventDelivery{})
	})
}

func TestActionsRegisterAndServe(t *testing.T) {
	descriptor := model.ActionDescriptor{Type: "create_page", Label: "Create page"}

	t.Run("dispatches by action name with typed fields and identity", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Return(nil)
		api.On("EmitEvent", "page_created", map[string]model.EventValue{"page_id": events.Text("p1")},
			model.EventCause("call-cause"), (*model.EmitOptions)(nil)).Return(nil)

		require.NoError(t, client.Actions.Register(descriptor, func(ctx *actions.Context, in actions.Fields) (actions.Fields, error) {
			assert.Equal(t, "create_page", ctx.Action)
			assert.Equal(t, "acting", ctx.ActingUserID)
			assert.Equal(t, "caller", ctx.CallerPluginID)
			assert.Equal(t, map[string]string{"run_as": "x"}, ctx.Attributes)
			assert.Equal(t, "trace", ctx.TraceID)
			assert.Equal(t, 1, ctx.Hop)
			require.NoError(t, ctx.Emit("page_created", actions.Fields{"page_id": actions.Text("p1")}))
			return actions.Fields{"page_id": actions.Text("p1"), "title": actions.Text(in.Text("title"))}, nil
		}))

		result, appErr := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{
			Action:         "create_page",
			Fields:         map[string]model.EventValue{"title": events.Text("Hello")},
			CallerPluginID: "caller",
			ActingUserID:   "acting",
			Cause:          "call-cause",
			TraceID:        "trace",
			Hop:            1,
			Attributes:     map[string]string{"run_as": "x"},
		})
		require.Nil(t, appErr)
		assert.Equal(t, map[string]model.EventValue{"page_id": events.Text("p1"), "title": events.Text("Hello")}, result.Fields)
	})

	t.Run("an unknown action is a 404", func(t *testing.T) {
		client, _ := newEventTestClient(t)
		result, appErr := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "missing"})
		assert.Nil(t, result)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
		assert.Contains(t, appErr.Message, "missing")
	})

	t.Run("handler errors are mapped", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", mock.Anything).Return(nil)
		conflict := &model.AppError{Id: "conflict", StatusCode: http.StatusConflict}
		require.NoError(t, client.Actions.Register(model.ActionDescriptor{Type: "conflict"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, conflict
		}))
		require.NoError(t, client.Actions.Register(model.ActionDescriptor{Type: "boom"}, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, errors.New("boom")
		}))

		_, appErr := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "conflict"})
		assert.Same(t, conflict, appErr)
		_, appErr = client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "boom"})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		assert.Equal(t, "boom", appErr.DetailedError)
	})

	t.Run("a failed registration does not store the handler", func(t *testing.T) {
		client, api := newEventTestClient(t)
		api.On("RegisterAction", descriptor).Return(errors.New("rejected"))
		require.Error(t, client.Actions.Register(descriptor, func(*actions.Context, actions.Fields) (actions.Fields, error) {
			return nil, nil
		}))
		_, appErr := client.Actions.ServeActionCall(&plugin.Context{}, &model.ActionCall{Action: "create_page"})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
	})
}
