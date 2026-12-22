-- Mattermost Plugin v2 Database Gatekeeper (PostgreSQL 16+).
-- psql variables: db, ns_mode ('fixed' | 'session_user'), fixed_ns, core_role
\set ON_ERROR_STOP on
BEGIN;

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
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_provision_privileged_callers') THEN
        CREATE ROLE mm_provision_privileged_callers NOLOGIN;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_password') THEN
        EXECUTE 'GRANT rds_password TO mm_plugin_admin WITH INHERIT TRUE, SET FALSE';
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

GRANT USAGE ON SCHEMA public TO mm_plugin_admin WITH GRANT OPTION;

SET LOCAL ROLE mm_plugin_admin;

CREATE TABLE IF NOT EXISTS mm_provision.settings (
    singleton                boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    ns_mode                  text NOT NULL CHECK (ns_mode IN ('fixed', 'session_user')),
    fixed_ns                 text CHECK (fixed_ns ~ '^[a-z][a-z0-9_]{0,15}$' AND fixed_ns !~ '_p_'),
    tenant_regex             text NOT NULL DEFAULT '^id_[a-z0-9]{26}$',
    core_role                name,
    max_plugins              int NOT NULL DEFAULT 16,
    max_conn_limit           int NOT NULL DEFAULT 32,
    max_statement_timeout_ms int NOT NULL DEFAULT 300000,
    CHECK ((ns_mode = 'fixed' AND fixed_ns IS NOT NULL) OR ns_mode = 'session_user')
);
ALTER TABLE mm_provision.settings
    ADD COLUMN IF NOT EXISTS max_statement_timeout_ms int NOT NULL DEFAULT 300000;

INSERT INTO mm_provision.settings (ns_mode, fixed_ns, core_role)
VALUES (:'ns_mode', NULLIF(:'fixed_ns', ''), NULLIF(:'core_role', ''))
ON CONFLICT (singleton) DO UPDATE
    SET ns_mode = EXCLUDED.ns_mode,
        fixed_ns = EXCLUDED.fixed_ns,
        core_role = EXCLUDED.core_role;

CREATE TABLE IF NOT EXISTS mm_provision.audit_log (
    at        timestamptz NOT NULL DEFAULT clock_timestamp(),
    caller    name NOT NULL,
    client    inet,
    action    text NOT NULL,
    target    text NOT NULL
);

CREATE TABLE IF NOT EXISTS mm_provision.plugin_configs (
    base                 text PRIMARY KEY,
    search_path_schemas  text[] NOT NULL,
    statement_timeout_ms int NOT NULL,
    read_only            boolean NOT NULL DEFAULT false,
    all_tables           boolean NOT NULL DEFAULT false
);
ALTER TABLE mm_provision.plugin_configs
    ADD COLUMN IF NOT EXISTS all_tables boolean NOT NULL DEFAULT false;

-- Drop legacy overloads and removed view-grant functions on upgrade.
DROP FUNCTION IF EXISTS mm_provision.plugin_ensure(text, int);
DROP FUNCTION IF EXISTS mm_provision.plugin_ensure(text, int, boolean, text, int, boolean, text[]);
DROP FUNCTION IF EXISTS mm_provision.plugin_set_login(text, text, text);
DROP FUNCTION IF EXISTS mm_provision.plugin_grant_views(text, text, text[]);
DROP FUNCTION IF EXISTS mm_provision.plugin_grant_privileged(text);

CREATE OR REPLACE FUNCTION mm_provision._ctx(p_slug text, OUT ns text, OUT base text, OUT core name)
LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    s record;
BEGIN
    -- An all_tables plugin inherits what Mattermost's role may do, except this.
    IF EXISTS (
        SELECT 1 FROM pg_auth_members m
        JOIN pg_roles g ON g.oid = m.roleid AND g.rolname = 'mm_plugins'
        JOIN pg_roles l ON l.oid = m.member AND l.rolname = session_user
    ) THEN
        RAISE EXCEPTION 'mm_provision: plugins may not manage plugin roles' USING ERRCODE = 'insufficient_privilege';
    END IF;
    SELECT ns_mode, tenant_regex, fixed_ns, core_role INTO STRICT s FROM mm_provision.settings;
    IF s.ns_mode = 'session_user' THEN
        IF session_user !~ s.tenant_regex THEN
            RAISE EXCEPTION 'mm_provision: % is not a tenant role', session_user
                USING ERRCODE = 'insufficient_privilege';
        END IF;
        ns := session_user;
        core := session_user;
    ELSE
        IF s.fixed_ns IS NULL THEN
            RAISE EXCEPTION 'mm_provision: fixed_ns is not configured'
                USING ERRCODE = 'object_not_in_prerequisite_state';
        END IF;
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

