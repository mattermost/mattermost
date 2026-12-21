#!/usr/bin/env bash
# Phase A PG 16+ Gatekeeper E2E Smoke Test (self-hosted + SaaS multi-tenant + PgBouncer transaction mode).
# Requires: docker (uses postgres:16 and edoburu/pgbouncer:v1.23.1-p3 or PGBOUNCER_IMAGE).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BOOTSTRAP_SQL="${SCRIPT_DIR}/mm_provision_bootstrap.sql"
PG_IMAGE="${PG_IMAGE:-postgres:16}"
PGBOUNCER_IMAGE="${PGBOUNCER_IMAGE:-edoburu/pgbouncer:v1.23.1-p3}"
NET_NAME="mm-gk-e2e-$$"
PG_CTR="mm-gk-pg-$$"
PGB_CTR="mm-gk-pgb-$$"

cleanup() {
    docker rm -f "${PGB_CTR}" "${PG_CTR}" >/dev/null 2>&1 || true
    docker network rm "${NET_NAME}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "PASS: $*"; }

# Generate a valid SCRAM-SHA-256 verifier for password "secret_<tag>" using Python stdlib.
make_scram() {
    python3 - "$1" <<'PY'
import base64, hashlib, hmac, os, sys
pw = sys.argv[1].encode()
salt = os.urandom(16)
iters = 4096
salted = hashlib.pbkdf2_hmac("sha256", pw, salt, iters)
client_key = hmac.new(salted, b"Client Key", hashlib.sha256).digest()
stored_key = hashlib.sha256(client_key).digest()
server_key = hmac.new(salted, b"Server Key", hashlib.sha256).digest()
print(f"SCRAM-SHA-256${iters}:{base64.b64encode(salt).decode()}${base64.b64encode(stored_key).decode()}:{base64.b64encode(server_key).decode()}")
PY
}

psql_pg() {
    local user="$1" pass="$2" db="$3"
    shift 3
    docker exec -e "PGPASSWORD=${pass}" -i "${PG_CTR}" psql -h 127.0.0.1 -U "${user}" -d "${db}" -v ON_ERROR_STOP=1 -qAt "$@"
}

psql_pgb() {
    local user="$1" pass="$2" db="$3"
    shift 3
    docker exec -e "PGPASSWORD=${pass}" -i "${PG_CTR}" psql -h "${PGB_CTR}" -p 5432 -U "${user}" -d "${db}" -v ON_ERROR_STOP=1 -qAt "$@"
}

expect_fail() {
    local desc="$1"
    shift
    if "$@" >/dev/null 2>&1; then
        fail "expected failure but succeeded: ${desc}"
    fi
    pass "${desc} (rejected as expected)"
}

echo "=== Starting ${PG_IMAGE} on isolated network ${NET_NAME} ==="
docker network create "${NET_NAME}" >/dev/null
docker run -d --name "${PG_CTR}" --network "${NET_NAME}" \
    -e POSTGRES_USER=postgres \
    -e POSTGRES_PASSWORD=supersecret \
    -e POSTGRES_INITDB_ARGS="--auth-host=scram-sha-256 --auth-local=scram-sha-256" \
    "${PG_IMAGE}" >/dev/null

for _ in $(seq 1 30); do
    docker exec "${PG_CTR}" pg_isready -U postgres >/dev/null 2>&1 && break
    sleep 1
done

VER="$(psql_pg postgres supersecret postgres -c 'SHOW server_version;')"
echo "Connected to PostgreSQL ${VER}"

# ============================================================================
# Scenario A: Self-hosted fixed namespace ('mm')
# ============================================================================
echo "=== Scenario A: Self-hosted (fixed namespace 'mm') ==="
psql_pg postgres supersecret postgres -c "CREATE ROLE mmcore LOGIN PASSWORD 'corepass' NOSUPERUSER NOCREATEDB NOCREATEROLE;" >/dev/null
psql_pg postgres supersecret postgres -c "CREATE DATABASE mm_selfhosted OWNER mmcore;" >/dev/null
psql_pg postgres supersecret mm_selfhosted -c "
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE TABLE public.users (id text PRIMARY KEY, password text);
INSERT INTO public.users VALUES ('u1', 'hashed_secret');
" >/dev/null

psql_pg postgres supersecret mm_selfhosted \
    -v db=mm_selfhosted -v ns_mode=fixed -v fixed_ns=mm -v core_role=mmcore \
    < "${BOOTSTRAP_SQL}" >/dev/null
psql_pg postgres supersecret mm_selfhosted -c "GRANT mm_provision_callers TO mmcore;" >/dev/null
pass "Scenario A bootstrap + caller grant"

# Verify mmcore has zero CREATEROLE and cannot bypass gatekeeper.
expect_fail "mmcore plain CREATE ROLE" psql_pg mmcore corepass mm_selfhosted -c "CREATE ROLE rogue;"
expect_fail "mmcore SET ROLE mm_plugin_admin" psql_pg mmcore corepass mm_selfhosted -c "SET ROLE mm_plugin_admin;"
expect_fail "mmcore direct read of mm_provision.settings" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.settings;"

# Ensure plugin + verify over-cap rejection (Weave-style 40 > 32).
expect_fail "plugin_ensure over max_conn_limit rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('playbooks_1a2b3c4d', 40);"
expect_fail "plugin_ensure bad slug injection rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('bad;drop', 10);"
expect_fail "plugin_ensure 21-char slug rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('abcdefghijklmnopqrstu', 10);"

ENSURE_OUT="$(psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('playbooks_1a2b3c4d', 12);")"
[[ "${ENSURE_OUT}" == "mm_p_playbooks_1a2b3c4d_o" ]] || fail "unexpected ensure output: ${ENSURE_OUT}"
SCHEMA_MARKER="$(psql_pg postgres supersecret mm_selfhosted -c "SELECT obj_description(oid, 'pg_namespace') FROM pg_namespace WHERE nspname = 'mm_p_playbooks_1a2b3c4d';")"
[[ "${SCHEMA_MARKER}" == "mattermost-plugin:v1:mm_selfhosted:mm:playbooks_1a2b3c4d:owner=mm_p_playbooks_1a2b3c4d_o" ]] || fail "unexpected schema marker: ${SCHEMA_MARKER}"
INHERIT_OPTS="$(psql_pg postgres supersecret mm_selfhosted -c "SELECT bool_or(am.inherit_option) || '|' || bool_or(am.set_option) FROM pg_auth_members am JOIN pg_roles m ON m.oid = am.member JOIN pg_roles r ON r.oid = am.roleid WHERE m.rolname = 'mm_plugin_admin' AND r.rolname = 'mm_p_playbooks_1a2b3c4d_o';")"
[[ "${INHERIT_OPTS}" == "false|false" ]] || fail "mm_plugin_admin must not retain INHERIT/SET on owner: ${INHERIT_OPTS}"
pass "plugin_ensure created schema + owner + _a/_b + DB-scoped marker + no permanent INHERIT"

