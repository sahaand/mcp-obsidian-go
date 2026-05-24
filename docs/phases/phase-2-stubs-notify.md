# Phase 2 — IDE stubs + change notifications

## Goal

Wire the four WebSocket-only stub tools and stand up the fsnotify
watcher so future WebSocket clients receive change notifications.

This phase is small but unblocks Phase 3 (WebSocket transport needs a
notification source).

## Lanes

### 2a — `internal/ide` + `internal/tools/ide`

- Implement the four stubs (`OpenDiffResult`, etc., already typed).
- Register in `Registrations()` with `TagIDE`.
- Handler tests: each returns the documented response shape.

Owner: `implementation` agent.

### 2b — `internal/vault/watcher.go`

- Recursive fsnotify watcher per
  [`.claude/skills/fsnotify-watcher/SKILL.md`](../../.claude/skills/fsnotify-watcher/SKILL.md).
- Honor `OBSIDIAN_WATCH_DISABLE` and `OBSIDIAN_WATCH_MAX_DIRS`.
- Debouncer with `OBSIDIAN_WATCH_DEBOUNCE_MS` (default 200ms).
- Integration test under `//go:build integration` tag.

### 2c — `internal/notify`

- `Broadcaster.Publish(Event)` + `Subscribe() (<-chan Event, cancel)`.
- Lock-free fast path, fall back to mutex for subscriber list mutation.
- No back-pressure to publisher: slow subscribers drop events with a
  WARN.

## Exit criteria

- Stubs respond.
- Watcher emits events for create/write/remove on a `t.TempDir()`
  vault.
- `make gate` green.

## Risks

- Watcher symlink-following: avoid entirely. Add a test that the
  watcher does not crash on a symlink loop inside the vault.

## Open questions

- Do we need to deduplicate events per millisecond (beyond
  debounce)? Default no; revisit if Phase 3 transports report
  excessive traffic.
