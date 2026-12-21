// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	defaultMaxOpenConns    = 4
	defaultMaxIdleConns    = 2
	defaultConnMaxLifetime = 5 * time.Minute
	reloadRetryBaseDelay   = 100 * time.Millisecond
	reloadRetryMaxDelay    = 5 * time.Second
)

type StableDB struct {
	dsnFile        string
	driverName     string
	isolationLevel string

	primary     atomic.Pointer[sql.DB]
	replica     atomic.Pointer[sql.DB]
	reloadCount atomic.Int64
	watcher     *fsnotify.Watcher
	stopCh      chan struct{}
	doneCh      chan struct{}
	closeOnce   sync.Once

	reloadMu        sync.Mutex
	hasDSN          bool
	lastDSNHash     [32]byte
	lastReloadErr   error
	onReloadErr     func(error)
	maxOpenConns    int
	maxIdleConns    int
	connMaxLifetime time.Duration
}

func OpenStableDB(driverName, dsnFile, isolationLevel string) (*StableDB, error) {
	s := &StableDB{
		dsnFile:         dsnFile,
		driverName:      driverName,
		isolationLevel:  isolationLevel,
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
		maxOpenConns:    defaultMaxOpenConns,
		maxIdleConns:    defaultMaxIdleConns,
		connMaxLifetime: defaultConnMaxLifetime,
	}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := w.Add(filepath.Dir(dsnFile)); err != nil {
		_ = w.Close()
		_ = s.Close()
		return nil, err
	}
	s.watcher = w
	go s.watchLoop()
	return s, nil
}

func (s *StableDB) SetPoolLimits(maxOpen, maxIdle int, maxLifetime time.Duration) {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	if maxOpen > 0 {
		s.maxOpenConns = maxOpen
	}
	if maxIdle >= 0 {
		s.maxIdleConns = maxIdle
	}
	if maxLifetime > 0 {
		s.connMaxLifetime = maxLifetime
	}
	if cur := s.primary.Load(); cur != nil {
		cur.SetMaxOpenConns(s.maxOpenConns)
		cur.SetMaxIdleConns(s.maxIdleConns)
		cur.SetConnMaxLifetime(s.connMaxLifetime)
	}
}

func (s *StableDB) SetReloadErrorHandler(fn func(error)) {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	s.onReloadErr = fn
}

func (s *StableDB) LastReloadError() error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	return s.lastReloadErr
}

func (s *StableDB) ReloadCount() int64 {
	return s.reloadCount.Load()
}

func (s *StableDB) Reload() error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	raw, err := os.ReadFile(s.dsnFile)
	if err != nil {
		s.lastReloadErr = err
		return err
	}
	dsn := strings.TrimSpace(string(raw))
	if dsn == "" {
		err = errors.New("sdk/db: empty DSN file")
		s.lastReloadErr = err
		return err
	}

	hash := sha256.Sum256([]byte(dsn))
	if s.hasDSN && hash == s.lastDSNHash {
		s.lastReloadErr = nil
		return nil
	}

	nextDB, err := sql.Open(s.driverName, dsn)
	if err != nil {
		s.lastReloadErr = err
		return err
	}
	nextDB.SetMaxOpenConns(s.maxOpenConns)
	nextDB.SetMaxIdleConns(s.maxIdleConns)
	nextDB.SetConnMaxLifetime(s.connMaxLifetime)

	if err := nextDB.Ping(); err != nil {
		_ = nextDB.Close()
		s.lastReloadErr = err
		return err
	}

	prev := s.primary.Swap(nextDB)
	s.lastDSNHash = hash
	s.hasDSN = true
	s.lastReloadErr = nil
	s.reloadCount.Add(1)

	if prev != nil {
		_ = prev.Close()
	}
	return nil
}

func (s *StableDB) reportReloadErr(err error) {
	s.reloadMu.Lock()
	cb := s.onReloadErr
	s.reloadMu.Unlock()
	if cb != nil {
		cb(err)
	}
}

func (s *StableDB) watchLoop() {
	defer close(s.doneCh)
	var retryTimer *time.Timer
	var retryCh <-chan time.Time
	backoff := reloadRetryBaseDelay

	stopRetry := func() {
		if retryTimer != nil {
			if !retryTimer.Stop() {
				select {
				case <-retryTimer.C:
				default:
				}
			}
			retryTimer = nil
			retryCh = nil
		}
		backoff = reloadRetryBaseDelay
	}
	defer stopRetry()

	tryReload := func() {
		if err := s.Reload(); err != nil {
			s.reportReloadErr(err)
			if retryTimer == nil {
				retryTimer = time.NewTimer(backoff)
			} else {
				retryTimer.Reset(backoff)
			}
			retryCh = retryTimer.C
			if backoff < reloadRetryMaxDelay {
				backoff *= 2
				if backoff > reloadRetryMaxDelay {
					backoff = reloadRetryMaxDelay
				}
			}
			return
		}
		stopRetry()
	}

	for {
		select {
		case <-s.stopCh:
			return
		case _, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			tryReload()
		case <-retryCh:
			retryCh = nil
			tryReload()
		case err, ok := <-s.watcher.Errors:
			if !ok {
				return
			}
			s.reportReloadErr(err)
		}
	}
}

func (s *StableDB) Primary() *sql.DB {
	return s.primary.Load()
}

func (s *StableDB) Replica() *sql.DB {
	if r := s.replica.Load(); r != nil {
		return r
	}
	return s.primary.Load()
}

func (s *StableDB) Session(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.Primary().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *StableDB) Lock(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || ':' || $1, 0))`, name)
	return err
}

func (s *StableDB) AssertOwnerBeforeDDL(ctx context.Context, expectedOwner string) error {
	if s.isolationLevel == "shared" {
		return nil
	}
	var cur string
	if err := s.Primary().QueryRowContext(ctx, `SELECT current_user`).Scan(&cur); err != nil {
		return err
	}
	if cur != expectedOwner {
		return fmt.Errorf("sdk/db: pre-DDL owner mismatch: current_user=%q expected=%q", cur, expectedOwner)
	}
	return nil
}

func (s *StableDB) Close() error {
	var err error
	s.closeOnce.Do(func() {
		close(s.stopCh)
		if s.watcher != nil {
			_ = s.watcher.Close()
			<-s.doneCh
		}
		s.reloadMu.Lock()
		defer s.reloadMu.Unlock()
		if p := s.primary.Swap(nil); p != nil {
			err = p.Close()
		}
	})
	return err
}
