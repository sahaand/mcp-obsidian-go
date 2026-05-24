# Security

## Reporting

Found a vulnerability? Email the maintainer privately rather than
opening a public issue. Include reproduction steps and the affected
version or commit SHA.

## Threat model

This server brokers an LLM's access to a local filesystem vault. The
main threats we defend against:

| Threat | Mitigation |
|--------|------------|
| Path traversal escapes vault root | Every filesystem op routes through `vault.Adapter.Resolve`, which cleans the input, joins under root, `EvalSymlinks`, re-checks the prefix, and rejects null bytes, absolute components, and traversal. Fuzz seed `vault/safepath_fuzz_test.go`. |
| Symlink-to-system-files | `EvalSymlinks` applied to both target and root; resulting absolute paths compared. Any symlink that resolves outside the vault is rejected. |
| WebSocket attach by other local users | WS listener binds `127.0.0.1` only and requires a 32-byte random `authToken` (rotated per process start) supplied in the `Sec-WebSocket-Protocol` header. The token lives in `~/.claude/ide/<port>.lock` with `0o600`. |
| Cross-site request forgery against HTTP/SSE | `Origin` header allowlist; defaults to no origins, requires explicit `OBSIDIAN_HTTP_ALLOWED_ORIGINS=` (comma-separated). Localhost binding is the default. |
| Token leak via logs | `config.Mask` redacts `authToken`, env vars matching `(TOKEN|SECRET|PASSWORD|KEY)`, and the `Sec-WebSocket-Protocol` header in request logs. |
| Write side-effects in read-only deployments | `OBSIDIAN_READ_ONLY=true` hides every tool tagged `write` at registration time; per-request enforcement as a second layer. |
| Prompt injection executing code | The `obsidian_api` JS-eval tool from the TS source is **not ported** and may not be reintroduced. No tool runs user-supplied code server-side. |
| Watcher inotify exhaustion on large vaults | `OBSIDIAN_WATCH_MAX_DIRS` cap (default 8k) on recursive watch; watcher refuses to start above the cap and logs a warning. `OBSIDIAN_WATCH_DISABLE=true` opts out entirely. |
| Sentinel file `claude-current.txt` escapes vault | The sentinel value is treated as a vault-relative path and passed through `vault.Adapter.Resolve` exactly like any other input. |
| `view` reads outside vault via binary content fixture | Binary content detected by null-byte scan in the first 8KB; binary files refuse to read, returning a typed `BinaryFileError`. |

## Hardening gate (every commit)

- `go vet ./...` clean.
- `golangci-lint run` clean with `gosec`, `errcheck`, `staticcheck`,
  `bodyclose`, `noctx`.
- `govulncheck ./...` clean.
- Tests for the new code, including at least one negative-path test
  (malformed input, traversal attempt, missing file).

Run via `make gate`.

## Fuzz targets (Phase 4)

- `vault.Adapter.Resolve` — path inputs.
- Lockfile reader — golden file plus mutated bytes.
- WS upgrade handler — token mismatch, missing header, wrong scheme.
- `view` slicer — line-range arithmetic.

## Dependencies

- Minimum dependencies, pinned in `go.mod`.
- `govulncheck` runs on every CI build and before releases.
- Transitive dependencies reviewed when adding a direct one.
- No CGO.

## Secrets

- WS `authToken` is generated per process from `crypto/rand`, never
  logged, persisted only in the `0o600` lockfile at
  `~/.claude/ide/<port>.lock`, and removed on graceful shutdown.
- `.env` files supported but never committed; `.env.example` is the
  template (committed).
- Per-vault config like `.obsidian/claude-current.txt` is read but never
  echoed at full path; relative paths only in logs.
