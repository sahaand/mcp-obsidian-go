# Porting notes — TS → Go

A running log of behavioral differences between
[`sahaand/obsidian-claude-code-mcp`](https://github.com/sahaand/obsidian-claude-code-mcp)
(TypeScript Obsidian plugin) and this Go server. Anything not listed
here should be byte-for-byte parity at the MCP tool level.

## Removed entirely

### `obsidian_api`

The TS plugin exposes an MCP tool that evaluates a string of
JavaScript inside Obsidian's plugin runtime with `app` and `obsidian`
bound, then returns the result.

This is not portable to a headless Go server and would be a serious
security problem even if it were: the LLM gets arbitrary local code
execution on the user's machine. **Do not reintroduce.**

The `security` agent grep-checks for this on every audit.

If a future user needs to script their vault, the supported answer is
to install the upstream TS plugin alongside this server.

## Adapted behavior

### `get_current_file`

The TS plugin can ask Obsidian's workspace API for the active file.
A headless Go server has no equivalent. The contract is:

- The Go server reads `<vault>/.obsidian/claude-current.txt` (path
  configurable via `OBSIDIAN_CURRENT_FILE_SENTINEL`).
- The file contains a single line: a vault-relative path.
- If the file is absent or empty, the tool returns
  `ErrCurrentFileUnset` (no fallback, no guess).
- A small companion Obsidian plugin (out of this repo's scope) is
  expected to write the sentinel on `active-leaf-change`.

### Filesystem operations

The TS plugin uses Obsidian's vault adapter, which abstracts
permissions and handles `.obsidian/`-internal special files. The Go
server uses the OS filesystem directly through `vault.Adapter` and:

- Treats `.obsidian/` as a normal directory (but most tools filter it
  via `OBSIDIAN_EXCLUDE_GLOBS=.obsidian/**`).
- Enforces strict path safety via `vault.Adapter.Resolve`.
- Uses LF line endings unless the source file already has CRLF; we
  preserve the existing convention on edits.

### IDE stub tools

`openDiff`, `close_tab`, `closeAllDiffTabs`, `getDiagnostics` exist as
no-op stubs so Claude Code IDE does not report missing capabilities.
The TS plugin can technically open a diff view inside Obsidian; the Go
server cannot. The IDE will gracefully handle the `accepted:false`
response.

### Embedded terminal

The TS plugin ships an xterm-based terminal pane that runs an
interactive shell. The Go server does not. Package
`internal/terminal/` is a build-tag-gated (`//go:build pty`) placeholder
in case we decide to add a `terminal_exec` MCP tool later. Doing so
requires:

- A PTY library (`github.com/creack/pty`).
- A command allowlist.
- Audit logging of every exec.
- A new env var `OBSIDIAN_PTY_ENABLE=true` with strong defaults.

This is post-MVP.

## Unchanged

- Tool names match the TS plugin byte-for-byte. Claude Code routes by
  name, so any drift breaks IDE integration.
- WebSocket lockfile schema matches the TS plugin exactly. See
  [`.claude/skills/lockfile-compat/SKILL.md`](../.claude/skills/lockfile-compat/SKILL.md).
- HTTP/SSE default port is `22360` (same as TS).
- `view` line-range semantics: 1-indexed, inclusive.
- `str_replace` exact-single-match policy: error if 0 or >1 occurrences.

## Parity table (filled by analyze agent per phase)

| TS tool | TS source | Go handler | Decision | Status |
|---|---|---|---|---|
| `get_current_file` | `src/tools/file-tools.ts` | `internal/tools/files/get_current_file.go` | Adapt (sentinel file) | Phase 1d |
| `get_workspace_files` | `src/tools/file-tools.ts` | `internal/tools/files/get_workspace_files.go` | Port | Phase 1d |
| `view` | `src/tools/file-tools.ts` | `internal/tools/files/view.go` | Port | Phase 1d |
| `str_replace` | `src/tools/file-tools.ts` | `internal/tools/edit/str_replace.go` | Port | Phase 1d |
| `create` | `src/tools/file-tools.ts` | `internal/tools/edit/create.go` | Port | Phase 1d |
| `insert` | `src/tools/file-tools.ts` | `internal/tools/edit/insert.go` | Port | Phase 1d |
| `obsidian_api` | `src/tools/general-tools.ts` | — | Drop (security) | n/a |
| `openDiff` | `src/ide/ide-tools.ts` | `internal/tools/ide/stub.go` | Adapt (no-op) | Phase 2 |
| `close_tab` | same | same | Adapt (no-op) | Phase 2 |
| `closeAllDiffTabs` | same | same | Adapt (no-op) | Phase 2 |
| `getDiagnostics` | same | same | Adapt (degraded result) | Phase 2 |
