#!/usr/bin/env bash
set -euo pipefail

# EKS pre-merge validation harness for Plugin v2: lists the Mattermost pods, then runs the
# load/fault, PG 16 gatekeeper and runner tests. Failover, soak and adversarial probes are
# not automated here.
# Requires explicit human authorization (ALLOW_AWS_EKS_VALIDATION=true).
if [[ "${ALLOW_AWS_EKS_VALIDATION:-false}" != "true" ]]; then
  echo "ERROR: Set ALLOW_AWS_EKS_VALIDATION=true after human approval to run EKS validation." >&2
  exit 1
fi

EKS_CLUSTER="${EKS_CLUSTER:?EKS_CLUSTER is required}"
NAMESPACE="${NAMESPACE:-mattermost}"
SOAK_DURATION="${SOAK_DURATION:-2h}"

echo "==> EKS validation on cluster=${EKS_CLUSTER} namespace=${NAMESPACE}"
kubectl -n "${NAMESPACE}" get pods -l app.kubernetes.io/name=mattermost

echo "==> Running BL-1..BL-7 per-request budget suite (D6=A)"
(cd server && go test -v -count=1 -run TestPluginV2LoadAndFaultInjection ./platform/services/pluginv2/e2e/...)

echo "==> Running live PG 16 gatekeeper + credential rotation verification"
(cd server && go test -v -count=1 ./platform/services/pluginv2/dbprov/... ./platform/services/pluginv2/runner/...)

echo "==> Soak window configured for ${SOAK_DURATION}; collect Prometheus metrics from dashboard.json"
echo "EKS validation script finished."
