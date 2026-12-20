// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

const (
	// BridgeSchemaVersion is the strict wire schema version for Bridge v1 gob payloads.
	BridgeSchemaVersion uint32 = 1

	// BridgeRPCPath is the single-port :8443 HTTP/2 path for BridgeService calls.
	BridgeRPCPath = "/_mm/bridge.v1/call"

	// MethodDeactivateCluster invokes plugin OnDeactivate on uninstall / cluster disable.
	// Pod SIGTERM drains in-flight calls and exits WITHOUT calling OnDeactivate.
	MethodDeactivateCluster = "DeactivateCluster"
)

var (
	ErrSchemaMismatch = errors.New("pluginv2/bridge: schema version mismatch")
	ErrMethodExcluded = errors.New("pluginv2/bridge: hook method excluded from Mode 2 remote bridge")
)

// IsExcludedMethod reports whether a hook method is explicitly excluded from Mode 2
// remote Bridge execution (FileWillBeUploaded and OnSharedChannels* stay Mode 1 / excluded).
func IsExcludedMethod(methodID string) bool {
	if methodID == "FileWillBeUploaded" {
		return true
	}
	return strings.HasPrefix(methodID, "OnSharedChannels")
}

// BridgeCallRequest is the Mode 2 Bridge v1 wire envelope.
type BridgeCallRequest struct {
	MethodID      string
	PluginID      string
	SchemaVersion uint32
	TraceCarrier  map[string]string
	DeadlineMs    int64
	GobPayload    []byte
}

// BridgeCallResponse is the Mode 2 Bridge v1 wire response.
type BridgeCallResponse struct {
	GobPayload     []byte
	Error          string
	SchemaMismatch bool
}

// BridgeHandler handles an inbound Bridge v1 RPC on the plugin-runner side.
type BridgeHandler func(ctx context.Context, methodID string, payload []byte) ([]byte, error)

// NewBridgeHTTPHandler returns an http.Handler for BridgeRPCPath enforcing strict
// BridgeSchemaVersion matching, excluded-method rejection, traceparent extraction,
// and best-effort deadline propagation.
func NewBridgeHTTPHandler(schemaVersion uint32, handler BridgeHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req BridgeCallRequest
		if err := gob.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf("decode bridge request: %v", err), http.StatusBadRequest)
			return
		}
		if IsExcludedMethod(req.MethodID) {
			writeBridgeResponse(w, http.StatusForbidden, BridgeCallResponse{
				Error: fmt.Sprintf("%s: %s", ErrMethodExcluded.Error(), req.MethodID),
			})
			return
		}
		if req.SchemaVersion != schemaVersion {
			writeBridgeResponse(w, http.StatusConflict, BridgeCallResponse{
				Error:          fmt.Sprintf("%s: client=%d server=%d", ErrSchemaMismatch.Error(), req.SchemaVersion, schemaVersion),
				SchemaMismatch: true,
			})
			return
		}

		ctx := r.Context()
		if len(req.TraceCarrier) > 0 {
			ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(req.TraceCarrier))
		}
		if req.DeadlineMs > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(req.DeadlineMs)*time.Millisecond)
			defer cancel()
		}

		respPayload, err := handler(ctx, req.MethodID, req.GobPayload)
		resp := BridgeCallResponse{GobPayload: respPayload}
		if err != nil {
			resp.Error = err.Error()
		}
		writeBridgeResponse(w, http.StatusOK, resp)
	})
}

