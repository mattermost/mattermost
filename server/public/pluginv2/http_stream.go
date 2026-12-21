// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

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

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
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
	addProtoHeaders(h, "", m)
	return h
}

// addProtoHeaders adds every value in m to dst, prefixing each key with prefix.
func addProtoHeaders(dst http.Header, prefix string, m map[string]*pb.HeaderValues) {
	for k, hv := range m {
		for _, v := range hv.GetValues() {
			dst.Add(prefix+k, v)
		}
	}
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
	req.Header = FromProtoHeaders(head.GetHeaders())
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

// streamBodyReader pulls Data frames only as the handler reads. With no background goroutine, no
// Recv can outlive the handler and gRPC flow control pushes back on the sender.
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
		r.buf = frame.GetData()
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
		if !strings.HasPrefix(k, http.TrailerPrefix) {
			headHeaders[k] = vals
		}
	}
	w.sendErr = w.stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_ResponseHead{
			ResponseHead: &pb.HTTPResponseHead{
				StatusCode: int32(statusCode),
				Headers:    ToProtoHeaders(headHeaders),
			},
		},
	})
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
	w.sendErr = w.stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_Flush{Flush: true},
	})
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

// startHTTPRequest sends head, then streams body in the background. done is closed once the body
// sender has exited. On failure the stream is canceled.
func startHTTPRequest(cancel context.CancelFunc, stream HTTPClientStream, head *pb.HTTPRequestHead, body io.ReadCloser) (<-chan struct{}, error) {
	if err := stream.Send(&pb.HTTPStreamFrame{
		Frame: &pb.HTTPStreamFrame_RequestHead{RequestHead: head},
	}); err != nil {
		cancel()
		return nil, mapGRPCError(err)
	}

	done := make(chan struct{})
	if body == nil || body == http.NoBody {
		if err := stream.CloseSend(); err != nil {
			cancel()
			return nil, mapGRPCError(err)
		}
		close(done)
	} else {
		go sendRequestBody(stream, body, done)
	}
	return done, nil
}

// sendRequestBody gives up silently on failure; the caller sees the outcome through Recv.
func sendRequestBody(stream HTTPClientStream, body io.Reader, done chan<- struct{}) {
	defer close(done)
	buf := make([]byte, httpStreamChunkSize)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			if err := stream.Send(&pb.HTTPStreamFrame{
				Frame: &pb.HTTPStreamFrame_Data{Data: chunk},
			}); err != nil {
				return
			}
		}
		if readErr != nil {
			_ = stream.CloseSend()
			return
		}
	}
}

// ProxyHTTPViaStream proxies an *http.Request to a gRPC ServeHTTP bidi stream and writes
// streamed response headers, chunks, flushes, and trailers directly to w without buffering.
func ProxyHTTPViaStream(cancel context.CancelFunc, stream HTTPClientStream, head *pb.HTTPRequestHead, body io.ReadCloser, w http.ResponseWriter) error {
	if cancel == nil {
		cancel = func() {}
	}
	sendDone, err := startHTTPRequest(cancel, stream, head, body)
	if err != nil {
		return err
	}

	flusher, canFlush := w.(http.Flusher)
	wroteHeader := false
	writeHeader := func(code int) {
		if !wroteHeader {
			w.WriteHeader(code)
			wroteHeader = true
		}
	}

	for {
		frame, err := stream.Recv()
		if err != nil {
			cancel()
			<-sendDone
			if errors.Is(err, io.EOF) {
				writeHeader(http.StatusOK)
				return nil
			}
			return mapGRPCError(err)
		}

		switch f := frame.GetFrame().(type) {
		case *pb.HTTPStreamFrame_ResponseHead:
			if !wroteHeader && f.ResponseHead != nil {
				addProtoHeaders(w.Header(), "", f.ResponseHead.GetHeaders())
				code := int(f.ResponseHead.GetStatusCode())
				if code == 0 {
					code = http.StatusOK
				}
				writeHeader(code)
			}
		case *pb.HTTPStreamFrame_Data:
			writeHeader(http.StatusOK)
			if len(f.Data) > 0 {
				if _, wErr := w.Write(f.Data); wErr != nil {
					cancel()
					<-sendDone
					return wErr
				}
				if canFlush {
					flusher.Flush()
				}
			}
		case *pb.HTTPStreamFrame_Flush:
			writeHeader(http.StatusOK)
			if canFlush {
				flusher.Flush()
			}
		case *pb.HTTPStreamFrame_Trailers:
			addProtoHeaders(w.Header(), http.TrailerPrefix, f.Trailers.GetHeaders())
		}
	}
}

type clientStreamResponseBody struct {
	cancel   context.CancelFunc
	stream   HTTPClientStream
	sendDone <-chan struct{}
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
			addProtoHeaders(b.trailers, "", f.Trailers.GetHeaders())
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
	b.cancel()
	<-b.sendDone
	return nil
}

// DoHTTPViaStream executes an *http.Request over a gRPC ServeHTTP/RelayPluginHTTP bidi stream
// and returns a streaming *http.Response (callers must close resp.Body).
func DoHTTPViaStream(cancel context.CancelFunc, stream HTTPClientStream, req *http.Request, targetPluginID string) (*http.Response, error) {
	if cancel == nil {
		cancel = func() {}
	}
	sendDone, err := startHTTPRequest(cancel, stream, RequestHeadFromHTTP(req, targetPluginID), req.Body)
	if err != nil {
		return nil, err
	}

	statusCode := http.StatusOK
	headers := make(http.Header)
	body := &clientStreamResponseBody{
		cancel:   cancel,
		stream:   stream,
		sendDone: sendDone,
		trailers: make(http.Header),
	}

head:
	for {
		frame, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				body.eof = true
				break
			}
			cancel()
			<-sendDone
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
			break head
		case *pb.HTTPStreamFrame_Data:
			body.buf = f.Data
			break head
		}
	}

	return &http.Response{
		Status:        fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		StatusCode:    statusCode,
		Proto:         "HTTP/2.0",
		ProtoMajor:    2,
		ProtoMinor:    0,
		Header:        headers,
		Trailer:       body.trailers,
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
