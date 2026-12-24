// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/errors"
)

const (
	// logBackupTimeFormat and logBackupCompressSuffix name the backups the file log target makes
	// when it rotates a log file: <name>-<local time>.<ext>, compressed to <name>-<local time>.<ext>.gz.
	logBackupTimeFormat     = "2006-01-02T15-04-05.000"
	logBackupCompressSuffix = ".gz"

	// gzipLogWindowSize is how much of a decompressed backup a scan keeps in memory. Reading
	// further back decompresses the backup again from its start.
	gzipLogWindowSize = 4 * 1024 * 1024
)

// newestLogBackup returns the path of the newest backup the file log target made when rotating
// logFile before the time cutoff returns, or of all its backups when it returns zero, or "" when
// there is none. When the backup is still uncompressed next to its compressed copy, as it is while
// being compressed, the uncompressed one is returned.
//
// cutoff is called once the directory has been listed, so a rotation the listing includes is one
// cutoff can see.
func newestLogBackup(logFile string, cutoff func() time.Time) (string, error) {
	dir := filepath.Dir(logFile)
	filename := filepath.Base(logFile)
	ext := filepath.Ext(filename)
	prefix := strings.TrimSuffix(filename, ext) + "-"

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.Wrap(err, "failed to list the log directory")
	}
	before := cutoff()

	var newest string
	var newestTime time.Time
	var newestCompressed bool
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		base, compressed := strings.CutSuffix(name, logBackupCompressSuffix)
		timestamp, ok := strings.CutPrefix(base, prefix)
		if !ok {
			continue
		}
		timestamp, ok = strings.CutSuffix(timestamp, ext)
		if !ok {
			continue
		}
		t, err := time.ParseInLocation(logBackupTimeFormat, timestamp, time.Local)
		if err != nil || (!before.IsZero() && !t.Before(before)) {
			continue
		}

		if newest == "" || t.After(newestTime) || (t.Equal(newestTime) && newestCompressed && !compressed) {
			newest = name
			newestTime = t
			newestCompressed = compressed
		}
	}

	if newest == "" {
		return "", nil
	}
	return filepath.Join(dir, newest), nil
}

// logReader is an open log file's contents.
type logReader interface {
	io.ReaderAt
	io.Closer
}

// logBackupCutoff returns the time a backup must have been made before to precede the log file a
// scan opened at opened, whose info was taken from the open file, or zero when any backup can.
// Backups listed before it is called are covered: had one of them been made from the file the
// scan opened, logFile would no longer be that file.
//
// While logFile is still the file the scan opened, every backup precedes it. Once the file has
// been rotated, it is a backup itself, made no earlier than opened. Backup names keep the time to
// the millisecond, truncated, so backups named in opened's millisecond or later are excluded. That
// only excludes the backup that precedes it when that one was also made in that millisecond, and
// the file has been rotated again during the scan.
func logBackupCutoff(logFile string, opened time.Time, info os.FileInfo) time.Time {
	if current, err := os.Stat(logFile); err == nil && os.SameFile(info, current) {
		return time.Time{}
	}
	return opened.Truncate(time.Millisecond)
}

// openLogBackup opens the backup at path and returns a reader of its contents, which the caller
// must close, and how many bytes they hold, not counting a trailing '\n'. A compressed backup is
// decompressed as it is read, and limit is called with the number of bytes decompressed so far
// while doing so. Reading an uncompressed backup doesn't call limit.
func openLogBackup(path string, limit func(work int64) error) (logReader, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}

	var r logReader = file
	var size int64
	if strings.HasSuffix(path, logBackupCompressSuffix) {
		gz := &gzipLogReaderAt{file: file, window: gzipLogWindowSize, limit: limit}
		err = gz.fill(-1, 0)
		r, size = gz, gz.size
	} else {
		var stat os.FileInfo
		stat, err = file.Stat()
		if stat != nil {
			size = stat.Size()
		}
	}
	if err != nil {
		file.Close()
		return nil, 0, err
	}

	return r, logContentSize(r, size), nil
}

// logContentSize returns the size of a log file's contents, less its trailing '\n' when it has one.
func logContentSize(r io.ReaderAt, size int64) int64 {
	if size > 0 {
		var b [1]byte
		if _, err := r.ReadAt(b[:], size-1); err == nil && b[0] == '\n' {
			size--
		}
	}
	return size
}

// gzipLogReaderAt reads a gzipped log file at any offset of its decompressed contents. It keeps
// the last window decompressed bytes up to the end of the latest read in memory, so reading a
// file backwards decompresses it from its start once per window rather than once per read.
type gzipLogReaderAt struct {
	file   *os.File
	window int
	// limit is called with work after each read from the decompressor, and the read fails with
	// the error it returns.
	limit func(work int64) error

	// size is the decompressed size, known once the whole file has been decompressed.
	size int64
	// data holds the decompressed bytes [start, start+len(data)).
	data  []byte
	start int64
	buf   []byte
	// work is how many bytes have been decompressed, over every pass.
	work int64
}

func (g *gzipLogReaderAt) Close() error {
	return g.file.Close()
}

func (g *gzipLogReaderAt) ReadAt(p []byte, off int64) (int, error) {
	end := off + int64(len(p))
	if off < 0 || end > g.size {
		return 0, io.ErrUnexpectedEOF
	}
	if off < g.start || end > g.start+int64(len(g.data)) {
		if err := g.fill(end, len(p)); err != nil {
			return 0, err
		}
	}

	return copy(p, g.data[off-g.start:]), nil
}

// fill decompresses the file from its start up to end, or to its end when end is negative, and
// keeps the last max(window, keep) bytes in data.
func (g *gzipLogReaderAt) fill(end int64, keep int) error {
	keep = max(keep, g.window)
	// Each time buf fills, its last keep bytes are moved to its start, so a buffer twice that
	// moves each decompressed byte at most once.
	if cap(g.buf) < 2*keep {
		g.buf = make([]byte, 0, 2*keep)
	}
	buf := g.buf[:0]
	g.data = nil

	zr, err := gzip.NewReader(io.NewSectionReader(g.file, 0, 1<<62))
	if err != nil {
		return errors.Wrap(err, "failed to read the compressed log file")
	}
	defer zr.Close()

	var pos int64
	for end < 0 || pos < end {
		if len(buf) == cap(buf) {
			buf = buf[:copy(buf, buf[len(buf)-keep:])]
		}
		read := buf[len(buf):cap(buf)]
		if end >= 0 {
			read = read[:min(int64(len(read)), end-pos)]
		}

		n, err := zr.Read(read)
		buf = buf[:len(buf)+n]
		pos += int64(n)
		g.work += int64(n)
		if err == io.EOF {
			if end >= 0 && pos < end {
				return io.ErrUnexpectedEOF
			}
			break
		} else if err != nil {
			return errors.Wrap(err, "failed to read the compressed log file")
		}
		if g.limit != nil {
			if err := g.limit(g.work); err != nil {
				return err
			}
		}
	}

	if end < 0 {
		g.size = pos
	}
	g.buf = buf
	g.data = buf[max(0, len(buf)-keep):]
	g.start = pos - int64(len(g.data))
	return nil
}