# Plugin quota enforcement.
psql_pg postgres supersecret mm_selfhosted -c "UPDATE mm_provision.settings SET max_plugins = 1;" >/dev/null
expect_fail "plugin_ensure over max_plugins quota rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('over_quota', 4);"
psql_pg postgres supersecret mm_selfhosted -c "UPDATE mm_provision.settings SET max_plugins = 16;" >/dev/null

# Cleartext, NULL, and low-iteration SCRAM rejected; valid SCRAM accepted.
expect_fail "plugin_set_login cleartext rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', 'plainpass');"
expect_fail "plugin_set_login NULL rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', NULL);"
expect_fail "plugin_set_login low-iter SCRAM rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', 'SCRAM-SHA-256\$1000:AAAAAAAAAAAAAAAAAAAAAA==\$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=');"

SCRAM_A="$(make_scram pass_a)"
SCRAM_B="$(make_scram pass_b)"
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', '${SCRAM_A}');" >/dev/null
pass "plugin_set_login slot a (SCRAM)"

# Adopt step as slot a, verify RESET ROLE / DISCARD ALL preserve owner, DDL owned by owner.
psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "ALTER ROLE CURRENT_USER IN DATABASE mm_selfhosted SET role = 'mm_p_playbooks_1a2b3c4d_o';" >/dev/null
OWNER_AFTER_DISCARD="$(psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted <<< $'RESET ROLE;\nDISCARD ALL;\nSELECT current_user;' | tail -n 1)"
[[ "${OWNER_AFTER_DISCARD}" == "mm_p_playbooks_1a2b3c4d_o" ]] || fail "expected owner after DISCARD ALL, got: ${OWNER_AFTER_DISCARD}"
pass "adopt preserves owner across RESET ROLE + DISCARD ALL"

