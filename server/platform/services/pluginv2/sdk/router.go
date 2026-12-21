// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// badRequestError marks a hook payload decode failure so handleHook returns HTTP 400.
type badRequestError struct {
	err error
}

func (e *badRequestError) Error() string { return e.err.Error() }
func (e *badRequestError) Unwrap() error { return e.err }

// Optional per-hook interfaces. A plugin struct only implements the hooks it cares about;
// RegisterHooks / Run automatically dispatches and marshals/unmarshals JSON payloads.

type MessageWillBePostedHook interface {
	MessageWillBePosted(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error)
}

type MessageWillBeUpdatedHook interface {
	MessageWillBeUpdated(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error)
}

type MessageHasBeenPostedHook interface {
	MessageHasBeenPosted(ctx context.Context, req *MessageHookRequest) error
}

type MessageHasBeenUpdatedHook interface {
	MessageHasBeenUpdated(ctx context.Context, req *MessageHookRequest) error
}

type ValidateMessageHook interface {
	ValidateMessage(ctx context.Context, req *MessageHookRequest) (*ValidationResponse, error)
}

type ExecuteCommandHook interface {
	ExecuteCommand(ctx context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error)
}

type EntityLookupHook interface {
	EntityLookup(ctx context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error)
}

type DeliverEventHook interface {
	DeliverEvent(ctx context.Context, req *DeliverEventRequest) (*DeliverEventResponse, error)
}

type ReceiveReplicaEventHook interface {
	ReceiveReplicaEvent(ctx context.Context, ev *ReplicaEvent) error
}

type ChannelWillBeArchivedHook interface {
	ChannelWillBeArchived(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)
}

type ChannelWillBeRestoredHook interface {
	ChannelWillBeRestored(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)
}

type PropertyValuesHaveBeenUpdatedHook interface {
	PropertyValuesHaveBeenUpdated(ctx context.Context, req *PropertyValuesUpdatedRequest) error
}

type GenerateSupportDataHook interface {
	GenerateSupportData(ctx context.Context) (*SupportDataResponse, error)
}

type OnInstallHook interface {
	OnInstall(ctx context.Context, req *LifecycleRequest) error
}

type OnClusterDisableHook interface {
	OnClusterDisable(ctx context.Context, req *LifecycleRequest) error
}

type ConfigurationChangeHook interface {
	OnConfigurationChange(ctx context.Context) error
}

type Activator interface {
	OnActivate(ctx context.Context) error
}

type Deactivator interface {
	OnDeactivate(ctx context.Context) error
}

// ShutdownHook is an optional per-process hook invoked on SIGTERM/SIGINT after
// draining in-flight requests. Unlike Deactivator (OnDeactivate), OnShutdown runs
// on normal pod restarts/terminations and must NOT tear down cluster-wide state.
type ShutdownHook interface {
	OnShutdown(ctx context.Context) error
}

type MetricsProvider interface {
	MetricsHandler() http.Handler
}

// WithHooks registers all optional hook, lifecycle, HTTP, and metrics interfaces
// implemented by impl on the Server.
func WithHooks(impl any) ServerOption {
	return func(s *Server) {
		s.RegisterHooks(impl)
	}
}

func wrapJSONHook[Req any, Resp any](method string, fn func(context.Context, *Req) (*Resp, error)) HookHandler {
	return func(ctx context.Context, _ string, payload []byte) ([]byte, error) {
		var req Req
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, &badRequestError{err: fmt.Errorf("sdk: decode %s request: %w", method, err)}
			}
		}
		resp, err := fn(ctx, &req)
		if err != nil {
			return nil, err
		}
		if resp == nil {
			return []byte("{}"), nil
		}
		out, err := json.Marshal(resp)
		if err != nil {
			return nil, fmt.Errorf("sdk: encode %s response: %w", method, err)
		}
		return out, nil
	}
}

func wrapJSONVoidHook[Req any](method string, fn func(context.Context, *Req) error) HookHandler {
	return func(ctx context.Context, _ string, payload []byte) ([]byte, error) {
		var req Req
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, &badRequestError{err: fmt.Errorf("sdk: decode %s request: %w", method, err)}
			}
		}
		if err := fn(ctx, &req); err != nil {
			return nil, err
		}
		return []byte("{}"), nil
	}
}

// HandleHook registers a low-level handler for a single hook method name.
func (s *Server) HandleHook(method string, fn HookHandler) {
	s.hooksMu.Lock()
	defer s.hooksMu.Unlock()
	if s.hooks == nil {
		s.hooks = make(map[string]HookHandler)
	}
	if fn == nil {
		delete(s.hooks, method)
		return
	}
	s.hooks[method] = fn
}

