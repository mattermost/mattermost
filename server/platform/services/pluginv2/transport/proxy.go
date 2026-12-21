// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"net"
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

const (
	HeaderMattermostUserID    = "Mattermost-User-Id"
	HeaderMattermostSessionID = "Mattermost-Session-Id"
	HeaderRequestID           = "X-Request-Id"
	HeaderForwardedFor        = "X-Forwarded-For"
	HeaderRealIP              = "X-Real-IP"
)

// AuditContext carries trusted Core request audit metadata forwarded to a plugin
// over the mTLS gRPC ServeHTTP stream.
type AuditContext struct {
	UserID    string
	SessionID string
	RequestID string
	ClientIP  string
}

// AuditContextExtractor derives trusted AuditContext from an incoming Core HTTP request.
type AuditContextExtractor func(r *http.Request) AuditContext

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
	h.Del(HeaderMattermostUserID)
	if userID != "" {
		h.Set(HeaderMattermostUserID, userID)
	}
}

// ApplyAuditContextHeaders injects Core-trusted audit headers (SessionId, RequestId,
// and client IP) onto the proxied request, stripping any client-spoofed values first.
func ApplyAuditContextHeaders(h http.Header, ac AuditContext) {
	h.Del(HeaderMattermostSessionID)
	if ac.SessionID != "" {
		h.Set(HeaderMattermostSessionID, ac.SessionID)
	}

	h.Del(HeaderRequestID)
	if ac.RequestID != "" {
		h.Set(HeaderRequestID, ac.RequestID)
	}

	if ac.ClientIP != "" {
		h.Set(HeaderRealIP, ac.ClientIP)
		if existing := strings.TrimSpace(h.Get(HeaderForwardedFor)); existing != "" {
			if !strings.Contains(existing, ac.ClientIP) {
				h.Set(HeaderForwardedFor, existing+", "+ac.ClientIP)
			}
		} else {
			h.Set(HeaderForwardedFor, ac.ClientIP)
		}
	}
}

func clientIPFromRequest(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get(HeaderForwardedFor)); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get(HeaderRealIP)); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func remoteHostIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return ""
}

// NewPluginReverseProxy builds a single-port :8443 mTLS gRPC streaming HTTP proxy
// targeting a Mode 2 plugin's EndpointResolver. It streams HTTP + SSE chunks immediately
// over BridgeService.ServeHTTP, enforces header sanitization, and forwards audit context
// headers (SessionId, RequestId, and client IP).
func NewPluginReverseProxy(
	serverSAN string,
	reloader *mtls.CertReloader,
	resolver *EndpointResolver,
	isSessionToken SessionTokenChecker,
	extractUserID func(r *http.Request) string,
) http.Handler {
	return NewPluginReverseProxyWithAuditContext(
		serverSAN,
		reloader,
		resolver,
		isSessionToken,
		func(r *http.Request) AuditContext {
			ac := AuditContext{
				SessionID: strings.TrimSpace(r.Header.Get(HeaderMattermostSessionID)),
				RequestID: strings.TrimSpace(r.Header.Get(HeaderRequestID)),
				ClientIP:  clientIPFromRequest(r),
			}
			if extractUserID != nil {
				ac.UserID = extractUserID(r)
			}
			return ac
		},
	)
}

// NewPluginReverseProxyWithAuditContext builds a single-port :8443 mTLS gRPC streaming
// HTTP proxy that uses extractAudit to supply Core-trusted UserID, SessionID, RequestID,
// and ClientIP.
func NewPluginReverseProxyWithAuditContext(
	serverSAN string,
	reloader *mtls.CertReloader,
	resolver *EndpointResolver,
	isSessionToken SessionTokenChecker,
	extractAudit AuditContextExtractor,
) http.Handler {
	bridgeClient := NewBridgeClient("", serverSAN, reloader, resolver)
	return NewGRPCBridgeHTTPProxy(bridgeClient, isSessionToken, extractAudit)
}

// NewGRPCBridgeHTTPProxy builds an http.Handler backed by an existing pooled BridgeClient
// so Core shares a single mTLS HTTP/2 gRPC connection pool for both hook calls and ServeHTTP.
func NewGRPCBridgeHTTPProxy(
	bridgeClient *BridgeClient,
	isSessionToken SessionTokenChecker,
	extractAudit AuditContextExtractor,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ac AuditContext
		if extractAudit != nil {
			ac = extractAudit(r)
		}
		if ac.ClientIP == "" {
			ac.ClientIP = clientIPFromRequest(r)
		}

		cloned := r.Clone(r.Context())
		SanitizePluginRequestHeaders(cloned.Header, ac.UserID, isSessionToken)
		ApplyAuditContextHeaders(cloned.Header, ac)
		if peerIP := remoteHostIP(r); peerIP != "" {
			if existing := strings.TrimSpace(cloned.Header.Get(HeaderForwardedFor)); existing != "" {
				if !strings.Contains(existing, peerIP) {
					cloned.Header.Set(HeaderForwardedFor, existing+", "+peerIP)
				}
			} else {
				cloned.Header.Set(HeaderForwardedFor, peerIP)
			}
		}

		if err := bridgeClient.ServeHTTP(r.Context(), w, cloned); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
}
