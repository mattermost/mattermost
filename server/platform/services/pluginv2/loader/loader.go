// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package loader

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultBundleDir            = "/run/plugin-bundle"
	DefaultMaxCompressedBytes   = 128 << 20 // 128 MiB
	DefaultMaxUncompressedBytes = 256 << 20 // 256 MiB
	DefaultMaxEntries           = 10_000
	DefaultHTTPTimeout          = 2 * time.Minute
)

var (
	ErrSHA256Mismatch   = errors.New("loader: bundle sha256 mismatch")
	ErrPathTraversal    = errors.New("loader: archive entry escapes target directory")
	ErrSizeLimitReached = errors.New("loader: bundle exceeds maximum allowed size")
	ErrUnsupportedEntry = errors.New("loader: unsupported tar entry type")
)

// Config holds the runtime configuration for plugin-v2-loader.
type Config struct {
	BundleURL            string
	BundleSHA256         string
	BundleDir            string
	TLSCertPath          string
	TLSKeyPath           string
	TLSCAPath            string
	TLSServerName        string
	Entrypoint           string
	ExecutableLink       string
	RootLink             string
	MaxCompressedBytes   int64
	MaxUncompressedBytes int64
	MaxEntries           int
	HTTPTimeout          time.Duration
}

// ConfigFromEnv populates Config from the PLUGIN_* environment variables.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		BundleURL:     strings.TrimSpace(os.Getenv("PLUGIN_BUNDLE_URL")),
		BundleSHA256:  strings.ToLower(strings.TrimSpace(os.Getenv("PLUGIN_BUNDLE_SHA256"))),
		BundleDir:     strings.TrimSpace(os.Getenv("PLUGIN_BUNDLE_DIR")),
		TLSCertPath:   strings.TrimSpace(os.Getenv("PLUGIN_TLS_CERT")),
		TLSKeyPath:    strings.TrimSpace(os.Getenv("PLUGIN_TLS_KEY")),
		TLSCAPath:     strings.TrimSpace(os.Getenv("PLUGIN_TLS_CA")),
		TLSServerName: strings.TrimSpace(os.Getenv("PLUGIN_TLS_SERVER_NAME")),
		Entrypoint:    strings.TrimSpace(os.Getenv("PLUGIN_ENTRYPOINT")),

		ExecutableLink: strings.TrimSpace(os.Getenv("PLUGIN_EXECUTABLE_LINK")),
		RootLink:       strings.TrimSpace(os.Getenv("PLUGIN_ROOT_LINK")),
	}
	if cfg.BundleDir == "" {
		cfg.BundleDir = DefaultBundleDir
	}
	if raw := strings.TrimSpace(os.Getenv("PLUGIN_MAX_UNCOMPRESSED_BYTES")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("invalid PLUGIN_MAX_UNCOMPRESSED_BYTES %q", raw)
		}
		cfg.MaxUncompressedBytes = n
	}
	if raw := strings.TrimSpace(os.Getenv("PLUGIN_MAX_COMPRESSED_BYTES")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("invalid PLUGIN_MAX_COMPRESSED_BYTES %q", raw)
		}
		cfg.MaxCompressedBytes = n
	}
	return cfg, cfg.Validate()
}

func (c *Config) applyDefaults() {
	if c.BundleDir == "" {
		c.BundleDir = DefaultBundleDir
	}
	if c.MaxCompressedBytes <= 0 {
		c.MaxCompressedBytes = DefaultMaxCompressedBytes
	}
	if c.MaxUncompressedBytes <= 0 {
		c.MaxUncompressedBytes = DefaultMaxUncompressedBytes
	}
	if c.MaxEntries <= 0 {
		c.MaxEntries = DefaultMaxEntries
	}
	if c.HTTPTimeout <= 0 {
		c.HTTPTimeout = DefaultHTTPTimeout
	}
}

// Validate checks all required fields and formats before making network or filesystem calls.
func (c Config) Validate() error {
	if c.BundleURL == "" {
		return errors.New("PLUGIN_BUNDLE_URL is required")
	}
	u, err := url.Parse(c.BundleURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("PLUGIN_BUNDLE_URL must be a valid https:// URL, got %q", c.BundleURL)
	}
	if len(c.BundleSHA256) != 64 {
		return errors.New("PLUGIN_BUNDLE_SHA256 must be 64 lowercase hex characters")
	}
	for _, r := range c.BundleSHA256 {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return errors.New("PLUGIN_BUNDLE_SHA256 must be lowercase hex")
		}
	}
	if c.TLSCertPath == "" || c.TLSKeyPath == "" || c.TLSCAPath == "" {
		return errors.New("PLUGIN_TLS_CERT, PLUGIN_TLS_KEY, and PLUGIN_TLS_CA are required")
	}
	return nil
}