TBL_OWNER="$(psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "CREATE TABLE ir_run(id int primary key); INSERT INTO ir_run VALUES (1); SELECT tableowner FROM pg_tables WHERE schemaname='mm_p_playbooks_1a2b3c4d' AND tablename='ir_run';")"
[[ "${TBL_OWNER}" == "mm_p_playbooks_1a2b3c4d_o" ]] || fail "expected table owner _o, got: ${TBL_OWNER}"
pass "DDL under slot a owned by owner group _o"

# Isolation boundaries.
expect_fail "plugin a cannot read Core public.users" psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT * FROM public.users;"
expect_fail "plugin a cannot CREATE TABLE in public" psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "CREATE TABLE public.squat(id int);"
expect_fail "plugin a cannot call gatekeeper" psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT mm_provision.plugin_ensure('other', 4);"
CORE_READ="$(psql_pg mmcore corepass mm_selfhosted -c "SELECT count(*) FROM mm_p_playbooks_1a2b3c4d.ir_run;")"
[[ "${CORE_READ}" == "1" ]] || fail "expected Core backup read=1, got: ${CORE_READ}"
expect_fail "Core cannot DELETE from plugin table" psql_pg mmcore corepass mm_selfhosted -c "DELETE FROM mm_p_playbooks_1a2b3c4d.ir_run;"
pass "Core backup read works; Core write blocked"

# Rotate a -> b: adopt b, ALTER TABLE created by a, disable a.
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'b', '${SCRAM_B}');" >/dev/null
psql_pg mm_p_playbooks_1a2b3c4d_b pass_b mm_selfhosted -c "ALTER ROLE CURRENT_USER IN DATABASE mm_selfhosted SET role = 'mm_p_playbooks_1a2b3c4d_o';" >/dev/null
psql_pg mm_p_playbooks_1a2b3c4d_b pass_b mm_selfhosted -c "ALTER TABLE ir_run ADD COLUMN note text DEFAULT 'rotated';" >/dev/null
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_disable_login('playbooks_1a2b3c4d', 'a');" >/dev/null
expect_fail "disabled slot a cannot log in" psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT 1;"
pass "rotation a->b + ALTER TABLE + disable old slot"

# Uninstall (retain data), reinstall + adopt, purge, and kill switch.
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_drop('playbooks_1a2b3c4d', false);" >/dev/null
psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('playbooks_1a2b3c4d', 12);" >/dev/null
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', '${SCRAM_A}');" >/dev/null
psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "ALTER ROLE CURRENT_USER IN DATABASE mm_selfhosted SET role = 'mm_p_playbooks_1a2b3c4d_o';" >/dev/null
REINSTALL_CNT="$(psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT count(*) FROM ir_run;")"
[[ "${REINSTALL_CNT}" == "1" ]] || fail "reinstall lost data: ${REINSTALL_CNT}"
pass "drop(false) -> reinstall + adopt preserves data"

# Reconcile roles + privileged grant/revoke checks.
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_reconcile_roles('playbooks_1a2b3c4d');" >/dev/null
expect_fail "plugin_grant_privileged without mm_provision_privileged_callers rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_grant_privileged('playbooks_1a2b3c4d');"
psql_pg postgres supersecret mm_selfhosted -c "GRANT mm_provision_privileged_callers TO mmcore;" >/dev/null
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_grant_privileged('playbooks_1a2b3c4d');" >/dev/null
PRIV_READ="$(psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT count(*) FROM public.users;")"
[[ "${PRIV_READ}" == "1" ]] || fail "privileged grant failed to read public.users: ${PRIV_READ}"
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_revoke_privileged('playbooks_1a2b3c4d');" >/dev/null
expect_fail "plugin a cannot read public.users after revoke_privileged" psql_pg mm_p_playbooks_1a2b3c4d_a pass_a mm_selfhosted -c "SELECT * FROM public.users;"
pass "reconcile_roles + grant_privileged/revoke_privileged verified"

