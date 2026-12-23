// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package loader_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/loader"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

type tarEntry struct {
	name     string
	typeflag byte
	mode     int64
	body     []byte
	linkname string
}

func buildTarGz(t *testing.T, entries []tarEntry) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			if tf == tar.TypeDir {
				mode = 0755
			} else {
				mode = 0644
			}
		}
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: tf,
			Mode:     mode,
			Size:     int64(len(e.body)),
			Linkname: e.linkname,
		}
		require.NoError(t, tw.WriteHeader(hdr))
		if len(e.body) > 0 {
			_, err := tw.Write(e.body)
			require.NoError(t, err)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gzw.Close())
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func writeClientCerts(t *testing.T, ca *mtls.InternalCA, san string) (certPath, keyPath, caPath string) {
	t.Helper()
	certPEM, keyPEM, err := ca.IssueLeafCert(san, time.Hour)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(dir, certPEM, keyPEM, ca.CertPEM))
	return filepath.Join(dir, mtls.CertFileName), filepath.Join(dir, mtls.KeyFileName), filepath.Join(dir, mtls.CAFileName)
}

func TestLoaderEndToEndDynamicInstallMTLS(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("mm-loader-test-ca", 24*time.Hour)
	require.NoError(t, err)

	const (
		coreSAN     = "mm-core-gateway.mm.svc.cluster.local"
		operatorSAN = "mm-operator.mm-system.svc.cluster.local"
		rogueSAN    = "rogue.default.svc.cluster.local"
	)
	pluginSAN := registry.SANForPlugin("com.example.demo", "mm")

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	coreDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	coreReloader, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = coreReloader.Close() })

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  "com.example.demo",
		Placement: registry.PlacementRemote,
		Runtime:   registry.RuntimeRunner,
		Namespace: "mm",
	}))
	store, err := gateway.NewLocalOperatorBundleStore(t.TempDir())
	require.NoError(t, err)

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry:            reg,
		OperatorStore:       store,
		OperatorAllowedSANs: []string{operatorSAN},
	})
	srv := httptest.NewUnstartedServer(gw)
	srv.TLS = coreReloader.ServerTLSConfig()
	srv.StartTLS()
	t.Cleanup(srv.Close)

	// Step 1: Dynamic Console upload -> store bundle in Core.
	bundleBytes, bundleSHA := buildTarGz(t, []tarEntry{
		{name: "plugin.json", body: []byte(`{"id":"com.example.demo","version":"1.0.0"}`)},
		// Include setuid bit (04755) to verify loader strips setuid/setgid while keeping 0755 executable bit.
		{name: "server/dist/plugin-linux-amd64", mode: 04755, body: []byte("#!/bin/sh\necho ok\n")},
		{name: "server/dist/plugin-current", typeflag: tar.TypeSymlink, linkname: "plugin-linux-amd64"},
	})
	_, err = store.UpsertPlugin(context.Background(), gateway.DesiredPlugin{
		PluginID:          "com.example.demo",
		Version:           "1.0.0",
		Enabled:           true,
		Source:            gateway.SourceBundle,
		PermissionsSHA256: "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		ConsentApproved:   true,
	}, bundleBytes)
	require.NoError(t, err)

	// Step 2: Operator queries GET /v2/operator/desired-plugins over mTLS.
	opCert, opKey, opCA := writeClientCerts(t, ca, operatorSAN)
	opHTTP, err := loader.NewMTLSClient(opCert, opKey, opCA, coreSAN, 5*time.Second)
	require.NoError(t, err)

	resp, err := opHTTP.Get(srv.URL + gateway.OperatorDesiredPluginsPath)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var desired gateway.DesiredPluginsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&desired))
	require.Len(t, desired.Plugins, 1)
	p := desired.Plugins[0]
	require.Equal(t, bundleSHA, p.BundleSHA256)

	// Step 3: plugin-v2-loader fetches, verifies SHA-256, and extracts into emptyDir using the plugin's mTLS cert.
	plugCert, plugKey, plugCA := writeClientCerts(t, ca, pluginSAN)
	extractDir := t.TempDir()
	err = loader.FetchVerifyAndExtract(context.Background(), loader.Config{
		BundleURL:     srv.URL + p.BundleURL,
		BundleSHA256:  p.BundleSHA256,
		BundleDir:     extractDir,
		TLSCertPath:   plugCert,
		TLSKeyPath:    plugKey,
		TLSCAPath:     plugCA,
		TLSServerName: coreSAN,
	})
	require.NoError(t, err)

	manifestBytes, err := os.ReadFile(filepath.Join(extractDir, "plugin.json"))
	require.NoError(t, err)
	require.Contains(t, string(manifestBytes), `"com.example.demo"`)

	binPath, err := loader.ResolveEntrypoint(extractDir, "server/dist/plugin-linux-amd64")
	require.NoError(t, err)
	info, err := os.Stat(binPath)
	require.NoError(t, err)
	require.Zero(t, info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky), "setuid/setgid/sticky bits must be stripped")
	require.NotZero(t, info.Mode()&0100, "owner execute bit must be preserved")

	// Step 4: Tampered expected SHA-256 is rejected before extraction (zero files written).
	tamperedDir := t.TempDir()
	wrongSHA := strings.Repeat("e", 64)
	// Serve the valid bundle from a mock mTLS server so we test loader-side SHA-256 verification directly.
	rawSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bundleBytes)
	}))
	rawSrv.TLS = coreReloader.ServerTLSConfig()
	rawSrv.StartTLS()
	t.Cleanup(rawSrv.Close)

	err = loader.FetchVerifyAndExtract(context.Background(), loader.Config{
		BundleURL:     rawSrv.URL + "/bundle.tar.gz",
		BundleSHA256:  wrongSHA,
		BundleDir:     tamperedDir,
		TLSCertPath:   plugCert,
		TLSKeyPath:    plugKey,
		TLSCAPath:     plugCA,
		TLSServerName: coreSAN,
	})
	require.ErrorIs(t, err, loader.ErrSHA256Mismatch)
	entries, err := os.ReadDir(tamperedDir)
	require.NoError(t, err)
	require.Empty(t, entries, "no files may be extracted when SHA-256 mismatches")

	// Step 5: Unauthorized client SAN is rejected by Gateway with 403.
	rogueCert, rogueKey, rogueCA := writeClientCerts(t, ca, rogueSAN)
	err = loader.FetchVerifyAndExtract(context.Background(), loader.Config{
		BundleURL:     srv.URL + p.BundleURL,
		BundleSHA256:  p.BundleSHA256,
		BundleDir:     t.TempDir(),
		TLSCertPath:   rogueCert,
		TLSKeyPath:    rogueKey,
		TLSCAPath:     rogueCA,
		TLSServerName: coreSAN,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTP 403")
}

func TestSafeExtractTarGzSecurityGuards(t *testing.T) {
	tests := []struct {
		name        string
		entries     []tarEntry
		maxBytes    int64
		expectedErr error
	}{
		{
			name:        "zip_slip_parent_traversal",
			entries:     []tarEntry{{name: "../escape.txt", body: []byte("pwn")}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "zip_slip_nested_traversal",
			entries:     []tarEntry{{name: "a/b/../../../escape.txt", body: []byte("pwn")}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "absolute_path",
			entries:     []tarEntry{{name: "/etc/passwd", body: []byte("pwn")}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "symlink_absolute_target",
			entries:     []tarEntry{{name: "link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "symlink_relative_escape",
			entries:     []tarEntry{{name: "sub/link", typeflag: tar.TypeSymlink, linkname: "../../outside"}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name: "two_step_symlink_parent_write",
			entries: []tarEntry{
				{name: "realdir", typeflag: tar.TypeDir},
				{name: "dirlink", typeflag: tar.TypeSymlink, linkname: "realdir"},
				{name: "dirlink/payload.txt", body: []byte("via-symlink")},
			},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "hardlink_escape",
			entries:     []tarEntry{{name: "hlink", typeflag: tar.TypeLink, linkname: "../outside"}},
			expectedErr: loader.ErrPathTraversal,
		},
		{
			name:        "gzip_bomb_max_uncompressed_limit",
			entries:     []tarEntry{{name: "big.bin", body: bytes.Repeat([]byte("A"), 4096)}},
			maxBytes:    1024,
			expectedErr: loader.ErrSizeLimitReached,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := buildTarGz(t, tc.entries)
			err := loader.SafeExtractTarGz(bytes.NewReader(data), t.TempDir(), tc.maxBytes, 100)
			require.ErrorIs(t, err, tc.expectedErr)
		})
	}
}
