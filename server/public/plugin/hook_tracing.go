// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"context"
	"strings"
)

// The results of a hook call that a hookTracer receives.
const (
	hookResultOK = "ok"
	// hookResultRejected means that the plugin refused the action, which isn't a failure.
	hookResultRejected = "rejected"
	// hookResultError means that the plugin returned an error.
	hookResultError = "error"
	// hookResultCallFailed means that the call didn't complete, such as when the plugin crashed.
	hookResultCallFailed = "call_failed"
)

const withRPCErrSuffix = "WithRPCErr"

// hookTracer records the hook calls of a traced request.
type hookTracer interface {
	// StartPluginHook returns a function to call with the result, or nil if the hook call isn't traced.
	StartPluginHook(parent context.Context, pluginID, hookName string) func(result string)
}

// WithHookTracer sets the tracer for hook calls. It is for the server's use.
func WithHookTracer(tracer hookTracer) EnvironmentOption {
	return func(env *Environment) {
		env.hookTracer = tracer
	}
}

// SetHookParentContext sets the context of the request that causes the hook call. It is for the
// server's use: the context never reaches a plugin, and a plugin that sets it changes nothing.
func SetHookParentContext(c *Context, parent context.Context) { //nolint:revive // c is what this changes
	c.hookParent = parent
}

// hookCall is one traced hook call. A nil hookCall does nothing.
type hookCall struct {
	end    func(result string)
	failed bool
}

// startHookCall returns the context to call the hook with.
func (hooks *hooksTimerLayer) startHookCall(c *Context, name string) (*Context, *hookCall) {
	name = strings.TrimSuffix(name, withRPCErrSuffix)
	if hooks.tracer == nil || c == nil || c.hookParent == nil || !hooks.implements(name) {
		return c, nil
	}
	end := hooks.tracer.StartPluginHook(c.hookParent, hooks.pluginID, name)
	if end == nil {
		return c, nil
	}

	call := &hookCall{end: end}
	// A copy, because several hook calls can share c.
	copied := *c
	copied.hookCall = call
	return &copied, call
}

func (hooks *hooksTimerLayer) implements(name string) bool {
	client, ok := hooks.hooksImpl.(*hooksRPCClient)
	if !ok {
		return true
	}
	id, ok := hookNameToId[name]
	return ok && client.implemented[id]
}

func (call *hookCall) finish(rejected, returnedError bool) {
	switch {
	case call == nil:
	case call.failed:
		call.end(hookResultCallFailed)
	case rejected:
		call.end(hookResultRejected)
	case returnedError:
		call.end(hookResultError)
	default:
		call.end(hookResultOK)
	}
}

// hookCallFailed tells the timer layer that the call didn't complete, because most hooks don't
// return that.
func (c *Context) hookCallFailed() {
	if c != nil && c.hookCall != nil {
		c.hookCall.failed = true
	}
}
