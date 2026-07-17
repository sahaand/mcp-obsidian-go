# TODO

Live phase tracker. Check items as they land. Each checked item must
correspond to at least one commit in `git log`.

## Done

### Phase 0 — Scaffold
- [x] `git init`, directory layout, `.gitignore`.
- [x] Reference TS repo cloned into `reference/` via bare + worktree.
- [x] `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`.
- [x] `README.md`, `CLAUDE.md`, `AGENTS.md`, `SECURITY.md`, `TODO.md`,
      `LICENSE`.
- [x] `.claude/agents/{analyze,implementation,review,test,security}.md`.
- [x] `.claude/skills/{port-typescript-tool,vault-path-safety,mcp-transport-setup,lockfile-compat,fsnotify-watcher,go-quality-gate}/SKILL.md`.
- [x] `.claude/commands/port-tool.md`.
- [x] `docs/{architecture,env-vars,tools,transports,porting-notes}.md`.
- [x] `docs/phases/phase-{0,1,2,3,4}-*.md` skeletons.
- [x] `go.mod`, `cmd/mcp-obsidian/main.go` (--version stub).
- [x] Compilable stubs under `internal/{config,vault,notify,mcpserver,transport,ide,terminal,tools}`.
- [x] `make build test vet lint` green on the stub.
- [x] Initial commit.

### Phase 1 — Vault core + stdio

#### 1a config
- [x] `internal/config`: env var parsing.
- [x] `Mask()` helper for secrets.
- [x] `.env` file loading.
- [x] Table-driven tests covering every env var.

#### 1b vault
- [x] `internal/vault.Adapter` with `Resolve`, `Read`, `Create`,
      `StrReplace`, `Insert`, `Listing`, `View`, `CurrentFile`.
- [x] Negative-path tests for traversal, symlink escape, null byte,
      absolute components.
- [x] `safepath_fuzz_test.go` seeded with the above.
- [x] `safepath.go` coverage ≥ 90%.
- [x] Per-resolved-path mutex for mutating ops.

#### 1c mcpserver + stdio
- [x] `internal/mcpserver.Server` with `Register`, `Allowed`,
      `InstallTools`, wraps the official MCP SDK server.
- [x] `internal/transport/stdio.Serve` wires `mcp.StdioTransport`.

#### 1d tools/files + tools/edit
- [x] `get_current_file`, `get_workspace_files`, `view`.
- [x] `str_replace`, `create`, `insert`.
- [x] Handler tests including the vault-path-safety negative matrix.

#### 1e wiring + filter
- [x] `cmd/mcp-obsidian` loads config, builds vault, registers tools,
      runs the selected transport with SIGINT/SIGTERM handling.
- [x] `OBSIDIAN_READ_ONLY=true` hides write-tagged tools.
- [x] `scripts/stdio-smoke.sh` exercises tools/list + tools/call.

### Phase 2 — IDE stubs + notifications

- [x] `internal/ide.Stubs` and `internal/tools/ide.Registrations`.
- [x] `internal/vault/watcher` with fsnotify + debounce.
- [x] `internal/notify` broadcaster.

## Phase 3 — Transports

- [ ] `internal/transport/websocket` with `127.0.0.1` bind, random
      token, lockfile (atomic, `0o600`).
- [x] `internal/transport/streamhttp` — streamable HTTP (spec
      2025-03-26) with `/mcp` + `/healthz`, optional bearer token
      (`OBSIDIAN_HTTP_AUTH_TOKEN`), origin allowlist via the SDK
      handler. Supersedes the planned legacy `httpsse` transport
      (stub removed; SSE-legacy intentionally not implemented).
- [x] `OBSIDIAN_TRANSPORT` env switch for `http` (multi-transport
      flag still pending).

## Phase 4 — Hardening + release

- [ ] `gosec ./...` clean.
- [ ] Fuzz seeds for `vault`, lockfile, `view`.
- [ ] Full TS↔Go parity table in `docs/porting-notes.md`.
- [ ] Tag `v0.1.0`.

## Deferred

- Embedded terminal (xterm + PTY).
- Multi-transport simultaneous mode (TS does this).
- Helper Obsidian plugin that writes `<vault>/.obsidian/claude-current.txt`.
