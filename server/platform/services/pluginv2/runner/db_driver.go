// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	DBTierNone       = "none"
	DBTierOwnTables  = "own_tables"
	DBTierDedicated  = "dedicated"
	DBTierPrivileged = "privileged"

	defaultDBConnTimeout = 30 * time.Second
)

var v1PluginDBTiers = map[string]string{
	"com.mattermost.conflux":           DBTierDedicated,
	"com.mattermost.weave":             DBTierDedicated,
	"mattermost-ai":                    DBTierPrivileged,
	"com.mattermost.boardsv2":          DBTierPrivileged,
	"com.mattermost.plugin-legal-hold": DBTierPrivileged,
	"playbooks":                        DBTierPrivileged,
}

func V1PluginDBTier(pluginID string) string {
	if tier, ok := v1PluginDBTiers[strings.TrimSpace(pluginID)]; ok {
		return tier
	}
	return DBTierNone
}

func isolationForTier(tier string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case DBTierOwnTables, DBTierDedicated:
		return "isolated", nil
	case DBTierPrivileged:
		return "shared", nil
	default:
		return "", fmt.Errorf("runner/db: unsupported DB tier %q", tier)
	}
}

type stableConnEntry struct {
	pluginID string
	conn     *sql.Conn
}

type StableDBDriver struct {
	db          *sdk.StableDB
	tier        string
	connTimeout time.Duration

	connMu  sync.RWMutex
	connMap map[string]*stableConnEntry
	txMu    sync.Mutex
	txMap   map[string]driver.Tx
	stMu    sync.RWMutex
	stMap   map[string]driver.Stmt
	rowsMu  sync.RWMutex
	rowsMap map[string]driver.Rows
}

var _ plugin.AppDriver = (*StableDBDriver)(nil)

func NewStableDBDriverFromFile(driverName, dsnFile, tier string) (*StableDBDriver, error) {
	if strings.TrimSpace(dsnFile) == "" {
		return nil, errors.New("runner/db: DSN file path is required")
	}
	if strings.TrimSpace(driverName) == "" {
		driverName = model.DatabaseDriverPostgres
	}
	isolation, err := isolationForTier(tier)
	if err != nil {
		return nil, err
	}
	sdb, err := sdk.OpenStableDB(driverName, dsnFile, isolation)
	if err != nil {
		return nil, fmt.Errorf("runner/db: open stable DB (%s): %w", tier, err)
	}
	return NewStableDBDriver(sdb, tier), nil
}

func NewStableDBDriver(sdb *sdk.StableDB, tier string) *StableDBDriver {
	return &StableDBDriver{
		db:          sdb,
		tier:        tier,
		connTimeout: defaultDBConnTimeout,
		connMap:     make(map[string]*stableConnEntry),
		txMap:       make(map[string]driver.Tx),
		stMap:       make(map[string]driver.Stmt),
		rowsMap:     make(map[string]driver.Rows),
	}
}

func (d *StableDBDriver) Tier() string {
	return d.tier
}

func (d *StableDBDriver) StableDB() *sdk.StableDB {
	return d.db
}

func (d *StableDBDriver) Close() error {
	d.closeAllHandles()
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}

func (d *StableDBDriver) closeAllHandles() {
	d.rowsMu.Lock()
	for id, r := range d.rowsMap {
		_ = r.Close()
		delete(d.rowsMap, id)
	}
	d.rowsMu.Unlock()

	d.stMu.Lock()
	for id, st := range d.stMap {
		_ = st.Close()
		delete(d.stMap, id)
	}
	d.stMu.Unlock()

	d.txMu.Lock()
	for id, tx := range d.txMap {
		_ = tx.Rollback()
		delete(d.txMap, id)
	}
	d.txMu.Unlock()

	d.connMu.Lock()
	for id, entry := range d.connMap {
		_ = entry.conn.Close()
		delete(d.connMap, id)
	}
	d.connMu.Unlock()
}

func (d *StableDBDriver) targetDB(isMaster bool) *sql.DB {
	if d.db == nil {
		return nil
	}
	if isMaster {
		return d.db.Primary()
	}
	return d.db.Replica()
}

func (d *StableDBDriver) Conn(isMaster bool) (string, error) {
	return d.ConnWithPluginID(isMaster, "")
}

func (d *StableDBDriver) ConnWithPluginID(isMaster bool, pluginID string) (string, error) {
	pool := d.targetDB(isMaster)
	if pool == nil {
		return "", driver.ErrBadConn
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.connTimeout)
	defer cancel()
	conn, err := pool.Conn(ctx)
	if err != nil {
		return "", err
	}
	connID := model.NewId()
	d.connMu.Lock()
	d.connMap[connID] = &stableConnEntry{pluginID: pluginID, conn: conn}
	d.connMu.Unlock()
	return connID, nil
}

