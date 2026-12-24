// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/logr/v2/targets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/config"
)

// testLogBackupTimeFormat is the time format of the backups the file log target makes, used to
// name fixtures. Which files are backups is decided by logr's targets.FileBackups, so if logr names
// them differently, these tests fail instead of the scan finding no backups.
const testLogBackupTimeFormat = "2006-01-02T15-04-05.000"

// logBackupName returns the name the file log target gives a backup of mattermost.log made at t.
func logBackupName(t time.Time, compressed bool) string {
	name := "mattermost-" + t.In(time.Local).Format(testLogBackupTimeFormat) + ".log"
	if compressed {
		name += ".gz"
	}
	return name
}

// logBackupBeforePath returns the path of the backup logBackupBefore finds, or "" when there is
// none.
func logBackupBeforePath(logFile string, cutoff func() time.Time) (string, error) {
	backup, ok, err := logBackupBefore(logFile, cutoff)
	if err != nil || !ok {
		return "", err
	}
	return backup.Path, nil
}

func gzipBytes(tb testing.TB, content []byte) []byte {
	tb.Helper()

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(content)
	require.NoError(tb, err)
	require.NoError(tb, zw.Close())
	return buf.Bytes()
}

// writeLogBackup writes content as a backup of the log file in dir made at t, compressed or not.
func writeLogBackup(tb testing.TB, dir string, t time.Time, compressed bool, content string) {
	tb.Helper()

	data := []byte(content)
	if compressed {
		data = gzipBytes(tb, data)
	}
	require.NoError(tb, os.WriteFile(filepath.Join(dir, logBackupName(t, compressed)), data, 0600))
}

func TestLogBackupBefore(t *testing.T) {
	rotated := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)

	t.Run("no backups", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		require.NoError(t, os.WriteFile(logFile, []byte("a\n"), 0600))

		path, err := logBackupBeforePath(logFile, func() time.Time { return time.Now() })
		require.NoError(t, err)
		assert.Empty(t, path)
	})

	t.Run("newest of several", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		for _, offset := range []time.Duration{-48 * time.Hour, 0, -time.Hour} {
			writeLogBackup(t, dir, rotated.Add(offset), true, "a\n")
		}
		// A millisecond older, so names compare the same as times
		writeLogBackup(t, dir, rotated.Add(-time.Millisecond), false, "a\n")

		path, err := logBackupBeforePath(logFile, func() time.Time { return time.Now() })
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, logBackupName(rotated, true)), path)
	})

	t.Run("uncompressed is preferred while it is being compressed", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		writeLogBackup(t, dir, rotated, true, "a\n")
		writeLogBackup(t, dir, rotated, false, "a\n")
		writeLogBackup(t, dir, rotated.Add(-time.Hour), false, "a\n")

		path, err := logBackupBeforePath(logFile, func() time.Time { return time.Now() })
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, logBackupName(rotated, false)), path)
	})

	t.Run("files that aren't backups are ignored", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		writeLogBackup(t, dir, rotated.Add(-time.Hour), true, "a\n")

		newer := rotated.Format(testLogBackupTimeFormat)
		for _, name := range []string{
			// the temp file the target compresses into
			"mattermost-" + newer + ".log.gz.tmp12345",
			"mattermost-latest.log",
			"mattermost-" + newer + ".txt",
			"audit-" + newer + ".log",
			"mattermost-" + newer + ".log.zip",
		} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("a\n"), 0600))
		}
		require.NoError(t, os.Mkdir(filepath.Join(dir, "mattermost-"+rotated.Add(time.Hour).Format(testLogBackupTimeFormat)+".log"), 0700))

		path, err := logBackupBeforePath(logFile, func() time.Time { return time.Now() })
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, logBackupName(rotated.Add(-time.Hour), true)), path)
	})

	t.Run("every backup when the time given is zero", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		writeLogBackup(t, dir, rotated, true, "a\n")
		writeLogBackup(t, dir, rotated.Add(time.Hour), true, "a\n")

		path, err := logBackupBeforePath(logFile, func() time.Time { return time.Time{} })
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, logBackupName(rotated.Add(time.Hour), true)), path)
	})

	t.Run("backups made at or after the time given are ignored", func(t *testing.T) {
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		writeLogBackup(t, dir, rotated.Add(-time.Hour), true, "a\n")
		writeLogBackup(t, dir, rotated, true, "a\n")
		writeLogBackup(t, dir, rotated.Add(time.Hour), false, "a\n")

		path, err := logBackupBeforePath(logFile, func() time.Time { return rotated })
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, logBackupName(rotated.Add(-time.Hour), true)), path)

		path, err = logBackupBeforePath(logFile, func() time.Time { return rotated.Add(-time.Hour) })
		require.NoError(t, err)
		assert.Empty(t, path)
	})
}

