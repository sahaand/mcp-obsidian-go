# Environment variables

All configuration is via environment variables. A `.env` file at the
working directory is loaded if present; process env overrides `.env`.

## Required

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_VAULT_PATH` | path | — | Absolute or relative path to the vault root. The directory must exist; symlinks are resolved once at startup. |

## Transport selection

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_TRANSPORT` | enum | `stdio` | One of `stdio`, `ws`, `http`. |

## Stdio

No knobs. Reads from `stdin`, writes to `stdout`. Logs to `stderr`.

## WebSocket

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_WS_BIND` | host | `127.0.0.1` | Bind interface. Setting to `0.0.0.0` logs a WARN; the auth token still applies. |
| `OBSIDIAN_WS_PORT` | int | `0` (ephemeral) | Forces a specific port. `0` lets the OS choose; the choice is written into the lockfile. |
| `OBSIDIAN_WS_DISCOVERY_DIR` | path | `~/.claude/ide` | Directory in which to write `<port>.lock`. |

The WebSocket transport writes `<discovery-dir>/<port>.lock` with
`0o600` permissions on startup and removes it on graceful shutdown.

## HTTP (streamable)

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_HTTP_BIND` | host:port | `127.0.0.1:22360` | Listen address. Override the port via `:N`. |
| `OBSIDIAN_HTTP_PORT` | int | `22360` | Convenience; equivalent to setting the port of `OBSIDIAN_HTTP_BIND`. |
| `OBSIDIAN_HTTP_ALLOWED_ORIGINS` | csv | empty | Browser `Origin` allowlist. Empty means "no browsers" — programmatic clients work either way. |
| `OBSIDIAN_HTTP_MAX_BODY_BYTES` | int | `1048576` (1 MiB) | Request body size cap. |
| `OBSIDIAN_HTTP_AUTH_TOKEN` | string | empty | Static bearer token gating `/mcp`. Empty disables auth (perimeter = localhost/tailnet). `/healthz` is never gated. |

## Tool filtering

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_READ_ONLY` | bool | `false` | Hides every tool tagged `TagWrite` at registration time. |
| `OBSIDIAN_ENABLED_TOOLSETS` | csv | `files,edit,ide` | Toolset allowlist. Unknown names are ignored with a WARN. |
| `OBSIDIAN_INCLUDE_GLOBS` | csv | `*.md,*.canvas,*.txt` | File globs the `get_workspace_files` tool reports. |
| `OBSIDIAN_EXCLUDE_GLOBS` | csv | `.obsidian/**,.git/**` | Globs to exclude from listing and watcher enumeration. |

## Watcher

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_WATCH_DISABLE` | bool | `false` | If true, the watcher does not start; no MCP change notifications are emitted. |
| `OBSIDIAN_WATCH_MAX_DIRS` | int | `8000` | Hard cap on recursive watch. Above the cap, the watcher logs WARN and continues without watching the overflow. |
| `OBSIDIAN_WATCH_DEBOUNCE_MS` | int | `200` | Debounce window in milliseconds. |

## Logging

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_LOG_LEVEL` | enum | `info` | One of `debug`, `info`, `warn`, `error`. |
| `OBSIDIAN_LOG_FORMAT` | enum | `text` | `text` or `json`. JSON for production aggregation. |

## Sentinel

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `OBSIDIAN_CURRENT_FILE_SENTINEL` | path | `.obsidian/claude-current.txt` | Vault-relative path to the file containing the "current file" vault-relative path. The `get_current_file` tool reads from here. See [docs/porting-notes.md](porting-notes.md). |

## Reserved (post-MVP)

| Variable | Status |
|----------|--------|
| `OBSIDIAN_PTY_ENABLE` | reserved; not yet wired. |
| `OBSIDIAN_NOTIFY_FAN_OUT` | reserved; planned for multi-client. |
