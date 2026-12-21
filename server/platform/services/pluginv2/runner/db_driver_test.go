// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
)

var (
	stubSQLOnce   sync.Once
	stubSQLDriver = "mm_runner_stub_sql"
)

func registerStubSQLDriver() {
	stubSQLOnce.Do(func() {
		sql.Register(stubSQLDriver, &stubDriver{})
	})
}

type stubDriver struct{}

func (d *stubDriver) Open(name string) (driver.Conn, error) {
	return &stubConn{dsn: name}, nil
}

type stubConn struct {
	dsn    string
	closed bool
}

func (c *stubConn) Prepare(query string) (driver.Stmt, error) {
	return &stubStmt{dsn: c.dsn, query: query}, nil
}
func (c *stubConn) Close() error              { c.closed = true; return nil }
func (c *stubConn) Begin() (driver.Tx, error) { return &stubTx{}, nil }
func (c *stubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &stubTx{}, nil
}
func (c *stubConn) Ping(context.Context) error { return nil }
func (c *stubConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	return &stubRows{cols: []string{"dsn", "query"}, data: [][]driver.Value{{c.dsn, query}}}, nil
}
func (c *stubConn) ExecContext(_ context.Context, _ string, _ []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}

type stubTx struct{}

func (t *stubTx) Commit() error   { return nil }
func (t *stubTx) Rollback() error { return nil }

type stubStmt struct {
	dsn   string
	query string
}

func (s *stubStmt) Close() error  { return nil }
func (s *stubStmt) NumInput() int { return 0 }
func (s *stubStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(2), nil
}
func (s *stubStmt) Query([]driver.Value) (driver.Rows, error) {
	return &stubRows{cols: []string{"dsn"}, data: [][]driver.Value{{s.dsn}}}, nil
}

type stubRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *stubRows) Columns() []string { return r.cols }
func (r *stubRows) Close() error      { return nil }
func (r *stubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func TestStableDBDriver_LifecycleAndHotReload(t *testing.T) {
	registerStubSQLDriver()

	dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "dsn-slot-a"))

	drv, err := runner.NewStableDBDriverFromFile(stubSQLDriver, dsnFile, runner.DBTierDedicated)
	require.NoError(t, err)
	defer func() { _ = drv.Close() }()
	require.Equal(t, runner.DBTierDedicated, drv.Tier())

	connID, err := drv.ConnWithPluginID(true, "com.mattermost.weave")
	require.NoError(t, err)
	require.NoError(t, drv.ConnPing(connID))

	rowsID, err := drv.ConnQuery(connID, "SELECT 1", nil)
	require.NoError(t, err)
	require.Equal(t, []string{"dsn", "query"}, drv.RowsColumns(rowsID))
	dest := make([]driver.Value, 2)
	require.NoError(t, drv.RowsNext(rowsID, dest))
	require.Equal(t, "dsn-slot-a", dest[0])
	require.ErrorIs(t, drv.RowsNext(rowsID, dest), io.EOF)
	require.NoError(t, drv.RowsClose(rowsID))

	execRes, err := drv.ConnExec(connID, "UPDATE t SET x=1", nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), execRes.RowsAffected)

	txID, err := drv.Tx(connID, driver.TxOptions{})
	require.NoError(t, err)
	require.NoError(t, drv.TxCommit(txID))
	require.ErrorIs(t, drv.TxRollback(txID), driver.ErrBadConn)

	stID, err := drv.Stmt(connID, "SELECT 2")
	require.NoError(t, err)
	require.Equal(t, 0, drv.StmtNumInput(stID))
	sRowsID, err := drv.StmtQuery(stID, nil)
	require.NoError(t, err)
	require.NoError(t, drv.RowsClose(sRowsID))
	sExecRes, err := drv.StmtExec(stID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), sExecRes.RowsAffected)
	require.NoError(t, drv.StmtClose(stID))
	require.ErrorIs(t, drv.StmtClose(stID), driver.ErrBadConn)

	require.NoError(t, drv.ConnClose(connID))
	require.ErrorIs(t, drv.ConnPing(connID), driver.ErrBadConn)

	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "dsn-slot-b"))
	require.Eventually(t, func() bool {
		return drv.StableDB().ReloadCount() >= 2
	}, 5*time.Second, 25*time.Millisecond)

	connID2, err := drv.ConnWithPluginID(false, "com.mattermost.weave")
	require.NoError(t, err)
	rowsID2, err := drv.ConnQuery(connID2, "SELECT 3", nil)
	require.NoError(t, err)
	dest2 := make([]driver.Value, 2)
	require.NoError(t, drv.RowsNext(rowsID2, dest2))
	require.Equal(t, "dsn-slot-b", dest2[0])
	require.NoError(t, drv.RowsClose(rowsID2))

	drv.ShutdownConns("com.mattermost.weave")
	require.ErrorIs(t, drv.ConnPing(connID2), driver.ErrBadConn)
}

