// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

// ProductionMMProvisionSQL is the Track C4 parameterized PG 16+ SECURITY DEFINER gatekeeper
// (<300 lines SQL) implementing S1-S6 and S9:
//   - Cluster-global mm_plugins umbrella group, mm_provision_callers, mm_provision_purge_callers
//   - 4 functions: plugin_ensure, plugin_set_login, plugin_drop, plugin_reconcile_roles
//   - Parameterized search_path, statement_timeout_ms, own_schema on/off, view_schema, read_only
//   - max_conn_limit = 32 (reject >32, never clamp)
//   - Audit log (mm_provision.audit_log) and one-statement kill switch
const ProductionMMProvisionSQL = `
DO $$
BEGIN
    IF current_setting('server_version_num')::int < 160000 THEN
        RAISE EXCEPTION 'mm_provision requires PostgreSQL 16+ (got %)', current_setting('server_version');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_plugins') THEN
        CREATE ROLE mm_plugins NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_provision_callers') THEN
        CREATE ROLE mm_provision_callers NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_provision_purge_callers') THEN
        CREATE ROLE mm_provision_purge_callers NOLOGIN;
    END IF;
END $$;

CREATE SCHEMA IF NOT EXISTS mm_provision;
REVOKE ALL ON SCHEMA mm_provision FROM PUBLIC;
GRANT USAGE ON SCHEMA mm_provision TO mm_provision_callers;

CREATE TABLE IF NOT EXISTS mm_provision.settings (
    id             int PRIMARY KEY CHECK (id = 1),
    namespace      text NOT NULL DEFAULT 'mm',
    max_conn_limit int  NOT NULL DEFAULT 32,
    core_role      text NOT NULL DEFAULT 'mmuser'
);
INSERT INTO mm_provision.settings (id, namespace, max_conn_limit, core_role)
VALUES (1, 'mm', 32, 'mmuser')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS mm_provision.audit_log (
    id          bigserial   PRIMARY KEY,
    called_at   timestamptz NOT NULL DEFAULT now(),
    caller_role text        NOT NULL,
    action      text        NOT NULL,
    plugin_slug text        NOT NULL,
    detail      text        NOT NULL DEFAULT ''
);

-- Core-owned lowercase unquoted views (<ns>_v1 and <ns>_cv1) exposing allowlisted columns only.
CREATE SCHEMA IF NOT EXISTS mm_v1;
CREATE SCHEMA IF NOT EXISTS mm_cv1;
REVOKE ALL ON SCHEMA mm_v1 FROM PUBLIC;
REVOKE ALL ON SCHEMA mm_cv1 FROM PUBLIC;

-- Narrow read-only views for Boards (cards.go): expose ONLY metadata/delta columns,
-- never message bodies, props, file_ids, or property values.
DO $$
BEGIN
    IF to_regclass('public.posts') IS NOT NULL THEN
        CREATE OR REPLACE VIEW mm_v1.posts AS
        SELECT id, channelid, rootid, type, createat, updateat, deleteat
        FROM public.posts;
        REVOKE ALL ON TABLE mm_v1.posts FROM PUBLIC;
    END IF;
    IF to_regclass('public.propertyvalues') IS NOT NULL THEN
        CREATE OR REPLACE VIEW mm_v1.property_values AS
        SELECT targetid, targettype, updateat, deleteat
        FROM public.propertyvalues;
        REVOKE ALL ON TABLE mm_v1.property_values FROM PUBLIC;

        -- Alias matching unquoted PostgreSQL identifier folding of "PropertyValues" in boards-v2/server/sqlstore/cards.go.
        CREATE OR REPLACE VIEW mm_v1.propertyvalues AS
        SELECT targetid, targettype, updateat, deleteat
        FROM public.propertyvalues;
        REVOKE ALL ON TABLE mm_v1.propertyvalues FROM PUBLIC;
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(
    p_slug                 text,
    p_conn_limit           int     DEFAULT 8,
    p_own_schema           boolean DEFAULT true,
    p_view_schema          text    DEFAULT NULL,
    p_statement_timeout_ms int     DEFAULT 30000,
    p_read_only            boolean DEFAULT false,
    p_extensions           text[]  DEFAULT ARRAY[]::text[]
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns         text;
    v_max_conn   int;
    v_core_role  text;
    v_owner      text;
    v_schema     text;
    v_path       text := '';
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;

    SELECT namespace, max_conn_limit, core_role INTO v_ns, v_max_conn, v_core_role
    FROM mm_provision.settings WHERE id = 1;

    IF p_conn_limit < 1 OR p_conn_limit > v_max_conn THEN
        RAISE EXCEPTION 'requested conn_limit % exceeds max_conn_limit %', p_conn_limit, v_max_conn;
    END IF;
    IF p_view_schema IS NOT NULL AND p_view_schema NOT IN (v_ns || '_v1', v_ns || '_cv1', 'public') THEN
        RAISE EXCEPTION 'disallowed view_schema: %', p_view_schema;
    END IF;

    v_owner  := v_ns || '_p_' || p_slug || '_owner';
    v_schema := v_ns || '_p_' || p_slug;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_owner) THEN
        EXECUTE format('CREATE ROLE %I NOLOGIN', v_owner);
    END IF;

    IF p_own_schema THEN
        EXECUTE format('CREATE SCHEMA IF NOT EXISTS %I AUTHORIZATION %I', v_schema, v_owner);
        EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', v_schema);
        -- Core backup read grant: SELECT only, no DELETE/UPDATE/INSERT.
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_core_role) THEN
            EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', v_schema, v_core_role);
            EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON TABLES TO %I', v_owner, v_schema, v_core_role);
        END IF;
        v_path := quote_ident(v_schema);
    END IF;

    IF p_view_schema IS NOT NULL THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', p_view_schema, v_owner);
        EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO %I', p_view_schema, v_owner);
        IF v_path <> '' THEN
            v_path := v_path || ', ' || quote_ident(p_view_schema);
        ELSE
            v_path := quote_ident(p_view_schema);
        END IF;
    END IF;

    IF v_path = '' THEN
        v_path := 'pg_temp';
    END IF;

    EXECUTE format('ALTER ROLE %I SET search_path = %s', v_owner, v_path);
    EXECUTE format('ALTER ROLE %I SET statement_timeout = %L', v_owner, p_statement_timeout_ms::text || 'ms');
    IF p_read_only THEN
        EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = on', v_owner);
    ELSE
        EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = off', v_owner);
    END IF;

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_ensure', p_slug, format('own=%s view=%s conn=%s ro=%s', p_own_schema, coalesce(p_view_schema,'none'), p_conn_limit, p_read_only));

    RETURN v_owner;
END;
$$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_set_login(
    p_slug           text,
    p_slot           text,
    p_scram_verifier text,
    p_conn_limit     int DEFAULT 8
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns       text;
    v_max_conn int;
    v_owner    text;
    v_login    text;
    v_cfg      text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;
    IF p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'invalid slot: % (must be a or b)', p_slot;
    END IF;
    IF p_scram_verifier IS NULL OR p_scram_verifier !~ '^SCRAM-SHA-256\$[0-9]{4,7}:[A-Za-z0-9+/]+={0,2}\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$' THEN
        RAISE EXCEPTION 'mm_provision: password must be a SCRAM-SHA-256 verifier'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    SELECT namespace, max_conn_limit INTO v_ns, v_max_conn FROM mm_provision.settings WHERE id = 1;
    IF p_conn_limit < 1 OR p_conn_limit > v_max_conn THEN
        RAISE EXCEPTION 'requested conn_limit % exceeds max_conn_limit %', p_conn_limit, v_max_conn;
    END IF;

    v_owner := v_ns || '_p_' || p_slug || '_owner';
    v_login := v_ns || '_p_' || p_slug || '_' || p_slot;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_owner) THEN
        RAISE EXCEPTION 'owner role % does not exist; run plugin_ensure first', v_owner;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_login) THEN
        EXECUTE format('CREATE ROLE %I LOGIN PASSWORD %L CONNECTION LIMIT %s', v_login, p_scram_verifier, p_conn_limit);
    ELSE
        EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L CONNECTION LIMIT %s', v_login, p_scram_verifier, p_conn_limit);
    END IF;

    EXECUTE format('GRANT mm_plugins TO %I', v_login);
    EXECUTE format('GRANT %I TO %I WITH INHERIT TRUE, SET TRUE', v_owner, v_login);
    -- Copy owner's search_path/timeout/read-only settings onto the login role.
    -- Note: ALTER ROLE <login> SET ROLE <owner> runs in the post-login Adopt step (S3)
    -- because PG 16 forbids SET role inside a SECURITY DEFINER function (SQLSTATE 42501).
    FOR v_cfg IN
        SELECT unnest(rolconfig) FROM pg_roles WHERE rolname = v_owner
    LOOP
        DECLARE
            v_k text := split_part(v_cfg, '=', 1);
            v_v text := substr(v_cfg, strpos(v_cfg, '=') + 1);
        BEGIN
            IF v_k = 'role' THEN
                CONTINUE;
            ELSIF v_k = 'search_path' THEN
                EXECUTE format('ALTER ROLE %I SET search_path = %s', v_login, v_v);
            ELSE
                EXECUTE format('ALTER ROLE %I SET %I = %L', v_login, v_k, v_v);
            END IF;
        END;
    END LOOP;

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_set_login', p_slug, 'slot=' || p_slot);

    RETURN v_login;
END;
$$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_drop(
    p_slug  text,
    p_purge boolean DEFAULT false
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns     text;
    v_schema text;
    v_loginA text;
    v_loginB text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;
    IF p_purge AND NOT pg_has_role(session_user, 'mm_provision_purge_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: purge requires mm_provision_purge_callers';
    END IF;

    SELECT namespace INTO v_ns FROM mm_provision.settings WHERE id = 1;
    v_schema := v_ns || '_p_' || p_slug;
    v_loginA := v_ns || '_p_' || p_slug || '_a';
    v_loginB := v_ns || '_p_' || p_slug || '_b';

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_loginA) THEN
        EXECUTE format('ALTER ROLE %I NOLOGIN', v_loginA);
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_loginB) THEN
        EXECUTE format('ALTER ROLE %I NOLOGIN', v_loginB);
    END IF;

    IF p_purge THEN
        EXECUTE format('DROP SCHEMA IF EXISTS %I CASCADE', v_schema);
    END IF;

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_drop', p_slug, 'purge=' || p_purge::text);
END;
$$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_reconcile_roles(
    p_slug text
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns     text;
    v_owner  text;
    v_schema text;
    v_tbl    record;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;

    SELECT namespace INTO v_ns FROM mm_provision.settings WHERE id = 1;
    v_owner  := v_ns || '_p_' || p_slug || '_owner';
    v_schema := v_ns || '_p_' || p_slug;

    IF EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = v_schema) THEN
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', v_schema, v_owner);
        FOR v_tbl IN SELECT tablename FROM pg_tables WHERE schemaname = v_schema LOOP
            EXECUTE format('ALTER TABLE %I.%I OWNER TO %I', v_schema, v_tbl.tablename, v_owner);
        END LOOP;
    END IF;

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_reconcile_roles', p_slug, 'reconciled');
END;
$$;

GRANT EXECUTE ON FUNCTION mm_provision.plugin_ensure(text, int, boolean, text, int, boolean, text[]) TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION mm_provision.plugin_set_login(text, text, text, int) TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION mm_provision.plugin_drop(text, boolean) TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION mm_provision.plugin_reconcile_roles(text) TO mm_provision_callers;

CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_views(
    p_slug        text,
    p_view_schema text,
    p_views       text[]
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns    text;
    v_owner text;
    v_view  text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;
    SELECT namespace INTO v_ns FROM mm_provision.settings WHERE id = 1;
    IF p_view_schema NOT IN (v_ns || '_v1', v_ns || '_cv1') THEN
        RAISE EXCEPTION 'disallowed view_schema for narrow grant: %', p_view_schema;
    END IF;

    v_owner := v_ns || '_p_' || p_slug || '_owner';
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_owner) THEN
        RAISE EXCEPTION 'owner role % does not exist; run plugin_ensure first', v_owner;
    END IF;

    EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', p_view_schema, v_owner);
    FOREACH v_view IN ARRAY p_views LOOP
        IF v_view !~ '^[a-z][a-z0-9_]{0,62}$' THEN
            RAISE EXCEPTION 'invalid view name: %', v_view;
        END IF;
        EXECUTE format('GRANT SELECT ON TABLE %I.%I TO %I', p_view_schema, v_view, v_owner);
    END LOOP;

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_grant_views', p_slug, format('schema=%s views=%s', p_view_schema, array_to_string(p_views, ',')));
END;
$$;

GRANT EXECUTE ON FUNCTION mm_provision.plugin_grant_views(text, text, text[]) TO mm_provision_callers;

-- Grants read/write access on all Core (public) tables ONLY to a privileged plugin's own owner role.
-- Requires explicit admin consent + privilegedApproved: true on the MattermostPlugin CR in Mode 4.
CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_privileged(
    p_slug text
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    v_ns    text;
    v_owner text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'invalid plugin slug: %', coalesce(p_slug, '<null>');
    END IF;

    SELECT namespace INTO v_ns FROM mm_provision.settings WHERE id = 1;
    v_owner := v_ns || '_p_' || p_slug || '_owner';
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_owner) THEN
        RAISE EXCEPTION 'owner role % does not exist; run plugin_ensure first', v_owner;
    END IF;

    EXECUTE format('GRANT USAGE ON SCHEMA public TO %I', v_owner);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', v_owner);
    EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', v_owner);

    INSERT INTO mm_provision.audit_log (caller_role, action, plugin_slug, detail)
    VALUES (session_user, 'plugin_grant_privileged', p_slug, 'tier=privileged all_tables_rw=owner_only');
END;
$$;

GRANT EXECUTE ON FUNCTION mm_provision.plugin_grant_privileged(text) TO mm_provision_callers;
`