// SetHTTPHandler mounts the plugin's HTTP handler on "/" and "/v2/hook/ServeHTTP".
func (s *Server) SetHTTPHandler(h http.Handler) {
	s.hooksMu.Lock()
	s.httpHandler = h
	s.hooksMu.Unlock()
}

// SetMetricsHandler mounts a custom Prometheus/metrics handler on :9090/metrics.
func (s *Server) SetMetricsHandler(h http.Handler) {
	s.hooksMu.Lock()
	s.metricsHandler = h
	s.hooksMu.Unlock()
}

func (s *Server) OnMessageWillBePosted(fn func(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error)) {
	s.HandleHook(HookMessageWillBePosted, wrapJSONHook(HookMessageWillBePosted, fn))
}

func (s *Server) OnMessageWillBeUpdated(fn func(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error)) {
	s.HandleHook(HookMessageWillBeUpdated, wrapJSONHook(HookMessageWillBeUpdated, fn))
}

func (s *Server) OnMessageHasBeenPosted(fn func(ctx context.Context, req *MessageHookRequest) error) {
	s.HandleHook(HookMessageHasBeenPosted, wrapJSONVoidHook(HookMessageHasBeenPosted, fn))
}

func (s *Server) OnMessageHasBeenUpdated(fn func(ctx context.Context, req *MessageHookRequest) error) {
	s.HandleHook(HookMessageHasBeenUpdated, wrapJSONVoidHook(HookMessageHasBeenUpdated, fn))
}

func (s *Server) OnValidateMessage(fn func(ctx context.Context, req *MessageHookRequest) (*ValidationResponse, error)) {
	s.HandleHook(HookValidateMessage, wrapJSONHook(HookValidateMessage, fn))
}

func (s *Server) OnExecuteCommand(fn func(ctx context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error)) {
	s.HandleHook(HookExecuteCommand, wrapJSONHook(HookExecuteCommand, fn))
}

func (s *Server) OnEntityLookup(fn func(ctx context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error)) {
	s.HandleHook(HookEntityLookup, wrapJSONHook(HookEntityLookup, fn))
}

func (s *Server) OnDeliverEvent(fn func(ctx context.Context, req *DeliverEventRequest) (*DeliverEventResponse, error)) {
	s.HandleHook(HookDeliverEvent, wrapJSONHook(HookDeliverEvent, fn))
}

func (s *Server) OnReceiveReplicaEvent(fn func(ctx context.Context, ev *ReplicaEvent) error) {
	s.HandleHook(HookReceiveReplicaEvent, wrapJSONVoidHook(HookReceiveReplicaEvent, fn))
}

func (s *Server) OnChannelWillBeArchived(fn func(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)) {
	s.HandleHook(HookChannelWillBeArchived, wrapJSONHook(HookChannelWillBeArchived, fn))
}

func (s *Server) OnChannelWillBeRestored(fn func(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)) {
	s.HandleHook(HookChannelWillBeRestored, wrapJSONHook(HookChannelWillBeRestored, fn))
}

func (s *Server) OnPropertyValuesHaveBeenUpdated(fn func(ctx context.Context, req *PropertyValuesUpdatedRequest) error) {
	s.HandleHook(HookPropertyValuesHaveBeenUpdated, wrapJSONVoidHook(HookPropertyValuesHaveBeenUpdated, fn))
}

func (s *Server) OnGenerateSupportData(fn func(ctx context.Context) (*SupportDataResponse, error)) {
	s.HandleHook(HookGenerateSupportData, func(ctx context.Context, _ string, _ []byte) ([]byte, error) {
		resp, err := fn(ctx)
		if err != nil {
			return nil, err
		}
		if resp == nil {
			return []byte("{}"), nil
		}
		out, err := json.Marshal(resp)
		if err != nil {
			return nil, fmt.Errorf("sdk: encode %s response: %w", HookGenerateSupportData, err)
		}
		return out, nil
	})
}

func (s *Server) OnInstall(fn func(ctx context.Context, req *LifecycleRequest) error) {
	s.HandleHook(HookOnInstall, wrapJSONVoidHook(HookOnInstall, fn))
}

func (s *Server) OnClusterDisable(fn func(ctx context.Context, req *LifecycleRequest) error) {
	s.HandleHook(HookOnClusterDisable, wrapJSONVoidHook(HookOnClusterDisable, fn))
}

