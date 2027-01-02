// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package events holds the types plugins use inside OnEvent handlers and shares typed field
// access with the actions package.
package events

import (
	"errors"

	"github.com/mattermost/mattermost/server/public/model"
)

// ErrUnsupported is returned when the server the plugin runs on has no plugin event bus.
var ErrUnsupported = errors.New("the server does not support the plugin event bus")

// Backend is the part of plugin.API the callback contexts emit through.
type Backend interface {
	EmitEvent(name string, payload map[string]model.EventValue, cause model.EventCause, opts *model.EmitOptions) (*model.EmitResult, error)
	ExecuteAction(req *model.ActionRequest, cause model.EventCause) (*model.ActionResponse, error)
}

// ExecuteAction calls an action through backend and returns its declared results. A server
// without the event bus answers with no response and no error, which is reported as
// ErrUnsupported.
func ExecuteAction(backend Backend, req *model.ActionRequest, cause model.EventCause) (Fields, error) {
	resp, err := backend.ExecuteAction(req, cause)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, ErrUnsupported
	}
	return Fields(resp.Fields), nil
}

// Fields is a set of typed event payload, action input or action result values.
type Fields map[string]model.EventValue

// Has reports whether key is set.
func (f Fields) Has(key string) bool {
	_, ok := f[key]
	return ok
}

func (f Fields) value(key string, want model.EventValueType) (model.EventValue, bool) {
	v, ok := f[key]
	if !ok || v.Type.Normalize() != want {
		return model.EventValue{}, false
	}
	return v, true
}

// Text returns the text field, or "" if it is missing or not text.
func (f Fields) Text(key string) string {
	v, _ := f.value(key, model.EventTypeText)
	return v.Text
}

// Textarea returns the textarea field, or "" if it is missing or not a textarea.
func (f Fields) Textarea(key string) string {
	v, _ := f.value(key, model.EventTypeTextarea)
	return v.Text
}

// Bool returns the bool field, or false if it is missing or not a bool.
func (f Fields) Bool(key string) bool {
	v, _ := f.value(key, model.EventTypeBool)
	return v.Bool
}

// Int returns the int field, or 0 if it is missing or not an int.
func (f Fields) Int(key string) int64 {
	v, _ := f.value(key, model.EventTypeInt)
	return v.Int
}

// Float returns the float field, or 0 if it is missing or not a float.
func (f Fields) Float(key string) float64 {
	v, _ := f.value(key, model.EventTypeFloat)
	return v.Float
}

// Text builds a text value.
func Text(value string) model.EventValue { return model.EventTextValue(value) }

// Textarea builds a textarea value. Subscription filters cannot match textarea values.
func Textarea(value string) model.EventValue { return model.EventTextareaValue(value) }

// Bool builds a bool value.
func Bool(value bool) model.EventValue { return model.EventBoolValue(value) }

// Int builds an int value.
func Int(value int64) model.EventValue { return model.EventIntValue(value) }

// Float builds a float value.
func Float(value float64) model.EventValue { return model.EventFloatValue(value) }

// Context is passed to an OnEvent handler. It carries the delivery's cause, so Emit and
// ExecuteAction continue the chain the delivery belongs to. It deliberately has no way to
// start a new chain; use EventService.EmitRoot and ActionService.ExecuteRoot for work that
// starts outside the bus.
type Context struct {
	// Delivery is the event being handled.
	Delivery        *model.EventDelivery
	TraceID         string
	Hop             int
	OriginUserID    string
	OriginUserSetBy string

	backend Backend
}

// NewContext returns the context for handling d.
func NewContext(backend Backend, d *model.EventDelivery) *Context {
	return &Context{
		Delivery:        d,
		TraceID:         d.TraceID,
		Hop:             d.Hop,
		OriginUserID:    d.OriginUserID,
		OriginUserSetBy: d.OriginUserSetBy,
		backend:         backend,
	}
}

// Emit emits an event this plugin registered as a continuation of the current delivery. Use it
// instead of EventService.EmitRoot whenever the event is a reaction to the delivery.
func (c *Context) Emit(name string, payload Fields) (*model.EmitResult, error) {
	return c.backend.EmitEvent(name, payload, c.Delivery.Cause, nil)
}

// ExecuteAction calls another plugin's action as a continuation of the current delivery and
// returns its declared results. Each delivery may make a limited number of calls. Use
// ActionService.ExecuteRoot instead for a call that starts outside the bus.
func (c *Context) ExecuteAction(req *model.ActionRequest) (Fields, error) {
	return ExecuteAction(c.backend, req, c.Delivery.Cause)
}
