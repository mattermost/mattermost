#!/usr/bin/env bash
# Prints the tag identifying the mattermost-build-server images, e.g.
# "go1.27.5-node24.11.1-fips0718ac97". The images bake in both toolchains, so the
# tag names both, plus the production FIPS runtime image the FIPS image is built
# on. CI resolves this once and propagates it as BUILD_SERVER_TAG.
#
# The tag comes from the Dockerfiles, since those are what actually determine
# the image, and they are checked against .go-version and .nvmrc so the pins
# cannot drift apart unnoticed. mise.toml pins Node for developers rather than
# for the image, but it is checked here too, for the same reason.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."

DOCKERFILES=(server/build/Dockerfile.buildenv server/build/Dockerfile.buildenv-fips)

fail() {
    echo "$*" >&2
    exit 1
}

# A pin may be more specific than its source of truth: the FIPS base image
# may carry a fourth component, e.g. 1.26.7.1 for Go 1.26.7.
satisfies() {
    [[ "$1" == "$2" || "$1" == "$2."* ]]
}

go_version=$(cat server/.go-version)
node_spec=$(cat .nvmrc)

mise_version=$(awk -F'"' '$1 ~ /^node[[:space:]]*=[[:space:]]*$/ { print $2; exit }' mise.toml)
[[ -n "${mise_version}" ]] || fail "mise.toml: no node pin"
satisfies "${mise_version}" "${node_spec}" ||
    fail "mise.toml: node is ${mise_version}, but .nvmrc says ${node_spec}"

node_version=""
for dockerfile in "${DOCKERFILES[@]}"; do
    from=$(awk '$1 == "FROM" { print $2; exit }' "${dockerfile}")
    [[ -n "${from}" ]] || fail "${dockerfile}: no FROM"
    base_version="${from#*:}"
    base_version="${base_version%%@*}"
    base_version="${base_version%-*}"
    satisfies "${base_version}" "${go_version}" ||
        fail "${dockerfile}: base image is Go ${base_version}, but server/.go-version says ${go_version}"

    version=$(awk -F= '$1 == "ARG NODE_VERSION" { print $2; exit }' "${dockerfile}")
    [[ -n "${version}" ]] || fail "${dockerfile}: no ARG NODE_VERSION"
    satisfies "${version}" "${node_spec}" ||
        fail "${dockerfile}: ARG NODE_VERSION is ${version}, but .nvmrc says ${node_spec}"

    # A single tag covers both images, so they have to agree.
    if [[ -n "${node_version}" && "${version}" != "${node_version}" ]]; then
        fail "${DOCKERFILES[0]} has Node ${node_version} but ${dockerfile} has ${version}"
    fi
    node_version="${version}"
done

# The FIPS build image must be built on the production FIPS runtime image.
stage_image() {
    awk -v stage="$2" '$1 == "FROM" && tolower($NF) == stage { print $2; exit }' "$1"
}
production_image=$(stage_image server/build/Dockerfile.fips base)
[[ "${production_image}" == *@sha256:* ]] || fail "server/build/Dockerfile.fips: base image is not pinned by digest"
buildenv_production_image=$(stage_image server/build/Dockerfile.buildenv-fips production)
[[ "${buildenv_production_image}" == "${production_image}" ]] ||
    fail "server/build/Dockerfile.buildenv-fips: production image is ${buildenv_production_image:-missing}, but Dockerfile.fips uses ${production_image}"

# The suffix makes a new production image digest produce a new tag, and so a rebuild.
production_digest="${production_image##*@sha256:}"
tag="go${go_version}-node${node_version}-fips${production_digest:0:8}"

# CI interpolates this tag into shell commands and workflow files, so refuse
# anything that isn't a well-formed Docker tag.
[[ "${tag}" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] || fail "invalid tag: ${tag}"

echo "${tag}"
