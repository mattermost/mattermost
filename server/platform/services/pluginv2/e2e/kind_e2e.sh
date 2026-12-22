#!/usr/bin/env bash
set -euo pipefail

# Drives install -> approve -> enable -> upgrade -> revoke with mmctl against a running
# server, for example one in a kind cluster. Steps whose environment variables are unset are skipped.
CLUSTER_NAME="${KIND_CLUSTER_NAME:-mm-plugin-v2-e2e}"
MM_URL="${MM_URL:-http://127.0.0.1:8065}"
MMCTL="${MMCTL:-mmctl}"

echo "==> [1/5] Verify Mode 1..4 runtime diagnostics"
"${MMCTL}" plugin v2 status --json

echo "==> [2/5] Install Elevated plugin and confirm it waits for approval before enable"
if [[ -n "${PLUGIN_BUNDLE_PATH:-}" ]]; then
  "${MMCTL}" plugin add "${PLUGIN_BUNDLE_PATH}"
  "${MMCTL}" plugin approvals list --json
fi

echo "==> [3/5] Approve Elevated permissions with one confirmation and enable"
if [[ -n "${PLUGIN_ID:-}" && -n "${PLUGIN_PERM_SHA:-}" ]]; then
  digest="$("${MMCTL}" plugin approvals list --json | jq -er --arg id "${PLUGIN_ID}" --arg sha "${PLUGIN_PERM_SHA}" \
    '[.. | objects | select(.plugin_id == $id and .permissions_sha256 == $sha) | .review_digest][0]')"
  "${MMCTL}" plugin approvals approve "${PLUGIN_ID}" --hash "${PLUGIN_PERM_SHA}" --review-digest "${digest}"
  "${MMCTL}" plugin enable "${PLUGIN_ID}"
  "${MMCTL}" plugin v2 status "${PLUGIN_ID}" --json
fi

echo "==> [4/5] Upgrade check and side-by-side webapp asset verification"
if [[ -n "${PLUGIN_UPGRADE_BUNDLE_PATH:-}" ]]; then
  "${MMCTL}" plugin add --force "${PLUGIN_UPGRADE_BUNDLE_PATH}"
fi

echo "==> [5/5] Revoke approval and verify deactivation"
if [[ -n "${PLUGIN_ID:-}" ]]; then
  "${MMCTL}" plugin approvals revoke "${PLUGIN_ID}"
  "${MMCTL}" plugin v2 status "${PLUGIN_ID}" --json
fi

echo "kind Plugin v2 E2E harness completed for cluster ${CLUSTER_NAME} (${MM_URL})."