func writeBridgeResponse(w http.ResponseWriter, status int, resp BridgeCallResponse) {
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(&resp)
	w.Header().Set("Content-Type", "application/x-mm-bridge-v1")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

// BridgeClient invokes Mode 2 Bridge v1 RPCs over :8443 mTLS HTTP/2 using EndpointResolver
// with automatic failover across healthy replicas on transport errors.
type BridgeClient struct {
	pluginID      string
	schemaVersion uint32
	resolver      *EndpointResolver
	httpClient    *http.Client
}

func NewBridgeClient(pluginID, serverSAN string, reloader *mtls.CertReloader, resolver *EndpointResolver) *BridgeClient {
	tr := &http.Transport{
		TLSClientConfig:     reloader.ClientTLSConfig(serverSAN),
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
	}
	return &BridgeClient{
		pluginID:      pluginID,
		schemaVersion: BridgeSchemaVersion,
		resolver:      resolver,
		httpClient:    &http.Client{Transport: tr},
	}
}

// SetSchemaVersion overrides the client's wire schema version (for skew tests).
func (c *BridgeClient) SetSchemaVersion(v uint32) {
	c.schemaVersion = v
}

// Call executes a Bridge v1 RPC with W3C traceparent injection, deadline propagation,
// and automatic failover across ready replicas if a pod is terminating or unreachable.
func (c *BridgeClient) Call(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
	if IsExcludedMethod(methodID) {
		return nil, fmt.Errorf("%w: %s", ErrMethodExcluded, methodID)
	}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	var deadlineMs int64
	if dl, ok := ctx.Deadline(); ok {
		rem := time.Until(dl).Milliseconds()
		if rem <= 0 {
			return nil, context.DeadlineExceeded
		}
		deadlineMs = rem
	}

	reqBody := BridgeCallRequest{
		MethodID:      methodID,
		PluginID:      c.pluginID,
		SchemaVersion: c.schemaVersion,
		TraceCarrier:  carrier,
		DeadlineMs:    deadlineMs,
		GobPayload:    payload,
	}
	var encoded bytes.Buffer
	if err := gob.NewEncoder(&encoded).Encode(&reqBody); err != nil {
		return nil, fmt.Errorf("encode bridge request: %w", err)
	}
	rawBytes := encoded.Bytes()

	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		endpoints, err := c.resolver.NextEndpoints()
		if err != nil {
			return nil, err
		}
		var hadTransportErr bool
		for _, ep := range endpoints {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			respPayload, retryable, callErr := c.callOne(ctx, ep, rawBytes)
			if callErr == nil {
				return respPayload, nil
			}
			lastErr = callErr
			if !retryable {
				return nil, callErr
			}
			hadTransportErr = true
		}
		if !hadTransportErr {
			break
		}
		// Trigger immediate DNS re-resolution on UNAVAILABLE / transport error before second pass.
		_ = c.resolver.ResolveNowSync(ctx)
	}
	return nil, lastErr
}

func (c *BridgeClient) callOne(ctx context.Context, endpoint string, rawBytes []byte) ([]byte, bool, error) {
	url := "https://" + endpoint + BridgeRPCPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(rawBytes))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/x-mm-bridge-v1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		c.resolver.ResolveNow()
		return nil, true, err
	}
	defer resp.Body.Close()

	// 503 Service Unavailable (e.g. draining pod) is retryable on another replica.
	if resp.StatusCode == http.StatusServiceUnavailable {
		_, _ = io.Copy(io.Discard, resp.Body)
		c.resolver.ResolveNow()
		return nil, true, fmt.Errorf("endpoint %s unavailable (503)", endpoint)
	}

	var bridgeResp BridgeCallResponse
	if decErr := gob.NewDecoder(resp.Body).Decode(&bridgeResp); decErr != nil {
		if errors.Is(decErr, io.EOF) || errors.Is(decErr, io.ErrUnexpectedEOF) {
			c.resolver.ResolveNow()
			return nil, true, fmt.Errorf("bridge stream closed prematurely: %w", decErr)
		}
		return nil, false, fmt.Errorf("decode bridge response (status %d): %w", resp.StatusCode, decErr)
	}
	if bridgeResp.SchemaMismatch || resp.StatusCode == http.StatusConflict {
		return nil, false, fmt.Errorf("%w: %s", ErrSchemaMismatch, bridgeResp.Error)
	}
	if bridgeResp.Error != "" {
		return nil, false, errors.New(bridgeResp.Error)
	}
	return bridgeResp.GobPayload, false, nil
}
