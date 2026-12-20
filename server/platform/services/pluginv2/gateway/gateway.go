// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	LegacyAPIPath        = "/_mm/gateway.v1/legacy-api"
	PluginHTTPRelayPath  = "/_mm/gateway.v1/plugin-http/"
	V2RPCPathPrefix      = "/_mm/gateway.v2/rpc/"
	ActorTokenHeader     = "X-MM-Actor-Token"
	DefaultMaxConcurrent = 64
)

// LegacyAPICall is the gob-encoded Mode 2 legacy-full API call payload sent to :8444.
type LegacyAPICall struct {
	Method  string
	Payload []byte
}

// LegacyAPIResponse is the gob-encoded Mode 2 legacy-full API response from :8444.
type LegacyAPIResponse struct {
	Payload []byte
	Error   string
}

// LegacyAPIHandler dispatches a verified Mode 2 plugin's legacy-full API call inside Core.
type LegacyAPIHandler func(ctx context.Context, pluginID, method string, payload []byte) ([]byte, error)

// PluginHTTPRelayHandler relays an inter-plugin HTTP request from callerPluginID to targetPluginID.
type PluginHTTPRelayHandler func(ctx context.Context, callerPluginID, targetPluginID string, r *http.Request) (*http.Response, error)

// V2RPCHandler dispatches a verified Plugin v2 CoreGatewayService JSON RPC call inside Core.
type V2RPCHandler func(ctx context.Context, pluginID, rpcName, actorToken string, payload []byte) ([]byte, error)

// Server implements the :8444 mTLS Connect/HTTP2 Gateway.
// Every request is authenticated via mTLS client certificate DNS SAN -> exact
// PluginRegistry.LookupBySAN(san), gated by the ConsentStore / ScopedGateway, and bounded
// by per-plugin concurrency guardrails.
type Server struct {
	reg             registry.PluginRegistry
	consent         ConsentStore
	scopedGateway   *contract.ScopedGateway
	legacyHandler   LegacyAPIHandler
	v2Handler       V2RPCHandler
	relayHandler    PluginHTTPRelayHandler
	maxConcurrent   int
	operatorStore   OperatorBundleStore
	operatorSANs    map[string]struct{}
	loaderSANs      map[string]struct{}
	longPollTimeout time.Duration

	semMu sync.Mutex
	sems  map[string]chan struct{}
}

type ServerConfig struct {
	Registry            registry.PluginRegistry
	Consent             ConsentStore
	ScopedGateway       *contract.ScopedGateway
	LegacyHandler       LegacyAPIHandler
	V2Handler           V2RPCHandler
	RelayHandler        PluginHTTPRelayHandler
	MaxConcurrent       int
	OperatorStore       OperatorBundleStore
	OperatorAllowedSANs []string
	LoaderAllowedSANs   []string
	LongPollTimeout     time.Duration
}

func NewServer(cfg ServerConfig) *Server {
	maxC := cfg.MaxConcurrent
	if maxC <= 0 {
		maxC = DefaultMaxConcurrent
	}
	lpTimeout := cfg.LongPollTimeout
	if lpTimeout <= 0 {
		lpTimeout = DefaultLongPollTimeout
	}
	opSANs := make(map[string]struct{}, len(cfg.OperatorAllowedSANs))
	for _, san := range cfg.OperatorAllowedSANs {
		if san != "" {
			opSANs[san] = struct{}{}
		}
	}
	ldSANs := make(map[string]struct{}, len(cfg.LoaderAllowedSANs))
	for _, san := range cfg.LoaderAllowedSANs {
		if san != "" {
			ldSANs[san] = struct{}{}
		}
	}
	return &Server{
		reg:             cfg.Registry,
		consent:         cfg.Consent,
		scopedGateway:   cfg.ScopedGateway,
		legacyHandler:   cfg.LegacyHandler,
		v2Handler:       cfg.V2Handler,
		relayHandler:    cfg.RelayHandler,
		maxConcurrent:   maxC,
		operatorStore:   cfg.OperatorStore,
		operatorSANs:    opSANs,
		loaderSANs:      ldSANs,
		longPollTimeout: lpTimeout,
		sems:            make(map[string]chan struct{}),
	}
}

