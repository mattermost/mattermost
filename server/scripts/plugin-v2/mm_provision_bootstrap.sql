-- Mattermost Plugin v2 Database Gatekeeper (PostgreSQL 16+).
-- Phase A smoke-test bootstrap script (prototype; formal security review is a Phase C gate).
-- Run once by an administrator connected to the Mattermost database.
-- psql variables: db, ns_mode ('fixed' | 'session_user'), fixed_ns, core_role
\set ON_ERROR_STOP on
BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_plugin_admin') THEN
        CREATE ROLE mm_plugin_admin NOLOGIN CREATEROLE NOINHERIT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_plugins') THEN
        CREATE ROLE mm_plugins NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_provision_callers') THEN
        CREATE ROLE mm_provision_callers NOLOGIN;
    END IF;
    -- On AWS RDS with rds.restrict_password_commands, mm_plugin_admin needs rds_password.
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_password') THEN
        EXECUTE 'GRANT rds_password TO mm_plugin_admin';
    END IF;
END $$;

GRANT mm_plugins TO mm_plugin_admin WITH ADMIN TRUE, INHERIT FALSE, SET FALSE;
GRANT CREATE ON DATABASE :"db" TO mm_plugin_admin;
GRANT mm_plugin_admin TO CURRENT_USER WITH SET TRUE, INHERIT FALSE;
CREATE SCHEMA IF NOT EXISTS mm_provision AUTHORIZATION mm_plugin_admin;

SET LOCAL ROLE mm_plugin_admin;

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

CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(p_slug text, p_conn_limit int DEFAULT 10)
RETURNS TABLE (plugin_schema text, owner_role text, login_a text, login_b text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET createrole_self_grant = ''
AS $$
DECLARE
    c          record;
    s          mm_provision.settings;
    marker     text;
    owner      text;
    login      text;
    slot       text;
    n          int;
    path       text;
    ext_schema text;
BEGIN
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

    IF c.core IS NOT NULL THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', c.base, c.core);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON TABLES TO %I',
                       owner, c.base, c.core);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I GRANT SELECT ON SEQUENCES TO %I',
                       owner, c.base, c.core);
    END IF;

    path := format('%I, %I', c.base, c.ns || '_v1');
    SELECT n3.nspname INTO ext_schema
    FROM pg_extension e JOIN pg_namespace n3 ON n3.oid = e.extnamespace
    WHERE e.extname = 'vector' AND n3.nspname <> 'public';
    IF ext_schema IS NOT NULL THEN
        path := path || ', ' || quote_ident(ext_schema);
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
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET search_path = %s', login, current_database(), path);
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET statement_timeout = %L', login, current_database(), '30s');
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET lock_timeout = %L', login, current_database(), '5s');
        EXECUTE format('ALTER ROLE %I IN DATABASE %I SET idle_in_transaction_session_timeout = %L',
                       login, current_database(), '60s');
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
    login text;
BEGIN
    c := mm_provision._ctx(p_slug);
    IF p_slot NOT IN ('a', 'b') THEN
        RAISE EXCEPTION 'mm_provision: invalid slot' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF p_scram_verifier !~ '^SCRAM-SHA-256\$[0-9]{4,7}:[A-Za-z0-9+/]+={0,2}\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$' THEN
        RAISE EXCEPTION 'mm_provision: password must be a SCRAM-SHA-256 verifier'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    login := c.base || '_' || p_slot;
    PERFORM mm_provision._assert_managed(login, 'mattermost-plugin:v1:' || c.ns || ':' || p_slug);
    EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L', login, p_scram_verifier);
    IF to_regclass('pgbouncer.pgbouncer_users') IS NOT NULL THEN
        DELETE FROM pgbouncer.pgbouncer_users WHERE usename = login;
        INSERT INTO pgbouncer.pgbouncer_users (usename, passwd) VALUES (login, p_scram_verifier);
    END IF;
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
