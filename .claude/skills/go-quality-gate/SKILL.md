---
name: go-quality-gate
description: The fail-closed quality gate for mcp-obsidian-go. Runs gofmt, vet, lint, test-race, govulncheck in sequence and fails on the first error. Called by other skills and by the implementation agent before reporting done; not invoked directly by the user.
when_to_use: After any code change in this repo, before marking a feature complete. Required before every commit. Other skills (port-typescript-tool, mcp-transport-setup) call this at the end of their workflow.
---

# go-quality-gate

The single sequence every implementation agent runs before reporting
done. Mirrors `make gate` and CI.

## Sequence

```bash
# 1. Format check.
gofmt -l . | tee /tmp/gofmt.out
test ! -s /tmp/gofmt.out || { echo "gofmt: files need formatting"; cat /tmp/gofmt.out; exit 1; }

# 2. Build.
go build ./...

# 3. Vet.
go vet ./...

# 4. Tests with race.
go test ./... -race -count=1 -coverprofile=coverage.out

# 5. Lint.
golangci-lint run

# 6. Vulnerability scan.
govulncheck ./...
```

Single line: `make gate`.

## What "fail-closed" means

If any step exits non-zero, stop. Do not silence with `//nolint`,
`//go:build ignore`, or `t.Skip`. Fix the root cause.

Exceptions (rare, must be justified):

- `//nolint:gosec // <rule>: <reason>` for a single line, only when
  the rule is a known false positive. Must include the rule name and
  a sentence of reasoning.
- `t.Skip` only with a TODO referencing an open issue and an env-gate
  (`if os.Getenv("OBSIDIAN_RUN_FLAKY") == "" { t.Skip(...) }`).

## What it does NOT do

- It does not run integration tests (`-tags=integration`). Those are
  invoked separately: `go test -tags=integration ./...`.
- It does not run `gosec` directly — `golangci-lint` runs `gosec`
  as a sub-linter (`.golangci.yml` enables it).
- It does not commit. The driving agent owns git history.

## Common failures and root causes

| Symptom | Likely cause | Fix |
|---|---|---|
| `gofmt -l` lists a file | new code not run through `gofmt` | `gofmt -w <file>` |
| `go vet`: composite literal uses unkeyed fields | struct literal without field names | add field names |
| `staticcheck SA9003`: empty branch | dead `if err != nil {}` | remove the branch or handle the error |
| `errcheck`: unchecked return value | `_ =` or actual handling | log the error or return it |
| `gosec G304`: file inclusion via variable | path not gated by `vault.Resolve` | route the path through `vault.Resolve` |
| `gosec G306`: poor file permissions | `0o644` on a secret-bearing file | use `0o600` |
| `go test -race` data race | shared map/slice without sync | `sync.Mutex` or scoped to goroutine |
| `govulncheck`: known CVE | direct or transitive dep | bump version in `go.mod` |

## Pre-flight checklist

- [ ] Working tree has only the intended changes (`git status`).
- [ ] No untracked files I forgot to add.
- [ ] No `reference/` writes.
- [ ] Ran `make gate` (or the 6-step sequence) and it exited 0.
