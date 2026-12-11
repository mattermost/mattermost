// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadFromURL(t *testing.T) {
	// Not parallel: t.Setenv redirects the download temp files for the whole process.
	th := Setup(t)
	tmpDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)

	th.App.Config().PluginSettings.AllowInsecureDownloadURL = new(true)

	const maxBytes = 1024
	var requests atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/succeeds-after-retry", func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= 2 {
			http.Error(w, "Request Timed out", http.StatusGatewayTimeout)
			return
		}
		_, _ = w.Write([]byte("Your request is successful."))
	})
	mux.HandleFunc("/fails-forever", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "This would fail forever", http.StatusInternalServerError)
	})
	mux.HandleFunc("/not-found", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	})
	mux.HandleFunc("/rate-limited-then-succeeds", func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "Slow down", http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("Your request is successful."))
	})
	mux.HandleFunc("/request-timeout-then-succeeds", func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "Request Timeout", http.StatusRequestTimeout)
			return
		}
		_, _ = w.Write([]byte("Your request is successful."))
	})
	mux.HandleFunc("/partial-then-complete", func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			// Promise more than is sent, so the client sees the connection drop mid-body.
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write(bytes.Repeat([]byte("x"), 50))
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write([]byte("complete"))
	})
	mux.HandleFunc("/exactly-at-limit", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxBytes))
	})
	mux.HandleFunc("/content-length-over-limit", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(maxBytes+1))
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		// Hold the body back: a client that waits for it instead of checking Content-Length stalls here.
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	// Bounded so a client that ignores the limit finishes instead of hanging the test.
	const endlessBytes = 64 * 1024 * 1024
	var endlessSent atomic.Int64
	mux.HandleFunc("/endless-chunked", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		endlessSent.Store(0)
		chunk := bytes.Repeat([]byte("z"), 64*1024)
		for endlessSent.Load() < endlessBytes {
			n, err := w.Write(chunk)
			endlessSent.Add(int64(n))
			if err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	})
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	requireNoTempFiles := func(t *testing.T) {
		t.Helper()
		leftovers, err := filepath.Glob(filepath.Join(tmpDir, "mattermost-download-*"))
		require.NoError(t, err)
		assert.Empty(t, leftovers)
	}

	download := func(t *testing.T, path string) (*os.File, func(), error) {
		t.Helper()
		requests.Store(0)
		return th.App.DownloadFromURL(testServer.URL+path, maxBytes)
	}

	readAndCleanup := func(t *testing.T, file *os.File, cleanup func()) string {
		t.Helper()
		data, err := io.ReadAll(file)
		require.NoError(t, err)
		cleanup()
		requireNoTempFiles(t)
		return string(data)
	}

	t.Run("succeeds after two retries", func(t *testing.T) {
		file, cleanup, err := download(t, "/succeeds-after-retry")
		require.NoError(t, err)
		assert.Equal(t, "Your request is successful.", readAndCleanup(t, file, cleanup))
		assert.EqualValues(t, 3, requests.Load())
	})

	t.Run("does not retry forever", func(t *testing.T) {
		_, _, err := download(t, "/fails-forever")
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrDownloadTooLarge)
		assert.EqualValues(t, 6, requests.Load())
		requireNoTempFiles(t)
	})

	t.Run("does not retry a client error", func(t *testing.T) {
		_, _, err := download(t, "/not-found")
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrDownloadTooLarge)
		assert.EqualValues(t, 1, requests.Load())
		requireNoTempFiles(t)
	})

	t.Run("retries when rate limited", func(t *testing.T) {
		file, cleanup, err := download(t, "/rate-limited-then-succeeds")
		require.NoError(t, err)
		assert.Equal(t, "Your request is successful.", readAndCleanup(t, file, cleanup))
		assert.EqualValues(t, 2, requests.Load())
	})

	t.Run("retries a request timeout", func(t *testing.T) {
		file, cleanup, err := download(t, "/request-timeout-then-succeeds")
		require.NoError(t, err)
		assert.Equal(t, "Your request is successful.", readAndCleanup(t, file, cleanup))
		assert.EqualValues(t, 2, requests.Load())
	})

	t.Run("discards a partial download before retrying", func(t *testing.T) {
		file, cleanup, err := download(t, "/partial-then-complete")
		require.NoError(t, err)
		assert.Equal(t, "complete", readAndCleanup(t, file, cleanup))
		assert.EqualValues(t, 2, requests.Load())
	})

	t.Run("accepts a body exactly at the limit", func(t *testing.T) {
		file, cleanup, err := download(t, "/exactly-at-limit")
		require.NoError(t, err)
		assert.Len(t, readAndCleanup(t, file, cleanup), maxBytes)
	})

	t.Run("downloads the body when the limit is the largest int64", func(t *testing.T) {
		requests.Store(0)
		file, cleanup, err := th.App.DownloadFromURL(testServer.URL+"/exactly-at-limit", math.MaxInt64)
		require.NoError(t, err)
		assert.Len(t, readAndCleanup(t, file, cleanup), maxBytes)
	})

	t.Run("rejects a Content-Length over the limit without reading the body", func(t *testing.T) {
		start := time.Now()
		_, _, err := download(t, "/content-length-over-limit")
		require.ErrorIs(t, err, ErrDownloadTooLarge)
		assert.Less(t, time.Since(start), 5*time.Second)
		assert.EqualValues(t, 1, requests.Load())
		requireNoTempFiles(t)
	})

	t.Run("stops an endless chunked response at the limit", func(t *testing.T) {
		_, _, err := download(t, "/endless-chunked")
		require.ErrorIs(t, err, ErrDownloadTooLarge)
		assert.EqualValues(t, 1, requests.Load())
		// Socket buffers let the server get somewhat ahead of the client, but nowhere near the whole response.
		assert.Less(t, endlessSent.Load(), int64(endlessBytes))
		requireNoTempFiles(t)
	})

	t.Run("rejects an invalid URL", func(t *testing.T) {
		_, _, err := th.App.DownloadFromURL("not a url", maxBytes)
		require.Error(t, err)
		requireNoTempFiles(t)
	})
}
