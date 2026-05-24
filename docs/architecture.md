# Architecture

This document explains the runtime shape of `mcp-obsidian-go` and why
it is layered the way it is.

## High-level layers

```
+-------------------------------------------------------------+
|  cmd/mcp-obsidian   (CLI, env load, transport selection)    |
+-------------------------------------------------------------+
|  internal/mcpserver (tool registry, filtering, deps)        |
+----------------+---------------------+----------------------+
| transport/     | transport/          | transport/           |
| stdio          | websocket           | httpsse              |
+----------------+---------------------+----------------------+
| tools/files    | tools/edit          | tools/ide            |
+----------------+---------------------+----------------------+
| internal/vault (path-safe FS adapter + watcher)             |
+-------------------------------------------------------------+
| internal/notify (change broadcaster)                        |
+-------------------------------------------------------------+
| internal/config (env vars + masking)                        |
+-------------------------------------------------------------+
```

Arrows point downward only. No upward, no sideways across siblings.

## Layer responsibilities

### `internal/config`

Parses environment variables (and `.env` if present) into typed
structs. Exposes `Mask` for safe logging. Has **no** internal deps.

### `internal/vault`

The single source of truth for filesystem access. Exposes
`*Adapter` with:

- `Resolve(rel) (abs, err)` — the path-safety gate. See
  [`.claude/skills/vault-path-safety/SKILL.md`](../.claude/skills/vault-path-safety/SKILL.md).
- `Read`, `Write`, `Insert`, `StrReplace`, `Listing`, `View` —
  file operations that internally route through `Resolve`.
- `Watcher` — recursive, debounced fsnotify watcher (Phase 2).

No other package may call `os.Open`, `os.ReadFile`, `os.WriteFile`,
`filepath.Join`, etc. on a user-supplied path. This is enforced by
`review` agent grep.

### `internal/notify`

Fan-out of normalized vault change events to subscribers (chiefly the
WebSocket transport). Depends on `internal/vault` event types only.

### `internal/mcpserver`

MCP server bootstrap. Owns:

- `*Server` — wraps the official MCP SDK server.
- `ToolRegistration` — declarative tool record used by every
  `internal/tools/*` package.
- `ToolTag` — `TagRead`, `TagWrite`, `TagIDE`. Used for read-only mode
  and IDE-only surface filtering.
- Tool filter logic for `OBSIDIAN_READ_ONLY` and per-transport
  surface (HTTP/SSE hides `TagIDE`).

### `internal/transport/*`

One package per transport. Each exports `Serve(ctx, srv, cfg) error`
with the contract in
[`.claude/skills/mcp-transport-setup/SKILL.md`](../.claude/skills/mcp-transport-setup/SKILL.md).

- `stdio` — default; what Claude Desktop uses.
- `websocket` — Claude Code IDE auto-discovery via
  `~/.claude/ide/<port>.lock`. Bound to `127.0.0.1` with a random
  per-process auth token.
- `httpsse` — HTTP + SSE on `127.0.0.1:22360`. Origin allowlist.

### `internal/tools/*`

Thin adapters between MCP and the vault. Each tool:

1. Decodes the typed input struct.
2. Calls `vault.Adapter` methods.
3. Shapes the response.

No filesystem code lives here directly. No transport-specific code.

### `internal/ide`

Response types for the IDE stub tools (`openDiff`, `close_tab`,
`closeAllDiffTabs`, `getDiagnostics`). Used by `internal/tools/ide`.

### `internal/terminal`

Build-tag-gated (`//go:build pty`) placeholder. Not in the default
binary.

## Request flow

```
client (Claude) --MCP--> transport --> mcpserver --> tools/<group> --> vault.Adapter --> FS
                                            ^               |
                                            |               v
                                            +-- ToolRegistration <-- tools/<group>.Registrations()
```

On startup:

1. `cmd/mcp-obsidian/main.go` calls `config.Load`.
2. Builds a `*vault.Adapter` rooted at `OBSIDIAN_VAULT_PATH`.
3. Builds a `*mcpserver.Server`.
4. Calls each `tools/<group>.Registrations(adapter)` and registers
   the results with the server.
5. Selects the transport from `OBSIDIAN_TRANSPORT` and calls its
   `Serve`.

## Rules

- `internal/tools/*` may import `internal/vault`, `internal/notify`,
  `internal/mcpserver`. Never `internal/transport/*`.
- `internal/transport/*` may import `internal/mcpserver`,
  `internal/notify`. Never `internal/tools/*` or `internal/vault`
  (transports route through the server, not directly).
- `internal/vault` may import `internal/notify` only for event types.
- `internal/config` has no internal deps.
- `cmd/*` imports only the things it wires; `internal/*` never imports
  from `cmd/*`.

## Why this layering

- **Path safety is centralized.** One package owns `Resolve`. The rest
  of the tree can be audited by grepping for `os.*` calls in
  unauthorized packages.
- **Transports are pluggable.** Adding gRPC or a Unix socket transport
  later is one new directory under `internal/transport/`.
- **Tools are pluggable.** Adding a new tool is one new file under
  `internal/tools/<group>/` plus a row in `Registrations`.
- **No cross-coupling.** A bug in HTTP transport cannot break the
  vault. A bug in `files` cannot break `edit`. CI catches violations
  via a no-circular-imports check.