func buildSyntheticDBPlugin(t *testing.T) (string, string) {
	t.Helper()
	pluginID := "com.mattermost.weave"
	srcDir := t.TempDir()
	const mainSrc = `package main

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/mattermost/mattermost/server/public/plugin"
)

type dbTestPlugin struct {
	plugin.MattermostPlugin
	dsnResult string
	dbErr     string
}

func (p *dbTestPlugin) OnActivate() error {
	connID, err := p.Driver.Conn(true)
	if err != nil {
		p.dbErr = err.Error()
		return nil
	}
	defer func() { _ = p.Driver.ConnClose(connID) }()
	rowsID, err := p.Driver.ConnQuery(connID, "SELECT 1", nil)
	if err != nil {
		p.dbErr = err.Error()
		return nil
	}
	defer func() { _ = p.Driver.RowsClose(rowsID) }()
	dest := make([]driver.Value, 2)
	if err := p.Driver.RowsNext(rowsID, dest); err != nil {
		p.dbErr = err.Error()
		return nil
	}
	if s, ok := dest[0].(string); ok {
		p.dsnResult = s
	}
	return nil
}

func (p *dbTestPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, _ *http.Request) {
	var leaked []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		u := strings.ToUpper(k)
		if strings.HasPrefix(u, "MM_PLUGIN_DB_DSN") || strings.HasPrefix(u, "DATABASE_URL") || strings.HasPrefix(u, "MM_SQLSETTINGS_") {
			leaked = append(leaked, k)
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"dsn_result": p.dsnResult,
		"db_err":     p.dbErr,
		"leaked":     leaked,
	})
}

func main() {
	plugin.ClientMain(&dbTestPlugin{})
}
`
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(mainSrc), 0644))

	bundleDir := t.TempDir()
	execRel := filepath.Join("server", "dist", "plugin-"+runtime.GOOS+"-"+runtime.GOARCH)
	execPath := filepath.Join(bundleDir, execRel)
	require.NoError(t, os.MkdirAll(filepath.Dir(execPath), 0755))

	manifestJSON := `{"id":"` + pluginID + `","name":"Synth DB","version":"0.1.0","server":{"executables":{"` + runtime.GOOS + `-` + runtime.GOARCH + `":"` + filepath.ToSlash(execRel) + `"}}}`
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0644))

	cmd := exec.Command("go", "build", "-o", execPath, filepath.Join(srcDir, "main.go"))
	cmd.Dir = findServerModuleDir(t)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "build synthetic db plugin: %s", string(out))
	return pluginID, bundleDir
}

func findServerModuleDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok, "resolve caller path")
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate server go.mod above %s", file)
		}
		dir = parent
	}
}

func TestV1Supervisor_DBDriverAndNilGuardEndToEnd(t *testing.T) {
	registerStubSQLDriver()
	pluginID, bundleDir := buildSyntheticDBPlugin(t)

	t.Run("NilDriverReturnsErrorNoCrash", func(t *testing.T) {
		h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", map[string]any{}))
		sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
			BundleDir:     bundleDir,
			GatewayClient: h.gwClient,
		})
		require.NoError(t, err)
		require.NoError(t, sup.OnActivate(context.Background()))
		defer func() { _ = sup.Stop() }()

		rec := httptest.NewRecorder()
		sup.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Contains(t, body["db_err"], "not configured")
		require.Empty(t, body["dsn_result"])
	})

	t.Run("DSNFileServesQueriesAndScrubsChildEnv", func(t *testing.T) {
		dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
		require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "postgres://weave_owner:secret@db:5432/mm"))
		t.Setenv("MM_PLUGIN_DB_DSN_FILE", dsnFile)
		t.Setenv("DATABASE_URL", "postgres://core:secret@db:5432/mm")

		h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", map[string]any{}))
		sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
			BundleDir:     bundleDir,
			GatewayClient: h.gwClient,
			DSNFile:       dsnFile,
			DBTier:        runner.DBTierOwnTables,
			SQLDriverName: stubSQLDriver,
		})
		require.NoError(t, err)
		require.NoError(t, sup.OnActivate(context.Background()))
		defer func() { _ = sup.Stop() }()

		rec := httptest.NewRecorder()
		sup.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Empty(t, body["db_err"])
		require.Equal(t, "postgres://weave_owner:secret@db:5432/mm", body["dsn_result"])
		require.Empty(t, body["leaked"])
	})
}