// NewMTLSClient builds a strict TLS 1.2+ mTLS HTTP client from cert, key, and CA PEM files.
func NewMTLSClient(certPath, keyPath, caPath, serverName string, timeout time.Duration) (*http.Client, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load client keypair: %w", err)
	}
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read CA bundle: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("parse CA bundle: no valid PEM certificates found")
	}
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			ForceAttemptHTTP2: true,
			TLSClientConfig: &tls.Config{
				MinVersion:   tls.VersionTLS12,
				Certificates: []tls.Certificate{cert},
				RootCAs:      pool,
				ServerName:   serverName,
			},
		},
	}, nil
}

// FetchVerifyAndExtract downloads the bundle over mTLS, verifies its exact SHA-256 before
// opening gzip/tar, and safely extracts it into cfg.BundleDir.
func FetchVerifyAndExtract(ctx context.Context, cfg Config) error {
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.BundleDir, 0750); err != nil {
		return fmt.Errorf("create bundle dir %q: %w", cfg.BundleDir, err)
	}

	client, err := NewMTLSClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath, cfg.TLSServerName, cfg.HTTPTimeout)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BundleURL, nil)
	if err != nil {
		return fmt.Errorf("build bundle request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch bundle: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("fetch bundle failed with HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	tmpFile, err := os.CreateTemp(cfg.BundleDir, ".plugin-bundle-*.tar.gz")
	if err != nil {
		return fmt.Errorf("create temp bundle file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmpFile, hasher), io.LimitReader(resp.Body, cfg.MaxCompressedBytes+1))
	if err != nil {
		return fmt.Errorf("download bundle: %w", err)
	}
	if written > cfg.MaxCompressedBytes {
		return fmt.Errorf("%w: compressed bundle exceeds %d bytes", ErrSizeLimitReached, cfg.MaxCompressedBytes)
	}

	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	if gotSHA != cfg.BundleSHA256 {
		return fmt.Errorf("%w: expected %s got %s", ErrSHA256Mismatch, cfg.BundleSHA256, gotSHA)
	}

	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind temp bundle: %w", err)
	}
	return SafeExtractTarGz(tmpFile, cfg.BundleDir, cfg.MaxUncompressedBytes, cfg.MaxEntries)
}

// SafeExtractTarGz extracts a .tar.gz stream into destDir while blocking zip-slip path traversal,
// absolute paths, escaping symlinks/hardlinks, symlink-parent writes, special devices, and gzip bombs.
func SafeExtractTarGz(r io.Reader, destDir string, maxUncompressedBytes int64, maxEntries int) error {
	if maxUncompressedBytes <= 0 {
		maxUncompressedBytes = DefaultMaxUncompressedBytes
	}
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return fmt.Errorf("resolve dest dir: %w", err)
	}
	if err = os.MkdirAll(absDest, 0750); err != nil {
		return fmt.Errorf("create dest dir: %w", err)
	}

	gzr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	var totalWritten int64
	entries := 0

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar header: %w", err)
		}

		entries++
		if entries > maxEntries {
			return fmt.Errorf("%w: archive exceeds %d entries", ErrSizeLimitReached, maxEntries)
		}

		dstPath, skip, err := safeJoin(absDest, hdr.Name)
		if err != nil {
			return err
		}
		if skip {
			continue
		}

		if err := ensureNoSymlinkParents(absDest, filepath.Dir(dstPath)); err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dstPath, safeDirMode(hdr.Mode)); err != nil {
				return fmt.Errorf("mkdir %q: %w", hdr.Name, err)
			}

		case tar.TypeReg:
			if hdr.Size < 0 || totalWritten+hdr.Size > maxUncompressedBytes {
				return fmt.Errorf("%w: uncompressed limit %d bytes exceeded at %q", ErrSizeLimitReached, maxUncompressedBytes, hdr.Name)
			}
			if err := os.MkdirAll(filepath.Dir(dstPath), 0750); err != nil {
				return fmt.Errorf("mkdir parent for %q: %w", hdr.Name, err)
			}
			if err := rejectExistingSymlink(dstPath); err != nil {
				return err
			}
			remaining := maxUncompressedBytes - totalWritten
			f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, safeFileMode(hdr.Mode))
			if err != nil {
				return fmt.Errorf("open %q: %w", hdr.Name, err)
			}
			n, copyErr := io.Copy(f, io.LimitReader(tr, remaining+1))
			closeErr := f.Close()
			if copyErr != nil {
				return fmt.Errorf("extract %q: %w", hdr.Name, copyErr)
			}
			if closeErr != nil {
				return fmt.Errorf("close %q: %w", hdr.Name, closeErr)
			}
			totalWritten += n
			if totalWritten > maxUncompressedBytes {
				_ = os.Remove(dstPath)
				return fmt.Errorf("%w: uncompressed limit %d bytes exceeded at %q", ErrSizeLimitReached, maxUncompressedBytes, hdr.Name)
			}

		case tar.TypeSymlink:
			if hdr.Linkname == "" || filepath.IsAbs(hdr.Linkname) || strings.HasPrefix(hdr.Linkname, "/") || strings.HasPrefix(hdr.Linkname, "\\") {
				return fmt.Errorf("%w: symlink %q -> %q must be relative inside target dir", ErrPathTraversal, hdr.Name, hdr.Linkname)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(dstPath), hdr.Linkname))
			if !isWithinDir(absDest, resolved) {
				return fmt.Errorf("%w: symlink %q -> %q escapes target dir", ErrPathTraversal, hdr.Name, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(dstPath), 0750); err != nil {
				return fmt.Errorf("mkdir parent for symlink %q: %w", hdr.Name, err)
			}
			_ = os.Remove(dstPath)
			if err := os.Symlink(hdr.Linkname, dstPath); err != nil {
				return fmt.Errorf("create symlink %q: %w", hdr.Name, err)
			}

		case tar.TypeLink:
			targetPath, skipTarget, err := safeJoin(absDest, hdr.Linkname)
			if err != nil || skipTarget {
				return fmt.Errorf("%w: hardlink %q -> %q escapes target dir", ErrPathTraversal, hdr.Name, hdr.Linkname)
			}
			if err := ensureNoSymlinkParents(absDest, filepath.Dir(targetPath)); err != nil {
				return err
			}
			info, statErr := os.Lstat(targetPath)
			if statErr != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("%w: hardlink target %q must be an existing regular file inside target dir", ErrPathTraversal, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(dstPath), 0750); err != nil {
				return fmt.Errorf("mkdir parent for hardlink %q: %w", hdr.Name, err)
			}
			_ = os.Remove(dstPath)
			if err := os.Link(targetPath, dstPath); err != nil {
				return fmt.Errorf("create hardlink %q: %w", hdr.Name, err)
			}

		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue

		default:
			return fmt.Errorf("%w: entry %q has unsupported type %d", ErrUnsupportedEntry, hdr.Name, hdr.Typeflag)
		}
	}
}

