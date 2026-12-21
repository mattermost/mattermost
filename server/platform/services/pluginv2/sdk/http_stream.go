// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
)

const httpStreamChunkSize = 64 * 1024

// HTTPBidiStream matches the Send/Recv/Context methods of PluginHooksService_ServeHTTPServer,
// BridgeService_ServeHTTPServer, and LegacyBridgeGatewayService_RelayPluginHTTPServer.
type HTTPBidiStream interface {
	Context() context.Context
	Send(*pb.HTTPStreamFrame) error
	Recv() (*pb.HTTPStreamFrame, error)
}

// HTTPClientStream matches the client-side bidi stream for ServeHTTP / RelayPluginHTTP.
type HTTPClientStream interface {
	HTTPBidiStream
	CloseSend() error
}

// ToProtoHeaders converts http.Header into protobuf map<string, HeaderValues>.
func ToProtoHeaders(h http.Header) map[string]*pb.HeaderValues {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]*pb.HeaderValues, len(h))
	for k, vals := range h {
		cp := make([]string, len(vals))
		copy(cp, vals)
		out[k] = &pb.HeaderValues{Values: cp}
	}
	return out
}

// FromProtoHeaders converts protobuf map<string, HeaderValues> into http.Header.
func FromProtoHeaders(m map[string]*pb.HeaderValues) http.Header {
	h := make(http.Header, len(m))
	for k, hv := range m {
		if hv == nil {
			continue
		}
		for _, v := range hv.GetValues() {
			h.Add(k, v)
		}
	}
	return h
}

// BuildHTTPRequestFromHead constructs an *http.Request from an HTTPRequestHead frame and body reader.
func BuildHTTPRequestFromHead(ctx context.Context, head *pb.HTTPRequestHead, body io.ReadCloser) (*http.Request, error) {
	method := head.GetMethod()
	if method == "" {
		method = http.MethodGet
	}
	path := head.GetPath()
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := &url.URL{
		Path:     path,
		RawQuery: head.GetRawQuery(),
	}
	req, err := http.NewRequestWithContext(ctx, method, u.RequestURI(), body)
	if err != nil {
		return nil, err
	}
	req.URL = u
	for k, hv := range head.GetHeaders() {
		if hv == nil {
			continue
		}
		for _, v := range hv.GetValues() {
			req.Header.Add(k, v)
		}
	}
	if head.GetUserId() != "" {
		req.Header.Set("Mattermost-User-Id", head.GetUserId())
	}
	if head.GetSessionId() != "" {
		req.Header.Set("X-Session-Id", head.GetSessionId())
	}
	if head.GetRequestId() != "" {
		req.Header.Set("X-Request-Id", head.GetRequestId())
	}
	if head.GetRemoteAddr() != "" {
		req.RemoteAddr = head.GetRemoteAddr()
	}
	if head.GetHost() != "" {
		req.Host = head.GetHost()
	}
	return req, nil
}

// streamBodyReader lazily pulls Data frames from a gRPC HTTPStreamFrame stream without
// spawning a background goroutine, eliminating Recv/return races and providing native HTTP/2 backpressure.
type streamBodyReader struct {
	stream HTTPBidiStream
	buf    []byte
	eof    bool
	closed bool
}

func (r *streamBodyReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.EOF
	}
	for len(r.buf) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		frame, err := r.stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				r.eof = true
				return 0, io.EOF
			}
			return 0, err
		}
		switch f := frame.GetFrame().(type) {
		case *pb.HTTPStreamFrame_Data:
			if len(f.Data) > 0 {
				r.buf = f.Data
			}
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

func (r *streamBodyReader) Close() error {
	r.closed = true
	r.buf = nil
	return nil
}

// grpcStreamResponseWriter implements http.ResponseWriter and http.Flusher directly over a gRPC bidi stream.
type grpcStreamResponseWriter struct {
	mu          sync.Mutex
	stream      HTTPBidiStream
	header      http.Header
	wroteHeader bool
	announcedTr []string
	sendErr     error
}

func newGRPCStreamResponseWriter(stream HTTPBidiStream) *grpcStreamResponseWriter {
	return &grpcStreamResponseWriter{
		stream: stream,
		header: make(http.Header),
	}
}

func (w *grpcStreamResponseWriter) Header() http.Header {
	return w.header
}

func (w *grpcStreamResponseWriter) writeHeaderLocked(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if statusCode == 0 {
		statusCode = http.StatusOK
	}
	for _, tr := range w.header.Values("Trailer") {
		for _, part := range strings.Split(tr, ",") {
			if name := http.CanonicalHeaderKey(strings.TrimSpace(part)); name != "" {
				w.announcedTr = append(w.announcedTr, name)
			}
		}
	}
	headHeaders := make(http.Header, len(w.header))
	for k, vals := range w.header {
		if strings.HasPrefix(k, http.TrailerPrefix) {
			continue
		}
		cp := make([]string, len(vals))
		copy(cp, vals)
		headHeaders[k] = cp
	}
	if err := w.stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_ResponseHead{
			ResponseHead: &pb.HTTPResponseHead{
				StatusCode: int32(statusCode),
				Headers:    ToProtoHeaders(headHeaders),
			},
		},
	}); err != nil {
		w.sendErr = err
	}
}