CREATE OR REPLACE FUNCTION mm_provision._marker(p_ns text, p_slug text) RETURNS text
LANGUAGE sql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT 'mattermost-plugin:v1:' || current_database() || ':' || p_ns || ':' || p_slug;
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

CREATE OR REPLACE FUNCTION mm_provision._assert_scram(p_verifier text) RETURNS void
LANGUAGE plpgsql IMMUTABLE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_iters int;
BEGIN
    IF p_verifier IS NULL OR p_verifier !~ '^SCRAM-SHA-256\$[0-9]{4,6}:[A-Za-z0-9+/]{22,44}={0,2}\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$' THEN
        RAISE EXCEPTION 'mm_provision: password must be a SCRAM-SHA-256 verifier'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    v_iters := split_part(split_part(p_verifier, '$', 2), ':', 1)::int;
    IF v_iters < 4096 OR v_iters > 600000 THEN
        RAISE EXCEPTION 'mm_provision: password must be a SCRAM-SHA-256 verifier'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision._apply_role_config(
    p_role       text,
    p_schemas    text[],
    p_timeout_ms int,
    p_read_only  boolean
) RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_path text;
BEGIN
    SELECT string_agg(quote_ident(elem), ', ') INTO v_path
    FROM unnest(coalesce(p_schemas, ARRAY[]::text[])) AS elem
    WHERE elem IS NOT NULL AND elem <> '';
    IF v_path IS NULL OR v_path = '' THEN
        v_path := 'pg_temp';
    END IF;
    EXECUTE format('ALTER ROLE %I IN DATABASE %I SET search_path = %s', p_role, current_database(), v_path);
    EXECUTE format('ALTER ROLE %I IN DATABASE %I SET statement_timeout = %L', p_role, current_database(), p_timeout_ms::text || 'ms');
    EXECUTE format('ALTER ROLE %I IN DATABASE %I SET lock_timeout = %L', p_role, current_database(), '5s');
    EXECUTE format('ALTER ROLE %I IN DATABASE %I SET idle_in_transaction_session_timeout = %L', p_role, current_database(), '60s');
    IF p_read_only THEN
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET default_transaction_read_only = on', p_role, current_database());
    ELSE
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET default_transaction_read_only = off', p_role, current_database());
    END IF;
END $$;

-- Applies a stored configuration to all roles of a plugin, from their next connection on.
CREATE OR REPLACE FUNCTION mm_provision._apply_plugin_config(p_cfg mm_provision.plugin_configs) RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_role    text;
    v_schemas text[] := p_cfg.search_path_schemas;
BEGIN
    -- Tables are created in the first schema: the plugin's own one, or else public.
    IF p_cfg.all_tables THEN
        v_schemas := 'public'::text || array_remove(v_schemas, p_cfg.base);
        IF p_cfg.base = ANY (p_cfg.search_path_schemas) THEN
            v_schemas := p_cfg.base || v_schemas;
        END IF;
    END IF;
    FOREACH v_role IN ARRAY ARRAY[p_cfg.base || '_o', p_cfg.base || '_a', p_cfg.base || '_b'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_role) THEN
            PERFORM mm_provision._apply_role_config(v_role, v_schemas, p_cfg.statement_timeout_ms, p_cfg.read_only);
        END IF;
    END LOOP;
END $$;

