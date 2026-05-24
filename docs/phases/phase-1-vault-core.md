# Phase 1 — Vault core + stdio transport

## Goal

A working stdio MCP server that exposes all six file/edit tools
against a real vault, with full path safety and tests, and ships
`OBSIDIAN_READ_ONLY` filtering. From this phase onward, real users can
plug the binary into Claude Desktop and have it work.

## Lanes

### 1a — `internal/config`

- Env var parsing, `.env` support.
- `Mask` (already stubbed; extend to handle all secret env vars).
- Table-driven tests covering each env var and precedence rule.

Owner: `implementation` agent.

### 1b — `internal/vault`

- `Adapter.Resolve` with the 5-step algorithm from
  [`.claude/skills/vault-path-safety/SKILL.md`](../../.claude/skills/vault-path-safety/SKILL.md).
- `Read`, `Write`, `Insert`, `StrReplace`, `Listing`, `View`.
- `safepath_test.go` (full negative matrix).
- `safepath_fuzz_test.go` (seeded).
- Coverage target ≥ 90% on `safepath.go`.

Owner: `implementation` agent. **Blocking** for 1d.

### 1c — `internal/mcpserver` + `internal/transport/stdio`

- Real `mcpserver.Server` wrapping the official MCP SDK server.
- `ToolRegistration` with `Register func(*mcp.Server) error`.
- Filtering by tag + `OBSIDIAN_READ_ONLY` + `OBSIDIAN_ENABLED_TOOLSETS`.
- `stdio.Serve` that wires the MCP SDK's `mcp.StdioTransport`.

Owner: `implementation` agent. **Blocking** for 1d.

### 1d — `internal/tools/files` + `internal/tools/edit`

- `get_current_file`, `get_workspace_files`, `view` in `files`.
- `str_replace`, `create`, `insert` in `edit`.
- Each handler routes through `vault.Adapter`.
- Table-driven tests with traversal/symlink negative cases (see
  vault-path-safety skill).
- Doc rows in `docs/tools.md`.

Owners: two parallel `implementation` agents (one per package). Each
runs `review` after.

### 1e — `cmd/mcp-obsidian/main.go`

- Real wiring: load config, build vault, build server, register tools,
  pick transport, serve.
- Signal handling for graceful shutdown.

## Exit criteria

- `OBSIDIAN_VAULT_PATH=./testdata/vault OBSIDIAN_TRANSPORT=stdio ./bin/mcp-obsidian`
  responds to `tools/list` and `tools/call` for all 6 tools.
- `OBSIDIAN_READ_ONLY=true` hides `str_replace`, `create`, `insert`.
- `safepath` coverage ≥ 90%.
- `make gate` green.
- `security` audit returns CLEAR.

## Risks

- WS auth token wiring is **not** in this phase; it lands in Phase 3.
  Phase 1 tests only exercise stdio.
- `view` line-range arithmetic on huge files. Add a 16 MiB size cap
  in `view.go`.

## Open questions

- Should `get_workspace_files` honor `.gitignore`-style rules in
  `.obsidianignore`? Defer to Phase 1.5 unless trivial.
- Concurrent edits: do `str_replace` and `insert` need a
  per-vault-file `sync.Mutex`? Decision: yes — keyed by resolved abs
  path. Implement in `vault.Adapter`.
