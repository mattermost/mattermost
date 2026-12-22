// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import "context"

// The results of a plugin hook, as the plugin package reports them.
const (
	hookResultOK         = "ok"
	hookResultRejected   = "rejected"
	hookResultError      = "error"
	hookResultCallFailed = "call_failed"
)

// StartPluginHook starts a span for a hook call, and returns a function that ends it with the call's
// result. It returns nil if the span in parent isn't sampled, because a trace of a single hook is
// of no use. The plugin package calls it for hooks that take a *plugin.Context.
func (s *Service) StartPluginHook(parent context.Context, pluginID, hookName string) func(result string) {
	if !SpanFromContext(parent).Sampled() {
		return nil
	}
	_, span := s.StartSpan(parent, SitePluginHook, hookName, PluginID(pluginID), peerName(pluginID))
	return func(result string) {
		span.SetAttributes(hookResult(result))
		if result != hookResultOK && result != hookResultRejected {
			span.SetError()
		}
		span.End()
	}
}

// StartPluginHookWithoutResult is StartPluginHook for hooks that take no *plugin.Context, where the
// caller can't tell a failed call from a plugin that changed nothing.
func (s *Service) StartPluginHookWithoutResult(parent context.Context, pluginID, hookName string) func(rejected bool) {
	if !SpanFromContext(parent).Sampled() {
		return func(bool) {}
	}
	_, span := s.StartSpan(parent, SitePluginHook, hookName, PluginID(pluginID), peerName(pluginID))
	return func(rejected bool) {
		if rejected {
			span.SetAttributes(hookResult(hookResultRejected))
		}
		span.End()
	}
}
