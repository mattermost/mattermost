// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path"
	"slices"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

// logDownloadBufferSize is how much of the log file a download reads, and of its output buffers, at a time.
const logDownloadBufferSize = 64 * 1024

// logUploadDir is the file store directory nodes upload their log file to for another node to stream.
const logUploadDir = "server_logs_tmp"

// LogUploadDir returns the file store directory UploadLogFile writes to for uploadID.
func LogUploadDir(uploadID string) string {
	return path.Join(logUploadDir, uploadID)
}

// LogUploadPath returns the file store path UploadLogFile writes to for uploadID.
func LogUploadPath(uploadID string) string {
	return path.Join(LogUploadDir(uploadID), config.LogFilename)
}

// WriteLogFile writes this node's log file to w: the whole file when logFilter filters no entries,
// otherwise every line that matches it, byte for byte and in file order. It reads the file forward
// through a fixed-size buffer, with no scan budget, until the end or until rctx's context is done.
//
// A line that isn't JSON, as written when LogSettings.FileJson is off, has no level, timestamp or
// fields to match. It's kept only when the filter has none of those, and it contains the search
// term, if any, ignoring case.
func (ps *PlatformService) WriteLogFile(rctx request.CTX, w io.Writer, logFilter *model.LogFilter) error {
	logFile, err := ps.getLogFilePath(rctx)
	if err != nil {
		return err
	}

	ps.Log().Flush()

	file, err := os.Open(logFile)
	if err != nil {
		return errors.Wrapf(err, "failed to open the log file at path %s", logFile)
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return errors.Wrapf(err, "failed to read the size of the log file at path %s", logFile)
	}

	ctx := rctx.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	// The server keeps writing to the file, so only the bytes its size was taken from are read.
	src := &contextReader{ctx: ctx, r: io.NewSectionReader(file, 0, stat.Size())}

	if !logFilter.FiltersEntries() {
		_, err = io.CopyBuffer(w, src, make([]byte, logDownloadBufferSize))
		return err
	}

	matcher := newLogMatcher(logFilter)
	reader := bufio.NewReaderSize(src, logDownloadBufferSize)
	writer := bufio.NewWriterSize(w, logDownloadBufferSize)
	var line []byte
	for {
		line, err = readLogLine(reader, line[:0])
		if len(line) > 0 && matcher.matches(bytes.TrimRight(line, "\r\n")) {
			if _, writeErr := writer.Write(line); writeErr != nil {
				return writeErr
			}
		}
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}
	}

	return writer.Flush()
}

// UploadLogFile writes this node's log file, filtered as WriteLogFile filters it, to
// LogUploadPath(uploadID) in the file store, for the node that asked for it to stream from there.
// The file streams through a pipe, so memory doesn't grow with its size.
func (ps *PlatformService) UploadLogFile(rctx request.CTX, uploadID string, logFilter *model.LogFilter) error {
	if !model.IsValidId(uploadID) {
		return errors.Errorf("invalid log upload id %q", uploadID)
	}

	ctx := rctx.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(ps.WriteLogFile(rctx, pw, logFilter))
	}()

	_, err := filestore.TryWriteFileContext(ctx, ps.FileBackend(), pr, LogUploadPath(uploadID))
	// Unblocks WriteLogFile when the file store stopped reading before the end
	pr.CloseWithError(err)
	return err
}

// readLogLine appends the next line of r, with its line break when it has one, to buf.
func readLogLine(r *bufio.Reader, buf []byte) ([]byte, error) {
	for {
		chunk, err := r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if err != bufio.ErrBufferFull {
			return buf, err
		}
	}
}

// contextReader fails reads once ctx is done, so that a scan stops when its request is cancelled.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// logMatcher reports whether a log line matches a LogFilter, as GetLogsSkipSend matches entries,
// with what can be worked out from the filter done once for every line of a download.
type logMatcher struct {
	filter   *model.LogFilter
	search   *logSearch
	fields   *logFields
	hasDates bool
	dateFrom time.Time
	dateTo   time.Time

	// A line that isn't JSON has no level, timestamp or fields to match
	keepsPlain bool

	// Each level as written in a JSON string. A line with none of them and no escape can't have one.
	quotedLevels [][]byte
}

func newLogMatcher(logFilter *model.LogFilter) *logMatcher {
	m := &logMatcher{
		filter:   logFilter,
		search:   newLogSearch(logFilter),
		fields:   newLogFields(logFilter),
		hasDates: logFilter.DateFrom != "" || logFilter.DateTo != "",
	}
	m.dateFrom, m.dateTo = logFilterDateBounds(logFilter)
	m.keepsPlain = len(logFilter.LogLevels) == 0 && !m.hasDates && m.fields == nil
	for _, level := range logFilter.LogLevels {
		m.quotedLevels = append(m.quotedLevels, []byte(`"`+level+`"`))
	}
	return m
}

// rejectsLevelRaw reports whether the line's raw bytes show its level can't be one of the filter's.
func (m *logMatcher) rejectsLevelRaw(line []byte) bool {
	return len(m.quotedLevels) > 0 && bytes.IndexByte(line, '\\') < 0 &&
		!slices.ContainsFunc(m.quotedLevels, func(level []byte) bool { return bytes.Contains(line, level) })
}

// matches reports whether line, without its line break, matches the filter.
func (m *logMatcher) matches(line []byte) bool {
	if m.search.rejectsRaw(line) || m.fields.rejectsRaw(line) {
		return false
	}
	// Neither a JSON entry with another level nor a plain-text line, which a level filter drops, can match
	if m.rejectsLevelRaw(line) {
		return false
	}

	var entry *model.LogEntry
	if json.Unmarshal(line, &entry) != nil || entry == nil {
		return m.keepsPlain && (m.search == nil || containsFold(line, m.search.term))
	}

	if isLogFilteredByLevel(m.filter, entry) || m.isFilteredByDate(entry) {
		return false
	}
	return !isLogFilteredByContent(m.search, m.fields, line)
}

// isFilteredByDate reports whether the entry was logged outside the filter's dates. An entry whose
// timestamp doesn't parse is kept, as isLogFilteredByDate keeps it.
func (m *logMatcher) isFilteredByDate(entry *model.LogEntry) bool {
	if !m.hasDates {
		return false
	}
	timestamp, ok := logEntryTimestamp(entry)
	return ok && (timestamp.Before(m.dateFrom) || timestamp.After(m.dateTo))
}
