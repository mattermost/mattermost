// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/lib/pq"
	"github.com/lib/pq/pqerror"
	"github.com/stretchr/testify/require"
)

const (
	allTablesDB   = "mm_all_tables_test"
	allTablesCore = "mm_all_tables_core"
)

type allTablesEnv struct {
	admin *sql.DB // a superuser in the test database
	core  *sql.DB // Mattermost's own role, which is not a superuser
}

func dsnFor(user, password, dbName string) string {
	return fmt.Sprintf("postgres://%s:%s@127.0.0.1:5432/%s?sslmode=disable", user, password, dbName)
}

func openPG(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), query, args...)
	require.NoError(t, err)
}

func requireDenied(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), query)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pqerror.Code("42501"), pqErr.Code, "%v", err)
}

func requireString(t *testing.T, db *sql.DB, want, query string) {
	t.Helper()
	var got string
	require.NoError(t, db.QueryRowContext(context.Background(), query).Scan(&got))
	require.Equal(t, want, got)
}

// newAllTablesEnv makes a database that belongs to a normal Mattermost role and has the gatekeeper.
func newAllTablesEnv(t *testing.T) *allTablesEnv {
	server := openAdminPG(t)
	drop := func() {
		_, _ = server.Exec(`DROP DATABASE IF EXISTS ` + allTablesDB + ` WITH (FORCE)`)
		for _, slug := range []string{"at_v1", "at_v2", "at_other"} {
			for _, suffix := range []string{"_a", "_b", "_o"} {
				_, _ = server.Exec(`DROP ROLE IF EXISTS mm_p_` + slug + suffix)
			}
		}
		_, _ = server.Exec(`DROP ROLE IF EXISTS ` + allTablesCore)
	}
	drop()
	t.Cleanup(drop)
	mustExec(t, server, `CREATE ROLE `+allTablesCore+` LOGIN PASSWORD 'core_pass' NOSUPERUSER`)
	mustExec(t, server, `CREATE DATABASE `+allTablesDB+` OWNER `+allTablesCore)

	env := &allTablesEnv{
		admin: openPG(t, dsnFor("mmuser", "mostest_password", allTablesDB)),
		core:  openPG(t, dsnFor(allTablesCore, "core_pass", allTablesDB)),
	}
	mustExec(t, env.core, `
		CREATE TABLE public.users (id text PRIMARY KEY, username text, password text, authdata text, mfasecret text);
		CREATE TABLE public.sessions (id text PRIMARY KEY, token text);
		INSERT INTO public.users VALUES ('u1', 'alice', 'hash', 'saml', 'totp');
		INSERT INTO public.sessions VALUES ('s1', 'session-token');
		CREATE TABLE public.plug_legacy (id text PRIMARY KEY);
		INSERT INTO public.plug_legacy VALUES ('from-the-server');`)
	mustExec(t, env.admin, strings.Replace(ProductionMMProvisionSQL, `VALUES ('fixed', 'mm', 'mmuser')`, `VALUES ('fixed', 'mm', '`+allTablesCore+`')`, 1))
	mustExec(t, env.admin, `GRANT mm_provision_callers, mm_provision_privileged_callers TO mmuser`)
	return env
}

// addPlugin provisions slug and returns the name of its owner role.
func (e *allTablesEnv) addPlugin(t *testing.T, slug string, ownSchema bool) (owner string) {
	t.Helper()
	require.NoError(t, e.admin.QueryRow(`SELECT mm_provision.plugin_ensure($1, 8, $2)`, slug, ownSchema).Scan(&owner))
	e.setLogin(t, slug, "a", owner)
	return owner
}

func (e *allTablesEnv) setLogin(t *testing.T, slug, slot, role string) {
	t.Helper()
	verifier, err := SCRAMSHA256Verifier("plugin_pass")
	require.NoError(t, err)
	mustExec(t, e.admin, `SELECT mm_provision.plugin_set_login($1, $2, $3)`, slug, slot, verifier)
	require.NoError(t, AdoptLoginRole(context.Background(), dsnFor("mm_p_"+slug+"_"+slot, "plugin_pass", allTablesDB), role))
}

// grant gives slug all_tables and returns the role its logins must adopt.
func (e *allTablesEnv) grant(t *testing.T, slug string) (role string) {
	t.Helper()
	require.NoError(t, e.admin.QueryRow(`SELECT mm_provision.plugin_grant_privileged($1)`, slug).Scan(&role))
	return role
}

func (e *allTablesEnv) connect(t *testing.T, slug, slot string) *sql.DB {
	t.Helper()
	return openPG(t, dsnFor("mm_p_"+slug+"_"+slot, "plugin_pass", allTablesDB))
}

