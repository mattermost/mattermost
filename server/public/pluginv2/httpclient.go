// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"syscall"
	"time"
)

// ErrSSRFBlocked is returned when an outbound connection targets a disallowed address
// (loopback, link-local / cloud IMDS, RFC1918 / ULA private ranges, CGNAT, or unspecified).
var ErrSSRFBlocked = errors.New("sdk/http: outbound connection blocked by SSRF policy")

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // RFC 6598 CGNAT
	netip.MustParsePrefix("192.0.0.0/24"),  // RFC 6890 IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"), // RFC 2544 benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),   // Reserved / broadcast
	netip.MustParsePrefix("100::/64"),      // RFC 6666 discard-only
	netip.MustParsePrefix("2001:db8::/32"), // RFC 3849 documentation
	netip.MustParsePrefix("2001::/23"),     // RFC 2928 IETF protocol assignments
	netip.MustParsePrefix("fec0::/10"),     // Deprecated site-local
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

	proxyFromEnv func(*http.Request) (*url.URL, error) // tests replace http.ProxyFromEnvironment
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
	if o.proxyFromEnv == nil {
		o.proxyFromEnv = http.ProxyFromEnvironment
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

// resolveAllowed returns the addresses of host, or an error if any of them is blocked. Checking
// all of them stops a name that has both a public and an internal record.
func (o HTTPClientOptions) resolveAllowed(ctx context.Context, network, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if IsBlockedSSRFAddr(ip, o.AllowPrivateCIDRs) {
			return nil, fmt.Errorf("%w: %s", ErrSSRFBlocked, ip.String())
		}
		return []netip.Addr{ip}, nil
	}

	ipNet := "ip"
	switch network {
	case "tcp4", "udp4":
		ipNet = "ip4"
	case "tcp6", "udp6":
		ipNet = "ip6"
	}
	ips, err := o.Resolver.LookupNetIP(ctx, ipNet, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("sdk/http: no IP addresses resolved for %q", host)
	}
	for _, ip := range ips {
		if IsBlockedSSRFAddr(ip, o.AllowPrivateCIDRs) {
			return nil, fmt.Errorf("%w: host %q resolved to blocked address %s", ErrSSRFBlocked, host, ip.String())
		}
	}
	return ips, nil
}

// NewSafeDialContext returns a DialContext function that resolves DNS once, validates
// every resolved IP against IsBlockedSSRFAddr, dials the validated IP literal directly
// (preventing DNS rebinding between lookup and connect), and re-verifies the connected
// address in net.Dialer.Control.
func NewSafeDialContext(opts HTTPClientOptions) func(ctx context.Context, network, addr string) (net.Conn, error) {
	cfg := opts.withDefaults()
	cfg.AllowPrivateCIDRs = slices.Clone(cfg.AllowPrivateCIDRs)

	baseDialer := &net.Dialer{
		Timeout:   cfg.DialTimeout,
		KeepAlive: cfg.KeepAlive,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid dial address %q", ErrSSRFBlocked, address)
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || IsBlockedSSRFAddr(ip, cfg.AllowPrivateCIDRs) {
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

		ips, err := cfg.resolveAllowed(ctx, network, host)
		if err != nil {
			return nil, err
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
//
// It uses the proxy from HTTP_PROXY, HTTPS_PROXY and NO_PROXY. The destination is resolved and
// checked before anything is sent to the proxy, so a name this process cannot resolve fails.
// The proxy resolves the name again, so it needs its own egress rules. The proxy itself may be
// on a private address.
func NewSafeHTTPTransport(opts HTTPClientOptions) *http.Transport {
	cfg := opts.withDefaults()
	safeDial := NewSafeDialContext(cfg)
	proxyDialer := &net.Dialer{Timeout: cfg.DialTimeout, KeepAlive: cfg.KeepAlive}
	var proxyAddrs sync.Map // host:port of each proxy in use

	return &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			proxy, err := cfg.proxyFromEnv(req)
			if err != nil {
				return nil, err
			}
			_, targetsProxy := proxyAddrs.Load(hostPort(req.URL))
			if proxy != nil || targetsProxy {
				if _, err = cfg.resolveAllowed(req.Context(), "tcp", req.URL.Hostname()); err != nil {
					return nil, err
				}
			}
			if proxy != nil {
				proxyAddrs.Store(hostPort(proxy), struct{}{})
			}
			return proxy, nil
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if _, ok := proxyAddrs.Load(addr); ok {
				return proxyDialer.DialContext(ctx, network, addr)
			}
			return safeDial(ctx, network, addr)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          cfg.MaxIdleConns,
		IdleConnTimeout:       cfg.IdleConnTimeout,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// hostPort returns the address http.Transport dials for u.
func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "socks5": "1080", "socks5h": "1080"}[u.Scheme]
		if port == "" {
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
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
