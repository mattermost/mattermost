// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
)

// badRequestError marks a hook payload decode failure so gRPC returns codes.InvalidArgument.
type badRequestError struct {
	err error
}

func (e *badRequestError) Error() string { return e.err.Error() }
func (e *badRequestError) Unwrap() error { return e.err }

// Optional per-hook interfaces. A plugin struct only implements the hooks it cares about;
// RegisterHooks / Run automatically wires them onto the gRPC PluginHooksService server.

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

// HandleHook registers a low-level raw handler for a single hook method name.
func (s *Server) HandleHook(method string, fn HookHandler) {
	s.hooksMu.Lock()
	defer s.hooksMu.Unlock()
	if s.rawHooks == nil {
		s.rawHooks = make(map[string]HookHandler)
	}
	if fn == nil {
		delete(s.rawHooks, method)
		return
	}
	s.rawHooks[method] = fn
}

// SetHTTPHandler mounts the plugin's HTTP handler for gRPC streaming ServeHTTP.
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
	s.hooksMu.Lock()
	s.onMessageWillBePosted = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnMessageWillBeUpdated(fn func(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error)) {
	s.hooksMu.Lock()
	s.onMessageWillBeUpdated = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnMessageHasBeenPosted(fn func(ctx context.Context, req *MessageHookRequest) error) {
	s.hooksMu.Lock()
	s.onMessageHasBeenPosted = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnMessageHasBeenUpdated(fn func(ctx context.Context, req *MessageHookRequest) error) {
	s.hooksMu.Lock()
	s.onMessageHasBeenUpdated = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnValidateMessage(fn func(ctx context.Context, req *MessageHookRequest) (*ValidationResponse, error)) {
	s.hooksMu.Lock()
	s.onValidateMessage = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnExecuteCommand(fn func(ctx context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error)) {
	s.hooksMu.Lock()
	s.onExecuteCommand = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnEntityLookup(fn func(ctx context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error)) {
	s.hooksMu.Lock()
	s.onEntityLookup = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnDeliverEvent(fn func(ctx context.Context, req *DeliverEventRequest) (*DeliverEventResponse, error)) {
	s.hooksMu.Lock()
	s.onDeliverEvent = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnReceiveReplicaEvent(fn func(ctx context.Context, ev *ReplicaEvent) error) {
	s.hooksMu.Lock()
	s.onReceiveReplicaEvent = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnChannelWillBeArchived(fn func(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)) {
	s.hooksMu.Lock()
	s.onChannelWillBeArchived = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnChannelWillBeRestored(fn func(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error)) {
	s.hooksMu.Lock()
	s.onChannelWillBeRestored = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnPropertyValuesHaveBeenUpdated(fn func(ctx context.Context, req *PropertyValuesUpdatedRequest) error) {
	s.hooksMu.Lock()
	s.onPropertyValuesHaveBeenUpdated = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnGenerateSupportData(fn func(ctx context.Context) (*SupportDataResponse, error)) {
	s.hooksMu.Lock()
	s.onGenerateSupportData = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnInstall(fn func(ctx context.Context, req *LifecycleRequest) error) {
	s.hooksMu.Lock()
	s.onInstall = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnClusterDisable(fn func(ctx context.Context, req *LifecycleRequest) error) {
	s.hooksMu.Lock()
	s.onClusterDisable = fn
	s.hooksMu.Unlock()
}

// OnDeactivate registers the plugin's real deactivation hook, invoked only when Core
// explicitly dispatches PluginHooksService.OnDeactivate (never on pod SIGTERM/SIGINT).
func (s *Server) OnDeactivate(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onDeactivate = fn
	s.hooksMu.Unlock()
}

// OnConfigurationChange registers the plugin's configuration-reload hook, invoked both
// before OnActivate during Server.Activate and when Core dispatches OnConfigurationChange.
func (s *Server) OnConfigurationChange(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onConfigChange = fn
	s.hooksMu.Unlock()
}

// OnActivate registers the plugin's activation hook invoked by Server.Activate.
func (s *Server) OnActivate(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onActivate = fn
	s.hooksMu.Unlock()
}

// RegisterHooks inspects impl for every optional hook, lifecycle, HTTP, and metrics
// interface it implements and wires them onto the gRPC Server.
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

// ============================================================================
// pb.PluginHooksServiceServer implementation via unexported grpcHooksAdapter
// ============================================================================

type grpcHooksAdapter struct {
	pb.UnimplementedPluginHooksServiceServer
	s *Server
}

func (s *Server) rawFallback(method string) HookHandler {
	s.hooksMu.RLock()
	fn := s.rawHooks[method]
	s.hooksMu.RUnlock()
	if fn != nil {
		return fn
	}
	return s.handler
}

func callRawFallbackTyped[Req any, Resp any](ctx context.Context, fn HookHandler, method string, req *Req) (*Resp, error) {
	if fn == nil {
		return nil, status.Errorf(codes.Unimplemented, "hook %q not implemented", method)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "marshal %s fallback: %v", method, err)
	}
	out, err := fn(ctx, method, raw)
	if err != nil {
		return nil, hookErrorToStatus(err)
	}
	var resp Resp
	if len(out) > 0 {
		_ = json.Unmarshal(out, &resp)
	}
	return &resp, nil
}

func (a *grpcHooksAdapter) MessageWillBePosted(ctx context.Context, req *pb.MessageHookRequest) (*pb.MessageHookResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onMessageWillBePosted
	s.hooksMu.RUnlock()
	sdkReq := messageHookReqFromProto(req)
	if fn != nil {
		resp, err := fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
		return messageHookRespToProto(resp), nil
	}
	resp, err := callRawFallbackTyped[MessageHookRequest, MessageHookResponse](ctx, s.rawFallback(HookMessageWillBePosted), HookMessageWillBePosted, sdkReq)
	if err != nil {
		return nil, err
	}
	return messageHookRespToProto(resp), nil
}

func (a *grpcHooksAdapter) MessageWillBeUpdated(ctx context.Context, req *pb.MessageHookRequest) (*pb.MessageHookResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onMessageWillBeUpdated
	s.hooksMu.RUnlock()
	sdkReq := messageHookReqFromProto(req)
	if fn != nil {
		resp, err := fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
		return messageHookRespToProto(resp), nil
	}
	resp, err := callRawFallbackTyped[MessageHookRequest, MessageHookResponse](ctx, s.rawFallback(HookMessageWillBeUpdated), HookMessageWillBeUpdated, sdkReq)
	if err != nil {
		return nil, err
	}
	return messageHookRespToProto(resp), nil
}

func (a *grpcHooksAdapter) MessageHasBeenPosted(ctx context.Context, req *pb.MessageHookRequest) (*pb.EmptyResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onMessageHasBeenPosted
	s.hooksMu.RUnlock()
	sdkReq := messageHookReqFromProto(req)
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.EmptyResponse{}, nil
	}
	if _, err := callRawFallbackTyped[MessageHookRequest, struct{}](ctx, s.rawFallback(HookMessageHasBeenPosted), HookMessageHasBeenPosted, sdkReq); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) MessageHasBeenUpdated(ctx context.Context, req *pb.MessageHookRequest) (*pb.EmptyResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onMessageHasBeenUpdated
	s.hooksMu.RUnlock()
	sdkReq := messageHookReqFromProto(req)
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.EmptyResponse{}, nil
	}
	if _, err := callRawFallbackTyped[MessageHookRequest, struct{}](ctx, s.rawFallback(HookMessageHasBeenUpdated), HookMessageHasBeenUpdated, sdkReq); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) ValidateMessage(ctx context.Context, req *pb.MessageHookRequest) (*pb.ValidationResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onValidateMessage
	s.hooksMu.RUnlock()
	sdkReq := messageHookReqFromProto(req)
	var resp *ValidationResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[MessageHookRequest, ValidationResponse](ctx, s.rawFallback(HookValidateMessage), HookValidateMessage, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.ValidationResponse{Allow: true}, nil
	}
	return &pb.ValidationResponse{Allow: resp.Allow, RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) ExecuteCommand(ctx context.Context, req *pb.ExecuteCommandRequest) (*pb.ExecuteCommandResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onExecuteCommand
	s.hooksMu.RUnlock()
	sdkReq := executeCommandReqFromProto(req)
	var resp *ExecuteCommandResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[ExecuteCommandRequest, ExecuteCommandResponse](ctx, s.rawFallback(HookExecuteCommand), HookExecuteCommand, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	return executeCommandRespToProto(resp), nil
}

func (a *grpcHooksAdapter) EntityLookup(ctx context.Context, req *pb.EntityLookupRequest) (*pb.EntityLookupResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onEntityLookup
	s.hooksMu.RUnlock()
	sdkReq := &EntityLookupRequest{
		EntityRef:  req.GetEntityRef(),
		UserID:     req.GetUserId(),
		ActorToken: req.GetActorToken().GetToken(),
	}
	var resp *EntityLookupResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[EntityLookupRequest, EntityLookupResponse](ctx, s.rawFallback(HookEntityLookup), HookEntityLookup, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.EntityLookupResponse{}, nil
	}
	return &pb.EntityLookupResponse{
		Found:    resp.Found,
		Title:    resp.Title,
		Subtitle: resp.Subtitle,
		Url:      resp.URL,
	}, nil
}

func (a *grpcHooksAdapter) DeliverEvent(ctx context.Context, req *pb.DeliverEventRequest) (*pb.DeliverEventResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onDeliverEvent
	s.hooksMu.RUnlock()
	sdkReq := &DeliverEventRequest{
		EventID:     req.GetEventId(),
		EventType:   req.GetEventType(),
		OrderingKey: req.GetOrderingKey(),
		PayloadJSON: req.GetPayloadJson(),
		CreatedAtMS: req.GetCreatedAtMs(),
	}
	var resp *DeliverEventResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[DeliverEventRequest, DeliverEventResponse](ctx, s.rawFallback(HookDeliverEvent), HookDeliverEvent, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.DeliverEventResponse{}, nil
	}
	return &pb.DeliverEventResponse{Ack: resp.Ack, ErrorMessage: resp.ErrorMessage}, nil
}

func (a *grpcHooksAdapter) ReceiveReplicaEvent(ctx context.Context, req *pb.ReplicaEvent) (*pb.ReplicaEventAck, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onReceiveReplicaEvent
	s.hooksMu.RUnlock()
	sdkReq := &ReplicaEvent{Topic: req.GetTopic(), Payload: req.GetPayload()}
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.ReplicaEventAck{}, nil
	}
	if _, err := callRawFallbackTyped[ReplicaEvent, struct{}](ctx, s.rawFallback(HookReceiveReplicaEvent), HookReceiveReplicaEvent, sdkReq); err != nil {
		return nil, err
	}
	return &pb.ReplicaEventAck{}, nil
}

func (a *grpcHooksAdapter) OnConfigurationChange(ctx context.Context, req *pb.ConfigurationChangeRequest) (*pb.LifecycleResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onConfigChange
	s.hooksMu.RUnlock()
	if fn != nil {
		if err := fn(ctx); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	sdkReq := &ConfigurationChangeRequest{PluginID: req.GetPluginId(), ConfigJSON: req.GetConfigJson()}
	if _, err := callRawFallbackTyped[ConfigurationChangeRequest, struct{}](ctx, s.rawFallback(HookOnConfigurationChange), HookOnConfigurationChange, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) OnInstall(ctx context.Context, req *pb.LifecycleRequest) (*pb.LifecycleResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onInstall
	s.hooksMu.RUnlock()
	sdkReq := &LifecycleRequest{PluginID: req.GetPluginId(), Version: req.GetVersion()}
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	if _, err := callRawFallbackTyped[LifecycleRequest, struct{}](ctx, s.rawFallback(HookOnInstall), HookOnInstall, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) OnClusterDisable(ctx context.Context, req *pb.LifecycleRequest) (*pb.LifecycleResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onClusterDisable
	s.hooksMu.RUnlock()
	sdkReq := &LifecycleRequest{PluginID: req.GetPluginId(), Version: req.GetVersion()}
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	if _, err := callRawFallbackTyped[LifecycleRequest, struct{}](ctx, s.rawFallback(HookOnClusterDisable), HookOnClusterDisable, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) OnDeactivate(ctx context.Context, req *pb.LifecycleRequest) (*pb.LifecycleResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onDeactivate
	s.hooksMu.RUnlock()
	if fn != nil {
		if err := fn(ctx); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	sdkReq := &LifecycleRequest{PluginID: req.GetPluginId(), Version: req.GetVersion()}
	if _, err := callRawFallbackTyped[LifecycleRequest, struct{}](ctx, s.rawFallback(HookOnDeactivate), HookOnDeactivate, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) ChannelWillBeArchived(ctx context.Context, req *pb.ChannelHookRequest) (*pb.ChannelHookResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onChannelWillBeArchived
	s.hooksMu.RUnlock()
	sdkReq := channelHookReqFromProto(req)
	var resp *ChannelHookResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[ChannelHookRequest, ChannelHookResponse](ctx, s.rawFallback(HookChannelWillBeArchived), HookChannelWillBeArchived, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.ChannelHookResponse{}, nil
	}
	return &pb.ChannelHookResponse{RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) ChannelWillBeRestored(ctx context.Context, req *pb.ChannelHookRequest) (*pb.ChannelHookResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onChannelWillBeRestored
	s.hooksMu.RUnlock()
	sdkReq := channelHookReqFromProto(req)
	var resp *ChannelHookResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx, sdkReq)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[ChannelHookRequest, ChannelHookResponse](ctx, s.rawFallback(HookChannelWillBeRestored), HookChannelWillBeRestored, sdkReq)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.ChannelHookResponse{}, nil
	}
	return &pb.ChannelHookResponse{RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) PropertyValuesHaveBeenUpdated(ctx context.Context, req *pb.PropertyValuesUpdatedRequest) (*pb.EmptyResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onPropertyValuesHaveBeenUpdated
	s.hooksMu.RUnlock()
	sdkReq := &PropertyValuesUpdatedRequest{
		TargetType: req.GetTargetType(),
		TargetID:   req.GetTargetId(),
		GroupID:    req.GetGroupId(),
		FieldIDs:   req.GetFieldIds(),
		ValuesJSON: req.GetValuesJson(),
	}
	if fn != nil {
		if err := fn(ctx, sdkReq); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.EmptyResponse{}, nil
	}
	if _, err := callRawFallbackTyped[PropertyValuesUpdatedRequest, struct{}](ctx, s.rawFallback(HookPropertyValuesHaveBeenUpdated), HookPropertyValuesHaveBeenUpdated, sdkReq); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) GenerateSupportData(ctx context.Context, _ *pb.EmptyRequest) (*pb.SupportDataResponse, error) {
	s := a.s
	s.hooksMu.RLock()
	fn := s.onGenerateSupportData
	s.hooksMu.RUnlock()
	var resp *SupportDataResponse
	var err error
	if fn != nil {
		resp, err = fn(ctx)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[struct{}, SupportDataResponse](ctx, s.rawFallback(HookGenerateSupportData), HookGenerateSupportData, &struct{}{})
		if err != nil {
			return nil, err
		}
	}
	if resp == nil {
		return &pb.SupportDataResponse{}, nil
	}
	return &pb.SupportDataResponse{Filename: resp.Filename, Content: resp.Content}, nil
}

func (a *grpcHooksAdapter) GetImplemented(_ context.Context, _ *pb.EmptyRequest) (*pb.ImplementedResponse, error) {
	return &pb.ImplementedResponse{Hooks: a.s.ImplementedHooks()}, nil
}

func (a *grpcHooksAdapter) InvokeRawHook(ctx context.Context, req *pb.RawHookRequest) (*pb.RawHookResponse, error) {
	method := req.GetMethod()
	payload := req.GetPayload()
	if out, handled, err := a.s.dispatchTypedRaw(ctx, method, payload); handled {
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.RawHookResponse{Payload: out}, nil
	}
	fn := a.s.rawFallback(method)
	if fn == nil {
		return nil, status.Errorf(codes.Unimplemented, "hook %q not implemented", method)
	}
	out, err := fn(ctx, method, payload)
	if err != nil {
		return nil, hookErrorToStatus(err)
	}
	return &pb.RawHookResponse{Payload: out}, nil
}

func (s *Server) dispatchTypedRaw(ctx context.Context, method string, payload []byte) ([]byte, bool, error) {
	s.hooksMu.RLock()
	defer s.hooksMu.RUnlock()

	switch method {
	case HookMessageWillBePosted:
		if s.onMessageWillBePosted == nil {
			return nil, false, nil
		}
		var req MessageHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onMessageWillBePosted
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := marshalRawHookResp(resp)
		return out, true, err
	case HookMessageWillBeUpdated:
		if s.onMessageWillBeUpdated == nil {
			return nil, false, nil
		}
		var req MessageHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onMessageWillBeUpdated
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := marshalRawHookResp(resp)
		return out, true, err
	case HookMessageHasBeenPosted:
		if s.onMessageHasBeenPosted == nil {
			return nil, false, nil
		}
		var req MessageHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onMessageHasBeenPosted
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookMessageHasBeenUpdated:
		if s.onMessageHasBeenUpdated == nil {
			return nil, false, nil
		}
		var req MessageHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onMessageHasBeenUpdated
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookValidateMessage:
		if s.onValidateMessage == nil {
			return nil, false, nil
		}
		var req MessageHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onValidateMessage
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookExecuteCommand:
		if s.onExecuteCommand == nil {
			return nil, false, nil
		}
		var req ExecuteCommandRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onExecuteCommand
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookEntityLookup:
		if s.onEntityLookup == nil {
			return nil, false, nil
		}
		var req EntityLookupRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onEntityLookup
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookDeliverEvent:
		if s.onDeliverEvent == nil {
			return nil, false, nil
		}
		var req DeliverEventRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onDeliverEvent
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookReceiveReplicaEvent:
		if s.onReceiveReplicaEvent == nil {
			return nil, false, nil
		}
		var req ReplicaEvent
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onReceiveReplicaEvent
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookChannelWillBeArchived:
		if s.onChannelWillBeArchived == nil {
			return nil, false, nil
		}
		var req ChannelHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onChannelWillBeArchived
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookChannelWillBeRestored:
		if s.onChannelWillBeRestored == nil {
			return nil, false, nil
		}
		var req ChannelHookRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onChannelWillBeRestored
		s.hooksMu.RUnlock()
		resp, err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookPropertyValuesHaveBeenUpdated:
		if s.onPropertyValuesHaveBeenUpdated == nil {
			return nil, false, nil
		}
		var req PropertyValuesUpdatedRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onPropertyValuesHaveBeenUpdated
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookGenerateSupportData:
		if s.onGenerateSupportData == nil {
			return nil, false, nil
		}
		fn := s.onGenerateSupportData
		s.hooksMu.RUnlock()
		resp, err := fn(ctx)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		out, err := json.Marshal(resp)
		return out, true, err
	case HookOnInstall:
		if s.onInstall == nil {
			return nil, false, nil
		}
		var req LifecycleRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onInstall
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookOnClusterDisable:
		if s.onClusterDisable == nil {
			return nil, false, nil
		}
		var req LifecycleRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, &badRequestError{err: err}
			}
		}
		fn := s.onClusterDisable
		s.hooksMu.RUnlock()
		err := fn(ctx, &req)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookOnConfigurationChange:
		if s.onConfigChange == nil {
			return nil, false, nil
		}
		fn := s.onConfigChange
		s.hooksMu.RUnlock()
		err := fn(ctx)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	case HookOnDeactivate:
		if s.onDeactivate == nil {
			return nil, false, nil
		}
		fn := s.onDeactivate
		s.hooksMu.RUnlock()
		err := fn(ctx)
		s.hooksMu.RLock()
		if err != nil {
			return nil, true, err
		}
		return []byte("{}"), true, nil
	default:
		return nil, false, nil
	}
}

func marshalRawHookResp[T any](resp *T) ([]byte, error) {
	if resp == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(resp)
}

func (a *grpcHooksAdapter) ServeHTTP(stream pb.PluginHooksService_ServeHTTPServer) error {
	a.s.hooksMu.RLock()
	httpH := a.s.httpHandler
	a.s.hooksMu.RUnlock()
	if httpH == nil {
		return status.Error(codes.Unimplemented, "ServeHTTP not implemented")
	}
	return ServeHTTPStream(stream, httpH)
}

// ============================================================================
// Protobuf <-> SDK hook DTO conversion helpers
// ============================================================================

func makeProtoActorToken(tok string) *pb.ActorToken {
	if tok == "" {
		return nil
	}
	return &pb.ActorToken{Token: tok}
}

func messageHookReqToProto(req *MessageHookRequest) *pb.MessageHookRequest {
	if req == nil {
		return &pb.MessageHookRequest{}
	}
	out := &pb.MessageHookRequest{
		PostId:     req.PostID,
		ChannelId:  req.ChannelID,
		TeamId:     req.TeamID,
		UserId:     req.UserID,
		Message:    req.Message,
		Props:      req.Props,
		ActorToken: makeProtoActorToken(req.ActorToken),
		Type:       req.Type,
		RootId:     req.RootID,
		FileIds:    req.FileIDs,
		SessionId:  req.SessionID,
		PropsJson:  req.PropsJSON,
	}
	if req.OldPost != nil {
		out.OldPost = &pb.PostSnapshot{
			Id:        req.OldPost.ID,
			ChannelId: req.OldPost.ChannelID,
			UserId:    req.OldPost.UserID,
			Message:   req.OldPost.Message,
			Type:      req.OldPost.Type,
			RootId:    req.OldPost.RootID,
			FileIds:   req.OldPost.FileIDs,
			Props:     req.OldPost.Props,
			PropsJson: req.OldPost.PropsJSON,
			CreateAt:  req.OldPost.CreateAt,
			UpdateAt:  req.OldPost.UpdateAt,
		}
	}
	return out
}

func messageHookReqFromProto(req *pb.MessageHookRequest) *MessageHookRequest {
	if req == nil {
		return &MessageHookRequest{}
	}
	out := &MessageHookRequest{
		PostID:     req.GetPostId(),
		ChannelID:  req.GetChannelId(),
		TeamID:     req.GetTeamId(),
		UserID:     req.GetUserId(),
		Message:    req.GetMessage(),
		Type:       req.GetType(),
		RootID:     req.GetRootId(),
		FileIDs:    req.GetFileIds(),
		Props:      req.GetProps(),
		PropsJSON:  req.GetPropsJson(),
		SessionID:  req.GetSessionId(),
		ActorToken: req.GetActorToken().GetToken(),
	}
	if op := req.GetOldPost(); op != nil {
		out.OldPost = &PostSnapshot{
			ID:        op.GetId(),
			ChannelID: op.GetChannelId(),
			UserID:    op.GetUserId(),
			Message:   op.GetMessage(),
			Type:      op.GetType(),
			RootID:    op.GetRootId(),
			FileIDs:   op.GetFileIds(),
			Props:     op.GetProps(),
			PropsJSON: op.GetPropsJson(),
			CreateAt:  op.GetCreateAt(),
			UpdateAt:  op.GetUpdateAt(),
		}
	}
	return out
}

func messageHookRespToProto(resp *MessageHookResponse) *pb.MessageHookResponse {
	if resp == nil {
		return &pb.MessageHookResponse{}
	}
	return &pb.MessageHookResponse{
		ModifiedMessage:   resp.ModifiedMessage,
		RejectReason:      resp.RejectReason,
		ModifiedProps:     resp.ModifiedProps,
		ModifiedFileIds:   resp.ModifiedFileIDs,
		ModifiedPropsJson: resp.ModifiedPropsJSON,
	}
}

func messageHookRespFromProto(resp *pb.MessageHookResponse) *MessageHookResponse {
	if resp == nil {
		return &MessageHookResponse{}
	}
	return &MessageHookResponse{
		ModifiedMessage:   resp.GetModifiedMessage(),
		RejectReason:      resp.GetRejectReason(),
		ModifiedProps:     resp.GetModifiedProps(),
		ModifiedFileIDs:   resp.GetModifiedFileIds(),
		ModifiedPropsJSON: resp.GetModifiedPropsJson(),
	}
}

func executeCommandReqToProto(req *ExecuteCommandRequest) *pb.ExecuteCommandRequest {
	if req == nil {
		return &pb.ExecuteCommandRequest{}
	}
	return &pb.ExecuteCommandRequest{
		TeamId:     req.TeamID,
		ChannelId:  req.ChannelID,
		UserId:     req.UserID,
		Command:    req.Command,
		ActorToken: makeProtoActorToken(req.ActorToken),
		RootId:     req.RootID,
		ParentId:   req.ParentID,
		SiteUrl:    req.SiteURL,
	}
}

func executeCommandReqFromProto(req *pb.ExecuteCommandRequest) *ExecuteCommandRequest {
	if req == nil {
		return &ExecuteCommandRequest{}
	}
	return &ExecuteCommandRequest{
		TeamID:     req.GetTeamId(),
		ChannelID:  req.GetChannelId(),
		UserID:     req.GetUserId(),
		Command:    req.GetCommand(),
		ActorToken: req.GetActorToken().GetToken(),
		RootID:     req.GetRootId(),
		ParentID:   req.GetParentId(),
		SiteURL:    req.GetSiteUrl(),
	}
}

func executeCommandRespToProto(resp *ExecuteCommandResponse) *pb.ExecuteCommandResponse {
	if resp == nil {
		return &pb.ExecuteCommandResponse{}
	}
	var propsJSON []byte
	if len(resp.Props) > 0 {
		propsJSON, _ = json.Marshal(resp.Props)
	}
	return &pb.ExecuteCommandResponse{
		ResponseType: resp.ResponseType,
		Text:         resp.Text,
		Username:     resp.Username,
		IconUrl:      resp.IconURL,
		Type:         resp.Type,
		PropsJson:    propsJSON,
		GotoLocation: resp.GotoLocation,
	}
}

func executeCommandRespFromProto(resp *pb.ExecuteCommandResponse) *ExecuteCommandResponse {
	if resp == nil {
		return &ExecuteCommandResponse{}
	}
	out := &ExecuteCommandResponse{
		ResponseType: resp.GetResponseType(),
		Text:         resp.GetText(),
		Username:     resp.GetUsername(),
		IconURL:      resp.GetIconUrl(),
		Type:         resp.GetType(),
		GotoLocation: resp.GetGotoLocation(),
	}
	if len(resp.GetPropsJson()) > 0 {
		_ = json.Unmarshal(resp.GetPropsJson(), &out.Props)
	}
	return out
}

func channelHookReqToProto(req *ChannelHookRequest) *pb.ChannelHookRequest {
	if req == nil {
		return &pb.ChannelHookRequest{}
	}
	return &pb.ChannelHookRequest{
		ChannelId:  req.ChannelID,
		TeamId:     req.TeamID,
		UserId:     req.UserID,
		ActorToken: makeProtoActorToken(req.ActorToken),
	}
}

func channelHookReqFromProto(req *pb.ChannelHookRequest) *ChannelHookRequest {
	if req == nil {
		return &ChannelHookRequest{}
	}
	return &ChannelHookRequest{
		ChannelID:  req.GetChannelId(),
		TeamID:     req.GetTeamId(),
		UserID:     req.GetUserId(),
		ActorToken: req.GetActorToken().GetToken(),
	}
}

// Unused import guard for fmt if needed by callers.
var _ = fmt.Sprintf
