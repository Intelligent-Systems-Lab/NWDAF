#!/usr/bin/env bash
# Fails when `deadcode ./cmd/...` (without -test, so code reached only from
# tests is reported) differs from deadcode-allowlist.txt: a new unreachable
# function, or an allowlist entry that is no longer unreachable.
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v deadcode >/dev/null; then
	echo "deadcode not found; see README.md (Lint) for the pinned install command" >&2
	exit 2
fi

actual=$(deadcode ./cmd/... | sed -E 's/:[0-9]+:[0-9]+: unreachable func: /: /' | sort)
allowed=$(grep -vE '^\s*(#|$)' deadcode-allowlist.txt | sort || true)

new=$(comm -23 <(echo "$actual") <(echo "$allowed"))
stale=$(comm -13 <(echo "$actual") <(echo "$allowed"))
[ -n "$new" ] && printf 'unreachable, not in deadcode-allowlist.txt:\n%s\n' "$new" >&2
[ -n "$stale" ] && printf 'stale entry in deadcode-allowlist.txt (reachable or removed):\n%s\n' "$stale" >&2
[ -z "$new$stale" ]
