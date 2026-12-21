// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mtls

import (
	"crypto/x509"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestEmptyCNSANLeafCertAndDualRootCARollover(t *testing.T) {
	ca1, err := GenerateInternalCA("mattermost-plugin-ca-1", 24*time.Hour)
	require.NoError(t, err)
	ca2, err := GenerateInternalCA("mattermost-plugin-ca-2", 24*time.Hour)
	require.NoError(t, err)

	// Verify 74-char SaaS SAN with empty X.509 CN.
	saasSAN := registry.SANForPlugin("com.mattermost.plugin-legal-hold", "id-aaaaaaaaaaaaaaaaaaaaaaaaaa")
	srvCert1, srvKey1, err := ca1.IssueLeafCert(saasSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	block, _ := pem.Decode(srvCert1)
	require.NotNil(t, block)
	parsed, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	require.Empty(t, parsed.Subject.CommonName, "X.509 CN must be empty")
	require.Equal(t, []string{saasSAN}, parsed.DNSNames)

	clientSAN := "mm-core-gateway.id-aaaaaaaaaaaaaaaaaaaaaaaaaa.svc"
	cliCert1, cliKey1, err := ca1.IssueLeafCert(clientSAN, 24*time.Hour)
	require.NoError(t, err)

	srvDir := t.TempDir()
	cliDir := t.TempDir()
	require.NoError(t, WriteCertDir(srvDir, srvCert1, srvKey1, ca1.CertPEM))
	require.NoError(t, WriteCertDir(cliDir, cliCert1, cliKey1, ca1.CertPEM))

	srvReloader, err := NewCertReloader(srvDir)
	require.NoError(t, err)
	defer func() { _ = srvReloader.Close() }()

	cliReloader, err := NewCertReloader(cliDir)
	require.NoError(t, err)
	defer func() { _ = cliReloader.Close() }()

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		san, sanErr := ExtractClientSAN(r.TLS)
		if sanErr != nil {
			http.Error(w, sanErr.Error(), http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, san)
	}))
	srv.TLS = srvReloader.ServerTLSConfig()
	srv.StartTLS()
	defer srv.Close()

	doCall := func() {
		t.Helper()
		client := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig:   cliReloader.ClientTLSConfig(saasSAN),
				ForceAttemptHTTP2: true,
				DisableKeepAlives: true, // Force fresh TLS handshake on every call to prove live reload.
			},
			Timeout: 3 * time.Second,
		}
		resp, reqErr := client.Get(srv.URL)
		require.NoError(t, reqErr)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		require.Equal(t, clientSAN, string(body))
	}

	// Phase 1: Initial CA1 cert works.
	doCall()

	// Phase 2: Leaf renewal under CA1 -> 0 dropped requests.
	srvCert1b, srvKey1b, err := ca1.IssueLeafCert(saasSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	require.NoError(t, WriteCertDir(srvDir, srvCert1b, srvKey1b, ca1.CertPEM))
	require.NoError(t, srvReloader.Reload())
	doCall()

	// Phase 3: Dual-root CA rollover (CA1 + CA2 bundle -> issue CA2 leaves -> drop CA1).
	dualCA := append(append([]byte{}, ca1.CertPEM...), ca2.CertPEM...)
	require.NoError(t, WriteCertDir(srvDir, srvCert1b, srvKey1b, dualCA))
	require.NoError(t, WriteCertDir(cliDir, cliCert1, cliKey1, dualCA))
	require.NoError(t, srvReloader.Reload())
	require.NoError(t, cliReloader.Reload())
	doCall()

	srvCert2, srvKey2, err := ca2.IssueLeafCert(saasSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cliCert2, cliKey2, err := ca2.IssueLeafCert(clientSAN, 24*time.Hour)
	require.NoError(t, err)
	require.NoError(t, WriteCertDir(srvDir, srvCert2, srvKey2, dualCA))
	require.NoError(t, WriteCertDir(cliDir, cliCert2, cliKey2, dualCA))
	require.NoError(t, srvReloader.Reload())
	require.NoError(t, cliReloader.Reload())
	doCall()

	// Drop CA1 completely — only CA2 remains.
	require.NoError(t, WriteCertDir(srvDir, srvCert2, srvKey2, ca2.CertPEM))
	require.NoError(t, WriteCertDir(cliDir, cliCert2, cliKey2, ca2.CertPEM))
	require.NoError(t, srvReloader.Reload())
	require.NoError(t, cliReloader.Reload())
	doCall()
}
