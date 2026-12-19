// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestRootHTMLETag(t *testing.T) {
	a := rootHTMLETag([]byte("<html>a</html>"))
	b := rootHTMLETag([]byte("<html>b</html>"))

	assert.True(t, strings.HasPrefix(a, `W/"`), "etag must be weak: %s", a)
	assert.True(t, strings.HasSuffix(a, `"`), "etag must be quoted: %s", a)
	assert.Equal(t, a, rootHTMLETag([]byte("<html>a</html>")), "same content must give the same etag")
	assert.NotEqual(t, a, b, "different content must give a different etag")
}

func TestIfNoneMatch(t *testing.T) {
	etag := `W/"abc123"`

	tests := []struct {
		name   string
		header string
		want   bool
	}{
		{"empty header", "", false},
		{"exact weak match", `W/"abc123"`, true},
		{"strong form of the same tag", `"abc123"`, true},
		{"wildcard", "*", true},
		{"match in a list", `"other", W/"abc123"`, true},
		{"match in a list without spaces", `"other",W/"abc123"`, true},
		{"different tag", `W/"def456"`, false},
		{"unquoted tag", `abc123`, false},
		{"list without a match", `"one", W/"two"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ifNoneMatch(tt.header, etag))
		})
	}
}

func TestRootHTMLRevalidationAndCompression(t *testing.T) {
	th := Setup(t)

	// Large enough for gzhttp to compress (its minimum is 1 KB), and containing the default
	// title so root() rewrites it when the site name changes.
	fakeRootHTML := `<html>
<head>
	<title>Mattermost</title>
</head>
<body><!--` + strings.Repeat("padding ", 1024) + `--></body>
</html>`

	rootPath := "./client/root.html"
	original, readErr := os.ReadFile(rootPath)
	require.NoError(t, os.WriteFile(rootPath, []byte(fakeRootHTML), 0600))
	t.Cleanup(func() {
		if readErr == nil {
			_ = os.WriteFile(rootPath, original, 0600)
		} else {
			_ = os.Remove(rootPath)
		}
	})

	get := func(t *testing.T, method string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		req, err := http.NewRequest(method, "/", nil)
		require.NoError(t, err)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res := httptest.NewRecorder()
		th.Web.MainRouter.ServeHTTP(res, req)
		return res
	}

	res := get(t, http.MethodGet, nil)
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, fakeRootHTML, res.Body.String())
	etag := res.Header().Get("ETag")
	require.NotEmpty(t, etag)
	require.True(t, strings.HasPrefix(etag, `W/"`), "etag must be weak: %s", etag)
	require.Empty(t, res.Header().Get("Last-Modified"), "Last-Modified must not be sent")
	require.Equal(t, "no-cache, max-age=31556926, public", res.Header().Get("Cache-Control"))

	t.Run("matching If-None-Match returns 304 without a body", func(t *testing.T) {
		for _, header := range []string{etag, strings.TrimPrefix(etag, "W/"), `"other", ` + etag, "*"} {
			res := get(t, http.MethodGet, map[string]string{"If-None-Match": header})
			require.Equal(t, http.StatusNotModified, res.Code, "If-None-Match: %s", header)
			require.Empty(t, res.Body.String())
			require.Equal(t, etag, res.Header().Get("ETag"))
			require.Equal(t, "no-cache, max-age=31556926, public", res.Header().Get("Cache-Control"))
		}
	})

	t.Run("HEAD with matching If-None-Match returns 304", func(t *testing.T) {
		res := get(t, http.MethodHead, map[string]string{"If-None-Match": etag})
		require.Equal(t, http.StatusNotModified, res.Code)
	})

	t.Run("different If-None-Match returns the page", func(t *testing.T) {
		res := get(t, http.MethodGet, map[string]string{"If-None-Match": `W/"stale"`})
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, fakeRootHTML, res.Body.String())
	})

	t.Run("compressed when the client accepts gzip, with the same etag", func(t *testing.T) {
		res := get(t, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, "gzip", res.Header().Get("Content-Encoding"))
		require.Contains(t, res.Header().Values("Vary"), "Accept-Encoding")
		require.Equal(t, etag, res.Header().Get("ETag"))
		require.Less(t, res.Body.Len(), len(fakeRootHTML))

		gz, err := gzip.NewReader(res.Body)
		require.NoError(t, err)
		body, err := io.ReadAll(gz)
		require.NoError(t, err)
		require.Equal(t, fakeRootHTML, string(body))

		res = get(t, http.MethodGet, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": etag})
		require.Equal(t, http.StatusNotModified, res.Code)
		require.Empty(t, res.Body.String())
	})

	t.Run("changing the site name changes the etag and the page", func(t *testing.T) {
		oldSiteName := *th.App.Config().TeamSettings.SiteName
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Renamed Site" })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = oldSiteName })
		})

		res := get(t, http.MethodGet, map[string]string{"If-None-Match": etag})
		require.Equal(t, http.StatusOK, res.Code)
		require.Contains(t, res.Body.String(), "<title>Renamed Site</title>")
		require.NotEqual(t, etag, res.Header().Get("ETag"))
	})

	t.Run("outdated desktop app still gets the upgrade page", func(t *testing.T) {
		oldMin := *th.App.Config().ServiceSettings.MinimumDesktopAppVersion
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.MinimumDesktopAppVersion = "5.0.0" })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.MinimumDesktopAppVersion = oldMin })
		})

		res := get(t, http.MethodGet, map[string]string{
			"User-Agent":    "Mozilla/5.0 Chrome/120.0.0.0 Electron/30.0.0 Safari/537.36 Mattermost/4.9.0",
			"If-None-Match": etag,
		})
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
		require.Empty(t, res.Header().Get("ETag"))
		require.NotEqual(t, fakeRootHTML, res.Body.String())
	})
}

func TestRootHTMLMissingDoesNotLeakPath(t *testing.T) {
	th := Setup(t)

	rootPath := "./client/root.html"
	original, readErr := os.ReadFile(rootPath)
	if err := os.Remove(rootPath); err != nil {
		require.ErrorIs(t, err, os.ErrNotExist)
	}
	t.Cleanup(func() {
		if readErr == nil {
			_ = os.WriteFile(rootPath, original, 0600)
		}
	})

	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	res := httptest.NewRecorder()
	th.Web.MainRouter.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	assert.NotContains(t, res.Body.String(), "root.html")
	assert.NotContains(t, res.Body.String(), "client")
}
