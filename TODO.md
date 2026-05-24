# TODO

Live phase tracker. Check items as they land. Each checked item must
correspond to at least one commit in `git log`.

## Phase 0 — Scaffold (in progress)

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
- [ ] Initial commit.

## Phase 1 — Vault core + stdio

### 1a config
- [ ] `internal/config`: env var parsing.
- [ ] `Mask()` helper for secrets.
- [ ] `.env` file loading.
- [ ] Table-driven tests covering every env var.

### 1b vault
- [ ] `internal/vault.Adapter` with `Resolve`, `Read`, `Write`,
      `StrReplace`, `Insert`, `Listing`, `View`.
- [ ] Negative-path tests for traversal, symlink escape, null byte,
      absolute components.
- [ ] `safepath_fuzz_test.go` seeded with the above.

### 1c mcpserver + stdio
- [ ] `internal/mcpserver.Server` with `Register`, `Filter`, `Run`.
- [ ] `internal/transport/stdio.Serve`.

### 1d tools/files + tools/edit
- [ ] `get_current_file`, `get_workspace_files`, `view`.
- [ ] `str_replace`, `create`, `insert`.
- [ ] Handler tests with httptest-free in-process fixtures.

### 1e read-only filter
- [ ] `OBSIDIAN_READ_ONLY=true` hides write-tagged tools.

## Phase 2 — IDE stubs + notifications

- [ ] `internal/ide.Stubs` and `internal/tools/ide.Registrations`.
- [ ] `internal/vault/watcher` with fsnotify + debounce.
- [ ] `internal/notify` broadcaster.

## Phase 3 — Transports

- [ ] `internal/transport/websocket` with `127.0.0.1` bind, random
      token, lockfile (atomic, `0o600`).
- [ ] `internal/transport/httpsse` with origin allowlist, `/sse` and
      `/message`.
- [ ] `OBSIDIAN_TRANSPORT` env switch + multi-transport flag.

## Phase 4 — Hardening + release

- [ ] `gosec ./...` clean.
- [ ] Fuzz seeds for `vault`, lockfile, `view`.
- [ ] Full TS↔Go parity table in `docs/porting-notes.md`.
- [ ] Tag `v0.1.0`.

## Deferred

- Embedded terminal (xterm + PTY).
- Multi-transport simultaneous mode (TS does this).
- Helper Obsidian plugin that writes `<vault>/.obsidian/claude-current.txt`.
