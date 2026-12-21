// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrSSRFBlocked is returned when an outbound connection targets a disallowed address
// (loopback, link-local / cloud IMDS, RFC1918 / ULA private ranges, CGNAT, or unspecified).
var ErrSSRFBlocked = errors.New("sdk/http: outbound connection blocked by SSRF policy")

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),     // RFC 6598 CGNAT
	netip.MustParsePrefix("192.0.0.0/24"),      // RFC 6890 IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"),     // RFC 2544 benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),       // Reserved / broadcast
	netip.MustParsePrefix("100::/64"),          // RFC 6666 discard-only
	netip.MustParsePrefix("2001:db8::/32"),     // RFC 3849 documentation
	netip.MustParsePrefix("2001::/23"),         // RFC 2928 IETF protocol assignments
	netip.MustParsePrefix("fec0::/10"),         // Deprecated site-local
}

// HTTPClientOptions configures the SSRF-safe HTTP client and dialer.
type HTTPClientOptions struct {
	Timeout           time.Duration
	DialTimeout       time.Duration
	KeepAlive         time.Duration
	MaxIdleConns      int
	IdleConnTimeout   time.Duration
	AllowPrivateCIDRs []netip.Prefix
	Resolver          *net.Resolver
}

func (o HTTPClientOptions) withDefaults() HTTPClientOptions {
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	if o.DialTimeout <= 0 {
		o.DialTimeout = 10 * time.Second
	}
	if o.KeepAlive <= 0 {
		o.KeepAlive = 30 * time.Second
	}
	if o.MaxIdleConns <= 0 {
		o.MaxIdleConns = 100
	}
	if o.IdleConnTimeout <= 0 {
		o.IdleConnTimeout = 90 * time.Second
	}
	if o.Resolver == nil {
		o.Resolver = net.DefaultResolver
	}
	return o
}

// IsBlockedSSRFAddr reports whether addr is disallowed by the default SSRF policy,
// unless explicitly permitted by allow.
func IsBlockedSSRFAddr(addr netip.Addr, allow []netip.Prefix) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	for _, p := range allow {
		if p.Contains(addr) {
			return false
		}
	}
	if addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsPrivate() ||
		addr.IsUnspecified() {
		return true
	}
	for _, p := range extraBlockedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// NewSafeDialContext returns a DialContext function that resolves DNS once, validates
// every resolved IP against IsBlockedSSRFAddr, dials the validated IP literal directly
// (preventing DNS rebinding between lookup and connect), and re-verifies the connected
// address in net.Dialer.Control.
func NewSafeDialContext(opts HTTPClientOptions) func(ctx context.Context, network, addr string) (net.Conn, error) {
	cfg := opts.withDefaults()
	allow := append([]netip.Prefix(nil), cfg.AllowPrivateCIDRs...)

	baseDialer := &net.Dialer{
		Timeout:   cfg.DialTimeout,
		KeepAlive: cfg.KeepAlive,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid dial address %q", ErrSSRFBlocked, address)
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || IsBlockedSSRFAddr(ip, allow) {
				return fmt.Errorf("%w: %s", ErrSSRFBlocked, host)
			}
			return nil
		},
	}

	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid address %q: %v", ErrSSRFBlocked, addr, err)
		}

		// Fast path: literal IP address.
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			if IsBlockedSSRFAddr(ip, allow) {
				return nil, fmt.Errorf("%w: %s", ErrSSRFBlocked, ip.String())
			}
			return baseDialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		}

		ipNet := "ip"
		switch network {
		case "tcp4", "udp4":
			ipNet = "ip4"
		case "tcp6", "udp6":
			ipNet = "ip6"
		}

		ips, err := cfg.Resolver.LookupNetIP(ctx, ipNet, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("sdk/http: no IP addresses resolved for %q", host)
		}

		// Reject if any resolved IP is disallowed (blocks dual-record DNS rebinding).
		for _, ip := range ips {
			if IsBlockedSSRFAddr(ip, allow) {
				return nil, fmt.Errorf("%w: host %q resolved to blocked address %s", ErrSSRFBlocked, host, ip.String())
			}
		}

		var lastErr error
		for _, ip := range ips {
			conn, dialErr := baseDialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
			if ctx.Err() != nil {
				break
			}
		}
		return nil, lastErr
	}
}

// NewSafeHTTPTransport returns an *http.Transport wired with NewSafeDialContext.
func NewSafeHTTPTransport(opts HTTPClientOptions) *http.Transport {
	cfg := opts.withDefaults()
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           NewSafeDialContext(cfg),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          cfg.MaxIdleConns,
		IdleConnTimeout:       cfg.IdleConnTimeout,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// NewSafeHTTPClient returns an *http.Client with SSRF protection enabled by default.
func NewSafeHTTPClient(opts ...HTTPClientOptions) *http.Client {
	var cfg HTTPClientOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	cfg = cfg.withDefaults()
	return &http.Client{
		Timeout:   cfg.Timeout,
		Transport: NewSafeHTTPTransport(cfg),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("sdk/http: stopped after 10 redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("%w: disallowed redirect scheme %q", ErrSSRFBlocked, req.URL.Scheme)
			}
			return nil
		},
	}
}

// DefaultHTTPClient returns a new SSRF-safe *http.Client with default timeouts.
func DefaultHTTPClient() *http.Client {
	return NewSafeHTTPClient()
}
