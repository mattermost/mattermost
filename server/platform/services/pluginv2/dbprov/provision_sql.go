// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

// ProductionMMProvisionSQL bootstraps the PostgreSQL 16+ SECURITY DEFINER gatekeeper
// owned by mm_plugin_admin.
const ProductionMMProvisionSQL = `
DO $$
BEGIN
    IF current_setting('server_version_num')::int < 160000 THEN
        RAISE EXCEPTION 'mm_provision requires PostgreSQL 16+ (got %)', current_setting('server_version');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_plugin_admin') THEN
        CREATE ROLE mm_plugin_admin NOLOGIN CREATEROLE NOINHERIT;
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
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_password') THEN
        EXECUTE 'GRANT rds_password TO mm_plugin_admin';
    END IF;
END $$;

GRANT mm_plugins TO mm_plugin_admin WITH ADMIN TRUE, INHERIT FALSE, SET FALSE;
DO $$
DECLARE
    v_ext_schema text;
BEGIN
    EXECUTE format('GRANT CREATE ON DATABASE %I TO mm_plugin_admin', current_database());
    FOR v_ext_schema IN
        SELECT DISTINCT n.nspname
        FROM pg_extension e
        JOIN pg_namespace n ON n.oid = e.extnamespace
        WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
    LOOP
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO mm_plugin_admin WITH GRANT OPTION', v_ext_schema);
    END LOOP;
END $$;
GRANT mm_plugin_admin TO CURRENT_USER WITH SET TRUE, INHERIT FALSE;
CREATE SCHEMA IF NOT EXISTS mm_provision AUTHORIZATION mm_plugin_admin;

CREATE SCHEMA IF NOT EXISTS mm_v1;
CREATE SCHEMA IF NOT EXISTS mm_cv1;
REVOKE ALL ON SCHEMA mm_v1 FROM PUBLIC;
REVOKE ALL ON SCHEMA mm_cv1 FROM PUBLIC;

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

        CREATE OR REPLACE VIEW mm_v1.propertyvalues AS
        SELECT targetid, targettype, updateat, deleteat
        FROM public.propertyvalues;
        REVOKE ALL ON TABLE mm_v1.propertyvalues FROM PUBLIC;
    END IF;
END $$;

GRANT USAGE ON SCHEMA mm_v1 TO mm_plugin_admin WITH GRANT OPTION;
GRANT USAGE ON SCHEMA mm_cv1 TO mm_plugin_admin WITH GRANT OPTION;
GRANT SELECT ON ALL TABLES IN SCHEMA mm_v1 TO mm_plugin_admin WITH GRANT OPTION;
GRANT SELECT ON ALL TABLES IN SCHEMA mm_cv1 TO mm_plugin_admin WITH GRANT OPTION;
ALTER DEFAULT PRIVILEGES IN SCHEMA mm_v1 GRANT SELECT ON TABLES TO mm_plugin_admin WITH GRANT OPTION;
ALTER DEFAULT PRIVILEGES IN SCHEMA mm_cv1 GRANT SELECT ON TABLES TO mm_plugin_admin WITH GRANT OPTION;

GRANT USAGE ON SCHEMA public TO mm_plugin_admin WITH GRANT OPTION;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO mm_plugin_admin WITH GRANT OPTION;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO mm_plugin_admin WITH GRANT OPTION;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO mm_plugin_admin WITH GRANT OPTION;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO mm_plugin_admin WITH GRANT OPTION;

SET ROLE mm_plugin_admin;

CREATE TABLE IF NOT EXISTS mm_provision.settings (
    singleton      boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    ns_mode        text NOT NULL CHECK (ns_mode IN ('fixed', 'session_user')),
    fixed_ns       text CHECK (fixed_ns ~ '^[a-z][a-z0-9_]{0,15}$'),
    tenant_regex   text NOT NULL DEFAULT '^id_[a-z0-9]{26}$',
    core_role      name,
    max_plugins    int NOT NULL DEFAULT 16,
    max_conn_limit int NOT NULL DEFAULT 32
);

INSERT INTO mm_provision.settings (ns_mode, fixed_ns, core_role)
VALUES ('fixed', 'mm', 'mmuser')
ON CONFLICT (singleton) DO NOTHING;

CREATE TABLE IF NOT EXISTS mm_provision.audit_log (
    at        timestamptz NOT NULL DEFAULT clock_timestamp(),
    caller    name NOT NULL,
    client    inet,
    action    text NOT NULL,
    target    text NOT NULL
);

CREATE OR REPLACE FUNCTION mm_provision._ctx(p_slug text, OUT ns text, OUT base text, OUT core name)
LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    s mm_provision.settings;
BEGIN
    SELECT * INTO STRICT s FROM mm_provision.settings;
    IF s.ns_mode = 'session_user' THEN
        IF session_user !~ s.tenant_regex THEN
            RAISE EXCEPTION 'mm_provision: % is not a tenant role', session_user
                USING ERRCODE = 'insufficient_privilege';
        END IF;
        ns := session_user;
        core := session_user;
    ELSE
        ns := s.fixed_ns;
        core := s.core_role;
    END IF;
    IF p_slug IS NULL OR p_slug !~ '^[a-z][a-z0-9_]{0,19}$' THEN
        RAISE EXCEPTION 'mm_provision: invalid plugin slug' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    base := ns || '_p_' || p_slug;
    IF octet_length(base || '_o') > 63 THEN
        RAISE EXCEPTION 'mm_provision: name too long' USING ERRCODE = 'name_too_long';
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision._audit(p_action text, p_target text) RETURNS void
LANGUAGE sql
SET search_path = pg_catalog, pg_temp
AS $$
    INSERT INTO mm_provision.audit_log (caller, client, action, target)
    VALUES (session_user, inet_client_addr(), p_action, p_target);
$$;

CREATE OR REPLACE FUNCTION mm_provision._assert_managed(p_role text, p_marker text) RETURNS void
LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_roles r
        WHERE r.rolname = p_role
          AND shobj_description(r.oid, 'pg_authid') = p_marker
    ) THEN
        RAISE EXCEPTION 'mm_provision: role % is not managed by this gatekeeper', p_role
            USING ERRCODE = 'insufficient_privilege';
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(
    p_slug                 text,
    p_conn_limit           int     DEFAULT 10,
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
    c             record;
    s             mm_provision.settings;
    marker        text;
    owner         text;
    login         text;
    slot          text;
    n             int;
    v_path        text := '';
    v_ext         text;
    ext_schema    text;
    added_schemas text[] := ARRAY[]::text[];
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    SELECT * INTO STRICT s FROM mm_provision.settings;
    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';

    IF p_conn_limit IS NULL THEN
        p_conn_limit := 10;
    END IF;
    IF p_conn_limit < 1 OR p_conn_limit > s.max_conn_limit THEN
        RAISE EXCEPTION 'mm_provision: connection limit % out of bounds [1, %]', p_conn_limit, s.max_conn_limit
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_view_schema IS NOT NULL AND p_view_schema NOT IN (c.ns || '_v1', c.ns || '_cv1', 'public') THEN
        RAISE EXCEPTION 'mm_provision: disallowed view_schema: %', p_view_schema
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = owner) THEN
        PERFORM mm_provision._assert_managed(owner, marker);
    ELSE
        SELECT count(*) INTO n FROM pg_roles
        WHERE rolname LIKE replace(c.ns, '_', '\_') || '\_p\_%\_o';
        IF n >= s.max_plugins THEN
            RAISE EXCEPTION 'mm_provision: plugin quota (%) reached for %', s.max_plugins, c.ns
                USING ERRCODE = 'configuration_limit_exceeded';
        END IF;
        EXECUTE format('CREATE ROLE %I NOLOGIN', owner);
        EXECUTE format('COMMENT ON ROLE %I IS %L', owner, marker);
        EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', owner);
    END IF;

    IF p_own_schema THEN
        IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = c.base) THEN
            IF NOT EXISTS (SELECT 1 FROM pg_namespace n2 JOIN pg_roles r ON r.oid = n2.nspowner
                           WHERE n2.nspname = c.base AND r.rolname = owner) THEN
                RAISE EXCEPTION 'mm_provision: schema % exists with a different owner', c.base
                    USING ERRCODE = 'insufficient_privilege';
            END IF;
        ELSE
            EXECUTE format('CREATE SCHEMA %I AUTHORIZATION %I', c.base, owner);
            EXECUTE format('COMMENT ON SCHEMA %I IS %L', c.base, marker || ':owner=' || owner);
        END IF;
        EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', c.base);
        IF c.core IS NOT NULL AND EXISTS (SELECT 1 FROM pg_roles WHERE rolname = c.core) THEN
            EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', c.base, c.core);
            EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON TABLES TO %I',
                           owner, c.base, c.core);
            EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON SEQUENCES TO %I',
                           owner, c.base, c.core);
        END IF;
        v_path := quote_ident(c.base);
        added_schemas := array_append(added_schemas, c.base);
    END IF;

    IF p_view_schema IS NOT NULL THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', p_view_schema, owner);
        EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO %I', p_view_schema, owner);
        IF NOT (p_view_schema = ANY(added_schemas)) THEN
            IF v_path <> '' THEN
                v_path := v_path || ', ' || quote_ident(p_view_schema);
            ELSE
                v_path := quote_ident(p_view_schema);
            END IF;
            added_schemas := array_append(added_schemas, p_view_schema);
        END IF;
    END IF;

    IF p_extensions IS NOT NULL THEN
        FOREACH v_ext IN ARRAY p_extensions LOOP
            SELECT n3.nspname INTO ext_schema
            FROM pg_extension e JOIN pg_namespace n3 ON n3.oid = e.extnamespace
            WHERE e.extname = v_ext;
            IF ext_schema IS NULL THEN
                RAISE EXCEPTION 'mm_provision: extension % is not installed', v_ext
                    USING ERRCODE = 'invalid_parameter_value';
            END IF;
            EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', ext_schema, owner);
            IF ext_schema <> 'public' AND NOT (ext_schema = ANY(added_schemas)) THEN
                IF v_path <> '' THEN
                    v_path := v_path || ', ' || quote_ident(ext_schema);
                ELSE
                    v_path := quote_ident(ext_schema);
                END IF;
                added_schemas := array_append(added_schemas, ext_schema);
            END IF;
        END LOOP;
    END IF;

    IF v_path = '' THEN
        v_path := 'pg_temp';
    END IF;

    EXECUTE format('ALTER ROLE %I SET search_path = %s', owner, v_path);
    EXECUTE format('ALTER ROLE %I SET statement_timeout = %L', owner, p_statement_timeout_ms::text || 'ms');
    EXECUTE format('ALTER ROLE %I SET lock_timeout = %L', owner, '5s');
    EXECUTE format('ALTER ROLE %I SET idle_in_transaction_session_timeout = %L', owner, '60s');
    IF p_read_only THEN
        EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = on', owner);
    ELSE
        EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = off', owner);
    END IF;

    FOREACH slot IN ARRAY ARRAY['a', 'b'] LOOP
        login := c.base || '_' || slot;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            PERFORM mm_provision._assert_managed(login, marker);
        ELSE
            EXECUTE format(
                'CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS '
                'INHERIT IN ROLE %I, mm_plugins', login, owner);
            EXECUTE format('COMMENT ON ROLE %I IS %L', login, marker);
        END IF;
        EXECUTE format('ALTER ROLE %I CONNECTION LIMIT %s', login, p_conn_limit);
        EXECUTE format('ALTER ROLE %I SET search_path = %s', login, v_path);
        EXECUTE format('ALTER ROLE %I SET statement_timeout = %L', login, p_statement_timeout_ms::text || 'ms');
        EXECUTE format('ALTER ROLE %I SET lock_timeout = %L', login, '5s');
        EXECUTE format('ALTER ROLE %I SET idle_in_transaction_session_timeout = %L', login, '60s');
        IF p_read_only THEN
            EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = on', login);
        ELSE
            EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = off', login);
        END IF;
    END LOOP;

    PERFORM mm_provision._audit('ensure', c.base);
    RETURN owner;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_set_login(
    p_slug           text,
    p_slot           text,
    p_scram_verifier text,
    p_conn_limit     int DEFAULT NULL
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c      record;
    s      mm_provision.settings;
    marker text;
    owner  text;
    login  text;
    v_cfg  text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    SELECT * INTO STRICT s FROM mm_provision.settings;
    IF p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_scram_verifier IS NULL OR p_scram_verifier !~ '^SCRAM-SHA-256\$[0-9]{4,7}:[A-Za-z0-9+/]+={0,2}\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$' THEN
        RAISE EXCEPTION 'mm_provision: password must be a SCRAM-SHA-256 verifier'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_conn_limit IS NOT NULL AND (p_conn_limit < 1 OR p_conn_limit > s.max_conn_limit) THEN
        RAISE EXCEPTION 'mm_provision: connection limit % out of bounds [1, %]', p_conn_limit, s.max_conn_limit
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(owner, marker);
    PERFORM mm_provision._assert_managed(login, marker);

    IF p_conn_limit IS NOT NULL THEN
        EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L CONNECTION LIMIT %s', login, p_scram_verifier, p_conn_limit);
    ELSE
        EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L', login, p_scram_verifier);
    END IF;

    FOR v_cfg IN
        SELECT unnest(rolconfig) FROM pg_roles WHERE rolname = owner
    LOOP
        DECLARE
            v_k text := split_part(v_cfg, '=', 1);
            v_v text := substr(v_cfg, strpos(v_cfg, '=') + 1);
        BEGIN
            IF v_k = 'role' THEN
                CONTINUE;
            ELSIF v_k = 'search_path' THEN
                EXECUTE format('ALTER ROLE %I SET search_path = %s', login, v_v);
            ELSE
                EXECUTE format('ALTER ROLE %I SET %I = %L', login, v_k, v_v);
            END IF;
        END;
    END LOOP;

    IF to_regclass('pgbouncer.pgbouncer_users') IS NOT NULL THEN
        DELETE FROM pgbouncer.pgbouncer_users WHERE usename = login;
        INSERT INTO pgbouncer.pgbouncer_users (usename, passwd) VALUES (login, p_scram_verifier);
    END IF;

    PERFORM mm_provision._audit('set_login', login);
    RETURN login;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_disable_login(
    p_slug text,
    p_slot text
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c     record;
    login text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    IF p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(login, 'mattermost-plugin:v1:' || c.ns || ':' || p_slug);
    EXECUTE format('ALTER ROLE %I NOLOGIN PASSWORD NULL', login);
    IF to_regclass('pgbouncer.pgbouncer_users') IS NOT NULL THEN
        DELETE FROM pgbouncer.pgbouncer_users WHERE usename = login;
    END IF;
    PERFORM mm_provision._audit('disable_login', login);
    RETURN login;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_drop(
    p_slug       text,
    p_purge_data boolean DEFAULT false
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c      record;
    marker text;
    owner  text;
    login  text;
    slot   text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF p_purge_data AND NOT pg_has_role(session_user, 'mm_provision_purge_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'mm_provision: purge requires mm_provision_purge_callers'
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);
    FOREACH slot IN ARRAY ARRAY['a', 'b'] LOOP
        login := c.base || '_' || slot;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            PERFORM mm_provision._assert_managed(login, marker);
            EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', login);
            EXECUTE format('REASSIGN OWNED BY %I TO %I', login, owner);
            EXECUTE format('DROP OWNED BY %I', login);
            EXECUTE format('DROP ROLE %I', login);
            IF to_regclass('pgbouncer.pgbouncer_users') IS NOT NULL THEN
                DELETE FROM pgbouncer.pgbouncer_users WHERE usename = login;
            END IF;
        END IF;
    END LOOP;
    IF p_purge_data THEN
        EXECUTE format('DROP OWNED BY %I CASCADE', owner);
        EXECUTE format('DROP ROLE %I', owner);
    END IF;
    PERFORM mm_provision._audit(CASE WHEN p_purge_data THEN 'purge' ELSE 'drop_logins' END, c.base);
    RETURN c.base;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_reconcile_roles(
    p_slug text
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c      record;
    marker text;
    owner  text;
    login  text;
    slot   text;
    v_tbl  record;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);

    FOREACH slot IN ARRAY ARRAY['a', 'b'] LOOP
        login := c.base || '_' || slot;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            PERFORM mm_provision._assert_managed(login, marker);
            EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', login);
            EXECUTE format('REASSIGN OWNED BY %I TO %I', login, owner);
        END IF;
    END LOOP;

    IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = c.base) THEN
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', c.base, owner);
        FOR v_tbl IN SELECT tablename FROM pg_tables WHERE schemaname = c.base LOOP
            EXECUTE format('ALTER TABLE %I.%I OWNER TO %I', c.base, v_tbl.tablename, owner);
        END LOOP;
    END IF;

    PERFORM mm_provision._audit('reconcile_roles', c.base);
END $$;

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
    c      record;
    marker text;
    owner  text;
    v_view text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    IF p_view_schema NOT IN (c.ns || '_v1', c.ns || '_cv1') THEN
        RAISE EXCEPTION 'mm_provision: disallowed view_schema for narrow grant: %', p_view_schema
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);

    EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', p_view_schema, owner);
    FOREACH v_view IN ARRAY p_views LOOP
        IF v_view !~ '^[a-z][a-z0-9_]{0,62}$' THEN
            RAISE EXCEPTION 'mm_provision: invalid view name: %', v_view
                USING ERRCODE = 'invalid_parameter_value';
        END IF;
        EXECUTE format('GRANT SELECT ON TABLE %I.%I TO %I', p_view_schema, v_view, owner);
    END LOOP;

    PERFORM mm_provision._audit('grant_views', c.base);
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_privileged(
    p_slug text
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c      record;
    marker text;
    owner  text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    marker := 'mattermost-plugin:v1:' || c.ns || ':' || p_slug;
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);

    EXECUTE format('GRANT USAGE ON SCHEMA public TO %I', owner);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', owner);
    EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', owner);

    PERFORM mm_provision._audit('grant_privileged', c.base);
END $$;

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA mm_provision FROM PUBLIC;
REVOKE ALL ON SCHEMA mm_provision FROM PUBLIC;
GRANT USAGE ON SCHEMA mm_provision TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION
    mm_provision.plugin_ensure(text, int, boolean, text, int, boolean, text[]),
    mm_provision.plugin_set_login(text, text, text, int),
    mm_provision.plugin_disable_login(text, text),
    mm_provision.plugin_drop(text, boolean),
    mm_provision.plugin_reconcile_roles(text),
    mm_provision.plugin_grant_views(text, text, text[]),
    mm_provision.plugin_grant_privileged(text)
TO mm_provision_callers;

RESET ROLE;
`

// BoardsMMV1ViewsSQL creates the narrow read-only mm_v1 views required by Boards'
// server/sqlstore/cards.go with zero public grants and only allowlisted columns.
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
