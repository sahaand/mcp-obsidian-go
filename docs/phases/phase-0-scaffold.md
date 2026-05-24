# Phase 0 — Scaffold

## Goal

A repository that compiles, passes the quality gate, has the agent
team + skill set fully defined, and is ready for Phase 1 to start
implementing the vault core.

## Deliverables

- `git init`, layout, `.gitignore`.
- Reference TS repo cloned into `reference/` via bare + worktree.
- Top-level docs: `README`, `CLAUDE`, `AGENTS`, `SECURITY`, `TODO`,
  `LICENSE`.
- Build & lint: `go.mod`, `Makefile`, `.golangci.yml`,
  `.github/workflows/ci.yml`.
- `.claude/agents/{analyze,implementation,review,test,security}.md`.
- `.claude/skills/{port-typescript-tool,vault-path-safety,mcp-transport-setup,lockfile-compat,fsnotify-watcher,go-quality-gate}/SKILL.md`.
- `.claude/commands/port-tool.md`.
- `docs/{architecture,env-vars,tools,transports,porting-notes}.md`.
- `docs/phases/phase-{0,1,2,3,4}-*.md` skeletons.
- Compilable stubs under:
  - `cmd/mcp-obsidian/main.go` (`--version` only)
  - `internal/config`
  - `internal/vault`
  - `internal/notify`
  - `internal/mcpserver`
  - `internal/transport/{stdio,websocket,httpsse}`
  - `internal/ide`
  - `internal/terminal` (build-tag-gated)
  - `internal/tools/{files,edit,ide}`
- `scripts/lockfile-probe.sh` (Phase 3 smoke test).

## Exit criteria

- `make build` succeeds.
- `go vet ./...` clean.
- `go test ./...` passes (only `Mask`, `New`, `Adapter.New` tests in
  Phase 0).
- `golangci-lint run` clean (or skipped with a TODO if not installed
  on the dev machine; CI runs it).
- `git log` has a single `scaffold:` commit.

## Out of scope

Everything else. Phase 1 owns vault core + tool implementations.

## Open questions

None. All Phase-0 decisions are settled in [CLAUDE.md](../../CLAUDE.md)
and the approved Phase-0 plan.
