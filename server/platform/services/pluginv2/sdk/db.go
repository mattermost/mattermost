// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"
)

// StableDB is the Plugin v2 Go SDK stable-handle *sql.DB connector:
//   - Watches a 0600 DSN file via fsnotify and hot-reloads credentials without restarting the plugin (S14, GC5 #6).
//   - Exposes Primary(), Replica() (falls back to Primary), Session(), AssertOwnerBeforeDDL() (S3, S13), and schema-salted Lock().
type StableDB struct {
	dsnFile        string
	driverName     string
	isolationLevel string // "isolated" | "shared" | "none"

	primary   atomic.Pointer[sql.DB]
	replica   atomic.Pointer[sql.DB]
	watcher   *fsnotify.Watcher
	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
	mu        sync.Mutex
	oldDBs    []*sql.DB
}

func OpenStableDB(driverName, dsnFile, isolationLevel string) (*StableDB, error) {
	s := &StableDB{
		dsnFile:        dsnFile,
		driverName:     driverName,
		isolationLevel: isolationLevel,
		stopCh:         make(chan struct{}),
		doneCh:         make(chan struct{}),
	}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := w.Add(filepath.Dir(dsnFile)); err != nil {
		_ = w.Close()
		return nil, err
	}
	s.watcher = w
	go s.watchLoop()
	return s, nil
}

// Reload reads the 0600 DSN file and atomically swaps the active primary *sql.DB handle.
func (s *StableDB) Reload() error {
	raw, err := os.ReadFile(s.dsnFile)
	if err != nil {
		return err
	}
	dsn := strings.TrimSpace(string(raw))
	if dsn == "" {
		return errors.New("sdk/db: empty DSN file")
	}
	nextDB, err := sql.Open(s.driverName, dsn)
	if err != nil {
		return err
	}
	if err := nextDB.Ping(); err != nil {
		_ = nextDB.Close()
		return err
	}
	prev := s.primary.Swap(nextDB)
	if prev != nil {
		s.mu.Lock()
		s.oldDBs = append(s.oldDBs, prev)
		s.mu.Unlock()
	}
	return nil
}

func (s *StableDB) watchLoop() {
	defer close(s.doneCh)
	for {
		select {
		case <-s.stopCh:
			return
		case _, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			_ = s.Reload()
		case _, ok := <-s.watcher.Errors:
			if !ok {
				return
			}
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

// Session executes fn inside a transaction so SET LOCAL (e.g. statement_timeout = 0 for index builds)
// is always transaction-scoped and safe under PgBouncer transaction pooling (GC4 #15).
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

// Lock acquires a schema-salted transactional advisory lock so plugins never collide on lock keys.
func (s *StableDB) Lock(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || ':' || $1, 0))`, name)
	return err
}

// AssertOwnerBeforeDDL verifies current_user == expectedOwner before running migrations (S3),
// skipping the schema-owner check only when isolationLevel == "shared" (S13, GC5 #7).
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
		}
		<-s.doneCh
		if p := s.primary.Load(); p != nil {
			err = p.Close()
		}
		s.mu.Lock()
		for _, old := range s.oldDBs {
			_ = old.Close()
		}
		s.mu.Unlock()
	})
	return err
}
