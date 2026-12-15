#!/usr/bin/env bash
# Decides whether a change must run the Playwright subpath E2E lane.
#
# Reads changed file paths (one per line) on stdin. Exits 0 and prints the reason when a path can change
# how the server or webapp behaves under a subpath, 1 otherwise. Shared by e2e-tests-ci.yml (PRs) and
# e2e-tests-on-merge.yml (master and release branches).
#
# The server rewrites the webapp's root.html at boot for a SiteURL with a path
# (server/channels/utils/subpath.go), so changes to the webapp build output or the server image can break
# it without touching subpath code.
set -u

changed=$(cat)

check() { # check <reason> <ERE>
  if printf '%s\n' "$changed" | grep -qE "$2"; then
    echo "$1"
    exit 0
  fi
}

check "subpath server code" '^server/channels/(utils/subpath|web/static)\.go$'
check "subpath specs" '^e2e-tests/playwright/specs/functional/subpath/'
check "webapp build" '^webapp/(package\.json|channels/(webpack\.config\.js|src/root\.html))$'
check "server image" '^server/build/Dockerfile(\.fips)?$'
check "subpath script" '^\.github/scripts/e2e-subpath-relevant\.sh$'

exit 1
