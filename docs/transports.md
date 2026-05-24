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

## http (HTTP + SSE)

Used by generic MCP clients and browser-based developers. The server:

1. Binds `OBSIDIAN_HTTP_BIND` (default `127.0.0.1:22360`).
2. Exposes:
   - `POST /message` — JSON-RPC 2.0 MCP request/response.
   - `GET  /sse` — Server-Sent Events stream for server-initiated
     notifications.
   - `GET  /healthz` — liveness probe.
3. Enforces an Origin allowlist via
   `OBSIDIAN_HTTP_ALLOWED_ORIGINS` (CSV). Default is empty, which
   means browsers cannot connect; non-browser clients work.

curl smoke test:

```bash
curl -s -X POST http://127.0.0.1:22360/message \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | jq '.result.tools[].name'
```

SSE stream:

```bash
curl -N http://127.0.0.1:22360/sse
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
