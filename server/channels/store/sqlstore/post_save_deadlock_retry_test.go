// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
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

// TestSaveMultipleRetriesBurnOnReadPayloadAfterDeadlock saves several posts in
// one batch. The first Posts insert deadlocks after CreateTemporaryPost has
// cleared each burn-on-read message and file IDs. The retry must store each
// original temporary payload once. A nil file list and an empty file list stay
// distinct when the transaction never commits.
func TestSaveMultipleRetriesBurnOnReadPayloadAfterDeadlock(t *testing.T) {
	t.Run("rollback restores caller file lists", func(t *testing.T) {
		script := &deadlockScriptDriver{failAllPostsInserts: true}
		ss := newDeadlockScriptStore(t, script)
		withFiles, nilFiles, emptyFiles, plain, fileA, fileB := burnOnReadDeadlockPosts(t)

		_, _, err := retrylayer.New(ss).Post().SaveMultiple(request.TestContext(t), []*model.Post{withFiles, nilFiles, emptyFiles, plain})
		require.Error(t, err)
		require.Empty(t, script.temporaryPayloads())
		require.Len(t, script.insertAttempts(), 3)

		require.Empty(t, withFiles.Id)
		require.Equal(t, "burn with files", withFiles.Message)
		require.ElementsMatch(t, []string{fileA, fileB}, []string(withFiles.FileIds))
		require.Empty(t, nilFiles.Id)
		require.Equal(t, "burn nil files", nilFiles.Message)
		require.Nil(t, nilFiles.FileIds)
		require.Empty(t, emptyFiles.Id)
		require.Equal(t, "burn empty files", emptyFiles.Message)
		require.NotNil(t, emptyFiles.FileIds)
		require.Empty(t, emptyFiles.FileIds)
		require.Equal(t, "plain stays", plain.Message)
	})

	t.Run("retry stores each payload once", func(t *testing.T) {
		script := &deadlockScriptDriver{}
		ss := newDeadlockScriptStore(t, script)
		withFiles, nilFiles, emptyFiles, plain, fileA, fileB := burnOnReadDeadlockPosts(t)

		saved, _, err := retrylayer.New(ss).Post().SaveMultiple(request.TestContext(t), []*model.Post{withFiles, nilFiles, emptyFiles, plain})

		attempts := script.insertAttempts()
		payloads := script.temporaryPayloads()
		if err != nil || len(attempts) < 2 || len(payloads) != 3 {
			t.Fatalf("SaveMultiple err=%v\ninsert attempts=%d temporary payloads=%d\nattempts=%+v\npayloads=%+v\nqueries=%q",
				err, len(attempts), len(payloads), attempts, payloads, script.queries())
		}
		require.Equal(t, "40P01", attempts[0].code)
		require.Empty(t, attempts[1].code)
		require.NotEqual(t, attempts[0].id, withFiles.Id)

		byMessage := make(map[string]temporaryPayload, len(payloads))
		for _, payload := range payloads {
			_, duplicate := byMessage[payload.message]
			require.Falsef(t, duplicate, "temporary message %q stored more than once: %+v", payload.message, payloads)
			byMessage[payload.message] = payload
		}

		withFilesPayload, ok := byMessage["burn with files"]
		require.Truef(t, ok, "missing attachment payload: %+v", payloads)
		require.Equal(t, withFiles.Id, withFilesPayload.id)
		var storedFiles []string
		require.NoError(t, json.Unmarshal([]byte(withFilesPayload.fileIDs), &storedFiles))
		require.ElementsMatch(t, []string{fileA, fileB}, storedFiles)

		nilFilesPayload, ok := byMessage["burn nil files"]
		require.Truef(t, ok, "missing nil-files payload: %+v", payloads)
		require.Equal(t, nilFiles.Id, nilFilesPayload.id)
		// PreCommit turns a nil file list into an empty slice before
		// CreateTemporaryPost copies it, so the committed row stores [].
		require.Equal(t, "[]", nilFilesPayload.fileIDs)

		emptyFilesPayload, ok := byMessage["burn empty files"]
		require.Truef(t, ok, "missing empty-files payload: %+v", payloads)
		require.Equal(t, emptyFiles.Id, emptyFilesPayload.id)
		require.Equal(t, "[]", emptyFilesPayload.fileIDs)

		require.Len(t, saved, 4)
		require.Empty(t, withFiles.Message)
		require.NotNil(t, withFiles.FileIds)
		require.Empty(t, withFiles.FileIds)
		require.Empty(t, nilFiles.Message)
		require.NotNil(t, nilFiles.FileIds)
		require.Empty(t, nilFiles.FileIds)
		require.Empty(t, emptyFiles.Message)
		require.Empty(t, emptyFiles.FileIds)
		require.Equal(t, "plain stays", plain.Message)
	})
}

