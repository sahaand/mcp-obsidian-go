---
name: fsnotify-watcher
description: Build a recursive, debounced fsnotify watcher under internal/vault/watcher.go that broadcasts normalized change events through internal/notify. Use when implementing the watcher subsystem in Phase 2. Covers recursive setup, debounce window, ulimit guard, OBSIDIAN_WATCH_DISABLE/MAX_DIRS env vars, ignore patterns, and integration test pattern.
when_to_use: Implementing or modifying internal/vault/watcher.go or internal/notify. Also use when diagnosing missed-change bugs or inotify-exhaustion errors.
---

# fsnotify-watcher

The watcher observes vault changes and broadcasts normalized events to
subscribers (chiefly the WebSocket transport, which forwards them as
MCP notifications).

## Constraints

- **Library**: `github.com/fsnotify/fsnotify` — pure Go, cross-platform.
- **Symlinks**: do not follow during recursive enumeration. A symlink
  inside the vault pointing outside is silently skipped.
- **Ulimit**: macOS and Linux default inotify watches per user are
  limited (~8k). Cap recursive watch via `OBSIDIAN_WATCH_MAX_DIRS`
  (default 8000). Refuse to start above the cap and log a WARN.
- **Opt-out**: `OBSIDIAN_WATCH_DISABLE=true` skips watcher startup
  entirely. Watcher subscribers must handle the watcher-less case
  (no events; tools that don't depend on watch still work).
- **Ignore patterns**: skip everything under `.obsidian/` (except the
  `claude-current.txt` sentinel, which IS watched), all dotfiles, and
  `~`-suffixed swap files.

## Public API

```go
// In internal/vault/watcher.go
type WatchEvent struct {
    Kind   EventKind // Create, Write, Remove, Rename
    Path   string    // vault-relative
    Source string    // "fsnotify"
}

type Watcher struct { ... }

func NewWatcher(v *Adapter, cfg WatchConfig, log *slog.Logger) (*Watcher, error)
func (w *Watcher) Run(ctx context.Context, sink chan<- WatchEvent) error
func (w *Watcher) Stop() error
```

`WatchConfig`:

```go
type WatchConfig struct {
    Disabled  bool
    MaxDirs   int           // default 8000
    Debounce  time.Duration // default 200ms
}
```

## Implementation outline

```go
func (w *Watcher) Run(ctx context.Context, sink chan<- WatchEvent) error {
    if w.cfg.Disabled { return nil }

    fw, err := fsnotify.NewWatcher()
    if err != nil { return err }
    defer fw.Close()

    if err := w.addRecursive(fw, w.adapter.Root()); err != nil { return err }

    debounced := newDebouncer(w.cfg.Debounce)

    for {
        select {
        case <-ctx.Done():
            return nil
        case ev, ok := <-fw.Events:
            if !ok { return nil }
            if w.shouldIgnore(ev.Name) { continue }
            // For new directories, expand recursively.
            if ev.Op&fsnotify.Create != 0 {
                if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
                    _ = w.addRecursive(fw, ev.Name)  // best-effort
                }
            }
            rel, err := w.relativize(ev.Name)
            if err != nil { continue }
            debounced.fire(rel, ev.Op, func(p string, op fsnotify.Op) {
                select {
                case sink <- WatchEvent{Kind: mapOp(op), Path: p, Source: "fsnotify"}:
                case <-ctx.Done():
                }
            })
        case err := <-fw.Errors:
            w.log.Warn("watcher error", "err", err)
        }
    }
}
```

## `addRecursive`

```go
func (w *Watcher) addRecursive(fw *fsnotify.Watcher, root string) error {
    count := 0
    return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
        if err != nil { return nil } // permission errors: skip silently
        if !d.IsDir() { return nil }
        if w.shouldIgnoreDir(p) { return filepath.SkipDir }
        if info, _ := d.Info(); info != nil && info.Mode()&os.ModeSymlink != 0 {
            return filepath.SkipDir
        }
        if count >= w.cfg.MaxDirs {
            w.log.Warn("watch dir cap reached; remaining dirs unwatched",
                "cap", w.cfg.MaxDirs)
            return filepath.SkipDir
        }
        count++
        return fw.Add(p)
    })
}
```

## Ignore rules

```go
func (w *Watcher) shouldIgnore(absPath string) bool {
    name := filepath.Base(absPath)
    if strings.HasSuffix(name, "~") { return true }      // swap files
    rel, err := w.relativize(absPath)
    if err != nil { return true }
    // .obsidian/ except claude-current.txt
    if strings.HasPrefix(rel, ".obsidian/") {
        return rel != ".obsidian/claude-current.txt"
    }
    if strings.HasPrefix(name, ".") { return true }
    return false
}
```

## Debouncer

Coalesce rapid same-path events into a single notification 200ms after
the last event for that path.

```go
type debouncer struct {
    window time.Duration
    timers map[string]*time.Timer
    mu     sync.Mutex
}

func (d *debouncer) fire(key string, op fsnotify.Op, send func(string, fsnotify.Op)) {
    d.mu.Lock()
    defer d.mu.Unlock()
    if t, ok := d.timers[key]; ok { t.Stop() }
    d.timers[key] = time.AfterFunc(d.window, func() {
        d.mu.Lock(); delete(d.timers, key); d.mu.Unlock()
        send(key, op)
    })
}
```

## Integration test

`internal/vault/watcher_integration_test.go` (tag `integration`):

```go
//go:build integration

func TestWatcher_NotifyOnWrite(t *testing.T) {
    root := t.TempDir()
    a, _ := New(Options{Root: root})
    w, _ := NewWatcher(a, WatchConfig{Debounce: 50 * time.Millisecond}, slog.Default())

    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    sink := make(chan WatchEvent, 8)
    go w.Run(ctx, sink)
    time.Sleep(100 * time.Millisecond)  // let recursive add finish

    if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("hi"), 0o644); err != nil {
        t.Fatal(err)
    }

    select {
    case ev := <-sink:
        if ev.Path != "note.md" { t.Fatalf("path=%q", ev.Path) }
    case <-ctx.Done():
        t.Fatal("no event before timeout")
    }
}
```

## Don't

- Follow symlinks during enumeration.
- Watch `.obsidian/` recursively (huge, churny, irrelevant).
- Skip the debouncer — editors save in bursts; subscribers will spam.
- Block on `sink <- ev` without a `select { case <-ctx.Done() }`
  fallback.
- Crash on ulimit exhaustion — log and continue with whatever was
  watched so far.