expect_fail "purge without mm_provision_purge_callers rejected" psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_drop('playbooks_1a2b3c4d', true);"
psql_pg postgres supersecret mm_selfhosted -c "GRANT mm_provision_purge_callers TO mmcore;" >/dev/null
psql_pg mmcore corepass mm_selfhosted -c "SELECT mm_provision.plugin_drop('playbooks_1a2b3c4d', true);" >/dev/null
psql_pg postgres supersecret mm_selfhosted -c "REVOKE mm_provision_callers FROM mmcore;" >/dev/null
expect_fail "kill-switch blocks new provisioning" psql_pg mmcore corepass mm_selfhosted -c "SELECT * FROM mm_provision.plugin_ensure('after_kill', 4);"
pass "purge gate + kill-switch REVOKE verified"

# ============================================================================
# Scenario B + C: SaaS multi-tenant (session_user) + PgBouncer transaction mode
# ============================================================================
echo "=== Scenario B+C: SaaS multi-tenant (session_user) + PgBouncer ==="
# Reset cluster-global roles so non-superuser cloudadmin bootstraps a clean cluster (RDS/Aurora shape).
psql_pg postgres supersecret postgres -c "DROP DATABASE mm_selfhosted;" >/dev/null
psql_pg postgres supersecret postgres -c "DROP ROLE mm_plugin_admin, mm_plugins, mm_provision_callers, mm_provision_purge_callers, mm_provision_privileged_callers, mmcore;" >/dev/null

TENANT_A="id_aaaaaaaaaaaaaaaaaaaaaaaaaa"
TENANT_B="id_8bbbbbbbbbbbbbbbbbbbbbbbbb"

psql_pg postgres supersecret postgres -c "CREATE ROLE cloudadmin LOGIN PASSWORD 'cloudpass' CREATEROLE CREATEDB;" >/dev/null
psql_pg postgres supersecret postgres -c "CREATE DATABASE mm_saas OWNER cloudadmin;" >/dev/null
psql_pg postgres supersecret postgres -c "CREATE ROLE pgbouncer_auth LOGIN PASSWORD 'pgbauth';" >/dev/null

