# Transports

`mcp-obsidian-go` supports three transports, selected via
`OBSIDIAN_TRANSPORT`.

## stdio (default)

Used by Claude Desktop and any subprocess-spawning MCP client. Reads
from stdin, writes to stdout, logs to stderr.

Claude Desktop config snippet:

```json
{
  "mcpServers": {
    "obsidian": {
      "command": "/abs/path/to/bin/mcp-obsidian",
      "env": {
        "OBSIDIAN_VAULT_PATH": "/Users/me/Vault",
        "OBSIDIAN_TRANSPORT": "stdio"
      }
    }
  }
}
```

## websocket

Used by Claude Code IDE. The server:

1. Binds `127.0.0.1` on a random ephemeral port (or
   `OBSIDIAN_WS_PORT` if set).
2. Generates a 32-byte random `authToken` and writes it into
   `~/.claude/ide/<port>.lock` with `0o600`.
3. Accepts WebSocket upgrades that present the token in the
   `Sec-WebSocket-Protocol` header.
4. Removes the lockfile on graceful shutdown.

The lockfile schema matches the TypeScript plugin byte-for-byte so
existing Claude Code installs auto-attach with no config change. See
[`.claude/skills/lockfile-compat/SKILL.md`](../.claude/skills/lockfile-compat/SKILL.md)
for the exact contract.

Claude Code does not need any explicit config — it polls
`~/.claude/ide/` for lockfiles.

## http (streamable HTTP)

The persistent-network-service transport (spec 2025-03-26 "Streamable
HTTP"), used by generic MCP clients — e.g. `pcloud-librarian` talking
to this server across a tailnet. The legacy HTTP+SSE transport
(`POST /message` + `GET /sse`) is **not** implemented; streamable HTTP
supersedes it. The server:

1. Binds `OBSIDIAN_HTTP_BIND` (default `127.0.0.1:22360`; set
   `0.0.0.0:22360` to serve a private network).
2. Exposes:
   - `POST/GET/DELETE /mcp` — the streamable MCP endpoint (sessions
     via `Mcp-Session-Id`, responses as JSON or SSE per the spec).
   - `GET /healthz` — liveness probe, always unauthenticated.
3. Optionally gates `/mcp` with a static bearer token
   (`OBSIDIAN_HTTP_AUTH_TOKEN`); empty disables auth, on the
   assumption that localhost/tailnet is the perimeter.
4. Enforces cross-origin protection via the SDK handler; trusted
   browser origins come from `OBSIDIAN_HTTP_ALLOWED_ORIGINS` (CSV).
   Non-browser clients (no `Origin` header) always pass.
5. Reaps idle sessions after 30 minutes; clients reconnect
   transparently.

curl smoke test (initialize):

```bash
curl -s -X POST http://127.0.0.1:22360/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"curl","version":"0"}}}'
```

Liveness:

```bash
curl -s http://127.0.0.1:22360/healthz
```

## Transport selection logic

```
if OBSIDIAN_TRANSPORT is set: use it
else if stdin is a pipe: stdio
else: print help and exit 1
```

Future: multi-transport mode (TS source supports this) will be added
post-MVP if there is demand. The current Phase 3 ships single
transport per process.

## Surface filtering per transport

| Tool tag | stdio | ws | http |
|----------|-------|----|------|
| read | yes | yes | yes |
| write | yes (unless `OBSIDIAN_READ_ONLY`) | same | same |
| ide | filtered out | exposed | filtered out |

`ide` tools are stubs (see [tools.md](tools.md)) that are only
meaningful when Claude Code IDE is the client. Exposing them over
HTTP would lie to other MCP clients about server capabilities.

## Shutdown

All transports honor SIGINT and SIGTERM. The shutdown sequence:

1. Stop accepting new connections.
2. Drain in-flight requests up to 5 seconds.
3. Close session resources.
4. Remove the lockfile (WS only).
5. Exit.