func TestLogBackupCutoff(t *testing.T) {
	// openLog creates the log file in a new directory with the backup that precedes it, made an
	// hour earlier, and opens it as a scan does
	openLog := func(t *testing.T) (logFile, previous string, opened time.Time, info os.FileInfo) {
		t.Helper()
		dir := t.TempDir()
		logFile = config.GetLogFileLocation(dir)
		require.NoError(t, os.WriteFile(logFile, []byte("current\n"), 0600))
		previousTime := time.Now().Add(-time.Hour)
		writeLogBackup(t, dir, previousTime, true, "previous\n")
		previous = filepath.Join(dir, logBackupName(previousTime, true))

		opened = time.Now()
		file, err := os.Open(logFile)
		require.NoError(t, err)
		t.Cleanup(func() { file.Close() })
		info, err = file.Stat()
		require.NoError(t, err)
		return logFile, previous, opened, info
	}

	// rotate renames the log file to a backup named at the time given, as the file log target
	// does, compressing it when asked, and starts a new log file
	rotate := func(t *testing.T, logFile string, at time.Time, compressed bool) {
		t.Helper()
		backup := filepath.Join(filepath.Dir(logFile), logBackupName(at, false))
		require.NoError(t, os.Rename(logFile, backup))
		if compressed {
			data, err := os.ReadFile(backup)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(backup+".gz", gzipBytes(t, data), 0600))
			require.NoError(t, os.Remove(backup))
		}
		require.NoError(t, os.WriteFile(logFile, nil, 0600))
	}

	t.Run("not rotated", func(t *testing.T) {
		logFile, _, opened, info := openLog(t)
		assert.True(t, logBackupCutoff(logFile, opened, info).IsZero())
	})

	for _, compressed := range []bool{false, true} {
		t.Run(fmt.Sprintf("rotated in the millisecond it was opened, compressed %t", compressed), func(t *testing.T) {
			logFile, previous, opened, info := openLog(t)
			// The backup's name has the same millisecond as opened, so it's earlier than opened
			rotate(t, logFile, opened, compressed)

			require.False(t, logBackupCutoff(logFile, opened, info).IsZero())
			path, err := logBackupBeforePath(logFile, func() time.Time { return logBackupCutoff(logFile, opened, info) })
			require.NoError(t, err)
			assert.Equal(t, previous, path)
		})
	}

	t.Run("cutoff is taken after the backups are listed", func(t *testing.T) {
		// A rotation between taking the cutoff and listing the backups would list the file the
		// scan read with a zero cutoff. Taking it after the listing, a rotation the listing
		// includes is one the cutoff sees, and one it doesn't include is never picked.
		logFile, previous, opened, info := openLog(t)

		path, err := logBackupBeforePath(logFile, func() time.Time {
			cutoff := logBackupCutoff(logFile, opened, info)
			rotate(t, logFile, opened, false)
			return cutoff
		})
		require.NoError(t, err)
		assert.Equal(t, previous, path)
	})

	t.Run("rotated before it was opened", func(t *testing.T) {
		// The scan opens the new log file, whose backup made just before is the one that precedes it
		dir := t.TempDir()
		logFile := config.GetLogFileLocation(dir)
		require.NoError(t, os.WriteFile(logFile, []byte("previous\n"), 0600))
		rotate(t, logFile, time.Now(), true)

		opened := time.Now()
		file, err := os.Open(logFile)
		require.NoError(t, err)
		defer file.Close()
		info, err := file.Stat()
		require.NoError(t, err)

		require.True(t, logBackupCutoff(logFile, opened, info).IsZero())
	})

	t.Run("log file missing while being rotated", func(t *testing.T) {
		logFile, _, opened, info := openLog(t)
		require.NoError(t, os.Rename(logFile, filepath.Join(filepath.Dir(logFile), logBackupName(opened, false))))

		assert.Equal(t, opened.Truncate(time.Millisecond), logBackupCutoff(logFile, opened, info))
	})
}

