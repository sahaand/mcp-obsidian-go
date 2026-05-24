---
name: lockfile-compat
description: Write ~/.claude/ide/<port>.lock with byte-exact compatibility with the TypeScript plugin so Claude Code IDE discovery works unchanged. Use when implementing or modifying internal/transport/websocket/lockfile.go. Includes atomic write, 0o600 permissions, shutdown removal, and a golden-file test seeded from the TS source.
when_to_use: Implementing or modifying the WebSocket transport's lockfile writer. Also use when investigating an IDE-discovery regression ("Claude Code no longer attaches").
---

# lockfile-compat

Claude Code IDE discovers MCP servers by polling `~/.claude/ide/`
for lockfiles. The schema is defined by the TypeScript plugin. This
skill ensures the Go port writes the same bytes so existing IDE
installs keep working with zero config changes.

## The schema (TS reference)

Read `reference/obsidian-claude-code-mcp/src/ide/ide-handler.ts`
and the `LockFile` shape. The current shape is:

```json
{
  "pid": 12345,
  "workspaceFolders": ["/abs/path/to/vault"],
  "ideName": "Obsidian",
  "transport": "ws",
  "runningInWindows": false,
  "authToken": "base64url-32-bytes"
}
```

Notes:

- `pid` — `os.Getpid()`.
- `workspaceFolders` — single-element array, absolute path to the
  vault root (after `filepath.Abs` + `filepath.EvalSymlinks`).
- `ideName` — exact string `"Obsidian"` (Claude Code uses this for
  display).
- `transport` — `"ws"` for WebSocket; HTTP/SSE writes no lockfile.
- `runningInWindows` — `runtime.GOOS == "windows"`.
- `authToken` — 32 bytes from `crypto/rand`, base64url-encoded
  without padding.

Key order in JSON output should match the TS source. Use a Go struct
with the fields in the order above; `encoding/json` preserves
declaration order.

## File location

```
filepath.Join(os.UserHomeDir() or "$HOME", ".claude", "ide", fmt.Sprintf("%d.lock", port))
```

`port` is the actual ephemeral port chosen by the WebSocket listener
(`l.Addr().(*net.TCPAddr).Port`). The directory must be created with
`os.MkdirAll(dir, 0o755)`.

## Atomic write

```go
func Write(path string, payload []byte) error {
    dir := filepath.Dir(path)
    tmp, err := os.CreateTemp(dir, ".lock-*")
    if err != nil { return err }
    defer os.Remove(tmp.Name())

    if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return err }
    if _, err := tmp.Write(payload); err != nil { tmp.Close(); return err }
    if err := tmp.Sync(); err != nil { tmp.Close(); return err }
    if err := tmp.Close(); err != nil { return err }

    return os.Rename(tmp.Name(), path)
}
```

Always `0o600`. Never world-readable.

## Shutdown removal

In `internal/transport/websocket/server.go`:

```go
defer func() {
    if err := os.Remove(lockPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
        log.Warn("failed to remove lockfile", "path", lockPath, "err", err)
    }
}()
```

A SIGINT-killed process may leak its lockfile. Document that the next
startup overwrites the lock for the same port (it will not, since
ports are ephemeral), and that stale lockfiles older than the
configured TTL are ignored by Claude Code. The Go server should
attempt cleanup but not depend on it.

## Token generation

```go
func newAuthToken() (string, error) {
    var b [32]byte
    if _, err := rand.Read(b[:]); err != nil { return "", err }
    return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
```

Use `crypto/rand`, not `math/rand`. 32 raw bytes → 43 base64url
characters.

## Golden-file test

`internal/transport/websocket/lockfile_test.go`:

```go
func TestLockfileGoldenSchema(t *testing.T) {
    var lf LockFile
    raw := os.ReadFile("testdata/lockfile_golden.json")
    if err := json.Unmarshal(raw, &lf); err != nil { t.Fatal(err) }
    // Round-trip
    out, _ := json.Marshal(lf)
    if !bytes.Equal(out, raw) {
        t.Fatalf("schema drift; check TS plugin")
    }
}
```

Seed `testdata/lockfile_golden.json` from the TS source. When the TS
plugin changes the schema, this test fails and we know.

The test verifies *shape*, not the random `authToken` value. For the
authToken test, generate a token and assert: length 43, charset
`[A-Za-z0-9_-]`.

## Field order matters

`encoding/json` emits fields in struct-declaration order. The struct
must be:

```go
type LockFile struct {
    PID              int      `json:"pid"`
    WorkspaceFolders []string `json:"workspaceFolders"`
    IDEName          string   `json:"ideName"`
    Transport        string   `json:"transport"`
    RunningInWindows bool     `json:"runningInWindows"`
    AuthToken        string   `json:"authToken"`
}
```

Any reorder breaks byte-equality with the TS golden file. The test
above catches that.

## Don't

- Write to a path other than `~/.claude/ide/<port>.lock`.
- Use `0o644`, `0o660`, or anything wider than `0o600`.
- Skip `os.Rename` — partial writes confuse Claude Code's polling.
- Embed the token in any log line.
- Reuse a token across runs.
