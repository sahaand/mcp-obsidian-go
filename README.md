# mcp-obsidian-go

A Go implementation of a Model Context Protocol (MCP) server for an
Obsidian-style markdown vault. Standalone port of
[sahaand/obsidian-claude-code-mcp](https://github.com/sahaand/obsidian-claude-code-mcp)
(TypeScript Obsidian plugin), built with the official
[MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).

Unlike the source plugin, this server does **not** run inside Obsidian.
It treats the vault as a plain directory on disk and exposes the same
MCP tools to Claude Code, Claude Desktop, and any compatible MCP client.

## Status

Under active development. See [TODO.md](TODO.md) for the live phase
tracker and [docs/phases/](docs/phases/) for per-phase designs.

| Phase | Scope | State |
|-------|-------|-------|
| 0 | Scaffold, docs, CI, agent team | in progress |
| 1 | Vault core + stdio transport, 6 file/edit tools | queued |
| 2 | IDE stub tools + change notifications | queued |
| 3 | WebSocket + HTTP/SSE transports | queued |
| 4 | Hardening, fuzzing, parity, release | queued |

## Goals

- Drop-in compatibility with Claude Code IDE auto-discovery
  (`~/.claude/ide/<port>.lock`).
- Single static binary, no runtime deps, no Obsidian app required.
- Path-safe by construction: every filesystem op routes through a
  resolver that rejects path traversal, symlink escapes, and null bytes.
- Three transports — stdio, WebSocket, HTTP/SSE — selected via env var.

## Non-goals

- Running inside Obsidian as a plugin. Use the upstream TS plugin for
  that.
- The `obsidian_api` arbitrary-JS-eval tool. Out of scope for security
  reasons; see [docs/porting-notes.md](docs/porting-notes.md).
- An embedded terminal UI. The TS plugin's xterm view is post-MVP at
  best; the PTY package is a build-tag-gated stub.

## Transports

| Transport | Default | Phase |
|-----------|---------|-------|
| `stdio` | yes | 1 |
| `websocket` | `127.0.0.1` random port + token + lockfile | 3 |
| `http` | `127.0.0.1:22360` with `/sse` and `/message` | 3 |

Select via `OBSIDIAN_TRANSPORT={stdio,ws,http}`.

## Install

Requires Go 1.26.12 or newer (earlier releases have known `net/http`
vulnerabilities). An older Go downloads it automatically.

```bash
go install github.com/sahaand/mcp-obsidian-go/cmd/mcp-obsidian@latest
```

Or build from source:

```bash
git clone <this-repo>
cd mcp-obsidian-go
make build       # produces bin/mcp-obsidian
```

### Container image

`make image` builds `mcp-obsidian:<git describe>` and `mcp-obsidian:latest`
for the host architecture (override with `IMAGE=` and `VERSION=`). The
`Dockerfile` is multi-stage: `golang:1.26` compiles a static binary
(`CGO_ENABLED=0`), and `gcr.io/distroless/static-debian12:nonroot` runs it
as a non-root user, with no shell and no package manager.

The image presets only `OBSIDIAN_VAULT_PATH=/vault`. Mount the vault there
and set the transport, bind and token yourself:

```bash
docker run --rm -p 127.0.0.1:22360:22360 \
  --user "$(id -u):$(id -g)" \
  -v "$HOME/Vault:/vault" \
  -e OBSIDIAN_TRANSPORT=http \
  -e OBSIDIAN_HTTP_BIND=0.0.0.0:22360 \
  -e OBSIDIAN_HTTP_AUTH_TOKEN="$(openssl rand -hex 32)" \
  mcp-obsidian:latest
```

`0.0.0.0` is the container's own interface; the published port decides who
can reach it. An empty `OBSIDIAN_HTTP_AUTH_TOKEN` leaves `/mcp`
unauthenticated, so set one whenever the port leaves the host. `--user`
makes the files the server creates yours rather than the image user's
(65532). The image has no shell or curl for a healthcheck to run; probe
`GET /healthz` from outside.

## Configuration

All configuration is via environment variables. See
[docs/env-vars.md](docs/env-vars.md) for the full inventory. Minimal
example:

```bash
export OBSIDIAN_VAULT_PATH=/Users/me/Vault
export OBSIDIAN_TRANSPORT=stdio
./bin/mcp-obsidian
```

Claude Desktop config:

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

## Tools

See [docs/tools.md](docs/tools.md). 10 tools total:

- **Files** — `get_current_file`, `get_workspace_files`, `view`
- **Edit** — `str_replace`, `create`, `insert`
- **IDE stubs** (WebSocket only) — `openDiff`, `close_tab`,
  `closeAllDiffTabs`, `getDiagnostics`

The `obsidian_api` tool from the TS source is intentionally not ported.

## Security

See [SECURITY.md](SECURITY.md) for the threat model, reporting policy,
and the hardening gate every feature must pass before merge
(`go vet`, `golangci-lint`, `gosec`, `govulncheck`, tests, docs).

## AI-assisted development

A Claude Code agent team and skill set live under [.claude/](.claude/):

- Agents: `analyze`, `implementation`, `review`, `test`, `security` —
  see [.claude/agents/](.claude/agents/).
- Skills: `port-typescript-tool`, `vault-path-safety`,
  `mcp-transport-setup`, `lockfile-compat`, `fsnotify-watcher`,
  `go-quality-gate` — see [.claude/skills/](.claude/skills/).
- Slash command: `/port-tool <ts-path>` — wraps `port-typescript-tool`.

Team conventions in [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md).

## License

Apache-2.0 — see [LICENSE](LICENSE).
