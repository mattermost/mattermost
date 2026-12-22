// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIsBlockedSSRFAddr(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		allow   []netip.Prefix
		blocked bool
	}{
		{"IPv4Loopback", "127.0.0.1", nil, true},
		{"IPv6Loopback", "::1", nil, true},
		{"IPv4MappedLoopback", "::ffff:127.0.0.1", nil, true},
		{"AWSIMDS", "169.254.169.254", nil, true},
		{"IPv6LinkLocal", "fe80::1", nil, true},
		{"RFC1918_10", "10.0.0.1", nil, true},
		{"RFC1918_172", "172.16.5.4", nil, true},
		{"RFC1918_192", "192.168.1.10", nil, true},
		{"IPv6ULA", "fd00::1", nil, true},
		{"CGNAT", "100.64.0.1", nil, true},
		{"UnspecifiedV4", "0.0.0.0", nil, true},
		{"UnspecifiedV6", "::", nil, true},
		{"PublicIPv4", "93.184.216.34", nil, false},
		{"PublicIPv6", "2606:2800:220:1:248:1893:25c8:1946", nil, false},
		{"AllowedPrivateOverride", "10.20.30.40", []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16")}, false},
		{"NonMatchingOverrideStillBlocked", "10.21.0.1", []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16")}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ip := netip.MustParseAddr(tc.addr)
			require.Equal(t, tc.blocked, IsBlockedSSRFAddr(ip, tc.allow))
		})
	}
}

func TestSafeHTTPClient_BlocksLoopbackAndIMDS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := DefaultHTTPClient()

	t.Run("BlocksLoopbackServer", func(t *testing.T) {
		_, err := client.Get(srv.URL)
		require.Error(t, err)
		require.ErrorIs(t, err, ErrSSRFBlocked)
	})

	t.Run("BlocksIMDSLiteral", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://169.254.169.254/latest/meta-data/", nil)
		require.NoError(t, err)
		_, err = client.Do(req)
		require.Error(t, err)
		require.ErrorIs(t, err, ErrSSRFBlocked)
	})

	t.Run("AllowsExplicitlyPermittedCIDR", func(t *testing.T) {
		allowedClient := NewSafeHTTPClient(HTTPClientOptions{
			AllowPrivateCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
		})
		resp, err := allowedClient.Get(srv.URL)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestSafeHTTPClient_ChecksDestinationBeforeProxy(t *testing.T) {
	var conns, requests atomic.Int32
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	proxy.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}
	proxy.Start()
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)

	// Without a proxy these fail in the dialer, so force every request to the proxy.
	client := NewSafeHTTPClient(HTTPClientOptions{proxyFromEnv: http.ProxyURL(proxyURL)})

	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"https://169.254.169.254/",
		"http://127.0.0.1/",
		"https://127.0.0.1/",
		"http://localhost/",
		"https://localhost/",
		proxy.URL,
	} {
		_, err = client.Get(target)
		require.ErrorIs(t, err, ErrSSRFBlocked, target)
	}
	require.Zero(t, conns.Load(), "a blocked destination must never reach the proxy")

	resp, err := client.Get("http://93.184.216.34/")
	require.NoError(t, err, "a proxy on a private address must be usable")
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Equal(t, int32(1), requests.Load())

	_, err = client.Get("https://localhost/")
	require.ErrorIs(t, err, ErrSSRFBlocked)
	require.Equal(t, int32(1), requests.Load())
}

func TestSafeHTTPClient_NoProxyDoesNotExposeTheProxyAddress(t *testing.T) {
	proxy := httptest.NewServer(http.NotFoundHandler())
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)
	client := NewSafeHTTPClient(HTTPClientOptions{proxyFromEnv: func(req *http.Request) (*url.URL, error) {
		if req.URL.Host == proxyURL.Host {
			return nil, nil // listed in NO_PROXY
		}
		return proxyURL, nil
	}})

	resp, err := client.Get("http://93.184.216.34/")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	_, err = client.Get(proxy.URL)
	require.ErrorIs(t, err, ErrSSRFBlocked)
}
