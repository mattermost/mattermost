// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

// SessionTokenChecker reports whether an incoming Authorization header value
// represents a Mattermost session token (matching app/plugin_requests.go:263).
// When true, the proxy strips Authorization; when false (e.g., an external OAuth
// or webhook Bearer token), the proxy preserves Authorization verbatim.
type SessionTokenChecker func(authHeader string) bool

// SanitizePluginRequestHeaders strips Mattermost session cookies (MMAUTHTOKEN,
// MMUSERID, MMCSRF), strips Authorization ONLY when isSessionToken(auth) is true,
// and injects the trusted Mattermost-User-Id header when userID != "".
func SanitizePluginRequestHeaders(h http.Header, userID string, isSessionToken SessionTokenChecker) {
	// Strip Mattermost session cookies while preserving unrelated cookies.
	if cookies := h.Values("Cookie"); len(cookies) > 0 {
		var kept []string
		for _, raw := range cookies {
			for _, part := range strings.Split(raw, ";") {
				trimmed := strings.TrimSpace(part)
				if trimmed == "" {
					continue
				}
				name, _, _ := strings.Cut(trimmed, "=")
				switch strings.ToUpper(strings.TrimSpace(name)) {
				case "MMAUTHTOKEN", "MMUSERID", "MMCSRF":
					continue
				default:
					kept = append(kept, trimmed)
				}
			}
		}
		h.Del("Cookie")
		if len(kept) > 0 {
			h.Set("Cookie", strings.Join(kept, "; "))
		}
	}

	// Preserve non-session Authorization headers (e.g. Bearer webhook/OAuth tokens);
	// strip Authorization only if it resolves to a valid Mattermost session token.
	if auth := h.Get("Authorization"); auth != "" && isSessionToken != nil && isSessionToken(auth) {
		h.Del("Authorization")
	}

	// Prevent client spoofing of Mattermost-User-Id.
	h.Del("Mattermost-User-Id")
	if userID != "" {
		h.Set("Mattermost-User-Id", userID)
	}
}

// NewPluginReverseProxy builds a single-port :8443 mTLS ReverseProxy targeting a
// Mode 2 plugin's EndpointResolver. It supports HTTP/2 (HTTP + SSE via FlushInterval=-1)
// and HTTP/1.1 WebSocket upgrades, while enforcing the header sanitization rule.
func NewPluginReverseProxy(
	serverSAN string,
	reloader *mtls.CertReloader,
	resolver *EndpointResolver,
	isSessionToken SessionTokenChecker,
	extractUserID func(r *http.Request) string,
) http.Handler {
	h2Transport := &http.Transport{
		TLSClientConfig:     reloader.ClientTLSConfig(serverSAN),
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
	}
	// WebSocket upgrades require HTTP/1.1 over TLS.
	wsTransport := &http.Transport{
		TLSClientConfig:   reloader.ClientTLSConfig(serverSAN, "http/1.1"),
		ForceAttemptHTTP2: false,
	}

	makeProxy := func(target string, tr http.RoundTripper, userID string) *httputil.ReverseProxy {
		targetURL := &url.URL{Scheme: "https", Host: target}
		p := httputil.NewSingleHostReverseProxy(targetURL)
		p.Transport = tr
		p.FlushInterval = -1 // Immediate flush for SSE streaming.
		origDirector := p.Director
		p.Director = func(req *http.Request) {
			origDirector(req)
			SanitizePluginRequestHeaders(req.Header, userID, isSessionToken)
		}
		return p
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eps, err := resolver.NextEndpoints()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		userID := ""
		if extractUserID != nil {
			userID = extractUserID(r)
		}
		tr := h2Transport
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			tr = wsTransport
		}
		proxy := makeProxy(eps[0], tr, userID)
		proxy.ServeHTTP(w, r)
	})
}
