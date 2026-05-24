# Phase 3 — WebSocket and HTTP/SSE transports

## Goal

Ship the two remote transports. After this phase, Claude Code IDE
auto-attaches via the lockfile, and HTTP/SSE clients can talk to the
server at `127.0.0.1:22360`.

## Lanes

### 3a — `internal/transport/websocket`

- Bind `127.0.0.1` (or `OBSIDIAN_WS_BIND`).
- Random per-process `authToken` from `crypto/rand`.
- Atomic lockfile write at `~/.claude/ide/<port>.lock` with `0o600`,
  matching the TS schema byte-for-byte (see
  [`.claude/skills/lockfile-compat/SKILL.md`](../../.claude/skills/lockfile-compat/SKILL.md)).
- Upgrade handshake validates `Sec-WebSocket-Protocol` token.
- Forward `notify.Event` values as MCP notifications.
- Cleanup lockfile on shutdown.

Owner: `implementation` agent.

### 3b — `internal/transport/httpsse`

- Bind `OBSIDIAN_HTTP_BIND` (default `127.0.0.1:22360`).
- `POST /message` for JSON-RPC.
- `GET /sse` for server-sent events; keep-alive comments every 15s.
- `GET /healthz`.
- Origin allowlist from `OBSIDIAN_HTTP_ALLOWED_ORIGINS`.
- `http.MaxBytesReader` cap from `OBSIDIAN_HTTP_MAX_BODY_BYTES`.

Owner: `implementation` agent.

### 3c — `cmd/mcp-obsidian/main.go`

- Switch on `OBSIDIAN_TRANSPORT`.

## Exit criteria

- `scripts/lockfile-probe.sh` verifies the lockfile contract.
- `curl` round-trip works for HTTP and SSE.
- Bind to a pre-bound port returns a clean error, not a panic.
- `security` audit returns CLEAR (lockfile permissions, token leak,
  origin enforcement).

## Risks

- TS plugin runs both transports simultaneously. We do not in MVP.
  Document as a deferred item in `TODO.md` and `README.md`.

## Open questions

- Do we accept lockfiles older than N minutes as stale on startup?
  Claude Code's discovery already handles staleness; we just rewrite
  on our own port. Defer.