func newDeadlockScriptStore(t *testing.T, script *deadlockScriptDriver) *SqlStore {
	t.Helper()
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
	ss.stores.temporaryPost = newSqlTemporaryPostStore(ss, nil)
	return ss
}

func burnOnReadDeadlockPosts(t *testing.T) (withFiles, nilFiles, emptyFiles, plain *model.Post, fileA, fileB string) {
	t.Helper()
	channelID := model.NewId()
	userID := model.NewId()
	fileA = model.NewId()
	fileB = model.NewId()
	expireAt := int64(1_700_000_000_000)

	withFiles = &model.Post{
		UserId:    userID,
		ChannelId: channelID,
		Message:   "burn with files",
		Type:      model.PostTypeBurnOnRead,
		FileIds:   []string{fileA, fileB},
	}
	withFiles.AddProp(model.PostPropsExpireAt, expireAt)

	nilFiles = &model.Post{
		UserId:    userID,
		ChannelId: channelID,
		Message:   "burn nil files",
		Type:      model.PostTypeBurnOnRead,
	}
	nilFiles.AddProp(model.PostPropsExpireAt, expireAt)
	require.Nil(t, nilFiles.FileIds)

	emptyFiles = &model.Post{
		UserId:    userID,
		ChannelId: channelID,
		Message:   "burn empty files",
		Type:      model.PostTypeBurnOnRead,
		FileIds:   []string{},
	}
	emptyFiles.AddProp(model.PostPropsExpireAt, expireAt)
	require.NotNil(t, emptyFiles.FileIds)
	require.Empty(t, emptyFiles.FileIds)

	plain = &model.Post{
		UserId:    userID,
		ChannelId: channelID,
		Message:   "plain stays",
	}
	require.Nil(t, plain.FileIds)
	return withFiles, nilFiles, emptyFiles, plain, fileA, fileB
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

type temporaryPayload struct {
	id      string
	message string
	fileIDs string
}

// deadlockScriptDriver is a database/sql driver. The first INSERT INTO Posts
// returns pq 40P01. Every later statement, including the next insert, succeeds.
// failAllPostsInserts makes every Posts insert return 40P01.
type deadlockScriptDriver struct {
	mu                  sync.Mutex
	inserts             int
	failAllPostsInserts bool
	attempts            []insertAttempt
	stored              []string
	temporary           []temporaryPayload
	seen                []string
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

func (d *deadlockScriptDriver) temporaryPayloads() []temporaryPayload {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]temporaryPayload, len(d.temporary))
	copy(out, d.temporary)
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

	lowerQuery := strings.ToLower(query)
	if strings.Contains(lowerQuery, "insert into temporaryposts") {
		// saveT writes PostId, Type, ExpireAt, Message, FileIds, then repeats
		// the last four values in the ON CONFLICT update.
		payload := temporaryPayload{}
		if len(args) >= 5 {
			payload.id, _ = args[0].Value.(string)
			payload.message, _ = args[3].Value.(string)
			payload.fileIDs, _ = args[4].Value.(string)
		}
		c.d.temporary = append(c.d.temporary, payload)
		return driver.RowsAffected(1), nil
	}

	if !strings.Contains(lowerQuery, "insert into posts") {
		return driver.RowsAffected(1), nil
	}

	id := ""
	if len(args) > 0 {
		id, _ = args[0].Value.(string)
	}
	c.d.inserts++
	if c.d.inserts == 1 || c.d.failAllPostsInserts {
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
