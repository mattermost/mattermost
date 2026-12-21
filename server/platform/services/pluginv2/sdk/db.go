// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	EnvPluginPoolDivisor = "MM_PLUGIN_POOL_DIVISOR"
	EnvPluginDBConnLimit = "MM_PLUGIN_DB_CONN_LIMIT"

	defaultAggregateConns  = 16
	defaultMaxOpenConns    = 4
	defaultMaxIdleConns    = 2
	defaultConnMaxLifetime = 5 * time.Minute
	reloadRetryBaseDelay   = 100 * time.Millisecond
	reloadRetryMaxDelay    = 5 * time.Second
)

func resolveDefaultPoolLimits() (maxOpen, maxIdle int) {
	divisorRaw := strings.TrimSpace(os.Getenv(EnvPluginPoolDivisor))
	if divisorRaw == "" {
		return defaultMaxOpenConns, defaultMaxIdleConns
	}
	divisor, err := strconv.Atoi(divisorRaw)
	if err != nil || divisor <= 0 {
		return defaultMaxOpenConns, defaultMaxIdleConns
	}

	aggregate := defaultAggregateConns
	if limitRaw := strings.TrimSpace(os.Getenv(EnvPluginDBConnLimit)); limitRaw != "" {
		if parsed, parseErr := strconv.Atoi(limitRaw); parseErr == nil && parsed > 0 {
			aggregate = parsed
		}
	}

	maxOpen = aggregate / divisor
	if maxOpen < 1 {
		maxOpen = 1
	}
	maxIdle = maxOpen / 2
	if maxIdle < 1 {
		maxIdle = 1
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	return maxOpen, maxIdle
}

type dsnState struct {
	dsn          string
	subConnector driver.Connector
	gen          int64
}

// rotatingConnector implements database/sql/driver.Connector so StableDB exposes a single
// long-lived *sql.DB handle across credential rotations. Connections opened under an older
// generation finish their in-flight query/transaction and are rejected on return/reuse via
// driver.Validator and driver.SessionResetter.
type rotatingConnector struct {
	drv        driver.Driver
	generation atomic.Int64
	state      atomic.Pointer[dsnState]
}

func (c *rotatingConnector) Driver() driver.Driver {
	return c.drv
}

func (c *rotatingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	st := c.state.Load()
	if st == nil {
		return nil, errors.New("sdk/db: connector has no active DSN")
	}
	inner, err := connectWithState(ctx, c.drv, st)
	if err != nil {
		return nil, err
	}
	return &versionedConn{
		inner:  inner,
		parent: c,
		gen:    st.gen,
	}, nil
}

func connectWithState(ctx context.Context, drv driver.Driver, st *dsnState) (driver.Conn, error) {
	if st.subConnector != nil {
		return st.subConnector.Connect(ctx)
	}
	return drv.Open(st.dsn)
}

type versionedConn struct {
	inner  driver.Conn
	parent *rotatingConnector
	gen    int64
}

func (v *versionedConn) Prepare(query string) (driver.Stmt, error) {
	return v.inner.Prepare(query)
}

func (v *versionedConn) Close() error {
	return v.inner.Close()
}

func (v *versionedConn) Begin() (driver.Tx, error) {
	return v.inner.Begin()
}

// IsValid implements driver.Validator. Returning false when the DSN generation has advanced
// tells database/sql to discard the connection instead of putting it back in the idle pool.
func (v *versionedConn) IsValid() bool {
	if v.gen != v.parent.generation.Load() {
		return false
	}
	if val, ok := v.inner.(driver.Validator); ok {
		return val.IsValid()
	}
	return true
}

// ResetSession implements driver.SessionResetter. Returning driver.ErrBadConn when the
// generation has advanced causes database/sql to transparently reconnect using the new DSN.
func (v *versionedConn) ResetSession(ctx context.Context) error {
	if v.gen != v.parent.generation.Load() {
		return driver.ErrBadConn
	}
	if sr, ok := v.inner.(driver.SessionResetter); ok {
		return sr.ResetSession(ctx)
	}
	return nil
}

func (v *versionedConn) Ping(ctx context.Context) error {
	if p, ok := v.inner.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (v *versionedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if pc, ok := v.inner.(driver.ConnPrepareContext); ok {
		return pc.PrepareContext(ctx, query)
	}
	return v.inner.Prepare(query)
}

func (v *versionedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if bt, ok := v.inner.(driver.ConnBeginTx); ok {
		return bt.BeginTx(ctx, opts)
	}
	if opts.Isolation != 0 || opts.ReadOnly {
		return nil, errors.New("sdk/db: driver does not support non-default transaction options")
	}
	return v.inner.Begin()
}

func (v *versionedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if ec, ok := v.inner.(driver.ExecerContext); ok {
		return ec.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (v *versionedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if qc, ok := v.inner.(driver.QueryerContext); ok {
		return qc.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (v *versionedConn) CheckNamedValue(nv *driver.NamedValue) error {
	if nvc, ok := v.inner.(driver.NamedValueChecker); ok {
		return nvc.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

type StableDB struct {
	dsnFile        string
	driverName     string
	isolationLevel string

	connector   *rotatingConnector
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
	maxOpen, maxIdle := resolveDefaultPoolLimits()
	s := &StableDB{
		dsnFile:         dsnFile,
		driverName:      driverName,
		isolationLevel:  isolationLevel,
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
		maxOpenConns:    maxOpen,
		maxIdleConns:    maxIdle,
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

func (s *StableDB) buildStateAndProbe(dsn string) (*dsnState, driver.Driver, error) {
	var drv driver.Driver
	if s.connector != nil {
		drv = s.connector.drv
	} else {
		probeDB, err := sql.Open(s.driverName, dsn)
		if err != nil {
			return nil, nil, err
		}
		drv = probeDB.Driver()
		_ = probeDB.Close()
	}

	st := &dsnState{dsn: dsn}
	if dc, ok := drv.(driver.DriverContext); ok {
		sub, err := dc.OpenConnector(dsn)
		if err != nil {
			return nil, nil, err
		}
		st.subConnector = sub
	}

	probeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := connectWithState(probeCtx, drv, st)
	if err != nil {
		return nil, nil, err
	}
	if pinger, ok := conn.(driver.Pinger); ok {
		if pingErr := pinger.Ping(probeCtx); pingErr != nil {
			_ = conn.Close()
			return nil, nil, pingErr
		}
	}
	_ = conn.Close()
	return st, drv, nil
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

	nextState, drv, err := s.buildStateAndProbe(dsn)
	if err != nil {
		s.lastReloadErr = err
		return err
	}

	if s.connector == nil {
		s.connector = &rotatingConnector{drv: drv}
	}
	nextState.gen = s.connector.generation.Add(1)
	s.connector.state.Store(nextState)

	if cur := s.primary.Load(); cur == nil {
		db := sql.OpenDB(s.connector)
		db.SetMaxOpenConns(s.maxOpenConns)
		db.SetMaxIdleConns(s.maxIdleConns)
		db.SetConnMaxLifetime(s.connMaxLifetime)
		s.primary.Store(db)
	} else {
		// Flush idle connections from the previous generation immediately so tight role
		// conn_limit pools do not hit SQLSTATE 53300 while checked-out queries drain naturally.
		cur.SetMaxIdleConns(0)
		cur.SetMaxIdleConns(s.maxIdleConns)
	}

	s.lastDSNHash = hash
	s.hasDSN = true
	s.lastReloadErr = nil
	s.reloadCount.Add(1)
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
