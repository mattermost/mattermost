// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

// newLogDownloadTestService returns a service whose log file holds content.
func newLogDownloadTestService(t testing.TB, content []byte) *PlatformService {
	t.Helper()
	root := t.TempDir()
	ps := newLogPathTestService(t, root, func(cfg *model.Config) {
		*cfg.LogSettings.EnableFile = true
		*cfg.LogSettings.FileLocation = root
	})
	ps.SetLogger(mlog.CreateConsoleTestLogger(t))
	require.NoError(t, os.WriteFile(config.GetLogFileLocation(root), content, 0600))
	return ps
}

// copyOpenLogFile copies the node's log file, as UploadLogFile does, to w.
func copyOpenLogFile(ps *PlatformService, rctx request.CTX, w io.Writer, logFilter *model.LogFilter) error {
	file, err := ps.OpenLogFile(rctx)
	if err != nil {
		return err
	}
	defer file.Close()
	return CopyLogFile(rctx, file, w, logFilter)
}

func writeLogFile(t *testing.T, ps *PlatformService, logFilter *model.LogFilter) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, copyOpenLogFile(ps, request.TestContext(t), &out, logFilter))
	return out.Bytes()
}

// keepLines returns the lines of content, line breaks included, that keep accepts.
func keepLines(content []byte, keep func(line string) bool) []byte {
	var kept bytes.Buffer
	for line := range strings.SplitAfterSeq(string(content), "\n") {
		if line != "" && keep(line) {
			kept.WriteString(line)
		}
	}
	return kept.Bytes()
}