func TestGzipLogReaderAt(t *testing.T) {
	var content []byte
	for i := range 3000 {
		content = fmt.Appendf(content, "line %d %s\n", i, strings.Repeat("x", (i*37)%90))
	}
	path := filepath.Join(t.TempDir(), "backup.log.gz")
	require.NoError(t, os.WriteFile(path, gzipBytes(t, content), 0600))

	open := func(t *testing.T, window int, limit func(int64) error) *gzipLogReaderAt {
		t.Helper()
		file, err := os.Open(path)
		require.NoError(t, err)
		t.Cleanup(func() { file.Close() })

		gz := &gzipLogReaderAt{file: file, window: window, limit: limit}
		require.NoError(t, gz.fill(-1, 0))
		return gz
	}

	t.Run("reads any range", func(t *testing.T) {
		gz := open(t, 1000, nil)
		require.Equal(t, int64(len(content)), gz.size)

		for _, r := range [][2]int{{len(content) - 10, len(content)}, {0, 10}, {5000, 7000}, {4990, 5010}, {0, len(content)}} {
			p := make([]byte, r[1]-r[0])
			n, err := gz.ReadAt(p, int64(r[0]))
			require.NoError(t, err)
			assert.Equal(t, len(p), n)
			assert.Equal(t, content[r[0]:r[1]], p)
		}

		_, err := gz.ReadAt(make([]byte, 2), int64(len(content)-1))
		assert.Error(t, err)
	})

	t.Run("reads backwards one window per pass", func(t *testing.T) {
		const window = 16 * 1024
		gz := open(t, window, nil)
		// the first pass leaves the last window in memory
		assert.Equal(t, int64(len(content)), gz.work)

		reader := newReverseLineReader(gz, int64(len(content)-1), 4096)
		var lines []string
		for {
			line, err := reader.Next()
			if err == io.EOF {
				break
			}
			require.NoError(t, err)
			lines = append(lines, string(line))
		}
		slices.Reverse(lines)
		assert.Equal(t, referenceLogLines(string(content)), lines)

		// every window but the last is decompressed from the file's start once more
		passes := int64(len(content)) / window
		assert.LessOrEqual(t, gz.work, (passes+2)*int64(len(content)))
	})

	t.Run("limit stops decompressing", func(t *testing.T) {
		stop := errors.New("stop")
		file, err := os.Open(path)
		require.NoError(t, err)
		defer file.Close()

		gz := &gzipLogReaderAt{file: file, window: 1000, limit: func(work int64) error {
			if work > 1000 {
				return stop
			}
			return nil
		}}
		assert.ErrorIs(t, gz.fill(-1, 0), stop)
	})

	t.Run("corrupt file", func(t *testing.T) {
		corrupt := filepath.Join(t.TempDir(), "backup.log.gz")
		data := gzipBytes(t, content)
		require.NoError(t, os.WriteFile(corrupt, data[:len(data)/2], 0600))

		_, _, err := openLogBackup(targets.FileBackup{Path: corrupt, Compressed: true}, nil)
		assert.Error(t, err)
	})
}

// newRotatedLogsTestService returns a service whose log file holds current, with a backup made an
// hour ago holding backup when it isn't empty.
func newRotatedLogsTestService(tb testing.TB, current, backup string, compressed bool) (*PlatformService, string) {
	tb.Helper()

	ps := newGetLogsTestService(tb, []byte(current))
	dir := *ps.Config().LogSettings.FileLocation
	if backup != "" {
		writeLogBackup(tb, dir, time.Now().Add(-time.Hour), compressed, backup)
	}
	return ps, dir
}