CREATE OR REPLACE FUNCTION mm_provision._leave_core_role(p_core name, p_owner text) RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_auth_members m
        JOIN pg_roles core ON core.oid = m.roleid AND core.rolname = p_core
        JOIN pg_roles owner ON owner.oid = m.member AND owner.rolname = p_owner
    ) THEN
        EXECUTE format('REVOKE %I FROM %I', p_core, p_owner);
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision._sync_pgbouncer_user(p_login text, p_scram_verifier text) RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_rel regclass;
BEGIN
    v_rel := to_regclass('pgbouncer.pgbouncer_users');
    IF v_rel IS NULL THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = v_rel AND NOT tgisinternal) THEN
        RAISE EXCEPTION 'mm_provision: triggers on pgbouncer.pgbouncer_users are not permitted'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF p_scram_verifier IS NOT NULL THEN
        INSERT INTO pgbouncer.pgbouncer_users (usename, passwd)
        VALUES (p_login, p_scram_verifier)
        ON CONFLICT (usename) DO UPDATE SET passwd = EXCLUDED.passwd;
    ELSE
        DELETE FROM pgbouncer.pgbouncer_users WHERE usename = p_login;
    END IF;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(
    p_slug                 text,
    p_conn_limit           int     DEFAULT 10,
    p_own_schema           boolean DEFAULT true,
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
    s             record;
    marker        text;
    marker_prefix text;
    owner         text;
    login         text;
    slot          text;
    n_active      int;
    n_retained    int;
    has_logins    boolean;
    v_ext         text;
    ext_schema    text;
    added_schemas text[] := ARRAY[]::text[];
    cfg           mm_provision.plugin_configs;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    PERFORM pg_advisory_xact_lock(hashtextextended('mm_provision:' || current_database() || ':' || c.ns, 0));
    SELECT max_plugins, max_conn_limit, max_statement_timeout_ms INTO STRICT s FROM mm_provision.settings;
    marker := mm_provision._marker(c.ns, p_slug);
    marker_prefix := 'mattermost-plugin:v1:' || current_database() || ':' || c.ns || ':%';
    owner := c.base || '_o';

    IF p_conn_limit IS NULL THEN
        p_conn_limit := 10;
    END IF;
    IF p_conn_limit < 1 OR p_conn_limit > s.max_conn_limit THEN
        RAISE EXCEPTION 'mm_provision: connection limit % out of bounds [1, %]', p_conn_limit, s.max_conn_limit
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_statement_timeout_ms IS NULL OR p_statement_timeout_ms < 100 OR p_statement_timeout_ms > s.max_statement_timeout_ms THEN
        RAISE EXCEPTION 'mm_provision: statement_timeout_ms % out of bounds [100, %]', p_statement_timeout_ms, s.max_statement_timeout_ms
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_read_only AND p_own_schema THEN
        RAISE EXCEPTION 'mm_provision: read-only plugins cannot own a schema'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    has_logins := EXISTS (SELECT 1 FROM pg_roles WHERE rolname IN (c.base || '_a', c.base || '_b'));
    IF NOT has_logins THEN
        SELECT count(*) INTO n_active FROM pg_roles r
        WHERE r.rolname LIKE replace(c.ns, '_', '\_') || '\_p\_%\_o'
          AND shobj_description(r.oid, 'pg_authid') LIKE marker_prefix
          AND EXISTS (
              SELECT 1 FROM pg_roles l
              WHERE l.rolname IN (left(r.rolname, length(r.rolname) - 2) || '_a',
                                  left(r.rolname, length(r.rolname) - 2) || '_b')
          );
        IF n_active >= s.max_plugins THEN
            RAISE EXCEPTION 'mm_provision: plugin quota (%) reached for %', s.max_plugins, c.ns
                USING ERRCODE = 'configuration_limit_exceeded';
        END IF;
    END IF;

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = owner) THEN
        PERFORM mm_provision._assert_managed(owner, marker);
    ELSE
        SELECT count(*) INTO n_retained FROM pg_roles r
        WHERE r.rolname LIKE replace(c.ns, '_', '\_') || '\_p\_%\_o'
          AND shobj_description(r.oid, 'pg_authid') LIKE marker_prefix;
        IF n_retained >= s.max_plugins * 4 THEN
            RAISE EXCEPTION 'mm_provision: retained plugin quota (%) reached for %', s.max_plugins * 4, c.ns
                USING ERRCODE = 'configuration_limit_exceeded';
        END IF;
        EXECUTE format('CREATE ROLE %I NOLOGIN', owner);
        EXECUTE format('COMMENT ON ROLE %I IS %L', owner, marker);
    END IF;

    IF p_own_schema THEN
        EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', owner);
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
        EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', owner);
        EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', owner);
        added_schemas := array_append(added_schemas, c.base);
    END IF;

    IF p_extensions IS NOT NULL THEN
        FOREACH v_ext IN ARRAY p_extensions LOOP
            IF v_ext IS NULL THEN
                RAISE EXCEPTION 'mm_provision: extension name cannot be null'
                    USING ERRCODE = 'invalid_parameter_value';
            END IF;
            SELECT n3.nspname INTO ext_schema
            FROM pg_extension e JOIN pg_namespace n3 ON n3.oid = e.extnamespace
            WHERE e.extname = v_ext;
            IF ext_schema IS NULL THEN
                RAISE EXCEPTION 'mm_provision: extension % is not installed', v_ext
                    USING ERRCODE = 'invalid_parameter_value';
            END IF;
            EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', ext_schema, owner);
            IF ext_schema <> 'public' AND NOT (ext_schema = ANY(added_schemas)) THEN
                added_schemas := array_append(added_schemas, ext_schema);
            END IF;
        END LOOP;
    END IF;

    INSERT INTO mm_provision.plugin_configs (base, search_path_schemas, statement_timeout_ms, read_only)
    VALUES (c.base, added_schemas, p_statement_timeout_ms, p_read_only)
    ON CONFLICT (base) DO UPDATE
        SET search_path_schemas = EXCLUDED.search_path_schemas,
            statement_timeout_ms = EXCLUDED.statement_timeout_ms,
            read_only = EXCLUDED.read_only
    RETURNING * INTO STRICT cfg;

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
    END LOOP;
    PERFORM mm_provision._apply_plugin_config(cfg);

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
    s      record;
    cfg    mm_provision.plugin_configs;
    marker text;
    owner  text;
    login  text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    c := mm_provision._ctx(p_slug);
    SELECT max_conn_limit INTO STRICT s FROM mm_provision.settings;
    IF p_slot IS NULL OR p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    PERFORM mm_provision._assert_scram(p_scram_verifier);
    IF p_conn_limit IS NOT NULL AND (p_conn_limit < 1 OR p_conn_limit > s.max_conn_limit) THEN
        RAISE EXCEPTION 'mm_provision: connection limit % out of bounds [1, %]', p_conn_limit, s.max_conn_limit
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    marker := mm_provision._marker(c.ns, p_slug);
    owner := c.base || '_o';
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(owner, marker);
    PERFORM mm_provision._assert_managed(login, marker);

    IF p_conn_limit IS NOT NULL THEN
        EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L CONNECTION LIMIT %s', login, p_scram_verifier, p_conn_limit);
    ELSE
        EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L', login, p_scram_verifier);
    END IF;

    SELECT p.base, p.search_path_schemas, p.statement_timeout_ms, p.read_only, p.all_tables
      INTO cfg FROM mm_provision.plugin_configs p WHERE p.base = c.base;
    IF FOUND THEN
        PERFORM mm_provision._apply_plugin_config(cfg);
    END IF;

    PERFORM mm_provision._sync_pgbouncer_user(login, p_scram_verifier);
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
    IF p_slot IS NULL OR p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(login, mm_provision._marker(c.ns, p_slug));
    EXECUTE format('ALTER ROLE %I NOLOGIN PASSWORD NULL', login);
    PERFORM mm_provision._sync_pgbouncer_user(login, NULL);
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

    SET LOCAL lock_timeout = '5s';
    c := mm_provision._ctx(p_slug);
    marker := mm_provision._marker(c.ns, p_slug);
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);
    -- A plugin that comes back needs a new all_tables grant.
    PERFORM mm_provision._leave_core_role(c.core, owner);
    UPDATE mm_provision.plugin_configs SET all_tables = false WHERE base = c.base;
    EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', owner);
    FOREACH slot IN ARRAY ARRAY['a', 'b'] LOOP
        login := c.base || '_' || slot;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            PERFORM mm_provision._assert_managed(login, marker);
            EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', login);
            EXECUTE format('REASSIGN OWNED BY %I TO %I', login, owner);
            EXECUTE format('DROP OWNED BY %I', login);
            EXECUTE format('DROP ROLE %I', login);
            PERFORM mm_provision._sync_pgbouncer_user(login, NULL);
        END IF;
    END LOOP;
    IF p_purge_data THEN
        EXECUTE format('DROP OWNED BY %I CASCADE', owner);
        EXECUTE format('DROP ROLE %I', owner);
        DELETE FROM mm_provision.plugin_configs WHERE base = c.base;
    ELSE
        EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', owner);
        EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', owner);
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
    v_obj  record;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'permission denied: caller % is not in mm_provision_callers', session_user
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    SET LOCAL lock_timeout = '5s';
    c := mm_provision._ctx(p_slug);
    marker := mm_provision._marker(c.ns, p_slug);
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, marker);
    EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', owner);

    FOREACH slot IN ARRAY ARRAY['a', 'b'] LOOP
        login := c.base || '_' || slot;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            PERFORM mm_provision._assert_managed(login, marker);
            EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', login);
            EXECUTE format('REASSIGN OWNED BY %I TO %I', login, owner);
            EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', login);
            EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', login);
        END IF;
    END LOOP;

    IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = c.base) THEN
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', c.base, owner);
        FOR v_obj IN
            SELECT cls.relname, cls.relkind
            FROM pg_class cls
            JOIN pg_namespace n ON n.oid = cls.relnamespace
            WHERE n.nspname = c.base AND cls.relkind IN ('r', 'p', 'S', 'v', 'm')
        LOOP
            IF v_obj.relkind IN ('r', 'p') THEN
                EXECUTE format('ALTER TABLE %I.%I OWNER TO %I', c.base, v_obj.relname, owner);
            ELSIF v_obj.relkind = 'S' THEN
                EXECUTE format('ALTER SEQUENCE %I.%I OWNER TO %I', c.base, v_obj.relname, owner);
            ELSIF v_obj.relkind = 'v' THEN
                EXECUTE format('ALTER VIEW %I.%I OWNER TO %I', c.base, v_obj.relname, owner);
            ELSIF v_obj.relkind = 'm' THEN
                EXECUTE format('ALTER MATERIALIZED VIEW %I.%I OWNER TO %I', c.base, v_obj.relname, owner);
            END IF;
        END LOOP;
        FOR v_obj IN
            SELECT p.oid::regprocedure AS sig, p.prokind
            FROM pg_proc p
            JOIN pg_namespace n ON n.oid = p.pronamespace
            WHERE n.nspname = c.base AND p.prokind IN ('f', 'p')
        LOOP
            IF v_obj.prokind = 'p' THEN
                EXECUTE format('ALTER PROCEDURE %s OWNER TO %I', v_obj.sig, owner);
            ELSE
                EXECUTE format('ALTER FUNCTION %s OWNER TO %I', v_obj.sig, owner);
            END IF;
        END LOOP;
        IF c.core IS NOT NULL AND EXISTS (SELECT 1 FROM pg_roles WHERE rolname = c.core) THEN
            EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', c.base, c.core);
            EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO %I', c.base, c.core);
            EXECUTE format('GRANT SELECT ON ALL SEQUENCES IN SCHEMA %I TO %I', c.base, c.core);
        END IF;
    END IF;

    EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', owner);
    EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', owner);
    PERFORM mm_provision._audit('reconcile_roles', c.base);
