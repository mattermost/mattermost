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

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

const defaultDBConnTimeout = 30 * time.Second

// checkDatabaseAccess accepts what a v1 plugin can have. It uses Mattermost's tables, or its own
// tables next to them in the same schema, so it needs all_tables or no database at all.
func checkDatabaseAccess(access, dsnFile string) error {
	switch access {
	case "":
		if dsnFile != "" {
			return fmt.Errorf("a DSN file is set but %s is not", sdkcontract.EnvDBAccess)
		}
	case sdkcontract.DatabaseAccessAllTables:
		if dsnFile == "" {
			return fmt.Errorf("%s is all_tables but no DSN file is set", sdkcontract.EnvDBAccess)
		}
	case sdkcontract.DatabaseAccessOwnTables:
		return errors.New("a v1 plugin cannot use own_tables; own_tables needs a v2 plugin running in its own pod (Mode 4)")
	default:
		return fmt.Errorf("unknown %s value %q", sdkcontract.EnvDBAccess, access)
	}
	return nil
}

type stableConnEntry struct {
	pluginID string
	conn     *sql.Conn
}

type StableDBDriver struct {
	db *sdk.StableDB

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

func NewStableDBDriverFromFile(driverName, dsnFile string) (*StableDBDriver, error) {
	if strings.TrimSpace(dsnFile) == "" {
		return nil, errors.New("runner/db: DSN file path is required")
	}
	if strings.TrimSpace(driverName) == "" {
		driverName = model.DatabaseDriverPostgres
	}
	sdb, err := sdk.OpenStableDB(driverName, dsnFile, "shared")
	if err != nil {
		return nil, fmt.Errorf("runner/db: open stable DB: %w", err)
	}
	return &StableDBDriver{
		db:      sdb,
		connMap: make(map[string]*stableConnEntry),
		txMap:   make(map[string]driver.Tx),
		stMap:   make(map[string]driver.Stmt),
		rowsMap: make(map[string]driver.Rows),
	}, nil
}

func (d *StableDBDriver) StableDB() *sdk.StableDB {
	return d.db
}

func (d *StableDBDriver) Close() error {
	d.closeAllHandles()
	return d.db.Close()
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
	ctx, cancel := context.WithTimeout(context.Background(), defaultDBConnTimeout)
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

func (d *StableDBDriver) conn(connID string) (*sql.Conn, bool) {
	d.connMu.RLock()
	defer d.connMu.RUnlock()
	entry, ok := d.connMap[connID]
	if !ok {
		return nil, false
	}
	return entry.conn, true
}

func (d *StableDBDriver) stmt(stID string) (driver.Stmt, bool) {
	d.stMu.RLock()
	defer d.stMu.RUnlock()
	st, ok := d.stMap[stID]
	return st, ok
}

func (d *StableDBDriver) openRows(rowsID string) (driver.Rows, bool) {
	d.rowsMu.RLock()
	defer d.rowsMu.RUnlock()
	rows, ok := d.rowsMap[rowsID]
	return rows, ok
}

func (d *StableDBDriver) addRows(rows driver.Rows) string {
	rowsID := model.NewId()
	d.rowsMu.Lock()
	defer d.rowsMu.Unlock()
	d.rowsMap[rowsID] = rows
	return rowsID
}

func resultContainer(res driver.Result) plugin.ResultContainer {
	var ret plugin.ResultContainer
	ret.LastID, ret.LastIDError = res.LastInsertId()
	ret.RowsAffected, ret.RowsAffectedError = res.RowsAffected()
	return ret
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
	conn, ok := d.conn(connID)
	if !ok {
		return driver.ErrBadConn
	}
	return conn.Raw(func(innerConn any) error {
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
	conn, ok := d.conn(connID)
	if !ok {
		return "", driver.ErrBadConn
	}
	var rows driver.Rows
	err := conn.Raw(func(innerConn any) error {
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
	return d.addRows(rows), nil
}

func (d *StableDBDriver) ConnExec(connID, q string, args []driver.NamedValue) (plugin.ResultContainer, error) {
	conn, ok := d.conn(connID)
	if !ok {
		return plugin.ResultContainer{}, driver.ErrBadConn
	}
	var res driver.Result
	err := conn.Raw(func(innerConn any) error {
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
		return plugin.ResultContainer{}, err
	}
	return resultContainer(res), nil
}

func (d *StableDBDriver) Tx(connID string, opts driver.TxOptions) (string, error) {
	conn, ok := d.conn(connID)
	if !ok {
		return "", driver.ErrBadConn
	}
	var tx driver.Tx
	err := conn.Raw(func(innerConn any) error {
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
	conn, ok := d.conn(connID)
	if !ok {
		return "", driver.ErrBadConn
	}
	var stmt driver.Stmt
	err := conn.Raw(func(innerConn any) error {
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
	st, ok := d.stmt(stID)
	if !ok {
		return -1
	}
	return st.NumInput()
}

func (d *StableDBDriver) StmtQuery(stID string, args []driver.NamedValue) (string, error) {
	st, ok := d.stmt(stID)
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
	return d.addRows(rows), nil
}

func (d *StableDBDriver) StmtExec(stID string, args []driver.NamedValue) (plugin.ResultContainer, error) {
	st, ok := d.stmt(stID)
	if !ok {
		return plugin.ResultContainer{}, driver.ErrBadConn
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
		return plugin.ResultContainer{}, err
	}
	return resultContainer(res), nil
}

func (d *StableDBDriver) RowsColumns(rowsID string) []string {
	rows, ok := d.openRows(rowsID)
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
	rows, ok := d.openRows(rowsID)
	if !ok {
		return io.EOF
	}
	return rows.Next(dest)
}

func (d *StableDBDriver) RowsHasNextResultSet(rowsID string) bool {
	rows, ok := d.openRows(rowsID)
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
	rows, ok := d.openRows(rowsID)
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
	rows, ok := d.openRows(rowsID)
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
	rows, ok := d.openRows(rowsID)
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