func (d *StableDBDriver) ShutdownConns(pluginID string) {
	d.connMu.Lock()
	defer d.connMu.Unlock()
	for connID, entry := range d.connMap {
		if entry.pluginID == pluginID {
			_ = entry.conn.Close()
			delete(d.connMap, connID)
		}
	}
}

func (d *StableDBDriver) ConnPing(connID string) error {
	d.connMu.RLock()
	entry, ok := d.connMap[connID]
	d.connMu.RUnlock()
	if !ok {
		return driver.ErrBadConn
	}
	return entry.conn.Raw(func(innerConn any) error {
		pinger, ok := innerConn.(driver.Pinger)
		if !ok {
			return nil
		}
		return pinger.Ping(context.Background())
	})
}

func (d *StableDBDriver) ConnClose(connID string) error {
	d.connMu.Lock()
	entry, ok := d.connMap[connID]
	if !ok {
		d.connMu.Unlock()
		return driver.ErrBadConn
	}
	delete(d.connMap, connID)
	d.connMu.Unlock()
	return entry.conn.Close()
}

func (d *StableDBDriver) ConnQuery(connID, q string, args []driver.NamedValue) (string, error) {
	d.connMu.RLock()
	entry, ok := d.connMap[connID]
	d.connMu.RUnlock()
	if !ok {
		return "", driver.ErrBadConn
	}
	var rows driver.Rows
	err := entry.conn.Raw(func(innerConn any) error {
		var qErr error
		if qc, ok := innerConn.(driver.QueryerContext); ok {
			rows, qErr = qc.QueryContext(context.Background(), q, args)
			return qErr
		}
		if qOld, ok := innerConn.(driver.Queryer); ok { //nolint:staticcheck
			vals := namedToValues(args)
			rows, qErr = qOld.Query(q, vals)
			return qErr
		}
		return driver.ErrSkip
	})
	if err != nil {
		return "", err
	}
	rowsID := model.NewId()
	d.rowsMu.Lock()
	d.rowsMap[rowsID] = rows
	d.rowsMu.Unlock()
	return rowsID, nil
}

func (d *StableDBDriver) ConnExec(connID, q string, args []driver.NamedValue) (plugin.ResultContainer, error) {
	var ret plugin.ResultContainer
	d.connMu.RLock()
	entry, ok := d.connMap[connID]
	d.connMu.RUnlock()
	if !ok {
		return ret, driver.ErrBadConn
	}
	var res driver.Result
	err := entry.conn.Raw(func(innerConn any) error {
		var eErr error
		if ec, ok := innerConn.(driver.ExecerContext); ok {
			res, eErr = ec.ExecContext(context.Background(), q, args)
			return eErr
		}
		if eOld, ok := innerConn.(driver.Execer); ok { //nolint:staticcheck
			vals := namedToValues(args)
			res, eErr = eOld.Exec(q, vals)
			return eErr
		}
		return driver.ErrSkip
	})
	if err != nil {
		return ret, err
	}
	ret.LastID, ret.LastIDError = res.LastInsertId()
	ret.RowsAffected, ret.RowsAffectedError = res.RowsAffected()
	return ret, nil
}

func (d *StableDBDriver) Tx(connID string, opts driver.TxOptions) (string, error) {
	d.connMu.RLock()
	entry, ok := d.connMap[connID]
	d.connMu.RUnlock()
	if !ok {
		return "", driver.ErrBadConn
	}
	var tx driver.Tx
	err := entry.conn.Raw(func(innerConn any) error {
		var tErr error
		if bt, ok := innerConn.(driver.ConnBeginTx); ok {
			tx, tErr = bt.BeginTx(context.Background(), opts)
			return tErr
		}
		tx, tErr = innerConn.(driver.Conn).Begin() //nolint:staticcheck
		return tErr
	})
	if err != nil {
		return "", err
	}
	txID := model.NewId()
	d.txMu.Lock()
	d.txMap[txID] = tx
	d.txMu.Unlock()
	return txID, nil
}

func (d *StableDBDriver) TxCommit(txID string) error {
	d.txMu.Lock()
	tx, ok := d.txMap[txID]
	delete(d.txMap, txID)
	d.txMu.Unlock()
	if !ok {
		return driver.ErrBadConn
	}
	return tx.Commit()
}

func (d *StableDBDriver) TxRollback(txID string) error {
	d.txMu.Lock()
	tx, ok := d.txMap[txID]
	delete(d.txMap, txID)
	d.txMu.Unlock()
	if !ok {
		return driver.ErrBadConn
	}
	return tx.Rollback()
}

