#!/usr/bin/env bash
# Checks authentication test coverage against the gates in a config file.
#
#   AUTH_COVERAGE_PROFILES  comma-separated coverage profiles (default: server/cover.out)
#   AUTH_COVERAGE_BASE      git ref the change starts from (default: origin/master)
#   AUTH_COVERAGE_DIFF      a `git diff -U0` file to use instead of AUTH_COVERAGE_BASE
#   AUTH_COVERAGE_CONFIG    gate config (default: server/scripts/auth-coverage.json)
#   AUTH_COVERAGE_REPO      repo whose diff is checked (default: the parent of server/)
#
# Profile, diff and config paths are relative to AUTH_COVERAGE_REPO.
# CI counts api4 tests toward channels/app (see run-shard-tests.sh); locally, add
# an api4 profile run with -coverpkg=./channels/api4,./channels/app to match.
set -euo pipefail

server_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
repo_dir="${AUTH_COVERAGE_REPO:-$(dirname "$server_dir")}"
profiles="${AUTH_COVERAGE_PROFILES:-server/cover.out}"
config="${AUTH_COVERAGE_CONFIG:-server/scripts/auth-coverage.json}"
if [[ -n "${AUTH_COVERAGE_DIFF:-}" ]]; then
  change=(-diff "$AUTH_COVERAGE_DIFF")
else
  change=(-base "${AUTH_COVERAGE_BASE:-origin/master}")
fi

bin="$(mktemp -d)/authcoverage"
trap 'rm -rf "$(dirname "$bin")"' EXIT
(cd "$server_dir" && go build -o "$bin" ./scripts/authcoverage)

cd "$repo_dir"
"$bin" -config "$config" -profiles "$profiles" "${change[@]}"