func TestCopyLogFile(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("writes the whole file as it is without a filter", func(t *testing.T) {
		content := []byte(`{"timestamp":"2026-12-01 10:00:00.000 Z","level":"info","msg":"first"}` + "\n" +
			"a plain-text line\r\n" +
			`{"timestamp":"2026-12-01 10:00:01.000 Z", "level":"error", "msg":"spaced out"}` + "\n" +
			`{"timestamp":"2026-12-01 10:00:02.000 Z","level":"debug","msg":"no line break at the end"}`)
		ps := newLogDownloadTestService(t, content)

		assert.Equal(t, content, writeLogFile(t, ps, nil))
		assert.Equal(t, content, writeLogFile(t, ps, &model.LogFilter{}))
		assert.Equal(t, content, writeLogFile(t, ps, &model.LogFilter{ServerNames: []string{"node-1"}}), "the server name picks the node, not entries")
	})

	t.Run("writes every matching line byte for byte, in file order, past what the viewer loads", func(t *testing.T) {
		// Written the way no encoder would write them, so re-encoded lines wouldn't match
		var content bytes.Buffer
		for i := range 25000 {
			level := "info"
			if i%2 == 0 {
				level = "error"
			}
			fmt.Fprintf(&content, `{"timestamp":"2026-12-01 10:%02d:%02d.000 Z",  "level":"%s","msg":"caf\u00e9 %d", "seq":%d }`+"\n", i/60%60, i%60, level, i, i)
		}
		ps := newLogDownloadTestService(t, content.Bytes())

		out := writeLogFile(t, ps, &model.LogFilter{LogLevels: []string{"error"}})

		want := keepLines(content.Bytes(), func(line string) bool { return strings.Contains(line, `"level":"error"`) })
		assert.Equal(t, 12500, bytes.Count(want, []byte("\n")), "more matches than a logs query returns")
		assert.Equal(t, want, out)
	})

	t.Run("reads past the scan budget that stops the viewer", func(t *testing.T) {
		var content bytes.Buffer
		for i := range 2000 {
			fmt.Fprintf(&content, `{"timestamp":"2026-12-01 10:00:00.000 Z","level":"info","msg":"line %d","match":%t}`+"\n", i, i%500 == 0)
		}
		ps := newLogDownloadTestService(t, content.Bytes())
		filter := &model.LogFilter{Fields: map[string][]string{"match": {"true"}}}

		lines, appErr := ps.getLogsSkipSend(request.TestContext(t), 0, 100, filter, logScanBudget{duration: time.Minute, bytes: 4096})
		require.Nil(t, appErr)
		require.NotEmpty(t, lines)
		require.Contains(t, lines[len(lines)-1], `"scan_limited":true`, "precondition: the viewer's scan stops before the older matches")

		want := keepLines(content.Bytes(), func(line string) bool { return strings.Contains(line, `"match":true`) })
		assert.Equal(t, 4, bytes.Count(want, []byte("\n")))
		assert.Equal(t, want, writeLogFile(t, ps, filter))
	})

	t.Run("matches the entries the logs query matches", func(t *testing.T) {
		buffer := &mlog.Buffer{}
		logger, err := mlog.NewLogger()
		require.NoError(t, err)
		require.NoError(t, mlog.AddWriterTarget(logger, buffer, true, mlog.LvlDebug, mlog.LvlInfo, mlog.LvlWarn, mlog.LvlError))
		for i := range 30 {
			pluginLogger := logger.With(mlog.String("plugin_id", []string{"github", "jira", "playbooks"}[i%3]), mlog.Int("seq", i))
			switch i % 4 {
			case 0:
				pluginLogger.Error("Websocket closed unexpectedly")
			case 1:
				pluginLogger.Warn("Slow request")
			case 2:
				pluginLogger.Info("Webhook received")
			default:
				pluginLogger.Debug("Polling")
			}
		}
		require.NoError(t, logger.Shutdown())
		ps := newLogDownloadTestService(t, []byte(buffer.String()))

		// The entries' timestamps are all within the last minutes, so the date filters cut around now
		now := time.Now()
		for name, filter := range map[string]*model.LogFilter{
			"levels":             {LogLevels: []string{"error", "warn"}},
			"search":             {Search: "WEBSOCKET"},
			"fields":             {Fields: map[string][]string{"plugin_id": {"jira", "playbooks"}}},
			"date from":          {DateFrom: now.Add(-time.Hour).Format(model.LogFilterDateLayout)},
			"date to":            {DateTo: now.Add(-time.Hour).Format(model.LogFilterDateLayout)},
			"everything at once": {LogLevels: []string{"error"}, Search: "closed", Fields: map[string][]string{"plugin_id": {"github"}}, DateFrom: now.Add(-time.Hour).Format(model.LogFilterDateLayout), DateTo: now.Add(time.Hour).Format(model.LogFilterDateLayout)},
		} {
			t.Run(name, func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 1000, filter)
				require.Nil(t, appErr)
				if name != "date to" {
					require.NotEmpty(t, lines, "the filter matches some entries, so an empty download can't pass")
				}
				var want bytes.Buffer
				for _, line := range lines {
					// The viewer's lines start with the line break before them
					want.WriteString(strings.TrimPrefix(line, "\n") + "\n")
				}
				assert.Equal(t, want.String(), string(writeLogFile(t, ps, filter)))
			})
		}
	})

	t.Run("keeps the entries between the dates, both included", func(t *testing.T) {
		var content bytes.Buffer
		for i := range 10 {
			fmt.Fprintf(&content, `{"timestamp":"2026-12-01 10:00:%02d.000 Z","level":"info","msg":"seq %d"}`+"\n", i, i)
		}
		ps := newLogDownloadTestService(t, content.Bytes())
		filter := &model.LogFilter{DateFrom: "2026-12-01 10:00:03.000 +00:00", DateTo: "2026-12-01 11:00:06.000 +01:00"}

		want := keepLines(content.Bytes(), func(line string) bool {
			return strings.Contains(line, "10:00:03") || strings.Contains(line, "10:00:04") || strings.Contains(line, "10:00:05") || strings.Contains(line, "10:00:06")
		})
		out := writeLogFile(t, ps, filter)
		assert.Equal(t, string(want), string(out))

		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, filter)
		require.Nil(t, appErr)
		assert.Len(t, lines, 4, "the logs query keeps the same entries")
	})

	t.Run("matches a level written with escapes", func(t *testing.T) {
		content := []byte(`{"timestamp":"2026-12-01 10:00:00.000 Z","level":"\u0065rror","msg":"escaped"}` + "\n" +
			`{"timestamp":"2026-12-01 10:00:01.000 Z","level":"info","msg":"mentions \"error\" in a value"}` + "\n" +
			`{"timestamp":"2026-12-01 10:00:02.000 Z","level":"info","msg":"other"}` + "\n")
		ps := newLogDownloadTestService(t, content)

		assert.Equal(t, strings.SplitAfter(string(content), "\n")[0], string(writeLogFile(t, ps, &model.LogFilter{LogLevels: []string{"error"}})))
	})

	t.Run("keeps plain-text lines only for a search they contain", func(t *testing.T) {
		content := []byte(`{"timestamp":"2026-12-01 10:00:00.000 Z","level":"error","msg":"websocket closed","plugin_id":"jira"}` + "\n" +
			"2026-12-01T10:00:01.000Z error Websocket closed in plain text\n" +
			"2026-12-01T10:00:02.000Z info something else\n")
		ps := newLogDownloadTestService(t, content)
		jsonLine, plainMatch := strings.SplitAfter(string(content), "\n")[0], strings.SplitAfter(string(content), "\n")[1]

		assert.Equal(t, jsonLine+plainMatch, string(writeLogFile(t, ps, &model.LogFilter{Search: "websocket"})))
		assert.Equal(t, jsonLine, string(writeLogFile(t, ps, &model.LogFilter{Search: "websocket", LogLevels: []string{"error"}})), "a plain line has no level")
		assert.Equal(t, jsonLine, string(writeLogFile(t, ps, &model.LogFilter{Search: "websocket", DateFrom: "2026-12-01 00:00:00.000 +00:00"})), "a plain line has no timestamp")
		assert.Equal(t, jsonLine, string(writeLogFile(t, ps, &model.LogFilter{Fields: map[string][]string{"plugin_id": {"jira"}}})), "a plain line has no fields")
	})

	t.Run("stops when the request is cancelled", func(t *testing.T) {
		ps := newLogDownloadTestService(t, bytes.Repeat([]byte(`{"level":"info","msg":"line"}`+"\n"), 1000))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		var out bytes.Buffer
		err := copyOpenLogFile(ps, request.TestContext(t).WithContext(ctx), &out, &model.LogFilter{LogLevels: []string{"info"}})
		require.ErrorIs(t, err, ctx.Err())
		assert.Empty(t, out.Bytes())
	})

	t.Run("skips a line too long to hold", func(t *testing.T) {
		before := `{"level":"error","msg":"MARKER before"}` + "\n"
		after := `{"level":"error","msg":"MARKER after"}` + "\n"
		long := `{"level":"error","msg":"MARKER ` + strings.Repeat("x", maxLogDownloadLineLength) + `"}` + "\n"
		noBreak := strings.Repeat("\x00", maxLogDownloadLineLength+1)
		ps := newLogDownloadTestService(t, []byte(before+long+after+noBreak))

		got := writeLogFile(t, ps, &model.LogFilter{Search: "MARKER"})
		assert.Equal(t, before+after, string(got))
	})

	t.Run("fails when file logging is off", func(t *testing.T) {
		ps := newLogDownloadTestService(t, []byte("line\n"))
		ps.UpdateConfig(func(cfg *model.Config) { *cfg.LogSettings.EnableFile = false })

		err := copyOpenLogFile(ps, request.TestContext(t), &bytes.Buffer{}, nil)
		require.ErrorContains(t, err, "LogSettings.EnableFile")
	})
}

