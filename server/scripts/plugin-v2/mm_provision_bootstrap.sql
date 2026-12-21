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
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_password') THEN
        EXECUTE 'GRANT rds_password TO mm_plugin_admin WITH INHERIT TRUE, SET FALSE';
    END IF;
END $$;

GRANT mm_plugins TO mm_plugin_admin WITH ADMIN TRUE, INHERIT FALSE, SET FALSE;
GRANT CREATE ON DATABASE :"db" TO mm_plugin_admin;
GRANT mm_plugin_admin TO CURRENT_USER WITH SET TRUE, INHERIT FALSE;
CREATE SCHEMA IF NOT EXISTS mm_provision AUTHORIZATION mm_plugin_admin;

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
    read_only            boolean NOT NULL DEFAULT false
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

CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(p_slug text, p_conn_limit int DEFAULT 10)
RETURNS TABLE (plugin_schema text, owner_role text, login_a text, login_b text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c             record;
    s             mm_provision.settings;
    marker        text;
    marker_prefix text;
    owner         text;
    login         text;
    slot          text;
    n_active      int;
    n_retained    int;
    has_logins    boolean;
    schemas       text[];
    ext_schema    text;
BEGIN
    c := mm_provision._ctx(p_slug);
    PERFORM pg_advisory_xact_lock(hashtextextended('mm_provision:' || current_database() || ':' || c.ns, 0));
    SELECT * INTO STRICT s FROM mm_provision.settings;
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

    EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT TRUE, SET TRUE', owner);
    IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = c.base) THEN
        IF NOT EXISTS (SELECT 1 FROM pg_namespace n2 JOIN pg_roles r ON r.oid = n2.nspowner
                       WHERE n2.nspname = c.base AND r.rolname = owner) THEN
            EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', owner);
            EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', owner);
            RAISE EXCEPTION 'mm_provision: schema % exists with a different owner', c.base
                USING ERRCODE = 'insufficient_privilege';
        END IF;
    ELSE
        EXECUTE format('CREATE SCHEMA %I AUTHORIZATION %I', c.base, owner);
        EXECUTE format('COMMENT ON SCHEMA %I IS %L', c.base, marker || ':owner=' || owner);
    END IF;

    IF c.core IS NOT NULL THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', c.base, c.core);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON TABLES TO %I',
                       owner, c.base, c.core);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON SEQUENCES TO %I',
                       owner, c.base, c.core);
    END IF;
    EXECUTE format('REVOKE INHERIT OPTION FOR %I FROM CURRENT_USER', owner);
    EXECUTE format('REVOKE SET OPTION FOR %I FROM CURRENT_USER', owner);

    schemas := ARRAY[c.base, c.ns || '_v1'];
    SELECT n3.nspname INTO ext_schema
    FROM pg_extension e JOIN pg_namespace n3 ON n3.oid = e.extnamespace
    WHERE e.extname = 'vector' AND n3.nspname <> 'public';
    IF ext_schema IS NOT NULL THEN
        schemas := array_append(schemas, ext_schema);
    END IF;

    INSERT INTO mm_provision.plugin_configs (base, search_path_schemas, statement_timeout_ms, read_only)
    VALUES (c.base, schemas, 30000, false)
    ON CONFLICT (base) DO UPDATE
        SET search_path_schemas = EXCLUDED.search_path_schemas,
            statement_timeout_ms = EXCLUDED.statement_timeout_ms,
            read_only = EXCLUDED.read_only;

    PERFORM mm_provision._apply_role_config(owner, schemas, 30000, false);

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
        PERFORM mm_provision._apply_role_config(login, schemas, 30000, false);
    END LOOP;

    PERFORM mm_provision._audit('ensure', c.base);
    RETURN QUERY SELECT c.base, owner, c.base || '_a', c.base || '_b';
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_set_login(p_slug text, p_slot text, p_scram_verifier text)
RETURNS text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c     record;
    cfg   mm_provision.plugin_configs;
    login text;
BEGIN
    c := mm_provision._ctx(p_slug);
    IF p_slot IS NULL OR p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    PERFORM mm_provision._assert_scram(p_scram_verifier);
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(login, mm_provision._marker(c.ns, p_slug));
    EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L', login, p_scram_verifier);
    SELECT * INTO cfg FROM mm_provision.plugin_configs WHERE base = c.base;
    IF FOUND THEN
        PERFORM mm_provision._apply_role_config(login, cfg.search_path_schemas, cfg.statement_timeout_ms, cfg.read_only);
    END IF;
    PERFORM mm_provision._sync_pgbouncer_user(login, p_scram_verifier);
    PERFORM mm_provision._audit('set_login', login);
    RETURN login;
END $$;

CREATE OR REPLACE FUNCTION mm_provision.plugin_disable_login(p_slug text, p_slot text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c     record;
    login text;
BEGIN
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

CREATE OR REPLACE FUNCTION mm_provision.plugin_drop(p_slug text, p_purge_data boolean DEFAULT false) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER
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
    IF p_purge_data AND NOT pg_has_role(session_user, 'mm_provision_purge_callers', 'MEMBER') THEN
        RAISE EXCEPTION 'mm_provision: purge requires mm_provision_purge_callers'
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

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA mm_provision FROM PUBLIC;
REVOKE ALL ON SCHEMA mm_provision FROM PUBLIC;
GRANT USAGE ON SCHEMA mm_provision TO mm_provision_callers;
GRANT EXECUTE ON FUNCTION
    mm_provision.plugin_ensure(text, int),
    mm_provision.plugin_set_login(text, text, text),
    mm_provision.plugin_disable_login(text, text),
    mm_provision.plugin_drop(text, boolean)
TO mm_provision_callers;

RESET ROLE;
COMMIT;
