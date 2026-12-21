// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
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

// OnDeactivate registers the plugin's real deactivation hook, invoked only when Core
// explicitly dispatches PluginHooksService.OnDeactivate (never on pod SIGTERM/SIGINT).
func (s *Server) OnDeactivate(fn func(ctx context.Context) error) {
	s.hooksMu.Lock()
	s.onDeactivate = fn
	s.hooksMu.Unlock()
}

func (s *Server) OnFileWillBeUploaded(fn func(ctx context.Context, req *FileUploadRequest) (*FileUploadResponse, error)) {
	s.hooksMu.Lock()
	s.onFileWillBeUploaded = fn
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

// grpcHooksAdapter implements pb.PluginHooksServiceServer on top of a Server's registered hooks.
type grpcHooksAdapter struct {
	pb.UnimplementedPluginHooksServiceServer
	s *Server
}

// registered reads one of the Server's hook or handler fields under hooksMu.
func registered[F any](s *Server, field *F) F {
	s.hooksMu.RLock()
	defer s.hooksMu.RUnlock()
	return *field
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

// invokeHook runs the typed hook fn, or the raw handler for method when fn is nil.
func invokeHook[Req any, Resp any](ctx context.Context, s *Server, method string, fn func(context.Context, *Req) (*Resp, error), req *Req) (*Resp, error) {
	if fn == nil {
		return callRawFallbackTyped[Req, Resp](ctx, s.rawFallback(method), method, req)
	}
	resp, err := fn(ctx, req)
	if err != nil {
		return nil, hookErrorToStatus(err)
	}
	return resp, nil
}

// notifyHook is invokeHook for hooks that only return an error.
func notifyHook[Req any](ctx context.Context, s *Server, method string, fn func(context.Context, *Req) error, req *Req) error {
	if fn == nil {
		_, err := callRawFallbackTyped[Req, struct{}](ctx, s.rawFallback(method), method, req)
		return err
	}
	return hookErrorToStatus(fn(ctx, req))
}

func (a *grpcHooksAdapter) MessageWillBePosted(ctx context.Context, req *pb.MessageHookRequest) (*pb.MessageHookResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookMessageWillBePosted, registered(a.s, &a.s.onMessageWillBePosted), messageHookReqFromProto(req))
	if err != nil {
		return nil, err
	}
	return messageHookRespToProto(resp), nil
}

func (a *grpcHooksAdapter) MessageWillBeUpdated(ctx context.Context, req *pb.MessageHookRequest) (*pb.MessageHookResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookMessageWillBeUpdated, registered(a.s, &a.s.onMessageWillBeUpdated), messageHookReqFromProto(req))
	if err != nil {
		return nil, err
	}
	return messageHookRespToProto(resp), nil
}

func (a *grpcHooksAdapter) MessageHasBeenPosted(ctx context.Context, req *pb.MessageHookRequest) (*pb.EmptyResponse, error) {
	if err := notifyHook(ctx, a.s, HookMessageHasBeenPosted, registered(a.s, &a.s.onMessageHasBeenPosted), messageHookReqFromProto(req)); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) MessageHasBeenUpdated(ctx context.Context, req *pb.MessageHookRequest) (*pb.EmptyResponse, error) {
	if err := notifyHook(ctx, a.s, HookMessageHasBeenUpdated, registered(a.s, &a.s.onMessageHasBeenUpdated), messageHookReqFromProto(req)); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) ValidateMessage(ctx context.Context, req *pb.MessageHookRequest) (*pb.ValidationResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookValidateMessage, registered(a.s, &a.s.onValidateMessage), messageHookReqFromProto(req))
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return &pb.ValidationResponse{Allow: true}, nil
	}
	return &pb.ValidationResponse{Allow: resp.Allow, RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) ExecuteCommand(ctx context.Context, req *pb.ExecuteCommandRequest) (*pb.ExecuteCommandResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookExecuteCommand, registered(a.s, &a.s.onExecuteCommand), executeCommandReqFromProto(req))
	if err != nil {
		return nil, err
	}
	return executeCommandRespToProto(resp), nil
}