// TestCopyLogFileMemory isn't parallel, so no other test allocates while it measures the heap.
func TestCopyLogFileMemory(t *testing.T) {
	const fileSize = 48 << 20

	var content bytes.Buffer
	for i := 0; content.Len() < fileSize; i++ {
		fmt.Fprintf(&content, `{"timestamp":"2026-12-01 10:00:00.000 Z","level":"error","msg":"line %d","pad":"%s"}`+"\n", i, strings.Repeat("x", 200))
	}
	ps := newLogDownloadTestService(t, content.Bytes())
	size := content.Len()
	content = bytes.Buffer{}

	for name, filter := range map[string]*model.LogFilter{
		"whole file":    nil,
		"matching only": {LogLevels: []string{"error"}},
	} {
		t.Run(name, func(t *testing.T) {
			runtime.GC()
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			w := &liveHeapWriter{base: stats.HeapAlloc}

			require.NoError(t, copyOpenLogFile(ps, request.TestContext(t), w, filter))

			assert.Equal(t, int64(size), w.written)
			assert.Greater(t, w.writes, 100, "written as it's read, not in one piece")
			assert.Less(t, w.peak, uint64(8<<20), "the live heap grew with the file")
		})
	}
}

// liveHeapWriter discards what it's written, and records how far the live heap grew past base while it was.
type liveHeapWriter struct {
	base    uint64
	peak    uint64
	writes  int
	written int64
}

func (w *liveHeapWriter) Write(p []byte) (int, error) {
	w.writes++
	w.written += int64(len(p))
	if w.writes%64 == 0 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		if stats.HeapAlloc > w.base && stats.HeapAlloc-w.base > w.peak {
			w.peak = stats.HeapAlloc - w.base
		}
	}
	return len(p), nil
}

func TestUploadLogFile(t *testing.T) {
	mainHelper.Parallel(t)

	content := []byte(`{"timestamp":"2026-12-01 10:00:00.000 Z","level":"error","msg":"kept"}` + "\n" +
		`{"timestamp":"2026-12-01 10:00:01.000 Z","level":"info","msg":"left out"}` + "\n")

	newService := func(t *testing.T) *PlatformService {
		ps := newLogDownloadTestService(t, content)
		backend, err := filestore.NewFileBackend(filestore.FileBackendSettings{DriverName: model.ImageDriverLocal, Directory: t.TempDir()})
		require.NoError(t, err)
		ps.filestore = backend
		return ps
	}

	t.Run("writes the filtered log file to the file store", func(t *testing.T) {
		ps := newService(t)
		uploadID := model.NewId()

		require.NoError(t, ps.UploadLogFile(request.TestContext(t), uploadID, &model.LogFilter{LogLevels: []string{"error"}}))

		uploaded, err := ps.FileBackend().ReadFile(LogUploadPath(uploadID))
		require.NoError(t, err)
		assert.Equal(t, strings.SplitAfter(string(content), "\n")[0], string(uploaded))
		assert.True(t, strings.HasPrefix(LogUploadPath(uploadID), LogUploadDir(uploadID)+"/"))
	})

	t.Run("rejects an upload ID that isn't an ID", func(t *testing.T) {
		ps := newService(t)

		require.Error(t, ps.UploadLogFile(request.TestContext(t), "../../config", nil))

		files, err := ps.FileBackend().ListDirectory(logUploadDir)
		require.NoError(t, err)
		assert.Empty(t, files)
	})

	t.Run("fails when the log file can't be read", func(t *testing.T) {
		ps := newService(t)
		ps.UpdateConfig(func(cfg *model.Config) { *cfg.LogSettings.EnableFile = false })

		err := ps.UploadLogFile(request.TestContext(t), model.NewId(), nil)
		require.ErrorContains(t, err, "LogSettings.EnableFile")
	})
}
