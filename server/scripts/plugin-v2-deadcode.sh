#!/usr/bin/env bash
# Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
# See LICENSE.txt for license information.
#
# Fails when Plugin v2 server code cannot be reached from a server binary, or when
# plugin-v2-deadcode-allowlist.txt lists something that is no longer dead.
# The SDK (public/pluginv2) is a library and is not checked.
#
# Usage: scripts/plugin-v2-deadcode.sh [--write-allowlist-candidates]
set -euo pipefail

cd "$(dirname "$0")/.."

readonly ALLOWLIST=scripts/plugin-v2-deadcode-allowlist.txt
readonly MODULE=github.com/mattermost/mattermost/server/v8
readonly V2_FILES='^(platform/services/pluginv2/|platform/shared/tracing/|channels/(app|api4|web|jobs)/[^ ]*(plugin_?v2|plugin_runtime|plugin_approvals))'

binaries=()
for name in mattermost mmctl plugin-runner plugin-v2-loader; do
	[ -d "cmd/$name" ] && binaries+=("./cmd/$name")
done

found=$(mktemp)
allowed=$(mktemp)
trap 'rm -f "$found" "$allowed"' EXIT

deadcode -filter "^$MODULE" \
	-f '{{range .Funcs}}{{.Position.File}} {{.Name}}{{"\n"}}{{end}}' "${binaries[@]}" |
	sed "s|^$PWD/||" | { grep -E "$V2_FILES" || true; } >"$found"

# deadcode only sees packages that a binary imports, so packages nothing imports are listed here.
if [ -d platform/services/pluginv2 ]; then
	comm -23 \
		<(go list -f '{{if .GoFiles}}{{.ImportPath}}{{end}}' ./platform/services/pluginv2/... | sort) \
		<(go list -deps "${binaries[@]}" | sort) |
		sed "s|^$MODULE/|package |" >>"$found"
fi
sort -u -o "$found" "$found"

if [ "${1:-}" = "--write-allowlist-candidates" ]; then
	cat "$found"
	exit 0
fi

sed -e 's/[[:space:]]*#.*$//' -e '/^[[:space:]]*$/d' "$ALLOWLIST" | sort -u >"$allowed"

if grep -vE '^[[:space:]]*(#|$)' "$ALLOWLIST" | grep -vE '#[[:space:]]*[^[:space:]]'; then
	echo "The allowlist entries above have no '# reason'." >&2
	exit 1
fi

status=0
if ! unlisted=$(comm -23 "$found" "$allowed") || [ -n "$unlisted" ]; then
	printf 'Unreachable Plugin v2 code. Call it, remove it, or add it to server/%s with a reason:\n%s\n' "$ALLOWLIST" "$unlisted" >&2
	status=1
fi
if ! stale=$(comm -13 "$found" "$allowed") || [ -n "$stale" ]; then
	printf 'No longer unreachable. Remove from server/%s:\n%s\n' "$ALLOWLIST" "$stale" >&2
	status=1
fi
exit $status