func TestGetLogsSkipSendRotated(t *testing.T) {
	entries := func(from, to int, msg string) string {
		var lines []string
		for i := from; i < to; i++ {
			lines = append(lines, logLine(testLogTimestamp(i), "info", fmt.Sprintf("%s %d", msg, i)))
		}
		return strings.Join(lines, "\n") + "\n"
	}

	backup := entries(0, 5, "backup")
	current := entries(5, 8, "current")
	backupLines := referenceLogLines(backup)
	currentLines := referenceLogLines(current)
	all := slices.Concat(backupLines, currentLines)

	for _, compressed := range []bool{false, true} {
		t.Run(fmt.Sprintf("compressed %t", compressed), func(t *testing.T) {
			ps, _ := newRotatedLogsTestService(t, current, backup, compressed)

			t.Run("page filled from the log file", func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 3, &model.LogFilter{})
				require.Nil(t, appErr)
				assert.Equal(t, currentLines, lines)
			})

			t.Run("page continues into the backup", func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 6, &model.LogFilter{})
				require.Nil(t, appErr)
				assert.Equal(t, all[2:], lines)

				lines, appErr = ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
				require.Nil(t, appErr)
				assert.Equal(t, all, lines)
			})

			t.Run("paging across the boundary", func(t *testing.T) {
				for _, perPage := range []int{1, 2, 3, 4} {
					for page := range 9 {
						lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), page, perPage, &model.LogFilter{})
						require.Nil(t, appErr)
						assert.Equal(t, referenceLogPage(all, page, perPage), lines, "page %d per page %d", page, perPage)
					}
				}
			})

			t.Run("filters apply in the backup", func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{Search: "backup 3"})
				require.Nil(t, appErr)
				assert.Equal(t, []string{backupLines[3]}, lines)

				lines, appErr = ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{
					DateFrom: "2026-10-21 10:00:02.000 +00:00",
					DateTo:   "2026-10-21 10:00:06.000 +00:00",
				})
				require.Nil(t, appErr)
				assert.Equal(t, all[2:7], lines)
			})

			t.Run("date to before the log file starts", func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{DateTo: "2026-10-21 10:00:01.000 +00:00"})
				require.Nil(t, appErr)
				assert.Equal(t, backupLines[:2], lines)
			})
		})
	}

	t.Run("empty log file reads the backup", func(t *testing.T) {
		for _, content := range []string{"", "\n"} {
			ps, _ := newRotatedLogsTestService(t, content, backup, true)

			lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
			require.Nil(t, appErr)
			assert.Equal(t, backupLines, lines)
		}
	})

	t.Run("only the newest backup is read", func(t *testing.T) {
		ps, dir := newRotatedLogsTestService(t, current, backup, true)
		writeLogBackup(t, dir, time.Now().Add(-48*time.Hour), true, entries(0, 5, "older backup"))

		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
		require.Nil(t, appErr)
		assert.Equal(t, all, lines)
	})

	t.Run("newest backup is read while the log file hasn't been rotated", func(t *testing.T) {
		// Named after the scan starts, as after the clock was set back
		ps, dir := newRotatedLogsTestService(t, current, entries(0, 5, "older backup"), true)
		writeLogBackup(t, dir, time.Now().Add(time.Hour), true, backup)

		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
		require.Nil(t, appErr)
		assert.Equal(t, all, lines)
	})

	t.Run("uncompressed copy is read while the backup is being compressed", func(t *testing.T) {
		ps, dir := newRotatedLogsTestService(t, current, "", false)
		rotated := time.Now().Add(-time.Hour)
		writeLogBackup(t, dir, rotated, false, backup)
		// a different backup under the same time, so the test can tell which one was read
		writeLogBackup(t, dir, rotated, true, entries(0, 5, "compressed"))

		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
		require.Nil(t, appErr)
		assert.Equal(t, all, lines)
	})

	t.Run("a backup that can't be read leaves the page from the log file", func(t *testing.T) {
		ps, dir := newRotatedLogsTestService(t, current, "", true)
		data := gzipBytes(t, []byte(backup))
		require.NoError(t, os.WriteFile(filepath.Join(dir, logBackupName(time.Now().Add(-time.Hour), true)), data[:len(data)/2], 0600))

		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, &model.LogFilter{})
		require.Nil(t, appErr)
		assert.Equal(t, currentLines, lines)
	})

	t.Run("date from", func(t *testing.T) {
		filter := &model.LogFilter{DateFrom: "2026-10-21 10:00:01.000 +00:00"}
		older := logLine(testLogTimestamp(0), "info", "older")
		inRange := logLine(testLogTimestamp(1), "info", "in range")
		newest := logLine(testLogTimestamp(2), "info", "newest")

		for _, tc := range []struct {
			name     string
			current  []string
			backup   []string
			expected []string
		}{
			{
				name:     "backup is read while the log file's entries are all in range",
				current:  []string{newest},
				backup:   []string{inRange, older},
				expected: []string{inRange, newest},
			},
			{
				name:     "backup is skipped once the log file's oldest entry is older",
				current:  []string{older, newest},
				backup:   []string{inRange},
				expected: []string{"\n" + newest},
			},
			{
				name:     "consecutive older entries end the scan in the backup",
				current:  []string{newest},
				backup:   slices.Concat([]string{inRange}, slices.Repeat([]string{older}, logDateFromStopEntries)),
				expected: []string{newest},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ps, _ := newRotatedLogsTestService(t, strings.Join(tc.current, "\n"), strings.Join(tc.backup, "\n"), true)

				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 100, filter)
				require.Nil(t, appErr)
				assert.Equal(t, tc.expected, lines)
			})
		}
	})

	t.Run("a client following the logs doesn't decompress the backup", func(t *testing.T) {
		// A poll asks for entries since the newest it has, so everything in the log file but the
		// new entries is older. A backup that can't be read would log a warning if it were opened.
		current := strings.Join([]string{logLine(testLogTimestamp(0), "info", "seen"), logLine(testLogTimestamp(2), "info", "new")}, "\n")
		ps, dir := newRotatedLogsTestService(t, current, "", true)
		require.NoError(t, os.WriteFile(filepath.Join(dir, logBackupName(time.Now().Add(-time.Hour), true)), []byte("not gzip"), 0600))
		buffer := &mlog.Buffer{}
		logger, err := mlog.NewLogger()
		require.NoError(t, err)
		require.NoError(t, mlog.AddWriterTarget(logger, buffer, false, mlog.LvlWarn))
		rctx := request.TestContext(t).WithLogger(logger)

		// The same backup is read, and fails, when the log file's entries are all in range
		lines, appErr := ps.GetLogsSkipSend(rctx, 0, 100, &model.LogFilter{DateFrom: "2026-10-21 09:59:59.000 +00:00"})
		require.Nil(t, appErr)
		assert.Len(t, lines, 2)
		require.NoError(t, logger.Flush())
		require.Equal(t, 1, strings.Count(buffer.String(), "Failed to read the rotated log file"))

		lines, appErr = ps.GetLogsSkipSend(rctx, 0, 100, &model.LogFilter{DateFrom: "2026-10-21 10:00:01.000 +00:00"})
		require.Nil(t, appErr)
		assert.Equal(t, []string{"\n" + logLine(testLogTimestamp(2), "info", "new")}, lines)
		require.NoError(t, logger.Shutdown())
		assert.Equal(t, 1, strings.Count(buffer.String(), "Failed to read the rotated log file"))
	})
}

