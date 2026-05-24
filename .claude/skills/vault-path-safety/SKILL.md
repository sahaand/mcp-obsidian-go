---
name: vault-path-safety
description: The single recipe for safely handling any vault-relative path in mcp-obsidian-go. Use any time new code wants to read, write, or stat a path supplied by an MCP client. Mandatory for every tool handler, watcher, and lockfile site. Provides the 5-step Resolve algorithm, the required negative tests, and a fuzz seed.
when_to_use: Writing or reviewing any code that touches the filesystem with a path derived (even indirectly) from an MCP tool input, an env var, or any other external source. If you are about to call os.Open/os.ReadFile/os.WriteFile/os.Stat/filepath.Join on a path that is not a constant in this repo, run this skill first.
---

# vault-path-safety

Every filesystem operation in `mcp-obsidian-go` must route through
`vault.Adapter.Resolve`. This file is the canonical recipe.

## Why

The vault is a local directory. An MCP client controls the relative
path. Without strict resolution the client could:

- Read `~/.ssh/id_rsa` via `..` traversal.
- Write a malicious payload outside the vault via an absolute path.
- Smuggle a null byte to confuse the kernel.
- Escape via a symlink the client itself created.

The cost of getting this wrong once is the same as never having tried.
Treat `Resolve` as a non-negotiable invariant.

## The Resolve contract

```go
// Resolve takes a vault-relative path and returns a cleaned absolute
// path guaranteed to be a descendant of the vault root.
//
// It rejects:
//   - null bytes anywhere in the input
//   - absolute paths (e.g., "/etc/passwd", "C:\\Windows")
//   - any input that, after Clean + Join + EvalSymlinks, is not a
//     strict-prefix descendant of the resolved vault root
//
// It returns a typed error:
//   - ErrInvalidPath for syntactic problems
//   - ErrEscape      for traversal or symlink escape
//   - ErrNotFound    if the user wanted Lstat semantics and the
//                    path does not exist (Resolve itself accepts
//                    non-existent paths so write tools can use it;
//                    use Stat helpers in vault for existence checks)
func (a *Adapter) Resolve(rel string) (abs string, err error) { ... }
```

## The 5-step algorithm

```go
func (a *Adapter) Resolve(rel string) (string, error) {
    // 1. Reject null bytes and empty input.
    if rel == "" { return "", ErrInvalidPath }
    if strings.ContainsRune(rel, 0) { return "", ErrInvalidPath }

    // 2. Reject absolute components. We force vault-relative input.
    if filepath.IsAbs(rel) { return "", ErrEscape }
    if strings.HasPrefix(rel, "~") { return "", ErrEscape }

    // 3. Clean + Join.
    cleaned := filepath.Clean(filepath.Join(a.root, rel))

    // 4. EvalSymlinks on root (cached on the Adapter) and on the
    //    target's nearest existing ancestor. Walk up until a real
    //    file appears; if no ancestor exists, the parent dir must
    //    still resolve under root.
    rootReal, err := a.resolvedRoot()
    if err != nil { return "", err }

    targetReal, err := evalSymlinksTolerant(cleaned)
    if err != nil { return "", err }

    // 5. Strict-prefix check. Use filepath.Rel and reject "..".
    rel2, err := filepath.Rel(rootReal, targetReal)
    if err != nil || rel2 == ".." || strings.HasPrefix(rel2, ".."+string(filepath.Separator)) {
        return "", ErrEscape
    }
    return targetReal, nil
}
```

`evalSymlinksTolerant` walks parents until it finds an existing
directory (so write tools can write to a not-yet-existing file), then
resolves symlinks on the parent and joins the unresolved tail. The
unresolved tail must not itself contain `..` (it cannot, post-Clean).

## Required tests

Every package that calls `Resolve` must add at minimum these cases to
its handler tests (in addition to `vault/safepath_test.go` which owns
the full matrix):

```go
{name: "traversal_relative", in: ...{Path: "../etc/passwd"}, wantErr: vault.ErrEscape},
{name: "traversal_double",   in: ...{Path: "a/../../etc/passwd"}, wantErr: vault.ErrEscape},
{name: "absolute_path",      in: ...{Path: "/etc/passwd"}, wantErr: vault.ErrEscape},
{name: "tilde_expansion",    in: ...{Path: "~/secrets"}, wantErr: vault.ErrEscape},
{name: "null_byte",          in: ...{Path: "a\x00b"}, wantErr: vault.ErrInvalidPath},
```

`vault/safepath_test.go` adds, beyond the above:

- empty input.
- `.` and `./` resolving to root (allowed).
- a symlink inside the vault pointing outside (must fail).
- a symlink inside the vault pointing inside (must succeed).
- idempotency: `Resolve(Resolve(x))` equals `Resolve(x)`.

## Fuzz seed

Create `internal/vault/safepath_fuzz_test.go`:

```go
//go:build go1.18

package vault

import "testing"

func FuzzResolve(f *testing.F) {
    seeds := []string{
        "", ".", "./", "..", "../etc/passwd", "/etc/passwd",
        "~/secrets", "a\x00b", "a/b/../../c", strings.Repeat("a/", 1000),
    }
    for _, s := range seeds { f.Add(s) }

    root := f.TempDir()
    a, _ := New(Options{Root: root})

    f.Fuzz(func(t *testing.T, in string) {
        abs, err := a.Resolve(in)
        if err == nil {
            // post-condition: abs is under root
            if rel, rerr := filepath.Rel(root, abs); rerr != nil ||
                rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
                t.Fatalf("Resolve(%q) returned %q which escapes root", in, abs)
            }
        }
    })
}
```

## Anti-patterns to grep for

After any commit that touches `internal/tools/*`, `internal/vault/*`,
or `internal/transport/*`, the `review` agent runs:

```bash
git grep -nE 'os\.(Open|ReadFile|WriteFile|Stat|Lstat|Create|MkdirAll|Remove|RemoveAll|Rename|Symlink|Chmod)\(' internal/
```

Every hit must operate on a path that came from `Resolve`. If the path
is a constant (e.g., the lockfile location, the sentinel file path),
document why it is safe in a `//nosec G304: <reason>` comment.

## Don't

- Call `filepath.Join(root, in.Path)` and use the result directly.
- Trust an `os.Stat` "not exist" return as evidence the path is safe.
- Skip `EvalSymlinks` because "we don't make symlinks". Users do.
- Use `os.Open` on a path returned by something other than `Resolve`.
- Use `filepath.Clean` alone as the safety check — it does not block
  absolutes or null bytes.