psql_pg postgres supersecret mm_saas -c "
CREATE SCHEMA pgbouncer AUTHORIZATION cloudadmin;
REVOKE ALL ON SCHEMA pgbouncer FROM PUBLIC;
CREATE TABLE pgbouncer.pgbouncer_users (usename text PRIMARY KEY, passwd text NOT NULL);
ALTER TABLE pgbouncer.pgbouncer_users OWNER TO cloudadmin;
GRANT USAGE ON SCHEMA pgbouncer TO pgbouncer_auth;
GRANT SELECT ON pgbouncer.pgbouncer_users TO pgbouncer_auth;
CREATE FUNCTION pgbouncer.user_lookup(p_user text)
RETURNS TABLE(usename text, passwd text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS \$\$ SELECT usename, passwd FROM pgbouncer.pgbouncer_users WHERE usename = p_user; \$\$;
REVOKE ALL ON FUNCTION pgbouncer.user_lookup(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pgbouncer.user_lookup(text) TO pgbouncer_auth;
" >/dev/null

# Non-superuser cloudadmin runs bootstrap (simulating RDS/Aurora master user).
psql_pg cloudadmin cloudpass mm_saas \
    -v db=mm_saas -v ns_mode=session_user -v fixed_ns='' -v core_role='' \
    < "${BOOTSTRAP_SQL}" >/dev/null

psql_pg cloudadmin cloudpass mm_saas -c "
CREATE ROLE ${TENANT_A} LOGIN PASSWORD 'tenanta';
CREATE ROLE ${TENANT_B} LOGIN PASSWORD 'tenantb';
GRANT mm_provision_callers TO ${TENANT_A}, ${TENANT_B};
GRANT USAGE ON SCHEMA pgbouncer TO mm_plugin_admin;
GRANT SELECT, INSERT, UPDATE, DELETE ON pgbouncer.pgbouncer_users TO mm_plugin_admin;
" >/dev/null
pass "SaaS non-superuser bootstrap + 2 tenants"

# Both tenants install the same plugin slug; 54-byte role names fit inside 63-byte NAMEDATALEN.
psql_pg "${TENANT_A}" tenanta mm_saas -c "SELECT * FROM mm_provision.plugin_ensure('playbooks_1a2b3c4d', 10);" >/dev/null
psql_pg "${TENANT_B}" tenantb mm_saas -c "SELECT * FROM mm_provision.plugin_ensure('playbooks_1a2b3c4d', 10);" >/dev/null
psql_pg "${TENANT_A}" tenanta mm_saas -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', '${SCRAM_A}');" >/dev/null
psql_pg "${TENANT_B}" tenantb mm_saas -c "SELECT mm_provision.plugin_set_login('playbooks_1a2b3c4d', 'a', '${SCRAM_B}');" >/dev/null

# Cross-tenant isolation checks.
expect_fail "tenant B cannot ALTER tenant A's plugin role" psql_pg "${TENANT_B}" tenantb mm_saas -c "ALTER ROLE ${TENANT_A}_p_playbooks_1a2b3c4d_a NOLOGIN;"
expect_fail "tenant B cannot SET ROLE to tenant A's plugin owner" psql_pg "${TENANT_B}" tenantb mm_saas -c "SET ROLE ${TENANT_A}_p_playbooks_1a2b3c4d_o;"

# Adopt over direct connection BEFORE pooling in PgBouncer!
psql_pg "${TENANT_A}_p_playbooks_1a2b3c4d_a" pass_a mm_saas -c "ALTER ROLE CURRENT_USER IN DATABASE mm_saas SET role = '${TENANT_A}_p_playbooks_1a2b3c4d_o';" >/dev/null
psql_pg "${TENANT_B}_p_playbooks_1a2b3c4d_a" pass_b mm_saas -c "ALTER ROLE CURRENT_USER IN DATABASE mm_saas SET role = '${TENANT_B}_p_playbooks_1a2b3c4d_o';" >/dev/null

# Start PgBouncer in transaction mode with auth_query pointing at pgbouncer.user_lookup.
docker run -d --name "${PGB_CTR}" --network "${NET_NAME}" \
    -e DB_HOST="${PG_CTR}" \
    -e DB_PORT=5432 \
    -e DB_NAME=mm_saas \
    -e AUTH_TYPE=scram-sha-256 \
    -e AUTH_USER=pgbouncer_auth \
    -e DB_USER=pgbouncer_auth \
    -e DB_PASSWORD=pgbauth \
    -e AUTH_QUERY="SELECT usename, passwd FROM pgbouncer.user_lookup(\$1)" \
    -e POOL_MODE=transaction \
    -e DEFAULT_POOL_SIZE=5 \
    -e MAX_CLIENT_CONN=100 \
    "${PGBOUNCER_IMAGE}" >/dev/null

for _ in $(seq 1 20); do
    psql_pgb "${TENANT_A}_p_playbooks_1a2b3c4d_a" pass_a mm_saas -c "SELECT 1;" >/dev/null 2>&1 && break
    sleep 1
done

PGB_USER="$(psql_pgb "${TENANT_A}_p_playbooks_1a2b3c4d_a" pass_a mm_saas -c "CREATE TABLE saas_t(id int); INSERT INTO saas_t VALUES (42); SELECT current_user || '|' || tableowner FROM pg_tables WHERE tablename='saas_t';")"
[[ "${PGB_USER}" == "${TENANT_A}_p_playbooks_1a2b3c4d_o|${TENANT_A}_p_playbooks_1a2b3c4d_o" ]] || fail "PgBouncer ownership mismatch: ${PGB_USER}"
pass "PgBouncer transaction-mode auth_query + adopt ownership verified (${PGB_USER})"

expect_fail "Tenant B plugin cannot read Tenant A plugin table via PgBouncer" \
    psql_pgb "${TENANT_B}_p_playbooks_1a2b3c4d_a" pass_b mm_saas -c "SELECT * FROM ${TENANT_A}_p_playbooks_1a2b3c4d.saas_t;"

echo "=== ALL PHASE A PG 16+ GATEKEEPER E2E CHECKS PASSED ==="