func (a *grpcHooksAdapter) EntityLookup(ctx context.Context, req *pb.EntityLookupRequest) (*pb.EntityLookupResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookEntityLookup, registered(a.s, &a.s.onEntityLookup), &EntityLookupRequest{
		EntityRef:  req.GetEntityRef(),
		UserID:     req.GetUserId(),
		ActorToken: req.GetActorToken().GetToken(),
		Provider:   req.GetProvider(),
		Type:       req.GetType(),
		PostID:     req.GetPostId(),
		CreateAtMS: req.GetCreateAtMs(),
	})
	if err != nil {
		return nil, err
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
	resp, err := invokeHook(ctx, a.s, HookDeliverEvent, registered(a.s, &a.s.onDeliverEvent), &DeliverEventRequest{
		EventID:     req.GetEventId(),
		EventType:   req.GetEventType(),
		OrderingKey: req.GetOrderingKey(),
		PayloadJSON: req.GetPayloadJson(),
		CreatedAtMS: req.GetCreatedAtMs(),
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return &pb.DeliverEventResponse{}, nil
	}
	return &pb.DeliverEventResponse{Ack: resp.Ack, ErrorMessage: resp.ErrorMessage}, nil
}

func (a *grpcHooksAdapter) ReceiveReplicaEvent(ctx context.Context, req *pb.ReplicaEvent) (*pb.ReplicaEventAck, error) {
	ev := &ReplicaEvent{Topic: req.GetTopic(), Payload: req.GetPayload()}
	if err := notifyHook(ctx, a.s, HookReceiveReplicaEvent, registered(a.s, &a.s.onReceiveReplicaEvent), ev); err != nil {
		return nil, err
	}
	return &pb.ReplicaEventAck{}, nil
}

func (a *grpcHooksAdapter) OnConfigurationChange(ctx context.Context, req *pb.ConfigurationChangeRequest) (*pb.LifecycleResponse, error) {
	if fn := registered(a.s, &a.s.onConfigChange); fn != nil {
		if err := fn(ctx); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	sdkReq := &ConfigurationChangeRequest{PluginID: req.GetPluginId(), ConfigJSON: req.GetConfigJson()}
	if _, err := callRawFallbackTyped[ConfigurationChangeRequest, struct{}](ctx, a.s.rawFallback(HookOnConfigurationChange), HookOnConfigurationChange, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) OnInstall(ctx context.Context, req *pb.LifecycleRequest) (*pb.LifecycleResponse, error) {
	sdkReq := &LifecycleRequest{PluginID: req.GetPluginId(), Version: req.GetVersion(), UserID: req.GetUserId()}
	if err := notifyHook(ctx, a.s, HookOnInstall, registered(a.s, &a.s.onInstall), sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) OnDeactivate(ctx context.Context, req *pb.LifecycleRequest) (*pb.LifecycleResponse, error) {
	if fn := registered(a.s, &a.s.onDeactivate); fn != nil {
		if err := fn(ctx); err != nil {
			return nil, hookErrorToStatus(err)
		}
		return &pb.LifecycleResponse{}, nil
	}
	sdkReq := &LifecycleRequest{PluginID: req.GetPluginId(), Version: req.GetVersion()}
	if _, err := callRawFallbackTyped[LifecycleRequest, struct{}](ctx, a.s.rawFallback(HookOnDeactivate), HookOnDeactivate, sdkReq); err != nil {
		return nil, err
	}
	return &pb.LifecycleResponse{}, nil
}

func (a *grpcHooksAdapter) ChannelWillBeArchived(ctx context.Context, req *pb.ChannelHookRequest) (*pb.ChannelHookResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookChannelWillBeArchived, registered(a.s, &a.s.onChannelWillBeArchived), channelHookReqFromProto(req))
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return &pb.ChannelHookResponse{}, nil
	}
	return &pb.ChannelHookResponse{RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) ChannelWillBeRestored(ctx context.Context, req *pb.ChannelHookRequest) (*pb.ChannelHookResponse, error) {
	resp, err := invokeHook(ctx, a.s, HookChannelWillBeRestored, registered(a.s, &a.s.onChannelWillBeRestored), channelHookReqFromProto(req))
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return &pb.ChannelHookResponse{}, nil
	}
	return &pb.ChannelHookResponse{RejectReason: resp.RejectReason}, nil
}

func (a *grpcHooksAdapter) FileWillBeUploaded(stream pb.PluginHooksService_FileWillBeUploadedServer) error {
	fn := registered(a.s, &a.s.onFileWillBeUploaded)
	if fn == nil {
		return status.Errorf(codes.Unimplemented, "method FileWillBeUploaded not implemented")
	}
	var fileID, channelID string
	var buf []byte
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if fileID == "" {
			fileID = chunk.GetFileId()
		}
		if channelID == "" {
			channelID = chunk.GetChannelId()
		}
		buf = append(buf, chunk.GetData()...)
		if chunk.GetEof() {
			break
		}
	}
	resp, err := fn(stream.Context(), &FileUploadRequest{
		FileID:    fileID,
		ChannelID: channelID,
		Data:      buf,
	})
	if err != nil {
		return hookErrorToStatus(err)
	}
	if resp != nil && resp.RejectReason != "" {
		return stream.Send(&pb.FileUploadChunk{
			FileId:       fileID,
			ChannelId:    channelID,
			RejectReason: resp.RejectReason,
			Eof:          true,
		})
	}
	if resp == nil || len(resp.Data) == 0 {
		return stream.Send(&pb.FileUploadChunk{FileId: fileID, ChannelId: channelID, Eof: true})
	}
	const chunkSize = 64 * 1024
	for off := 0; off < len(resp.Data); off += chunkSize {
		end := min(off+chunkSize, len(resp.Data))
		if err := stream.Send(&pb.FileUploadChunk{
			FileId:    fileID,
			ChannelId: channelID,
			Data:      resp.Data[off:end],
			Eof:       end == len(resp.Data),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *grpcHooksAdapter) PropertyValuesHaveBeenUpdated(ctx context.Context, req *pb.PropertyValuesUpdatedRequest) (*pb.EmptyResponse, error) {
	sdkReq := &PropertyValuesUpdatedRequest{
		TargetType: req.GetTargetType(),
		TargetID:   req.GetTargetId(),
		GroupID:    req.GetGroupId(),
		FieldIDs:   req.GetFieldIds(),
		ValuesJSON: req.GetValuesJson(),
	}
	if err := notifyHook(ctx, a.s, HookPropertyValuesHaveBeenUpdated, registered(a.s, &a.s.onPropertyValuesHaveBeenUpdated), sdkReq); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (a *grpcHooksAdapter) GenerateSupportData(ctx context.Context, _ *pb.EmptyRequest) (*pb.SupportDataResponse, error) {
	var resp *SupportDataResponse
	var err error
	if fn := registered(a.s, &a.s.onGenerateSupportData); fn != nil {
		resp, err = fn(ctx)
		if err != nil {
			return nil, hookErrorToStatus(err)
		}
	} else {
		resp, err = callRawFallbackTyped[struct{}, SupportDataResponse](ctx, a.s.rawFallback(HookGenerateSupportData), HookGenerateSupportData, &struct{}{})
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

// dispatchTypedRaw serves a JSON InvokeRawHook call with the typed hook registered for method.
// handled is false when there is none.
func (s *Server) dispatchTypedRaw(ctx context.Context, method string, payload []byte) (out []byte, handled bool, err error) {
	s.hooksMu.RLock()
	defer s.hooksMu.RUnlock()

	switch method {
	case HookMessageWillBePosted:
		return rawInvoke(ctx, s, payload, s.onMessageWillBePosted, marshalRawHookResp)
	case HookMessageWillBeUpdated:
		return rawInvoke(ctx, s, payload, s.onMessageWillBeUpdated, marshalRawHookResp)
	case HookMessageHasBeenPosted:
		return rawNotify(ctx, s, payload, s.onMessageHasBeenPosted)
	case HookMessageHasBeenUpdated:
		return rawNotify(ctx, s, payload, s.onMessageHasBeenUpdated)
	case HookValidateMessage:
		return rawInvoke(ctx, s, payload, s.onValidateMessage, marshalNullable)
	case HookExecuteCommand:
		return rawInvoke(ctx, s, payload, s.onExecuteCommand, marshalNullable)
	case HookEntityLookup:
		return rawInvoke(ctx, s, payload, s.onEntityLookup, marshalNullable)
	case HookDeliverEvent:
		return rawInvoke(ctx, s, payload, s.onDeliverEvent, marshalNullable)
	case HookReceiveReplicaEvent:
		return rawNotify(ctx, s, payload, s.onReceiveReplicaEvent)
	case HookChannelWillBeArchived:
		return rawInvoke(ctx, s, payload, s.onChannelWillBeArchived, marshalNullable)
	case HookChannelWillBeRestored:
		return rawInvoke(ctx, s, payload, s.onChannelWillBeRestored, marshalNullable)
	case HookPropertyValuesHaveBeenUpdated:
		return rawNotify(ctx, s, payload, s.onPropertyValuesHaveBeenUpdated)
	case HookGenerateSupportData:
		fn := s.onGenerateSupportData
		if fn == nil {
			return nil, false, nil
		}
		resp, err := callUnlocked(s, func() (*SupportDataResponse, error) { return fn(ctx) })
		if err != nil {
			return nil, true, err
		}
		out, err = marshalNullable(resp)
		return out, true, err
	case HookOnInstall:
		return rawNotify(ctx, s, payload, s.onInstall)
	case HookOnConfigurationChange:
		return rawSignal(ctx, s, s.onConfigChange)
	case HookOnDeactivate:
		return rawSignal(ctx, s, s.onDeactivate)
	default:
		return nil, false, nil
	}
}

// callUnlocked releases the read lock held by dispatchTypedRaw while the hook runs, and takes
// it again even if the hook panics.
func callUnlocked[T any](s *Server, call func() (T, error)) (T, error) {
	s.hooksMu.RUnlock()
	defer s.hooksMu.RLock()
	return call()
}

func decodeRawHook[Req any](payload []byte) (*Req, error) {
	req := new(Req)
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, req); err != nil {
			return nil, &badRequestError{err: err}
		}
	}
	return req, nil
}

func rawInvoke[Req any, Resp any](ctx context.Context, s *Server, payload []byte, fn func(context.Context, *Req) (*Resp, error), marshal func(*Resp) ([]byte, error)) ([]byte, bool, error) {
	if fn == nil {
		return nil, false, nil
	}
	req, err := decodeRawHook[Req](payload)
	if err != nil {
		return nil, true, err
	}
	resp, err := callUnlocked(s, func() (*Resp, error) { return fn(ctx, req) })
	if err != nil {
		return nil, true, err
	}
	out, err := marshal(resp)
	return out, true, err
}

func rawNotify[Req any](ctx context.Context, s *Server, payload []byte, fn func(context.Context, *Req) error) ([]byte, bool, error) {
	if fn == nil {
		return nil, false, nil
	}
	req, err := decodeRawHook[Req](payload)
	if err != nil {
		return nil, true, err
	}
	return rawSignal(ctx, s, func(ctx context.Context) error { return fn(ctx, req) })
}

// rawSignal runs a hook that takes no payload and replies with an empty JSON object.
func rawSignal(ctx context.Context, s *Server, fn func(context.Context) error) ([]byte, bool, error) {
	if fn == nil {
		return nil, false, nil
	}
	if _, err := callUnlocked(s, func() (struct{}, error) { return struct{}{}, fn(ctx) }); err != nil {
		return nil, true, err
	}
	return []byte("{}"), true, nil
}

// marshalRawHookResp encodes a nil message hook response as an empty object.
func marshalRawHookResp[T any](resp *T) ([]byte, error) {
	if resp == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(resp)
}

// marshalNullable encodes a nil response as JSON null.
func marshalNullable[T any](resp *T) ([]byte, error) {
	return json.Marshal(resp)
}

func (a *grpcHooksAdapter) ServeHTTP(stream pb.PluginHooksService_ServeHTTPServer) error {
	httpH := registered(a.s, &a.s.httpHandler)
	if httpH == nil {
		return status.Error(codes.Unimplemented, "ServeHTTP not implemented")
	}
	return ServeHTTPStream(stream, httpH)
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
		TriggerId:  req.TriggerID,
		SessionId:  req.SessionID,
		RequestId:  req.RequestID,
		SourceIp:   req.SourceIP,
		UserAgent:  req.UserAgent,
	}
}

func executeCommandReqFromProto(req *pb.ExecuteCommandRequest) *ExecuteCommandRequest {
	return &ExecuteCommandRequest{
		TeamID:     req.GetTeamId(),
		ChannelID:  req.GetChannelId(),
		UserID:     req.GetUserId(),
		Command:    req.GetCommand(),
		ActorToken: req.GetActorToken().GetToken(),
		RootID:     req.GetRootId(),
		ParentID:   req.GetParentId(),
		SiteURL:    req.GetSiteUrl(),
		TriggerID:  req.GetTriggerId(),
		SessionID:  req.GetSessionId(),
		RequestID:  req.GetRequestId(),
		SourceIP:   req.GetSourceIp(),
		UserAgent:  req.GetUserAgent(),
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
	return &ChannelHookRequest{
		ChannelID:  req.GetChannelId(),
		TeamID:     req.GetTeamId(),
		UserID:     req.GetUserId(),
		ActorToken: req.GetActorToken().GetToken(),
	}
}