func TestAllTables_V1Plugin(t *testing.T) {
	env := newAllTablesEnv(t)
	owner := env.addPlugin(t, "at_v1", false)
	connect := func() *sql.DB { return env.connect(t, "at_v1", "a") }
	requireDenied(t, connect(), `SELECT 1 FROM public.users`)

	role := env.grant(t, "at_v1")
	require.Equal(t, allTablesCore, role)
	requireString(t, connect(), "session-token", `SELECT token FROM sessions`) // before the login adopts it
	env.setLogin(t, "at_v1", "a", role)
	pluginDB := connect()

	requireString(t, pluginDB, "mm_p_at_v1_a", `SELECT session_user`)
	requireString(t, pluginDB, "public", `SHOW search_path`)
	requireString(t, pluginDB, "public", `SELECT current_schema()`)

	t.Run("every table and column can be read and written", func(t *testing.T) {
		requireString(t, pluginDB, "hash/saml/totp", `SELECT concat_ws('/', password, authdata, mfasecret) FROM users WHERE id = 'u1'`)
		requireString(t, pluginDB, "session-token", `SELECT token FROM sessions`)
		mustExec(t, pluginDB, `UPDATE users SET authdata = 'changed' WHERE id = 'u1'`)
	})

	t.Run("its migrations can change tables made while it ran on the server, and back", func(t *testing.T) {
		mustExec(t, pluginDB, `
			ALTER TABLE plug_legacy ADD COLUMN note text;
			CREATE INDEX plug_legacy_note ON plug_legacy (note);
			CREATE TABLE plug_new (id serial PRIMARY KEY, legacy_id text REFERENCES plug_legacy (id));
			INSERT INTO plug_new (legacy_id) VALUES ('from-the-server');`)
		requireString(t, pluginDB, allTablesCore, `SELECT tableowner FROM pg_tables WHERE tablename = 'plug_new'`)
		mustExec(t, env.core, `ALTER TABLE plug_new ADD COLUMN note text; DROP INDEX plug_legacy_note`)
	})

	t.Run("a new plugin_ensure and a password rotation keep the access", func(t *testing.T) {
		mustExec(t, env.admin, `SELECT mm_provision.plugin_ensure('at_v1', 8, false)`)
		env.setLogin(t, "at_v1", "b", role)
		rotated := env.connect(t, "at_v1", "b")
		requireString(t, rotated, "public", `SHOW search_path`)
		requireString(t, rotated, allTablesCore, `SELECT current_user`)
		mustExec(t, rotated, `DISCARD ALL`)
		mustExec(t, rotated, `ALTER TABLE plug_legacy ADD COLUMN rotated text`)
	})

	t.Run("it cannot manage plugin roles, even if Mattermost can", func(t *testing.T) {
		mustExec(t, env.admin, `GRANT mm_provision_callers, mm_provision_privileged_callers TO `+allTablesCore)
		mustExec(t, env.core, `SELECT mm_provision.plugin_ensure('at_other', 4)`)
		requireDenied(t, pluginDB, `SELECT mm_provision.plugin_ensure('at_other', 4)`)
		requireDenied(t, pluginDB, `SELECT mm_provision.plugin_grant_privileged('at_other')`)
	})

	t.Run("revoking ends open sessions and leaves no access", func(t *testing.T) {
		conn, err := pluginDB.Conn(context.Background())
		require.NoError(t, err)
		defer conn.Close()
		_, err = conn.ExecContext(context.Background(), `SELECT 1`)
		require.NoError(t, err)

		mustExec(t, env.admin, `SELECT mm_provision.plugin_revoke_privileged('at_v1')`)
		_, err = conn.ExecContext(context.Background(), `SELECT 1 FROM public.users`)
		require.Error(t, err, "the open session must be gone")
		requireDenied(t, connect(), `SELECT 1 FROM public.users`)
		requireDenied(t, connect(), `SET ROLE `+allTablesCore)
		requireString(t, env.core, "1", `SELECT count(*) FROM plug_new`)
		env.setLogin(t, "at_v1", "a", owner)
		requireDenied(t, connect(), `SELECT 1 FROM public.users`)

		var actions string
		require.NoError(t, env.admin.QueryRow(`
			SELECT string_agg(action, ',' ORDER BY at) FROM mm_provision.audit_log
			WHERE target = 'mm_p_at_v1' AND action LIKE '%privileged'`).Scan(&actions))
		require.Equal(t, "grant_privileged,revoke_privileged", actions)
	})
}

// A v2 plugin has its own schema as well and keeps creating its tables there.
func TestAllTables_PluginWithOwnSchema(t *testing.T) {
	env := newAllTablesEnv(t)
	owner := env.addPlugin(t, "at_v2", true)
	connect := func() *sql.DB { return env.connect(t, "at_v2", "a") }
	require.Equal(t, owner, env.grant(t, "at_v2"))

	pluginDB := connect()
	mustExec(t, pluginDB, `CREATE TABLE own_data (id int); ALTER TABLE plug_legacy ADD COLUMN v2 text`)
	requireString(t, pluginDB, "mm_p_at_v2/"+owner, `SELECT schemaname || '/' || tableowner FROM pg_tables WHERE tablename = 'own_data'`)
	requireString(t, pluginDB, "session-token", `SELECT token FROM sessions`)

	mustExec(t, env.admin, `SELECT mm_provision.plugin_revoke_privileged('at_v2')`)
	requireDenied(t, connect(), `SELECT 1 FROM public.sessions`)
	mustExec(t, connect(), `INSERT INTO own_data VALUES (1)`)
}

