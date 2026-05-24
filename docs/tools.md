# Tools

10 MCP tools, organized by group. The TypeScript source exposes 11;
`obsidian_api` is intentionally not ported (see
[porting-notes.md](porting-notes.md)).

| Name | Group | Description | Tags | Phase |
|------|-------|-------------|------|-------|
| `get_current_file` | files | Returns the vault-relative path of the file currently considered "active". Reads `<vault>/.obsidian/claude-current.txt`. | `read` | 1 |
| `get_workspace_files` | files | Lists vault files honoring include/exclude globs; optional regex filter on the path. | `read` | 1 |
| `view` | files | Reads a file's contents. Optional 1-indexed line range. Binary files return a typed error. | `read` | 1 |
| `str_replace` | edit | Replaces exactly one occurrence of an exact-match string. Errors if 0 or >1 match. Returns a unified diff. | `write` | 1 |
| `create` | edit | Creates a new file. Refuses to overwrite unless `overwrite=true`. Creates parent dirs as needed. | `write` | 1 |
| `insert` | edit | Inserts text at a 1-indexed line number. Bounds-checked. | `write` | 1 |
| `openDiff` | ide | WebSocket-only IDE stub. Acknowledges with `{accepted:true, reason:"headless server: diff UI not available"}`. | `ide` | 2 |
| `close_tab` | ide | WebSocket-only IDE stub. No-op success. | `ide` | 2 |
| `closeAllDiffTabs` | ide | WebSocket-only IDE stub. No-op success. | `ide` | 2 |
| `getDiagnostics` | ide | WebSocket-only IDE stub. Returns vault file count and last-change timestamp. | `ide` | 2 |

## Tag semantics

- **`read`** — read-only. Always available.
- **`write`** — mutates the vault. Hidden when `OBSIDIAN_READ_ONLY=true`.
- **`ide`** — IDE-only surface. Hidden by transports other than
  WebSocket; the HTTP/SSE transport filters them out at registration
  time.

## Filtering

The effective tool set for a given run is:

```
all_tools
  ∩ toolsets_in(OBSIDIAN_ENABLED_TOOLSETS)
  − write_tools if OBSIDIAN_READ_ONLY
  − ide_tools  if transport != ws
```

The `mcpserver` package applies this filter via `Server.Allowed()`
when each registered tool is installed at Run time. IDE-tagged tools
are only installed when the active transport is WebSocket
(`OBSIDIAN_TRANSPORT=ws`).

## Inputs and outputs

Each tool's full input/output schema lives in its handler source under
`internal/tools/<group>/inputs.go`. The handler's `jsonschema:` struct
tags are the source of truth — they become the JSON Schema the MCP
client sees on `tools/list`.

## Path conventions

- Every `Path` field is **vault-relative**. Absolute paths are
  rejected. `..` traversal is rejected. Null bytes are rejected.
- Paths use forward slashes regardless of platform. Backslashes are
  treated as literal filename characters on POSIX.
- Trailing slashes are tolerated; the resolved file is the same as
  without.