func TestFindServerModuleDir(t *testing.T) {
	dir := findServerModuleDir(t)
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	require.NoError(t, err)
}

func TestNewStableDBDriverFromFile_DBTiers(t *testing.T) {
	registerStubSQLDriver()

	dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "dsn-own-tables"))

	t.Run("AcceptsOwnTablesTier", func(t *testing.T) {
		drv, err := runner.NewStableDBDriverFromFile(stubSQLDriver, dsnFile, runner.DBTierOwnTables)
		require.NoError(t, err)
		defer func() { _ = drv.Close() }()
		require.Equal(t, runner.DBTierOwnTables, drv.Tier())
	})

	t.Run("RejectsNoneTier", func(t *testing.T) {
		_, err := runner.NewStableDBDriverFromFile(stubSQLDriver, dsnFile, runner.DBTierNone)
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported DB tier")
	})
}

func writeDummyV1Bundle(t *testing.T, pluginID string) string {
	t.Helper()
	bundleDir := t.TempDir()
	execRel := filepath.Join("server", "dist", "plugin-"+runtime.GOOS+"-"+runtime.GOARCH)
	execPath := filepath.Join(bundleDir, execRel)
	require.NoError(t, os.MkdirAll(filepath.Dir(execPath), 0755))
	require.NoError(t, os.WriteFile(execPath, []byte("#!/bin/sh\n"), 0755))
	manifestJSON := `{"id":"` + pluginID + `","name":"Dummy","version":"0.1.0","server":{"executables":{"` + runtime.GOOS + `-` + runtime.GOARCH + `":"` + filepath.ToSlash(execRel) + `"}}}`
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0644))
	return bundleDir
}

func TestV1Supervisor_DBTierHandlingWithDSNFile(t *testing.T) {
	registerStubSQLDriver()

	dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "postgres://owner:secret@db:5432/mm"))

	t.Run("ExplicitDBTierNoneFailsClosed", func(t *testing.T) {
		pluginID := "com.mattermost.weave"
		bundleDir := writeDummyV1Bundle(t, pluginID)
		h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", map[string]any{}))

		_, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
			BundleDir:     bundleDir,
			GatewayClient: h.gwClient,
			DSNFile:       dsnFile,
			DBTier:        runner.DBTierNone,
			SQLDriverName: stubSQLDriver,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), `DB tier "none"`)
	})

	t.Run("ImplicitDBTierNoneFailsClosed", func(t *testing.T) {
		pluginID := "com.example.stateless"
		bundleDir := writeDummyV1Bundle(t, pluginID)
		h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", map[string]any{}))

		_, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
			BundleDir:     bundleDir,
			GatewayClient: h.gwClient,
			DSNFile:       dsnFile,
			SQLDriverName: stubSQLDriver,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), `DB tier "none"`)
	})

	t.Run("OwnTablesTierAccepted", func(t *testing.T) {
		pluginID := "com.example.stateless"
		bundleDir := writeDummyV1Bundle(t, pluginID)
		h := newV1TestHarness(t, pluginID, newFakeCoreAPI("https://mm.example.test", map[string]any{}))

		sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
			BundleDir:     bundleDir,
			GatewayClient: h.gwClient,
			DSNFile:       dsnFile,
			DBTier:        runner.DBTierOwnTables,
			SQLDriverName: stubSQLDriver,
		})
		require.NoError(t, err)
		require.NoError(t, sup.Stop())
	})
}

