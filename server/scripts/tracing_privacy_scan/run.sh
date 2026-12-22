#!/bin/bash
# Runs the tracing privacy scan against a server image. Needs Docker and Go.
#   SERVER_IMAGE  the server to test: an enterprise edition, whose free Entry license includes tracing
#   OUTPUT_DIR    where to write traces.jsonl, report.md and server.log (default: ./tracing-privacy-scan)
set -euo pipefail

: "${SERVER_IMAGE:?}"
OUTPUT_DIR=${OUTPUT_DIR:-$PWD/tracing-privacy-scan}
HERE=$(cd "$(dirname "$0")" && pwd)
PREFIX=tracing-privacy-scan
PORT=${PORT:-8065}

mkdir -p "$OUTPUT_DIR"
OUTPUT_DIR=$(cd "$OUTPUT_DIR" && pwd)
rm -f "$OUTPUT_DIR"/{traces.jsonl,report.md,server.log}

cleanup() {
  docker logs "$PREFIX-server" >"$OUTPUT_DIR/server.log" 2>&1 || true
  docker rm -f -v "$PREFIX-server" "$PREFIX-postgres" "$PREFIX-collector" >/dev/null 2>&1 || true
  docker network rm "$PREFIX" >/dev/null 2>&1 || true
}
cleanup
trap cleanup EXIT

docker network create "$PREFIX" >/dev/null
docker run -d --name "$PREFIX-postgres" --network "$PREFIX" \
  -e POSTGRES_USER=mmuser -e POSTGRES_PASSWORD=mostest -e POSTGRES_DB=mattermost \
  postgres:15-alpine >/dev/null
docker run -d --name "$PREFIX-collector" --network "$PREFIX" --user "$(id -u):$(id -g)" \
  -v "$HERE/collector.yaml:/etc/otelcol-contrib/config.yaml:ro" -v "$OUTPUT_DIR:/out" \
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
go run ./scripts/tracing_privacy_scan -url "http://localhost:$PORT" -traces "$OUTPUT_DIR/traces.jsonl" -report "$OUTPUT_DIR/report.md"