func (w *grpcStreamResponseWriter) WriteHeader(statusCode int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writeHeaderLocked(statusCode)
}

func (w *grpcStreamResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.wroteHeader {
		if w.header.Get("Content-Type") == "" && len(p) > 0 {
			w.header.Set("Content-Type", http.DetectContentType(p))
		}
		w.writeHeaderLocked(http.StatusOK)
	}
	if w.sendErr != nil {
		return 0, w.sendErr
	}

	written := 0
	for len(p) > 0 {
		n := len(p)
		if n > httpStreamChunkSize {
			n = httpStreamChunkSize
		}
		chunk := make([]byte, n)
		copy(chunk, p[:n])
		if err := w.stream.Send(&pb.HTTPStreamFrame{
			Frame: &pb.HTTPStreamFrame_Data{Data: chunk},
		}); err != nil {
			w.sendErr = err
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func (w *grpcStreamResponseWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.wroteHeader {
		w.writeHeaderLocked(http.StatusOK)
	}
	if w.sendErr != nil {
		return
	}
	if err := w.stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_Flush{Flush: true},
	}); err != nil {
		w.sendErr = err
	}
}

func (w *grpcStreamResponseWriter) finish() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.wroteHeader {
		w.writeHeaderLocked(http.StatusOK)
	}
	if w.sendErr != nil {
		return w.sendErr
	}

	trailers := make(http.Header)
	for k, vals := range w.header {
		if strings.HasPrefix(k, http.TrailerPrefix) {
			name := strings.TrimPrefix(k, http.TrailerPrefix)
			trailers[name] = append([]string(nil), vals...)
		}
	}
	for _, name := range w.announcedTr {
		if vals, ok := w.header[name]; ok {
			trailers[name] = append([]string(nil), vals...)
		}
	}
	if len(trailers) > 0 {
		if err := w.stream.Send(&pb.HTTPStreamFrame{
			Frame: &pb.HTTPStreamFrame_Trailers{
				Trailers: &pb.HTTPHeaders{Headers: ToProtoHeaders(trailers)},
			},
		}); err != nil {
			w.sendErr = err
			return err
		}
	}
	return nil
}

// ServeHTTPStream adapts a gRPC HTTPStreamFrame bidi stream into an http.Handler call,
// streaming request bodies lazily and flushing response chunks without buffering.
func ServeHTTPStream(stream HTTPBidiStream, handler http.Handler) error {
	if handler == nil {
		return status.Error(codes.Unimplemented, "ServeHTTP handler not registered")
	}
	first, err := stream.Recv()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return status.Error(codes.InvalidArgument, "empty ServeHTTP stream")
		}
		return err
	}
	head := first.GetRequestHead()
	if head == nil {
		return status.Error(codes.InvalidArgument, "first ServeHTTP frame must be request_head")
	}

	body := &streamBodyReader{stream: stream}
	req, err := BuildHTTPRequestFromHead(stream.Context(), head, body)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "build HTTP request: %v", err)
	}

	rw := newGRPCStreamResponseWriter(stream)
	handler.ServeHTTP(rw, req)
	_ = body.Close()
	return rw.finish()
}

// RequestHeadFromHTTP builds a protobuf HTTPRequestHead from an *http.Request.
func RequestHeadFromHTTP(req *http.Request, targetPluginID string) *pb.HTTPRequestHead {
	path := "/"
	rawQuery := ""
	if req.URL != nil {
		if req.URL.Path != "" {
			path = req.URL.Path
		}
		rawQuery = req.URL.RawQuery
	}
	return &pb.HTTPRequestHead{
		Method:         req.Method,
		Path:           path,
		RawQuery:       rawQuery,
		Headers:        ToProtoHeaders(req.Header),
		Host:           req.Host,
		RemoteAddr:     req.RemoteAddr,
		TargetPluginId: targetPluginID,
	}
}