func (d *StableDBDriver) Stmt(connID, q string) (string, error) {
	d.connMu.RLock()
	entry, ok := d.connMap[connID]
	d.connMu.RUnlock()
	if !ok {
		return "", driver.ErrBadConn
	}
	var stmt driver.Stmt
	err := entry.conn.Raw(func(innerConn any) error {
		var sErr error
		stmt, sErr = innerConn.(driver.Conn).Prepare(q)
		return sErr
	})
	if err != nil {
		return "", err
	}
	stID := model.NewId()
	d.stMu.Lock()
	d.stMap[stID] = stmt
	d.stMu.Unlock()
	return stID, nil
}

func (d *StableDBDriver) StmtClose(stID string) error {
	d.stMu.Lock()
	st, ok := d.stMap[stID]
	delete(d.stMap, stID)
	d.stMu.Unlock()
	if !ok {
		return driver.ErrBadConn
	}
	return st.Close()
}

func (d *StableDBDriver) StmtNumInput(stID string) int {
	d.stMu.RLock()
	st, ok := d.stMap[stID]
	d.stMu.RUnlock()
	if !ok {
		return -1
	}
	return st.NumInput()
}

func (d *StableDBDriver) StmtQuery(stID string, args []driver.NamedValue) (string, error) {
	d.stMu.RLock()
	st, ok := d.stMap[stID]
	d.stMu.RUnlock()
	if !ok {
		return "", driver.ErrBadConn
	}
	var (
		rows driver.Rows
		err  error
	)
	if sqc, ok := st.(driver.StmtQueryContext); ok {
		rows, err = sqc.QueryContext(context.Background(), args)
	} else {
		rows, err = st.Query(namedToValues(args)) //nolint:staticcheck
	}
	if err != nil {
		return "", err
	}
	rowsID := model.NewId()
	d.rowsMu.Lock()
	d.rowsMap[rowsID] = rows
	d.rowsMu.Unlock()
	return rowsID, nil
}

func (d *StableDBDriver) StmtExec(stID string, args []driver.NamedValue) (plugin.ResultContainer, error) {
	var ret plugin.ResultContainer
	d.stMu.RLock()
	st, ok := d.stMap[stID]
	d.stMu.RUnlock()
	if !ok {
		return ret, driver.ErrBadConn
	}
	var (
		res driver.Result
		err error
	)
	if sec, ok := st.(driver.StmtExecContext); ok {
		res, err = sec.ExecContext(context.Background(), args)
	} else {
		res, err = st.Exec(namedToValues(args)) //nolint:staticcheck
	}
	if err != nil {
		return ret, err
	}
	ret.LastID, ret.LastIDError = res.LastInsertId()
	ret.RowsAffected, ret.RowsAffectedError = res.RowsAffected()
	return ret, nil
}

func (d *StableDBDriver) RowsColumns(rowsID string) []string {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return nil
	}
	return rows.Columns()
}

func (d *StableDBDriver) RowsClose(rowsID string) error {
	d.rowsMu.Lock()
	rows, ok := d.rowsMap[rowsID]
	delete(d.rowsMap, rowsID)
	d.rowsMu.Unlock()
	if !ok {
		return nil
	}
	return rows.Close()
}

func (d *StableDBDriver) RowsNext(rowsID string, dest []driver.Value) error {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return io.EOF
	}
	return rows.Next(dest)
}

func (d *StableDBDriver) RowsHasNextResultSet(rowsID string) bool {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return false
	}
	nrs, ok := rows.(driver.RowsNextResultSet)
	if !ok {
		return false
	}
	return nrs.HasNextResultSet()
}

func (d *StableDBDriver) RowsNextResultSet(rowsID string) error {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return io.EOF
	}
	nrs, ok := rows.(driver.RowsNextResultSet)
	if !ok {
		return io.EOF
	}
	return nrs.NextResultSet()
}

func (d *StableDBDriver) RowsColumnTypeDatabaseTypeName(rowsID string, index int) string {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return ""
	}
	tn, ok := rows.(driver.RowsColumnTypeDatabaseTypeName)
	if !ok {
		return ""
	}
	return tn.ColumnTypeDatabaseTypeName(index)
}

func (d *StableDBDriver) RowsColumnTypePrecisionScale(rowsID string, index int) (int64, int64, bool) {
	d.rowsMu.RLock()
	rows, ok := d.rowsMap[rowsID]
	d.rowsMu.RUnlock()
	if !ok {
		return 0, 0, false
	}
	ps, ok := rows.(driver.RowsColumnTypePrecisionScale)
	if !ok {
		return 0, 0, false
	}
	return ps.ColumnTypePrecisionScale(index)
}

func namedToValues(args []driver.NamedValue) []driver.Value {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	return vals
}