// ResolveEntrypoint validates that entrypoint stays inside bundleDir and returns its absolute path.
func ResolveEntrypoint(bundleDir, entrypoint string) (string, error) {
	absDest, err := filepath.Abs(bundleDir)
	if err != nil {
		return "", err
	}
	target, skip, err := safeJoin(absDest, entrypoint)
	if err != nil || skip {
		return "", fmt.Errorf("%w: invalid entrypoint %q", ErrPathTraversal, entrypoint)
	}
	if err = ensureNoSymlinkParents(absDest, filepath.Dir(target)); err != nil {
		return "", err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", fmt.Errorf("stat entrypoint %q: %w", entrypoint, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: entrypoint %q is not a regular file", ErrPathTraversal, entrypoint)
	}
	return target, nil
}

// ExecEntrypoint replaces the current process with the extracted plugin entrypoint.
func ExecEntrypoint(bundleDir, entrypoint string, args []string) error {
	binPath, err := ResolveEntrypoint(bundleDir, entrypoint)
	if err != nil {
		return err
	}
	argv := append([]string{binPath}, args...)
	return syscall.Exec(binPath, argv, os.Environ())
}

func safeJoin(absDest, name string) (string, bool, error) {
	if name == "" || strings.ContainsRune(name, '\x00') || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || filepath.IsAbs(name) {
		return "", false, fmt.Errorf("%w: invalid path %q", ErrPathTraversal, name)
	}
	normalized := strings.ReplaceAll(name, "\\", "/")
	if slices.Contains(strings.Split(normalized, "/"), "..") {
		return "", false, fmt.Errorf("%w: path traversal segment in %q", ErrPathTraversal, name)
	}
	cleaned := filepath.Clean(normalized)
	if cleaned == "." {
		return absDest, true, nil
	}
	joined := filepath.Join(absDest, cleaned)
	if !isWithinDir(absDest, joined) {
		return "", false, fmt.Errorf("%w: %q escapes %q", ErrPathTraversal, name, absDest)
	}
	return joined, false, nil
}

func isWithinDir(absBase, candidate string) bool {
	rel, err := filepath.Rel(absBase, candidate)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func ensureNoSymlinkParents(absDest, dir string) error {
	if !isWithinDir(absDest, dir) {
		return fmt.Errorf("%w: parent %q escapes %q", ErrPathTraversal, dir, absDest)
	}
	rel, err := filepath.Rel(absDest, dir)
	if err != nil || rel == "." {
		return nil
	}
	cur := absDest
	for part := range strings.SplitSeq(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, statErr := os.Lstat(cur)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return nil
			}
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: parent path %q traverses symlink", ErrPathTraversal, cur)
		}
	}
	return nil
}

func rejectExistingSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: refusing to overwrite symlink %q", ErrPathTraversal, path)
	}
	return nil
}

func safeFileMode(mode int64) os.FileMode {
	m := os.FileMode(mode) & 0755 // Strip setuid, setgid, sticky, and group/world write bits.
	return m | 0600
}

func safeDirMode(mode int64) os.FileMode {
	m := os.FileMode(mode) & 0755
	return m | 0700
}
