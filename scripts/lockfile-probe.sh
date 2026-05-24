#!/usr/bin/env bash
# lockfile-probe.sh — verify that mcp-obsidian wrote a Claude-Code-
# compatible lockfile at ~/.claude/ide/<port>.lock after starting the
# WebSocket transport. Used as a Phase 3 smoke test and by CI nightly.
#
# Usage: OBSIDIAN_VAULT_PATH=/path/to/vault ./scripts/lockfile-probe.sh

set -euo pipefail

: "${OBSIDIAN_VAULT_PATH:?OBSIDIAN_VAULT_PATH must be set}"
BIN="${BIN:-./bin/mcp-obsidian}"
LOCKDIR="${HOME}/.claude/ide"

if [[ ! -x "$BIN" ]]; then
  echo "build the binary first: make build" >&2
  exit 1
fi

mkdir -p "$LOCKDIR"
before="$(ls -1 "$LOCKDIR"/*.lock 2>/dev/null | wc -l | tr -d ' ')"

OBSIDIAN_TRANSPORT=ws "$BIN" &
pid=$!
trap 'kill -INT "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' EXIT

# Give the listener a moment to bind + write the lockfile.
for _ in 1 2 3 4 5 6 7 8 9 10; do
  after="$(ls -1 "$LOCKDIR"/*.lock 2>/dev/null | wc -l | tr -d ' ')"
  if (( after > before )); then
    break
  fi
  sleep 0.2
done

if (( after <= before )); then
  echo "FAIL: no new lockfile under $LOCKDIR" >&2
  exit 1
fi

new_lock="$(ls -t "$LOCKDIR"/*.lock | head -1)"
echo "lockfile: $new_lock"
jq -e '.transport == "ws" and .ideName == "Obsidian" and (.authToken | length) >= 40' \
  "$new_lock" >/dev/null

echo "OK"