END $$;

CREATE OR REPLACE FUNCTION mm_provision._assert_fixed_mode() RETURNS void
LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_mode text;
BEGIN
    SELECT ns_mode INTO STRICT v_mode FROM mm_provision.settings;
    IF v_mode <> 'fixed' THEN
        RAISE EXCEPTION 'mm_provision: privileged grants are forbidden in % mode', v_mode
            USING ERRCODE = 'insufficient_privilege';
    END IF;
END $$;

-- all_tables: the plugin becomes a member of Mattermost's own role and can do what that role can,
-- under its own login. Returns the role its logins must adopt. A plugin without its own schema
-- acts as Mattermost's role, so the tables it creates in public belong to Mattermost, as they do
-- when the plugin runs on the server.
CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_privileged(
    p_slug text
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c     record;
    cfg   mm_provision.plugin_configs;
    owner text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_privileged_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'mm_provision: privileged grant requires mm_provision_privileged_callers'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    PERFORM mm_provision._assert_fixed_mode();

    c := mm_provision._ctx(p_slug);
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, mm_provision._marker(c.ns, p_slug));

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = c.core) THEN
        RAISE EXCEPTION 'mm_provision: the Mattermost role % does not exist', c.core
            USING ERRCODE = 'undefined_object';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = c.core AND rolsuper) THEN
        RAISE EXCEPTION 'mm_provision: all_tables is not available while the Mattermost role % is a superuser', c.core
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NOT pg_has_role(current_user, c.core, 'MEMBER WITH ADMIN OPTION') THEN
        RAISE EXCEPTION 'mm_provision: % may not grant %; run the bootstrap again as a role with ADMIN on it', current_user, c.core
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    UPDATE mm_provision.plugin_configs SET all_tables = true WHERE base = c.base RETURNING * INTO STRICT cfg;
    EXECUTE format('GRANT %I TO %I WITH ADMIN FALSE, INHERIT TRUE, SET TRUE', c.core, owner);
    PERFORM mm_provision._apply_plugin_config(cfg);
    PERFORM mm_provision._audit('grant_privileged', c.base);
    RETURN CASE WHEN c.base = ANY (cfg.search_path_schemas) THEN owner ELSE c.core::text END;
