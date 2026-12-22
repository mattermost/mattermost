#!/usr/bin/env bash
set -euo pipefail

# Builds Plugin v2 images from the current commit, generates SPDX SBOMs (syft),
# and signs image digests with cosign when SIGN_IMAGES=true.
REPO_ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
COMMIT_SHA="$(git -C "${REPO_ROOT}" rev-parse --short=12 HEAD)"
GO_VERSION="$(awk '$1 == "go" { print $2; exit }' "${REPO_ROOT}/server/go.mod")"
IMAGE_REGISTRY="${IMAGE_REGISTRY:-ghcr.io/mattermost}"
IMAGE_TAG="${IMAGE_TAG:-${COMMIT_SHA}}"
SBOM_DIR="${SBOM_DIR:-${REPO_ROOT}/dist/sbom}"
mkdir -p "${SBOM_DIR}"

for component in plugin-runner plugin-v2-loader; do
  img="${IMAGE_REGISTRY}/mattermost-${component}:${IMAGE_TAG}"
  echo "==> Building ${img} from commit ${COMMIT_SHA}"
  docker build \
    -f "${REPO_ROOT}/server/build/pluginv2/Dockerfile.${component}" \
    --build-arg "GO_VERSION=${GO_VERSION}" \
    --build-arg "COMMIT_SHA=${COMMIT_SHA}" \
    -t "${img}" \
    "${REPO_ROOT}"

  if command -v syft >/dev/null 2>&1; then
    echo "==> Generating SPDX SBOM for ${img}"
    syft "${img}" -o "spdx-json=${SBOM_DIR}/mattermost-${component}-${IMAGE_TAG}.spdx.json"
  fi

  if [[ "${SIGN_IMAGES:-false}" == "true" ]]; then
    echo "==> Signing ${img} with cosign"
    cosign sign --yes "${img}"
  fi
done
