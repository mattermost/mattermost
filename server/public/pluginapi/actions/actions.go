// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package actions holds the types plugins use inside action handlers.
package actions

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/pluginapi/events"
)

// Fields is a set of typed action inputs or results.
type Fields = events.Fields

// Value constructors, shared with the events package.
var (
	Text     = events.Text
	Textarea = events.Textarea
	Bool     = events.Bool
	Int      = events.Int
	Float    = events.Float
)

// Handler runs one action. It returns the result fields; the server keeps only the declared
// ones. Return a *model.AppError to control the status code the caller sees.
type Handler func(ctx *Context, in Fields) (Fields, error)

// Context is passed to an action Handler. Emit continues the chain of the call. It has no
// ExecuteAction, because the server only accepts call tokens for emitting, and no EmitRoot.
type Context struct {
	Action         string
	ActingUserID   string
	CallerPluginID string
	Attributes     map[string]string
	TraceID        string
	Hop            int
	// ActingAs says whether ActingUserID is the caller's bot, the chain's origin user, or a user
	// the caller was granted to act as.
	ActingAs model.ActingUserKind
	// OriginUserID is the user the chain was started on behalf of, by OriginUserSetBy.
	OriginUserID    string
	OriginUserSetBy string

	call    *model.ActionCall
	backend events.Backend
}

// NewContext returns the context for handling call.
func NewContext(backend events.Backend, call *model.ActionCall) *Context {
	return &Context{
		Action:          call.Action,
		ActingUserID:    call.ActingUserID,
		CallerPluginID:  call.CallerPluginID,
		Attributes:      call.Attributes,
		TraceID:         call.TraceID,
		Hop:             call.Hop,
		ActingAs:        call.ActingAs,
		OriginUserID:    call.OriginUserID,
		OriginUserSetBy: call.OriginUserSetBy,
		call:            call,
		backend:         backend,
	}
}

// Emit emits an event this plugin registered as a continuation of the current call. Use it
// instead of EventService.EmitRoot whenever the event is a result of the action.
func (c *Context) Emit(name string, payload Fields) (*model.EmitResult, error) {
	return c.backend.EmitEvent(name, payload, c.call.Cause, nil)
}
