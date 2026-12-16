// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/retrylayer"
)

// TestSaveMultipleRetriesInsertAfterDeadlock runs the real SqlPostStore.SaveMultiple
// through RetryLayerPostStore.Save. The database driver fails the first Posts
// insert with PostgreSQL 40P01 after PreSave has assigned an ID, then accepts
// the next insert.
func TestSaveMultipleRetriesInsertAfterDeadlock(t *testing.T) {
	script := &deadlockScriptDriver{}
	db := openDeadlockScriptDB(t, script)
	t.Cleanup(func() { _ = db.Close() })

	driverName := model.DatabaseDriverPostgres
	timeout := 30
	trace := false
	ss := &SqlStore{
		settings: &model.SqlSettings{
			DriverName:   &driverName,
			QueryTimeout: &timeout,
			Trace:        &trace,
		},
	}
	ss.SetMasterX(db)

	postStore := newSqlPostStore(ss, nil).(*SqlPostStore)
	postStore.maxPostSizeOnce.Do(func() {
		postStore.maxPostSizeCached = model.PostMessageMaxRunesV2
	})
	ss.stores.post = postStore

	layer := retrylayer.New(ss)
	post := &model.Post{
		UserId:    model.NewId(),
		ChannelId: model.NewId(),
		Message:   "plain text",
	}
	require.Empty(t, post.Id)

	saved, err := layer.Post().Save(request.TestContext(t), post)

	attempts := script.insertAttempts()
	stored := script.storedIDs()
	var invalid *store.ErrInvalidInput
	returnedInvalidInput := errors.As(err, &invalid)
	secondReachedInsert := len(attempts) >= 2

	if err != nil || len(stored) != 1 || !secondReachedInsert {
		t.Fatalf("Save err=%v\ninsert attempts=%d stored=%d\nsecond attempt reached insert=%v\nsecond attempt returned ErrInvalidInput=%v\nattempts=%+v\nqueries=%q",
			err, len(attempts), len(stored), secondReachedInsert, returnedInvalidInput, attempts, script.queries())
	}
	require.Equal(t, attempts[1].id, saved.Id)
	require.NotEqual(t, attempts[0].id, attempts[1].id)
	require.Equal(t, "40P01", attempts[0].code)
	require.Empty(t, attempts[1].code)
}

var deadlockScriptSeq atomic.Int64

func openDeadlockScriptDB(t *testing.T, script *deadlockScriptDriver) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("deadlock-script-%d", deadlockScriptSeq.Add(1))
	sql.Register(name, script)
	db, err := sql.Open(name, "")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	return db
}

type insertAttempt struct {
	id   string
	code string
}

// deadlockScriptDriver is a database/sql driver. The first INSERT INTO Posts
// returns pq 40P01. Every later statement, including the next insert, succeeds.
type deadlockScriptDriver struct {
	mu       sync.Mutex
	inserts  int
	attempts []insertAttempt
	stored   []string
	seen     []string
}

func (d *deadlockScriptDriver) Open(name string) (driver.Conn, error) {
	return &deadlockScriptConn{d: d}, nil
}

func (d *deadlockScriptDriver) insertAttempts() []insertAttempt {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]insertAttempt, len(d.attempts))
	copy(out, d.attempts)
	return out
}

func (d *deadlockScriptDriver) storedIDs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, len(d.stored))
	copy(out, d.stored)
	return out
}

func (d *deadlockScriptDriver) queries() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, len(d.seen))
	copy(out, d.seen)
	return out
}

type deadlockScriptConn struct {
	d *deadlockScriptDriver
}

func (c *deadlockScriptConn) Prepare(query string) (driver.Stmt, error) {
	return nil, errors.New("deadlock script driver: prepared statements are not used")
}

func (c *deadlockScriptConn) Close() error { return nil }

func (c *deadlockScriptConn) Begin() (driver.Tx, error) {
	return deadlockScriptTx{}, nil
}

func (c *deadlockScriptConn) CheckNamedValue(nv *driver.NamedValue) error {
	switch v := nv.Value.(type) {
	case nil, string, int64, float64, bool, []byte, time.Time:
		return nil
	case *string:
		if v == nil {
			nv.Value = nil
		} else {
			nv.Value = *v
		}
		return nil
	default:
		return driver.ErrSkip
	}
}

func (c *deadlockScriptConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.d.mu.Lock()
	defer c.d.mu.Unlock()
	c.d.seen = append(c.d.seen, query)

	if !strings.Contains(strings.ToLower(query), "insert into posts") {
		return driver.RowsAffected(1), nil
	}

	id := ""
	if len(args) > 0 {
		id, _ = args[0].Value.(string)
	}
	c.d.inserts++
	if c.d.inserts == 1 {
		c.d.attempts = append(c.d.attempts, insertAttempt{id: id, code: "40P01"})
		return nil, &pq.Error{Code: "40P01", Message: "deadlock detected"}
	}
	c.d.attempts = append(c.d.attempts, insertAttempt{id: id})
	c.d.stored = append(c.d.stored, id)
	return driver.RowsAffected(1), nil
}

type deadlockScriptTx struct{}

func (deadlockScriptTx) Commit() error   { return nil }
func (deadlockScriptTx) Rollback() error { return nil }
