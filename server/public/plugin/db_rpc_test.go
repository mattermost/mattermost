// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"database/sql/driver"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDBRPCServer_NilDriverReturnsErrorWithoutPanic(t *testing.T) {
	srv := &dbRPCServer{dbImpl: nil}

	var strRet Z_DbStrErrReturn
	require.NoError(t, srv.Conn(true, &strRet))
	require.ErrorContains(t, strRet.B, "not configured")

	var errRet Z_DbErrReturn
	require.NoError(t, srv.ConnPing("c1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.ConnClose("c1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	strRet = Z_DbStrErrReturn{}
	require.NoError(t, srv.Tx(&Z_DbTxArgs{A: "c1"}, &strRet))
	require.ErrorContains(t, strRet.B, "not configured")

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.TxCommit("t1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.TxRollback("t1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	strRet = Z_DbStrErrReturn{}
	require.NoError(t, srv.Stmt(&Z_DbStmtArgs{A: "c1", B: "SELECT 1"}, &strRet))
	require.ErrorContains(t, strRet.B, "not configured")

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.StmtClose("s1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	var intRet Z_DbIntReturn
	require.ErrorIs(t, srv.StmtNumInput("s1", &intRet), errNilDBDriver)

	strRet = Z_DbStrErrReturn{}
	require.NoError(t, srv.StmtQuery(&Z_DbStmtQueryArgs{A: "s1"}, &strRet))
	require.ErrorContains(t, strRet.B, "not configured")

	var resRet Z_DbResultContErrReturn
	require.NoError(t, srv.StmtExec(&Z_DbStmtQueryArgs{A: "s1"}, &resRet))
	require.ErrorContains(t, resRet.B, "not configured")

	strRet = Z_DbStrErrReturn{}
	require.NoError(t, srv.ConnQuery(&Z_DbConnArgs{A: "c1", B: "SELECT 1"}, &strRet))
	require.ErrorContains(t, strRet.B, "not configured")

	resRet = Z_DbResultContErrReturn{}
	require.NoError(t, srv.ConnExec(&Z_DbConnArgs{A: "c1", B: "UPDATE x SET y=1"}, &resRet))
	require.ErrorContains(t, resRet.B, "not configured")

	var colsRet Z_DbStrSliceReturn
	require.ErrorIs(t, srv.RowsColumns("r1", &colsRet), errNilDBDriver)

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.RowsClose("r1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	var scanRet Z_DbRowScanReturn
	require.NoError(t, srv.RowsNext(&Z_DbRowScanArg{A: "r1", B: make([]driver.Value, 1)}, &scanRet))
	require.ErrorContains(t, scanRet.A, "not configured")

	var boolRet Z_DbBoolReturn
	require.ErrorIs(t, srv.RowsHasNextResultSet("r1", &boolRet), errNilDBDriver)

	errRet = Z_DbErrReturn{}
	require.NoError(t, srv.RowsNextResultSet("r1", &errRet))
	require.ErrorContains(t, errRet.A, "not configured")

	var typeName string
	require.ErrorIs(t, srv.RowsColumnTypeDatabaseTypeName(&Z_DbRowsColumnArg{A: "r1", B: 0}, &typeName), errNilDBDriver)

	var psRet Z_DbRowsColumnTypePrecisionScaleReturn
	require.ErrorIs(t, srv.RowsColumnTypePrecisionScale(&Z_DbRowsColumnArg{A: "r1", B: 0}, &psRet), errNilDBDriver)
}