func sendRequestBodyAsync(stream HTTPClientStream, body io.ReadCloser, doneCh chan<- error) {
	defer close(doneCh)
	if body == nil || body == http.NoBody {
		doneCh <- stream.CloseSend()
		return
	}
	buf := make([]byte, httpStreamChunkSize)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			if err := stream.Send(&pb.HTTPStreamFrame{
				Frame: &pb.HTTPStreamFrame_Data{Data: chunk},
			}); err != nil {
				doneCh <- err
				return
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				doneCh <- stream.CloseSend()
				return
			}
			_ = stream.CloseSend()
			doneCh <- readErr
			return
		}
	}
}

// ProxyHTTPViaStream proxies an *http.Request to a gRPC ServeHTTP bidi stream and writes
// streamed response headers, chunks, flushes, and trailers directly to w without buffering.
func ProxyHTTPViaStream(cancel context.CancelFunc, stream HTTPClientStream, head *pb.HTTPRequestHead, body io.ReadCloser, w http.ResponseWriter) error {
	if err := stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_RequestHead{RequestHead: head},
	}); err != nil {
		if cancel != nil {
			cancel()
		}
		return mapGRPCError(err)
	}

	var sendDone chan error
	if body == nil || body == http.NoBody {
		if err := stream.CloseSend(); err != nil {
			if cancel != nil {
				cancel()
			}
			return mapGRPCError(err)
		}
	} else {
		sendDone = make(chan error, 1)
		go sendRequestBodyAsync(stream, body, sendDone)
	}

	flusher, canFlush := w.(http.Flusher)
	wroteHeader := false

	for {
		frame, err := stream.Recv()
		if err != nil {
			if cancel != nil {
				cancel()
			}
			if sendDone != nil {
				<-sendDone
			}
			if errors.Is(err, io.EOF) {
				if !wroteHeader {
					w.WriteHeader(http.StatusOK)
				}
				return nil
			}
			return mapGRPCError(err)
		}

		switch f := frame.GetFrame().(type) {
		case *pb.HTTPStreamFrame_ResponseHead:
			if !wroteHeader && f.ResponseHead != nil {
				for k, hv := range f.ResponseHead.GetHeaders() {
					if hv == nil {
						continue
					}
					for _, v := range hv.GetValues() {
						w.Header().Add(k, v)
					}
				}
				code := int(f.ResponseHead.GetStatusCode())
				if code == 0 {
					code = http.StatusOK
				}
				w.WriteHeader(code)
				wroteHeader = true
			}
		case *pb.HTTPStreamFrame_Data:
			if !wroteHeader {
				w.WriteHeader(http.StatusOK)
				wroteHeader = true
			}
			if len(f.Data) > 0 {
				if _, wErr := w.Write(f.Data); wErr != nil {
					if cancel != nil {
						cancel()
					}
					if sendDone != nil {
						<-sendDone
					}
					return wErr
				}
				if canFlush {
					flusher.Flush()
				}
			}
		case *pb.HTTPStreamFrame_Flush:
			if !wroteHeader {
				w.WriteHeader(http.StatusOK)
				wroteHeader = true
			}
			if canFlush {
				flusher.Flush()
			}
		case *pb.HTTPStreamFrame_Trailers:
			if f.Trailers != nil {
				for k, hv := range f.Trailers.GetHeaders() {
					if hv == nil {
						continue
					}
					for _, v := range hv.GetValues() {
						w.Header().Add(http.TrailerPrefix+k, v)
					}
				}
			}
		}
	}
}

type clientStreamResponseBody struct {
	cancel   context.CancelFunc
	stream   HTTPClientStream
	sendDone chan error
	buf      []byte
	trailers http.Header
	eof      bool
	closed   bool
}

func (b *clientStreamResponseBody) Read(p []byte) (int, error) {
	if b.closed {
		return 0, io.EOF
	}
	for len(b.buf) == 0 {
		if b.eof {
			return 0, io.EOF
		}
		frame, err := b.stream.Recv()
		if err != nil {
			b.eof = true
			if errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			return 0, mapGRPCError(err)
		}
		switch f := frame.GetFrame().(type) {
		case *pb.HTTPStreamFrame_Data:
			if len(f.Data) > 0 {
				b.buf = f.Data
			}
		case *pb.HTTPStreamFrame_Trailers:
			if f.Trailers != nil && b.trailers != nil {
				for k, hv := range f.Trailers.GetHeaders() {
					if hv == nil {
						continue
					}
					for _, v := range hv.GetValues() {
						b.trailers.Add(k, v)
					}
				}
			}
		}
	}
	n := copy(p, b.buf)
	b.buf = b.buf[n:]
	return n, nil
}