END $$;

-- Also ends the plugin's open sessions, which would keep the access. A login that adopted
-- Mattermost's role must adopt the owner role again; until then it runs as itself.
CREATE OR REPLACE FUNCTION mm_provision.plugin_revoke_privileged(
    p_slug text
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c     record;
    cfg   mm_provision.plugin_configs;
    owner text;
    login text;
BEGIN
    IF NOT pg_has_role(session_user, 'mm_provision_privileged_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'mm_provision: privileged revoke requires mm_provision_privileged_callers'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    PERFORM mm_provision._assert_fixed_mode();

    c := mm_provision._ctx(p_slug);
    owner := c.base || '_o';
    PERFORM mm_provision._assert_managed(owner, mm_provision._marker(c.ns, p_slug));

    UPDATE mm_provision.plugin_configs SET all_tables = false WHERE base = c.base RETURNING * INTO STRICT cfg;
    PERFORM mm_provision._leave_core_role(c.core, owner);

    FOREACH login IN ARRAY ARRAY[c.base || '_a', c.base || '_b'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login) THEN
            EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET FALSE', login);
            PERFORM pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = login;
            EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', login);
        END IF;
    END LOOP;
    PERFORM mm_provision._apply_plugin_config(cfg);
    PERFORM mm_provision._audit('revoke_privileged', c.base);
END $$;

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA mm_provision FROM PUBLIC;
REVOKE ALL ON SCHEMA mm_provision FROM PUBLIC;
GRANT USAGE ON SCHEMA mm_provision TO mm_provision_callers, mm_provision_privileged_callers;
GRANT EXECUTE ON FUNCTION
    mm_provision.plugin_ensure(text, int, boolean, int, boolean, text[]),
    mm_provision.plugin_set_login(text, text, text, int),
    mm_provision.plugin_disable_login(text, text),
    mm_provision.plugin_drop(text, boolean),
    mm_provision.plugin_reconcile_roles(text)
TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION
    mm_provision.plugin_grant_privileged(text),
    mm_provision.plugin_revoke_privileged(text)
TO mm_provision_privileged_callers;

DO $$
BEGIN
    PERFORM set_config('mm_provision.core_role', coalesce((SELECT core_role::text FROM mm_provision.settings), ''), true);
END $$;
RESET ROLE;

-- plugin_grant_privileged makes a plugin a member of Mattermost's own role, which needs ADMIN on it.
DO $$
DECLARE
    v_core name := current_setting('mm_provision.core_role');
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_core AND NOT rolsuper) THEN
        RAISE NOTICE 'mm_provision: % is missing or a superuser; no plugin can get all_tables', v_core;
        RETURN;
    END IF;
    EXECUTE format('GRANT %I TO mm_plugin_admin WITH ADMIN TRUE, INHERIT FALSE, SET FALSE', v_core);
EXCEPTION WHEN insufficient_privilege THEN
    RAISE WARNING 'mm_provision: % may not grant %; no plugin can get all_tables until a superuser runs: GRANT % TO mm_plugin_admin WITH ADMIN TRUE, INHERIT FALSE, SET FALSE',
        current_user, v_core, quote_ident(v_core);
END $$;
COMMIT;
