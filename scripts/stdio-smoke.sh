#!/usr/bin/env bash
# stdio-smoke.sh — drive the mcp-obsidian binary over stdio and
# verify tools/list and tools/call. Used by the Phase 1 exit check.
set -euo pipefail

BIN=${BIN:-./bin/mcp-obsidian}
VAULT=${VAULT:-./testdata/vault}

if [[ ! -x "$BIN" ]]; then
  echo "missing $BIN; run 'make build' first" >&2
  exit 1
fi
if [[ ! -d "$VAULT" ]]; then
  echo "missing fixture vault $VAULT" >&2
  exit 1
fi

req() {
  printf '%s\n' "$1"
}

run() {
  local readonly_flag=${OBSIDIAN_READ_ONLY:-false}
  {
    req '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
    req '{"jsonrpc":"2.0","method":"notifications/initialized"}'
    req '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
    req '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"view","arguments":{"path":"welcome.md"}}}'
    sleep 0.1
  } | OBSIDIAN_VAULT_PATH="$VAULT" \
      OBSIDIAN_TRANSPORT=stdio \
      OBSIDIAN_READ_ONLY="$readonly_flag" \
      "$BIN" 2>/dev/null
}

run