func (s *Server) acquireSlot(pluginID string) (func(), bool) {
	s.semMu.Lock()
	sem, ok := s.sems[pluginID]
	if !ok {
		sem = make(chan struct{}, s.maxConcurrent)
		s.sems[pluginID] = sem
	}
	s.semMu.Unlock()

	select {
	case sem <- struct{}{}:
		return func() { <-sem }, true
	default:
		return nil, false
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	san, err := mtls.ExtractClientSAN(r.TLS)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	switch {
	case r.URL.Path == OperatorDesiredPluginsPath:
		s.handleOperatorDesiredPlugins(w, r, san)
		return
	case strings.HasPrefix(r.URL.Path, OperatorBundlesPathPrefix):
		s.handleOperatorBundleDownload(w, r, san)
		return
	}

	if s.reg == nil {
		http.Error(w, "plugin registry not configured", http.StatusForbidden)
		return
	}
	entry, ok := s.reg.LookupBySAN(san)
	if !ok || entry.Placement != registry.PlacementRemote {
		http.Error(w, "plugin not registered or not remote for SAN", http.StatusForbidden)
		return
	}
	if s.consent != nil {
		if err := s.consent.Check(entry.PluginID, entry.LegacySharedDBOptIn); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
	}

	release, acquired := s.acquireSlot(entry.PluginID)
	if !acquired {
		http.Error(w, "per-plugin concurrency limit exceeded", http.StatusTooManyRequests)
		return
	}
	defer release()

	switch {
	case r.URL.Path == LegacyAPIPath:
		s.handleLegacyAPI(w, r, entry.PluginID)
	case strings.HasPrefix(r.URL.Path, V2RPCPathPrefix):
		rpcName := strings.TrimPrefix(r.URL.Path, V2RPCPathPrefix)
		s.handleV2RPC(w, r, entry.PluginID, rpcName)
	case strings.HasPrefix(r.URL.Path, PluginHTTPRelayPath):
		targetID := strings.TrimPrefix(r.URL.Path, PluginHTTPRelayPath)
		targetID, _, _ = strings.Cut(targetID, "/")
		s.handlePluginHTTPRelay(w, r, entry.PluginID, targetID)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleLegacyAPI(w http.ResponseWriter, r *http.Request, pluginID string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.legacyHandler == nil {
		http.Error(w, "legacy API handler not configured", http.StatusNotImplemented)
		return
	}
	var call LegacyAPICall
	if err := gob.NewDecoder(r.Body).Decode(&call); err != nil {
		http.Error(w, fmt.Sprintf("decode legacy call: %v", err), http.StatusBadRequest)
		return
	}
	out, err := s.legacyHandler(r.Context(), pluginID, call.Method, call.Payload)
	resp := LegacyAPIResponse{Payload: out}
	if err != nil {
		resp.Error = err.Error()
	}
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(&resp)
	w.Header().Set("Content-Type", "application/x-mm-gateway-v1")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) handlePluginHTTPRelay(w http.ResponseWriter, r *http.Request, callerPluginID, targetPluginID string) {
	if targetPluginID == "" {
		http.Error(w, "target plugin id is required", http.StatusBadRequest)
		return
	}
	if s.relayHandler == nil {
		http.Error(w, "plugin HTTP relay not configured", http.StatusNotImplemented)
		return
	}
	// Stamp verified caller plugin ID; never trust client-supplied header.
	r.Header.Set("Mattermost-Plugin-ID", callerPluginID)

	resp, err := s.relayHandler(r.Context(), callerPluginID, targetPluginID, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// Client calls the Core :8444 mTLS Gateway from a Mode 2 plugin-runner.
type Client struct {
	endpoint   string
	httpClient *http.Client
}

func NewClient(endpoint, coreServerSAN string, reloader *mtls.CertReloader) *Client {
	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"),
		httpClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig:     reloader.ClientTLSConfig(coreServerSAN),
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     90 * time.Second,
			},
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) CallLegacyAPI(ctx context.Context, method string, payload []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&LegacyAPICall{Method: method, Payload: payload}); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+LegacyAPIPath, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-mm-gateway-v1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("gateway status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var gwResp LegacyAPIResponse
	if err := gob.NewDecoder(resp.Body).Decode(&gwResp); err != nil {
		return nil, err
	}
	if gwResp.Error != "" {
		return nil, errors.New(gwResp.Error)
	}
	return gwResp.Payload, nil
}

// RelayPluginHTTP forwards an inter-plugin PluginHTTP request over mTLS to Core's
// :8444 PluginHTTPRelay endpoint, preserving method, path, query, headers, and body.
func (c *Client) RelayPluginHTTP(ctx context.Context, req *http.Request) (*http.Response, error) {
	relPath := strings.TrimPrefix(req.URL.Path, "/")
	targetURL := c.endpoint + PluginHTTPRelayPath + relPath
	if req.URL.RawQuery != "" {
		targetURL += "?" + req.URL.RawQuery
	}
	outReq, err := http.NewRequestWithContext(ctx, req.Method, targetURL, req.Body)
	if err != nil {
		return nil, err
	}
	for k, vals := range req.Header {
		for _, v := range vals {
			outReq.Header.Add(k, v)
		}
	}
	return c.httpClient.Do(outReq)
}
