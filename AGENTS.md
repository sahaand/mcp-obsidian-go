# AGENTS.md

Team structure and protocols for AI agents implementing this project.
This file is authoritative for how a Lead agent fans work out to
specialist sub-agents and how those agents collaborate without stepping
on each other.

The concrete agent prompts live in `.claude/agents/`; the operational
how-to procedures live in `.claude/skills/`. This file is the contract
between them.

## Team roster

| Agent | Definition | Scope | Writes code? |
|-------|------------|-------|--------------|
| **Lead** | (driving agent, no `.claude/agents/` file) | Owns git history, task list, phase sequencing, integration. Spawns the others. | Yes (scaffold + integration glue). |
| **analyze** | [.claude/agents/analyze.md](.claude/agents/analyze.md) | Reads `reference/obsidian-claude-code-mcp/src/**` and the Atlassian blueprint, produces a parity spec for one feature under `docs/phases/`. | No. |
| **implementation** | [.claude/agents/implementation.md](.claude/agents/implementation.md) | Implements one Go package end-to-end (types, handler, registration, unit tests, doc snippet). Single directory under `internal/` per invocation. | Yes. |
| **review** | [.claude/agents/review.md](.claude/agents/review.md) | Runs the quality gate, conventions check, parity diff vs the TS reference. Findings only — never edits. | No. |
| **test** | [.claude/agents/test.md](.claude/agents/test.md) | Adds table-driven tests, fixtures under `testdata/`, integration smoke tests. Increases coverage without changing behavior. | Yes, tests + fixtures only. |
| **security** | [.claude/agents/security.md](.claude/agents/security.md) | Audits path-traversal, lockfile permissions, WS origin/token, secret masking, fsnotify symlink escapes, `obsidian_api` non-reintroduction. Findings only. | No. |

## Fan-out rules

1. **One package = one implementation agent.** Never two implementation
   agents in the same `internal/<x>/` directory at the same time.
2. **Shared types go first.** `internal/config`, `internal/vault`, and
   `internal/mcpserver` must exist as compilable stubs before any tools
   or transports agent runs.
3. **Non-overlapping parallel lanes allowed.** Examples:
   - `internal/transport/stdio` + `internal/transport/websocket` +
     `internal/transport/httpsse` once `internal/mcpserver` is stable.
   - `internal/tools/files` + `internal/tools/edit` once
     `internal/vault` is stable.
4. **`review` runs after each feature commit,** not after a batch.
   `security` runs end-of-phase 1, 3, 4 and before any tag.
5. **Lead integrates.** Sub-agents hand back patches or write directly
   into non-overlapping files; Lead resolves any cross-cutting changes.

## Briefing template (Lead → implementation)

Every implementation briefing must include:

- **Goal** — one sentence.
- **Target directory** — single `internal/...` path.
- **Public API** — function signatures and types it must expose.
- **Upstream deps** — other already-merged `internal/...` packages it
  may use. Anything else is off-limits.
- **Reference** — paths under `reference/obsidian-claude-code-mcp/src/`
  whose behavior to mirror.
- **Tests** — table-driven cases the agent must add.
- **Docs** — which `docs/*.md` file to update.
- **Quality gate** — must pass `make gate` before reporting done.
- **Do-not list** — files the agent must not touch.

## Sub-agent output contract

Every sub-agent reports back with:

- Files created or modified (paths only).
- Test results — summary of `go test ./<pkg>/... -race`.
- Lint results — clean or violations.
- Security considerations addressed (path-safety, secret masking,
  origin/token check).
- Open follow-ups (bulleted list; may be empty).

## Skill invocation

Skills under `.claude/skills/` are repeatable procedures. Implementation
agents are expected to use them rather than reinventing steps:

- `port-typescript-tool` — port a single TS handler from
  `reference/src/tools/*` to Go.
- `vault-path-safety` — checklist + fuzz seed for any new filesystem
  code.
- `mcp-transport-setup` — boilerplate + tests for a new transport.
- `lockfile-compat` — atomic write of `~/.claude/ide/<port>.lock`
  matching the TS schema byte-for-byte.
- `fsnotify-watcher` — debounced recursive watcher with ulimit guard.
- `go-quality-gate` — the make-gate sequence, fail-closed. Called by
  the other skills; not invoked directly by users.

`/port-tool <path>` is a slash command alias for the first skill.

## Conflict and back-pressure

- If an implementation agent discovers it needs to modify a package
  outside its lane, it stops, documents the need, and returns control
  to the Lead. The Lead either expands the lane, spawns a separate
  agent first, or refactors the plan.
- If two sub-agents are unexpectedly writing the same file, the second
  one stops and waits.

## Prohibited

- Agents do not run `git push`.
- Agents do not amend commits authored by the user.
- Agents do not add files outside the agreed directory layout.
- Agents do not install new Go dependencies without approval; proposed
  deps are flagged in the report and the Lead decides.
- Agents do not introduce CGO.
- Agents do not add emojis.
- Agents do not touch `reference/` or `.git-references/`.

## Phase-specific plans

### Phase 0 — Scaffold
Lead only. No sub-agents. Layout, docs, CI, agent + skill definitions,
compilable stubs, initial commit.

### Phase 1 — Vault core + stdio
Wave A (sequential): `analyze` produces specs for vault, config,
mcpserver from the TS reference.
Wave B (parallel): `implementation` for `internal/config` +
`internal/vault`. `review` after each.
Wave C (sequential): `implementation` for `internal/mcpserver`,
then `internal/transport/stdio`.
Wave D (parallel): `implementation` for `internal/tools/files` +
`internal/tools/edit`. `review` after each.
Wave E: `test` runs to close coverage gaps. `security` audit before
phase exit.

### Phase 2 — IDE stubs + notifications
`implementation` for `internal/ide` and `internal/tools/ide`,
`implementation` for `internal/vault/watcher` and `internal/notify`,
`test`, `review`.

### Phase 3 — Transports
Parallel `implementation` for `internal/transport/websocket` +
`internal/transport/httpsse`. `security` audit gates phase exit
(token leak, origin allowlist, lockfile permissions).

### Phase 4 — Hardening + parity
`security` heavy: fuzz seeds, gosec/govulncheck sweep, parity table
between TS and Go tools. `test` adds end-to-end integration tests
across all three transports.