func TestDoctorAllTables(t *testing.T) {
	env := newAllTablesEnv(t)
	ctx := context.Background()
	check := func(want string, wantPrivileges []string) {
		t.Helper()
		problem, err := DoctorCheckAllTables(ctx, env.core, "mm_p_at_v1_o")
		require.NoError(t, err)
		if want == "" {
			require.Empty(t, problem)
		} else {
			require.Contains(t, problem, want)
		}
		privileges, err := DoctorCheckCorePrivileges(ctx, env.core, "mm_p_at_v1_o")
		require.NoError(t, err)
		require.Equal(t, wantPrivileges, privileges)
	}

	check("does not exist", nil)
	env.addPlugin(t, "at_v1", false)
	check("is not a member of "+allTablesCore, nil)
	env.grant(t, "at_v1")
	check("", []string{"member of " + allTablesCore})

	mustExec(t, env.admin, `ALTER ROLE `+allTablesCore+` SUPERUSER`)
	problem, err := DoctorCheckAllTables(ctx, env.core, "mm_p_at_v1_o")
	require.NoError(t, err)
	require.Contains(t, problem, "superuser")
}

func TestAllTables_DropEndsTheGrant(t *testing.T) {
	env := newAllTablesEnv(t)
	env.addPlugin(t, "at_v1", false)
	env.setLogin(t, "at_v1", "a", env.grant(t, "at_v1"))
	mustExec(t, env.connect(t, "at_v1", "a"), `CREATE TABLE plug_new (id int)`)

	mustExec(t, env.admin, `SELECT mm_provision.plugin_drop('at_v1', false)`)
	env.addPlugin(t, "at_v1", false)
	requireDenied(t, env.connect(t, "at_v1", "a"), `SELECT 1 FROM public.users`)

	env.setLogin(t, "at_v1", "a", env.grant(t, "at_v1"))
	mustExec(t, env.admin, `GRANT mm_provision_purge_callers TO mmuser`)
	mustExec(t, env.admin, `SELECT mm_provision.plugin_drop('at_v1', true)`)
	requireString(t, env.core, "0", `SELECT count(*) FROM plug_new`)
	requireString(t, env.core, "1", `SELECT count(*) FROM users`)
}

// Managed PostgreSQL gives no superuser: the admin that made Mattermost's role runs the bootstrap.
func TestAllTables_BootstrapWithoutSuperuser(t *testing.T) {
	env := newAllTablesEnv(t)
	_, _ = env.admin.Exec(`DROP ROLE IF EXISTS mm_all_tables_admin`)
	mustExec(t, env.admin, `CREATE ROLE mm_all_tables_admin LOGIN PASSWORD 'admin_pass' CREATEROLE`)
	t.Cleanup(func() {
		_, _ = env.admin.Exec(`DROP OWNED BY mm_all_tables_admin CASCADE; DROP ROLE mm_all_tables_admin`)
	})
	mustExec(t, env.admin, `
		REVOKE `+allTablesCore+` FROM mm_plugin_admin;
		GRANT `+allTablesCore+` TO mm_all_tables_admin WITH ADMIN TRUE`)
	adminDB := openPG(t, dsnFor("mm_all_tables_admin", "admin_pass", allTablesDB))
	coreGrant := ProductionMMProvisionSQL[strings.LastIndex(ProductionMMProvisionSQL, "DO $$"):]
	mustExec(t, adminDB, `BEGIN; SET LOCAL mm_provision.core_role = '`+allTablesCore+`';`+coreGrant)
	mustExec(t, env.admin, `SELECT mm_provision.plugin_ensure('at_v1', 8, false)`)
	env.grant(t, "at_v1")
}

func TestAllTables_GrantRefused(t *testing.T) {
	env := newAllTablesEnv(t)
	env.addPlugin(t, "at_v1", false)
	const grant = `SELECT mm_provision.plugin_grant_privileged('at_v1')`

	t.Run("caller without the privileged role", func(t *testing.T) {
		mustExec(t, env.admin, `GRANT mm_provision_callers TO `+allTablesCore)
		requireDenied(t, env.core, grant)
	})
	t.Run("multi-tenant database", func(t *testing.T) {
		mustExec(t, env.admin, `UPDATE mm_provision.settings SET ns_mode = 'session_user'`)
		requireDenied(t, env.admin, grant)
		mustExec(t, env.admin, `UPDATE mm_provision.settings SET ns_mode = 'fixed'`)
	})
	t.Run("Mattermost's role is a superuser", func(t *testing.T) {
		mustExec(t, env.admin, `ALTER ROLE `+allTablesCore+` SUPERUSER`)
		requireDenied(t, env.admin, grant)
		mustExec(t, env.admin, `ALTER ROLE `+allTablesCore+` NOSUPERUSER`)
	})
	t.Run("the gatekeeper has no ADMIN on Mattermost's role", func(t *testing.T) {
		mustExec(t, env.admin, `REVOKE `+allTablesCore+` FROM mm_plugin_admin`)
		requireDenied(t, env.admin, grant)
	})
}
