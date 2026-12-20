# CLAUDE.md

Operational guidance for Claude Code (and compatible AI assistants) working
in this repository. Read this before making changes.

## Project context

- Go port of [sahaand/obsidian-claude-code-mcp](https://github.com/sahaand/obsidian-claude-code-mcp)
  (TypeScript Obsidian plugin). The reference is cloned read-only into
  `reference/obsidian-claude-code-mcp/` via a bare-repo + worktree pair
  (see `.git-references/`). Both paths are gitignored.
- Unlike the source, this implementation is a **standalone MCP server**.
  There is no Obsidian app at runtime; the "vault" is a plain directory
  passed via `OBSIDIAN_VAULT_PATH`. All filesystem access goes through
  `internal/vault.Adapter`, which enforces path-traversal safety.
- Module: `github.com/sahaand/mcp-obsidian-go`. Go 1.26.12 (the first
  1.26 release without known `net/http` vulnerabilities; the MCP SDK
  itself requires 1.25). Lint needs golangci-lint v2.
- MCP SDK: `github.com/modelcontextprotocol/go-sdk` (official, v1.5+).
- Target: local MCP server for Claude Code IDE (via WebSocket
  auto-discovery), Claude Desktop (via stdio), and generic MCP clients
  (HTTP/SSE on `:22360`). Sibling project `mcp-atlassian-go` is the
  structural blueprint; mirror its conventions.

## Working style

- **One feature per commit.** Each commit must be buildable, testable,
  and pass the quality gate (below). Do not batch unrelated changes.
- **Tests land with the code.** Every feature commit includes unit tests.
  Table-driven tests are the default. Integration tests go under
  `internal/*/integration_test.go` guarded by the `integration` build tag.
- **Docs land with the code.** A new MCP tool requires an entry in
  `docs/tools.md`. A new env var requires an entry in `docs/env-vars.md`.
  A phase completion requires ticking `TODO.md`.
- **No emojis** in code, comments, commit messages, or docs.
- **No remote push.** Local commits only unless the maintainer explicitly
  asks. `git push` is off-limits.
- **No `--no-verify`.** If a hook fails, fix the cause.

## Quality gate (must be green before commit)

```bash
make gate           # build + vet + lint + test-race + govulncheck
# or piecewise:
go build ./...
go vet ./...
go test ./... -race
golangci-lint run
govulncheck ./...
```

Mask the root cause, never the symptom. Do not add lint directives to
silence warnings. If a rule is wrong for the project, disable it in
`.golangci.yml` in its own commit with rationale.

## Architecture boundaries

```
cmd/mcp-obsidian                # entrypoint, CLI flag parsing
internal/config                 # env var schema, parsing, masking
internal/vault                  # path-safe filesystem adapter + watcher
internal/notify                 # change-notification broadcaster
internal/mcpserver              # MCP server bootstrap, tool registry, filtering
internal/transport/stdio        # stdio transport (default)
internal/transport/websocket    # IDE auto-discovery, lockfile, token auth
internal/transport/httpsse      # HTTP + SSE on :22360
internal/ide                    # IDE stub responses (openDiff etc.)
internal/terminal               # PTY stub, gated by build tag (post-MVP)
internal/tools/files            # get_current_file, get_workspace_files, view
internal/tools/edit             # str_replace, create, insert
internal/tools/ide              # IDE stub tool registrations
```

Rules:
- `internal/tools/*` depends on `internal/vault`, `internal/notify`,
  `internal/mcpserver`. Never on `internal/transport/*`.
- `internal/transport/*` depends on `internal/mcpserver`. Never on
  `internal/tools/*`.
- `internal/vault` has no dependency on `internal/mcpserver` or above.
- `internal/config` has no internal deps.
- No `internal/*` package imports from `cmd/*`.

## Path safety (load-bearing)

Every vault filesystem operation MUST go through
`vault.Adapter.Resolve(rel string) (abs string, err error)`. The resolver:

1. Rejects null bytes and absolute path components in the input.
2. Joins under the vault root and `filepath.Clean`s.
3. `filepath.EvalSymlinks` on both the resolved path and the vault root.
4. Re-checks the cleaned/evaluated path is a strict prefix descendant of
   the root.
5. Rejects anything that escapes.

A new test in any vault-touching package must include a negative case
for `..`, an absolute input, a symlink-out-of-vault, and a null byte.
See `.claude/skills/vault-path-safety/SKILL.md` for the recipe.

## Secrets and logging

- Treat env var names containing `TOKEN`, `SECRET`, `PASSWORD`, or
  `KEY` as sensitive. Use `internal/config.Mask(s string) string` for
  any log line that might contain one.
- Never log the WebSocket `authToken`. The lockfile must be `0o600`.
- Never log full vault paths to stdout; relative paths only.

## Transport hardening

- WebSocket binds **127.0.0.1 only** and requires the per-process random
  `authToken` in the `Sec-WebSocket-Protocol` header. The token is
  written into `~/.claude/ide/<port>.lock` (`0o600`) and rotated on
  every process start.
- HTTP/SSE binds the configured `OBSIDIAN_HTTP_PORT` (default `22360`)
  with an `Origin` allowlist; localhost only unless
  `OBSIDIAN_HTTP_ALLOWED_ORIGINS` is set.
- The `obsidian_api` tool from the TS source is **not ported**. Do not
  reintroduce arbitrary code execution; see `docs/porting-notes.md`.

## When using subagents

- Parallelize only on non-overlapping packages. Shared types
  (`config`, `vault`, `mcpserver`) go in first and sequentially.
- Each subagent must read this file and `AGENTS.md` before editing.
- Subagents hand back: diff summary, test results, remaining TODOs.
- Do not ask subagents to commit — the driving agent owns git history.

## Commit message format

```
<area>: <imperative summary>

<optional body explaining why, not what>

Phase: <N>
Tool/Feature: <name or n/a>
Tests: <added|updated|n/a>
Docs: <added|updated|n/a>
```

`<area>` is one of: `config`, `vault`, `notify`, `mcpserver`,
`transport/stdio`, `transport/ws`, `transport/http`, `ide`,
`tools/files`, `tools/edit`, `tools/ide`, `docs`, `ci`, `build`,
`scaffold`.

## Do not

- Add emojis anywhere.
- Bypass `vault.Adapter.Resolve` in any filesystem code path.
- Reintroduce the `obsidian_api` JS-eval tool.
- Add a new top-level directory without updating this file.
- Push to any remote.
- Use `--no-verify` on commits.
- Touch files under `reference/` or `.git-references/` (read-only).