// OnDeactivate registers the plugin's real deactivation hook, invoked only when Core
// explicitly dispatches /v2/hook/OnDeactivate (never on pod SIGTERM/SIGINT).
func (s *Server) OnDeactivate(fn func(ctx context.Context) error) {
	if fn == nil {
		s.HandleHook(HookOnDeactivate, nil)
		return
	}
	s.HandleHook(HookOnDeactivate, func(ctx context.Context, _ string, _ []byte) ([]byte, error) {
		if err := fn(ctx); err != nil {
			return nil, err
		}
		return []byte("{}"), nil
	})
}

// OnConfigurationChange registers the plugin's configuration-reload hook, invoked both
// before OnActivate during Server.Activate and when Core dispatches /v2/hook/OnConfigurationChange.
func (s *Server) OnConfigurationChange(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onConfigChange = fn
	s.hooksMu.Unlock()
	if fn == nil {
		s.HandleHook(HookOnConfigurationChange, nil)
		return
	}
	s.HandleHook(HookOnConfigurationChange, func(ctx context.Context, _ string, _ []byte) ([]byte, error) {
		if err := fn(ctx); err != nil {
			return nil, err
		}
		return []byte("{}"), nil
	})
}

// OnActivate registers the plugin's activation hook invoked by Server.Activate.
func (s *Server) OnActivate(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onActivate = fn
	s.hooksMu.Unlock()
}

// RegisterHooks inspects impl for every optional hook, lifecycle, HTTP, and metrics
// interface it implements and wires them onto the Server with automatic JSON marshaling.
func (s *Server) RegisterHooks(impl any) {
	if impl == nil {
		return
	}
	if h, ok := impl.(MessageWillBePostedHook); ok {
		s.OnMessageWillBePosted(h.MessageWillBePosted)
	}
	if h, ok := impl.(MessageWillBeUpdatedHook); ok {
		s.OnMessageWillBeUpdated(h.MessageWillBeUpdated)
	}
	if h, ok := impl.(MessageHasBeenPostedHook); ok {
		s.OnMessageHasBeenPosted(h.MessageHasBeenPosted)
	}
	if h, ok := impl.(MessageHasBeenUpdatedHook); ok {
		s.OnMessageHasBeenUpdated(h.MessageHasBeenUpdated)
	}
	if h, ok := impl.(ValidateMessageHook); ok {
		s.OnValidateMessage(h.ValidateMessage)
	}
	if h, ok := impl.(ExecuteCommandHook); ok {
		s.OnExecuteCommand(h.ExecuteCommand)
	}
	if h, ok := impl.(EntityLookupHook); ok {
		s.OnEntityLookup(h.EntityLookup)
	}
	if h, ok := impl.(DeliverEventHook); ok {
		s.OnDeliverEvent(h.DeliverEvent)
	}
	if h, ok := impl.(ReceiveReplicaEventHook); ok {
		s.OnReceiveReplicaEvent(h.ReceiveReplicaEvent)
	}
	if h, ok := impl.(ChannelWillBeArchivedHook); ok {
		s.OnChannelWillBeArchived(h.ChannelWillBeArchived)
	}
	if h, ok := impl.(ChannelWillBeRestoredHook); ok {
		s.OnChannelWillBeRestored(h.ChannelWillBeRestored)
	}
	if h, ok := impl.(PropertyValuesHaveBeenUpdatedHook); ok {
		s.OnPropertyValuesHaveBeenUpdated(h.PropertyValuesHaveBeenUpdated)
	}
	if h, ok := impl.(GenerateSupportDataHook); ok {
		s.OnGenerateSupportData(h.GenerateSupportData)
	}
	if h, ok := impl.(OnInstallHook); ok {
		s.OnInstall(h.OnInstall)
	}
	if h, ok := impl.(OnClusterDisableHook); ok {
		s.OnClusterDisable(h.OnClusterDisable)
	}
	if h, ok := impl.(Deactivator); ok {
		s.OnDeactivate(h.OnDeactivate)
	}
	if h, ok := impl.(ConfigurationChangeHook); ok {
		s.OnConfigurationChange(h.OnConfigurationChange)
	}
	if h, ok := impl.(Activator); ok {
		s.OnActivate(h.OnActivate)
	}
	if h, ok := impl.(http.Handler); ok {
		s.SetHTTPHandler(h)
	}
	if h, ok := impl.(MetricsProvider); ok {
		if mh := h.MetricsHandler(); mh != nil {
			s.SetMetricsHandler(mh)
		}
	}
}