func TestGetLogsSkipSendRotatedScanBudget(t *testing.T) {
	var backupEntries []string
	for i := range 2000 {
		msg := "routine work " + strings.Repeat("x", (i*37)%200)
		if i == 0 {
			msg = "rare event"
		}
		backupEntries = append(backupEntries, logLine(testLogTimestamp(i), "info", msg))
	}
	backup := strings.Join(backupEntries, "\n") + "\n"
	require.Greater(t, len(backup), 4*logReadBlockSize)
	current := logLine(testLogTimestamp(2000), "info", "rare event") + "\n"
	rare := &model.LogFilter{Search: "rare event"}

	for _, compressed := range []bool{false, true} {
		t.Run(fmt.Sprintf("compressed %t", compressed), func(t *testing.T) {
			ps, _ := newRotatedLogsTestService(t, current, backup, compressed)

			t.Run("within budget", func(t *testing.T) {
				lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 10, rare)
				require.Nil(t, appErr)
				assert.Equal(t, []string{backupEntries[0], current[:len(current)-1]}, lines)
			})

			t.Run("budget is shared by both files", func(t *testing.T) {
				// Enough for the log file and part of the backup, decompressed or not
				budget := logScanBudget{duration: time.Minute, bytes: int64(len(current)) + 2*logReadBlockSize}
				lines, appErr := ps.getLogsSkipSend(request.TestContext(t), 0, 10, rare, budget)
				require.Nil(t, appErr)
				require.Len(t, lines, 2)
				assert.Equal(t, current[:len(current)-1], lines[0])

				marker := scanLimitMarker(t, lines)
				require.NotNil(t, marker)
				if compressed {
					// decompressing the whole backup to find its end used up the budget
					assert.Equal(t, testLogTimestamp(2000), marker["scanned_back_to"])
				} else {
					assert.NotEqual(t, testLogTimestamp(2000), marker["scanned_back_to"])
				}
			})

			t.Run("budget spent on the log file leaves the backup unread", func(t *testing.T) {
				budget := logScanBudget{duration: time.Minute, bytes: int64(len(current) - 1)}
				lines, appErr := ps.getLogsSkipSend(request.TestContext(t), 0, 10, rare, budget)
				require.Nil(t, appErr)
				require.Len(t, lines, 2)
				assert.Equal(t, current[:len(current)-1], lines[0])
				require.NotNil(t, scanLimitMarker(t, lines))
			})
		})
	}

	t.Run("little budget left doesn't shrink reads from a compressed backup", func(t *testing.T) {
		// A long line in the window decompressed to open the backup costs nothing more to read, so
		// it is found well within the time budget even with a byte of the budget left
		long := logLine(testLogTimestamp(0), "info", "rare event "+strings.Repeat("x", 2<<20))
		ps, _ := newRotatedLogsTestService(t, current, long+"\n", true)

		budget := logScanBudget{duration: 5 * time.Second, bytes: int64(len(current)-1) + int64(len(long)+1) + 1}
		lines, appErr := ps.getLogsSkipSend(request.TestContext(t), 0, 10, rare, budget)
		require.Nil(t, appErr)
		assert.Equal(t, []string{long, current[:len(current)-1]}, lines)
	})
}

