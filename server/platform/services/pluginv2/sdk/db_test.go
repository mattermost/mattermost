// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// rotatingTestDriver tracks which DSN served each query, counts closed connections,
// and lets a test pause a query mid-flight to prove StableDB rotation never invalidates
// the *sql.DB handle or aborts an in-flight query.
var registerRotatingTestDriverOnce sync.Once

type rotatingTestControl struct {
	mu           sync.Mutex
	inFlightGate chan struct{}
	queryStarted chan struct{}
	closedCount  atomic.Int64
}

var rotatingCtrl = &rotatingTestControl{}

type rotatingTestDriver struct{}

func (rotatingTestDriver) Open(dsn string) (driver.Conn, error) {
	return &rotatingTestConn{dsn: dsn}, nil
}

type rotatingTestConn struct {
	dsn    string
	closed atomic.Bool
}

func (c *rotatingTestConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (c *rotatingTestConn) Begin() (driver.Tx, error)           { return rotatingTestTx{}, nil }
func (c *rotatingTestConn) Ping(context.Context) error          { return nil }

func (c *rotatingTestConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		rotatingCtrl.closedCount.Add(1)
	}
	return nil
}

func (c *rotatingTestConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if query == "SELECT slow_dsn" {
		rotatingCtrl.mu.Lock()
		started := rotatingCtrl.queryStarted
		gate := rotatingCtrl.inFlightGate
		rotatingCtrl.mu.Unlock()
		if started != nil {
			close(started)
		}
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	if c.closed.Load() {
		return nil, driver.ErrBadConn
	}
	return &singleStringRows{val: c.dsn}, nil
}

type rotatingTestTx struct{}

func (rotatingTestTx) Commit() error   { return nil }
func (rotatingTestTx) Rollback() error { return nil }

type singleStringRows struct {
	val  string
	done bool
}

func (r *singleStringRows) Columns() []string { return []string{"dsn"} }
func (r *singleStringRows) Close() error      { return nil }
func (r *singleStringRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	dest[0] = r.val
	r.done = true
	return nil
}

func registerRotatingTestDriver() {
	registerRotatingTestDriverOnce.Do(func() {
		sql.Register("sdk_rotating_test", rotatingTestDriver{})
	})
}

func TestStableDB_SinglePoolHandle_PreservesInFlightQueriesAcrossRotation(t *testing.T) {
	registerRotatingTestDriver()

	dsnFile := filepath.Join(t.TempDir(), "plugin.dsn")
	require.NoError(t, WriteDSNFile0600(dsnFile, "dsn://slot-a"))

	sdb, err := OpenStableDB("sdk_rotating_test", dsnFile, "isolated")
	require.NoError(t, err)
	defer func() { _ = sdb.Close() }()

	// Caller caches the *sql.DB pointer (e.g., inside sqlx/gorm/squirrel wrapper).
	cachedDB := sdb.Primary()
	require.NotNil(t, cachedDB)

	ctx := context.Background()
	var got string
	require.NoError(t, cachedDB.QueryRowContext(ctx, "SELECT dsn").Scan(&got))
	require.Equal(t, "dsn://slot-a", got)

	// Start a slow in-flight query on cachedDB using slot-a.
	started := make(chan struct{})
	gate := make(chan struct{})
	rotatingCtrl.mu.Lock()
	rotatingCtrl.queryStarted = started
	rotatingCtrl.inFlightGate = gate
	rotatingCtrl.mu.Unlock()
	defer func() {
		rotatingCtrl.mu.Lock()
		rotatingCtrl.queryStarted = nil
		rotatingCtrl.inFlightGate = nil
		rotatingCtrl.mu.Unlock()
	}()

	inFlightRes := make(chan string, 1)
	inFlightErr := make(chan error, 1)
	go func() {
		var dsn string
		qErr := cachedDB.QueryRowContext(ctx, "SELECT slow_dsn").Scan(&dsn)
		inFlightErr <- qErr
		inFlightRes <- dsn
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight query did not start")
	}

	// Rotate DSN to slot-b WHILE the slot-a query is mid-flight!
	require.NoError(t, WriteDSNFile0600(dsnFile, "dsn://slot-b"))
	require.NoError(t, sdb.Reload())

	// Primary() MUST return the exact same *sql.DB pointer (no pointer swap).
	require.Same(t, cachedDB, sdb.Primary())

	// Concurrent query on the SAME cachedDB handle must immediately dial slot-b.
	require.NoError(t, cachedDB.QueryRowContext(ctx, "SELECT dsn").Scan(&got))
	require.Equal(t, "dsn://slot-b", got)

	// Release the in-flight query: it must complete cleanly without ErrConnDone / closed pool errors.
	closedBeforeRelease := rotatingCtrl.closedCount.Load()
	close(gate)
	require.NoError(t, <-inFlightErr)
	require.Equal(t, "dsn://slot-a", <-inFlightRes)

	// Once returned to the pool, versionedConn.IsValid() returns false so the old connection is closed.
	require.Eventually(t, func() bool {
		return rotatingCtrl.closedCount.Load() > closedBeforeRelease
	}, time.Second, 10*time.Millisecond)

	// Subsequent queries continue using slot-b through the original cachedDB handle.
	for i := 0; i < 5; i++ {
		require.NoError(t, cachedDB.QueryRowContext(ctx, "SELECT dsn").Scan(&got))
		require.Equal(t, "dsn://slot-b", got)
	}
}

func TestStableDB_PoolDivisorEnv(t *testing.T) {
	registerRotatingTestDriver()

	tests := []struct {
		name        string
		divisor     string
		connLimit   string
		wantMaxOpen int
		wantMaxIdle int
	}{
		{"UnsetUsesDefault", "", "", defaultMaxOpenConns, defaultMaxIdleConns},
		{"InvalidDivisorUsesDefault", "not-a-number", "", defaultMaxOpenConns, defaultMaxIdleConns},
		{"ZeroDivisorUsesDefault", "0", "", defaultMaxOpenConns, defaultMaxIdleConns},
		{"Divisor2WithDefaultAggregate", "2", "", 8, 4},
		{"Divisor4WithDefaultAggregate", "4", "", 4, 2},
		{"Divisor32ClampsTo1", "32", "", 1, 1},
		{"CustomAggregateWithDivisor4", "4", "40", 10, 5},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvPluginPoolDivisor, tc.divisor)
			t.Setenv(EnvPluginDBConnLimit, tc.connLimit)

			maxOpen, maxIdle := resolveDefaultPoolLimits()
			require.Equal(t, tc.wantMaxOpen, maxOpen)
			require.Equal(t, tc.wantMaxIdle, maxIdle)

			dsnFile := filepath.Join(t.TempDir(), "plugin.dsn")
			require.NoError(t, WriteDSNFile0600(dsnFile, "dsn://pool-test"))
			sdb, err := OpenStableDB("sdk_rotating_test", dsnFile, "isolated")
			require.NoError(t, err)
			defer func() { _ = sdb.Close() }()
			require.Equal(t, tc.wantMaxOpen, sdb.Primary().Stats().MaxOpenConnections)
		})
	}
}
