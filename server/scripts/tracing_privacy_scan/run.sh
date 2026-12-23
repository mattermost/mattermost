#!/bin/bash
# Runs the tracing privacy scan against a server image, first with user and session IDs in the traces
# and then without. Needs Docker and Go.
#   SERVER_IMAGE  the server to test: an enterprise edition, whose free Entry license includes tracing
#   OUTPUT_DIR    where to write ids-{true,false}/{traces.jsonl,report.md,server.log} (default: ./tracing-privacy-scan)
set -euo pipefail

: "${SERVER_IMAGE:?}"
OUTPUT_DIR=${OUTPUT_DIR:-$PWD/tracing-privacy-scan}
HERE=$(cd "$(dirname "$0")" && pwd)
PREFIX=tracing-privacy-scan
PORT=${PORT:-8065}

mkdir -p "$OUTPUT_DIR"
OUTPUT_DIR=$(cd "$OUTPUT_DIR" && pwd)
rm -rf "$OUTPUT_DIR"/ids-{true,false}

remove() {
  docker rm -f -v "$PREFIX-server" "$PREFIX-postgres" "$PREFIX-collector" >/dev/null 2>&1 || true
  docker network rm "$PREFIX" >/dev/null 2>&1 || true
}
trap remove EXIT

# Runs in a subshell, so that its trap saves the server's log for each run.
scan() (
  set -e
  include_ids=$1
  out=$OUTPUT_DIR/ids-$include_ids
  mkdir -p "$out"

  cleanup() {
    docker logs "$PREFIX-server" >"$out/server.log" 2>&1 || true
    remove
  }
  remove
  trap cleanup EXIT

  docker network create "$PREFIX" >/dev/null
  docker run -d --name "$PREFIX-postgres" --network "$PREFIX" \
    -e POSTGRES_USER=mmuser -e POSTGRES_PASSWORD=mostest -e POSTGRES_DB=mattermost \
    postgres:15-alpine >/dev/null
  docker run -d --name "$PREFIX-collector" --network "$PREFIX" --user "$(id -u):$(id -g)" \
    -v "$HERE/collector.yaml:/etc/otelcol-contrib/config.yaml:ro" -v "$out:/out" \
    otel/opentelemetry-collector-contrib:0.145.0 >/dev/null
  until docker exec "$PREFIX-postgres" pg_isready -q -h 127.0.0.1 -U mmuser -d mattermost; do sleep 1; done

  docker run -d --name "$PREFIX-server" --network "$PREFIX" -p "127.0.0.1:$PORT:8065" \
    -e MM_SQLSETTINGS_DRIVERNAME=postgres \
    -e "MM_SQLSETTINGS_DATASOURCE=postgres://mmuser:mostest@$PREFIX-postgres:5432/mattermost?sslmode=disable" \
    -e "MM_SERVICESETTINGS_SITEURL=http://localhost:$PORT" \
    -e 'MM_SERVICESETTINGS_TRUSTEDPROXYIPHEADER=X-Forwarded-For' \
    -e MM_PLUGINSETTINGS_ENABLEUPLOADS=true \
    -e MM_PLUGINSETTINGS_AUTOMATICPREPACKAGEDPLUGINS=false \
    -e MM_LOGSETTINGS_ENABLEDIAGNOSTICS=false \
    -e MM_TRACINGSETTINGS_ENABLE=true \
    -e "MM_TRACINGSETTINGS_OTLPENDPOINT=$PREFIX-collector:4317" \
    -e MM_TRACINGSETTINGS_INSECURE=true \
    -e MM_TRACINGSETTINGS_SAMPLINGRATIO=1 \
    -e "MM_TRACINGSETTINGS_INCLUDEUSERANDSESSIONIDS=$include_ids" \
    "$SERVER_IMAGE" >/dev/null

  for _ in $(seq 120); do
    if curl -fsS "http://localhost:$PORT/api/v4/system/ping" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 1
  done
  if [ -z "${ready:-}" ]; then
    echo "The server didn't start." >&2
    exit 1
  fi

  cd "$HERE/../.."
  go run ./scripts/tracing_privacy_scan -url "http://localhost:$PORT" -traces "$out/traces.jsonl" -report "$out/report.md" "-include-ids=$include_ids"
)

# Bash ignores set -e in a function whose result is checked in place, as in "scan true || ...".
set +e
scan true
with_ids=$?
scan false
without_ids=$?
exit $((with_ids || without_ids))