// BoardsMMV1ViewsSQL creates the narrow read-only mm_v1 views required by Boards'
// server/sqlstore/cards.go (GetCardPostIDs, GetCardRefsBefore, GetCardChanges) with
// zero public grants and only allowlisted metadata/delta columns.
const BoardsMMV1ViewsSQL = `
CREATE SCHEMA IF NOT EXISTS mm_v1;
REVOKE ALL ON SCHEMA mm_v1 FROM PUBLIC;

CREATE OR REPLACE VIEW mm_v1.posts AS
SELECT id, channelid, rootid, type, createat, updateat, deleteat
FROM public.posts;
REVOKE ALL ON TABLE mm_v1.posts FROM PUBLIC;

CREATE OR REPLACE VIEW mm_v1.property_values AS
SELECT targetid, targettype, updateat, deleteat
FROM public.propertyvalues;
REVOKE ALL ON TABLE mm_v1.property_values FROM PUBLIC;

CREATE OR REPLACE VIEW mm_v1.propertyvalues AS
SELECT targetid, targettype, updateat, deleteat
FROM public.propertyvalues;
REVOKE ALL ON TABLE mm_v1.propertyvalues FROM PUBLIC;
`

// BoardsMMV1ViewNames lists the narrow views granted to Boards via mm_provision.plugin_grant_views.
var BoardsMMV1ViewNames = []string{"posts", "property_values", "propertyvalues"}

// BoardsPostsViewColumns lists the exact allowlisted columns exposed by mm_v1.posts.
var BoardsPostsViewColumns = []string{"id", "channelid", "rootid", "type", "createat", "updateat", "deleteat"}

// BoardsPropertyValuesViewColumns lists the exact allowlisted columns exposed by mm_v1.property_values.
var BoardsPropertyValuesViewColumns = []string{"targetid", "targettype", "updateat", "deleteat"}