func (b *clientStreamResponseBody) Close() error {
	if b.closed {
		return nil
	}
	b.closed = true
	if b.cancel != nil {
		b.cancel()
	}
	if b.sendDone != nil {
		<-b.sendDone
	}
	return nil
}

// DoHTTPViaStream executes an *http.Request over a gRPC ServeHTTP/RelayPluginHTTP bidi stream
// and returns a streaming *http.Response (callers must close resp.Body).
func DoHTTPViaStream(cancel context.CancelFunc, stream HTTPClientStream, req *http.Request, targetPluginID string) (*http.Response, error) {
	head := RequestHeadFromHTTP(req, targetPluginID)
	if err := stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_RequestHead{RequestHead: head},
	}); err != nil {
		if cancel != nil {
			cancel()
		}
		return nil, mapGRPCError(err)
	}

	var sendDone chan error
	if req.Body == nil || req.Body == http.NoBody {
		if err := stream.CloseSend(); err != nil {
			if cancel != nil {
				cancel()
			}
			return nil, mapGRPCError(err)
		}
	} else {
		sendDone = make(chan error, 1)
		go sendRequestBodyAsync(stream, req.Body, sendDone)
	}

	var (
		statusCode = http.StatusOK
		headers    = make(http.Header)
		trailers   = make(http.Header)
		initialBuf []byte
		eof        bool
	)

	for {
		frame, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				eof = true
				break
			}
			if cancel != nil {
				cancel()
			}
			if sendDone != nil {
				<-sendDone
			}
			return nil, mapGRPCError(err)
		}
		switch f := frame.GetFrame().(type) {
		case *pb.HTTPStreamFrame_ResponseHead:
			if f.ResponseHead != nil {
				if f.ResponseHead.GetStatusCode() != 0 {
					statusCode = int(f.ResponseHead.GetStatusCode())
				}
				headers = FromProtoHeaders(f.ResponseHead.GetHeaders())
			}
			goto gotHead
		case *pb.HTTPStreamFrame_Data:
			initialBuf = append(initialBuf, f.Data...)
			goto gotHead
		}
	}

gotHead:
	body := &clientStreamResponseBody{
		cancel:   cancel,
		stream:   stream,
		sendDone: sendDone,
		buf:      initialBuf,
		trailers: trailers,
		eof:      eof,
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		StatusCode:    statusCode,
		Proto:         "HTTP/2.0",
		ProtoMajor:    2,
		ProtoMinor:    0,
		Header:        headers,
		Trailer:       trailers,
		Body:          body,
		ContentLength: -1,
		Request:       req,
	}, nil
}

// ProxyRequestToProtoHead converts an HTTPProxyRequest convenience struct into an HTTPRequestHead.
func ProxyRequestToProtoHead(req *HTTPProxyRequest) *pb.HTTPRequestHead {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	path := req.Path
	if path == "" {
		path = "/"
	}
	return &pb.HTTPRequestHead{
		Method:     method,
		Path:       path,
		RawQuery:   req.RawQuery,
		Headers:    ToProtoHeaders(http.Header(req.Headers)),
		UserId:     req.UserID,
		SessionId:  req.SessionID,
		RequestId:  req.RequestID,
		RemoteAddr: req.RemoteAddr,
	}
}

// ReadStreamedHTTPResponse reads a full HTTPProxyResponse from a gRPC HTTPClientStream.
func ReadStreamedHTTPResponse(cancel context.CancelFunc, stream HTTPClientStream, req *HTTPProxyRequest) (*HTTPProxyResponse, error) {
	httpReq, err := http.NewRequestWithContext(stream.Context(), req.Method, "http://plugin"+req.Path, bytes.NewReader(req.Body))
	if err != nil {
		if cancel != nil {
			cancel()
		}
		return nil, err
	}
	httpReq.URL.RawQuery = req.RawQuery
	for k, vals := range req.Headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	if req.UserID != "" {
		httpReq.Header.Set("Mattermost-User-Id", req.UserID)
	}
	if req.SessionID != "" {
		httpReq.Header.Set("X-Session-Id", req.SessionID)
	}
	if req.RequestID != "" {
		httpReq.Header.Set("X-Request-Id", req.RequestID)
	}
	httpReq.RemoteAddr = req.RemoteAddr

	resp, err := DoHTTPViaStream(cancel, stream, httpReq, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &HTTPProxyResponse{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       body,
	}, nil
}

func mapGRPCError(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.DeadlineExceeded:
		return fmt.Errorf("%w: %s", context.DeadlineExceeded, st.Message())
	case codes.Canceled:
		return fmt.Errorf("%w: %s", context.Canceled, st.Message())
	default:
		return err
	}
}
