# Phase 4 — Hardening, fuzzing, release

## Goal

Reach `v0.1.0` quality. No new features.

## Lanes

### 4a — Fuzz

- `vault.Resolve` fuzz seeds (already present from Phase 1).
- `view` line-range fuzz.
- Lockfile reader fuzz (mutated JSON bytes).
- WebSocket upgrade fuzz (malformed Sec-WebSocket-Protocol header).

Owner: `test` agent.

### 4b — Security audit

- Walk the SECURITY.md checklist.
- Run `gosec ./...` and `govulncheck ./...`.
- Verify origin allowlist defaults and bind defaults.

Owner: `security` agent. **Blocking** for tag.

### 4c — Parity verification

- Open `reference/obsidian-claude-code-mcp/src/` and walk each TS
  tool against its Go counterpart. Fill the table in
  [docs/porting-notes.md](../porting-notes.md).
- Run a smoke test against a real vault end-to-end via each transport.

Owner: `analyze` agent (read-only).

### 4d — Release

- Tag `v0.1.0`.
- Build the binary via `make build`.
- Update `README.md` install snippet.
- Generate a CHANGELOG entry.

Owner: Lead.

## Exit criteria

- `gosec` clean.
- `govulncheck` clean.
- Fuzz seeds run for at least 60s with no crash.
- `security` audit returns CLEAR.
- `make gate` green at the tag commit.

## Open questions

- Release artifacts (Homebrew tap? GitHub release with binaries?).
  Defer; tag-only for v0.1.0.