func TestStableDBDriver_PinnedConnSurvivesRotation(t *testing.T) {
	registerStubSQLDriver()

	dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "dsn-slot-a"))

	drv, err := runner.NewStableDBDriverFromFile(stubSQLDriver, dsnFile, runner.DBTierOwnTables)
	require.NoError(t, err)
	defer func() { _ = drv.Close() }()

	// Pin an open connID before rotation.
	pinnedID, err := drv.ConnWithPluginID(true, "com.mattermost.weave")
	require.NoError(t, err)
	txID, err := drv.Tx(pinnedID, driver.TxOptions{})
	require.NoError(t, err)

	// Rotate DSN while pinnedID and its transaction are open.
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, "dsn-slot-b"))
	require.Eventually(t, func() bool {
		return drv.StableDB().ReloadCount() >= 2
	}, 5*time.Second, 25*time.Millisecond)

	// Pinned connID still completes its in-flight query and commits on slot-a.
	rowsID, err := drv.ConnQuery(pinnedID, "SELECT 1", nil)
	require.NoError(t, err)
	dest := make([]driver.Value, 2)
	require.NoError(t, drv.RowsNext(rowsID, dest))
	require.Equal(t, "dsn-slot-a", dest[0])
	require.NoError(t, drv.RowsClose(rowsID))
	require.NoError(t, drv.TxCommit(txID))

	// New connID opened after rotation uses slot-b.
	freshID, err := drv.ConnWithPluginID(true, "com.mattermost.weave")
	require.NoError(t, err)
	rowsID2, err := drv.ConnQuery(freshID, "SELECT 2", nil)
	require.NoError(t, err)
	dest2 := make([]driver.Value, 2)
	require.NoError(t, drv.RowsNext(rowsID2, dest2))
	require.Equal(t, "dsn-slot-b", dest2[0])
	require.NoError(t, drv.RowsClose(rowsID2))

	require.NoError(t, drv.ConnClose(pinnedID))
	require.NoError(t, drv.ConnClose(freshID))
}

func withAppName(t *testing.T, rawDSN, appName string) string {
	t.Helper()
	u, err := url.Parse(rawDSN)
	require.NoError(t, err)
	q := u.Query()
	q.Set("application_name", appName)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestStableDBDriver_LivePG16RotationWithPinnedConnIDs(t *testing.T) {
	baseDSN := strings.TrimSpace(os.Getenv("MM_PLUGIN_V2_PG16_DSN"))
	if baseDSN == "" {
		baseDSN = strings.TrimSpace(os.Getenv("PG_TEST_DSN"))
	}
	if baseDSN == "" {
		t.Skip("set MM_PLUGIN_V2_PG16_DSN (or PG_TEST_DSN) to run live PG 16 StableDBDriver rotation test")
	}

	dsnA := withAppName(t, baseDSN, "mm_runner_slot_a")
	dsnB := strings.TrimSpace(os.Getenv("MM_PLUGIN_V2_PG16_DSN_B"))
	if dsnB == "" {
		dsnB = withAppName(t, baseDSN, "mm_runner_slot_b")
	}

	dsnFile := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnA))

	drv, err := runner.NewStableDBDriverFromFile(model.DatabaseDriverPostgres, dsnFile, runner.DBTierOwnTables)
	require.NoError(t, err)
	defer func() { _ = drv.Close() }()

	// Pin an open connID and start a transaction before rotation.
	pinnedID, err := drv.ConnWithPluginID(true, "com.mattermost.weave")
	require.NoError(t, err)
	txID, err := drv.Tx(pinnedID, driver.TxOptions{})
	require.NoError(t, err)

	// Rotate DSN file to slot B while pinnedID is held open.
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnB))
	require.Eventually(t, func() bool {
		return drv.StableDB().ReloadCount() >= 2
	}, 5*time.Second, 25*time.Millisecond)

	// Pinned connID still finishes queries and commits cleanly on its original backend.
	rowsID, err := drv.ConnQuery(pinnedID, "SELECT current_setting('application_name')", nil)
	require.NoError(t, err)
	dest := make([]driver.Value, 1)
	require.NoError(t, drv.RowsNext(rowsID, dest))
	require.Equal(t, "mm_runner_slot_a", string(dest[0].([]byte)))
	require.NoError(t, drv.RowsClose(rowsID))
	require.NoError(t, drv.TxCommit(txID))

	// Newly acquired connID connects with rotated slot B credentials/DSN.
	freshID, err := drv.ConnWithPluginID(true, "com.mattermost.weave")
	require.NoError(t, err)
	rowsID2, err := drv.ConnQuery(freshID, "SELECT current_setting('application_name')", nil)
	require.NoError(t, err)
	dest2 := make([]driver.Value, 1)
	require.NoError(t, drv.RowsNext(rowsID2, dest2))
	require.Equal(t, "mm_runner_slot_b", string(dest2[0].([]byte)))
	require.NoError(t, drv.RowsClose(rowsID2))

	require.NoError(t, drv.ConnClose(pinnedID))
	require.NoError(t, drv.ConnClose(freshID))
	require.ErrorIs(t, drv.ConnPing(pinnedID), driver.ErrBadConn)
}