// TestGetLogsSkipSendReadsFileTargetBackup rotates a log file through the file target the server
// configures, and checks that the scan reads on into its backup. How a backup is named and
// compressed is logr's to decide, and the scan finds backups through targets.FileBackups; this
// checks the two together, so the next logr upgrade can't leave the scan without backups after a
// rotation unnoticed.
func TestGetLogsSkipSendReadsFileTargetBackup(t *testing.T) {
	for _, compressed := range []bool{true, false} {
		t.Run(fmt.Sprintf("compressed %t", compressed), func(t *testing.T) {
			dir := t.TempDir()
			settings := model.LogSettings{}
			settings.SetDefaults()
			*settings.EnableConsole = false
			*settings.EnableFile = true
			*settings.FileLocation = dir
			cfg, err := config.MloggerConfigFromLoggerConfig(&settings, nil, config.GetLogFileLocation)
			require.NoError(t, err)

			// Rotate at 1 MB rather than 100, keeping the server's other options
			target := cfg["_defFile"]
			var options map[string]any
			require.NoError(t, json.Unmarshal(target.Options, &options))
			require.Equal(t, true, options["compress"], "the server compresses backups")
			options["max_size"] = 1
			options["compress"] = compressed
			target.Options, err = json.Marshal(options)
			require.NoError(t, err)
			cfg["_defFile"] = target

			logger, err := mlog.NewLogger()
			require.NoError(t, err)
			require.NoError(t, logger.ConfigureTargets(cfg, nil))

			// About 1.5 MB, so the file rotates once and both files hold entries
			const count = 1500
			pad := strings.Repeat("x", 1000)
			for i := range count {
				logger.Info("entry", mlog.Int("seq", i), mlog.String("pad", pad))
			}
			require.NoError(t, logger.Shutdown())

			logFile := config.GetLogFileLocation(dir)
			// The backup is compressed after the rotation, in the background
			require.Eventually(t, func() bool {
				backup, ok, err := logBackupBefore(logFile, func() time.Time { return time.Time{} })
				return err == nil && ok && backup.Compressed == compressed
			}, 10*time.Second, 50*time.Millisecond, "no backup found")

			ps := newLogPathTestService(t, dir, func(cfg *model.Config) {
				*cfg.LogSettings.EnableFile = true
				*cfg.LogSettings.FileLocation = dir
			})
			ps.logger = mlog.CreateConsoleTestLogger(t)

			lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, count, &model.LogFilter{})
			require.Nil(t, appErr)
			require.Len(t, lines, count)
			for i, line := range lines {
				var entry struct {
					Seq int `json:"seq"`
				}
				require.NoError(t, json.Unmarshal([]byte(line), &entry))
				require.Equal(t, i, entry.Seq)
			}
		})
	}
}
