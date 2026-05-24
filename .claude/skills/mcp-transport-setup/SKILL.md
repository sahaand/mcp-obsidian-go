---
name: mcp-transport-setup
description: Boilerplate, structure, and tests for a new MCP transport under internal/transport/<name>/. Use when adding stdio, WebSocket, HTTP/SSE, or any future transport. Defines the Serve signature, graceful shutdown contract, port-bind logging, and the integration test pattern.
when_to_use: Adding a new transport (or significantly refactoring an existing one) under internal/transport/. Not for editing a single handler or for adjusting tool registration; use port-typescript-tool for tools.
---

# mcp-transport-setup

This skill is the recipe for adding a transport: contract, file layout,
shutdown semantics, logging, and tests.

## Public contract

Every transport exports exactly:

```go
// Serve starts the transport on the configured bind address and
// returns when the context is canceled or an unrecoverable error
// occurs. The MCP server passed in is already wired with tools.
//
// Serve is responsible for graceful shutdown: when ctx is canceled,
// it must stop accepting connections, drain in-flight requests up to
// cfg.ShutdownTimeout (default 5s), and close any resources it
// created (lockfile, listener, http.Server).
func Serve(ctx context.Context, srv *mcpserver.Server, cfg Config) error
```

`Config` is package-local and carries only the env-derived knobs
relevant to this transport. The caller in
`cmd/mcp-obsidian/main.go` constructs it from `*config.AppConfig`.

## File layout

```
internal/transport/<name>/
  doc.go          // package comment
  server.go       // Serve, Config
  <feature>.go    // optional: lockfile.go, handshake.go, session.go
  server_test.go  // unit + smoke tests
```

## doc.go template

```go
// Package <name> implements the <name> MCP transport for
// mcp-obsidian-go. It exports Serve(ctx, srv, cfg) and is selected
// by setting OBSIDIAN_TRANSPORT=<name>.
package <name>
```

## Shutdown contract

- Honor `ctx.Done()`. Do not poll.
- On shutdown:
  1. Stop accepting new connections (`listener.Close()` or
     `http.Server.Shutdown`).
  2. Drain in-flight requests up to `cfg.ShutdownTimeout`.
  3. Close any session resources.
  4. Remove transient files (lockfile, named pipes).
- Return the first error encountered, wrapped with `fmt.Errorf("%s
  transport: %w", "<name>", err)`. `context.Canceled` is **not** an
  error — return nil.

## Logging

Use the `*slog.Logger` injected via `srv.Logger()`. On startup,
log exactly one line:

```
log.Info("transport started", "transport", "<name>", "addr", addr)
```

Do not log raw tokens, raw paths, or every request body. The
`mcpserver` package handles per-request logs uniformly.

## Bind safety

- **WebSocket and HTTP/SSE**: bind `127.0.0.1` by default. Allow
  override only via an explicit env var (`OBSIDIAN_HTTP_BIND`,
  `OBSIDIAN_WS_BIND`). `0.0.0.0` is allowed but logged at WARN level
  with the message "transport bound to all interfaces; ensure auth
  is in place".

## Integration test pattern

A transport's `server_test.go` includes:

1. **Smoke test** (unit, fast) — start the transport on an ephemeral
   port using `net.Listen("tcp", "127.0.0.1:0")`, connect a minimal
   in-process MCP client, call `tools/list`, assert the expected tool
   names.
2. **Shutdown test** — call `Serve` in a goroutine, cancel the
   context after 50ms, assert it returns nil and the listener is
   closed.
3. **Bind-failure test** — pre-bind the port, assert `Serve` returns
   a meaningful error.

For WebSocket and HTTP, also:

4. **Origin allowlist** — a request with a disallowed `Origin`
   returns 403.
5. **Auth** — for WebSocket, a missing or wrong token returns 401
   during the upgrade handshake.

Use `httptest.Server` for HTTP, `net.Pipe`-backed `mcp.Transport` for
in-process MCP wiring.

## Wiring into `main.go`

Lead-only step. In `cmd/mcp-obsidian/main.go`:

```go
switch cfg.Transport {
case "stdio":
    err = stdio.Serve(ctx, srv, stdio.Config{...})
case "ws", "websocket":
    err = websocket.Serve(ctx, srv, websocket.Config{...})
case "http", "sse":
    err = httpsse.Serve(ctx, srv, httpsse.Config{...})
default:
    return fmt.Errorf("unknown transport %q", cfg.Transport)
}
```

## Do not

- Spin separate goroutines that outlive `Serve`.
- Call `os.Exit` inside the transport.
- Touch `internal/tools/*` from a transport package.
- Add a global mutable variable; thread state via the server or
  Config.
- Bind a default to `0.0.0.0`.
