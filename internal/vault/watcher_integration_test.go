//go:build integration

package vault

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func runWatcher(t *testing.T, root string, debounce time.Duration) (chan WatchEvent, context.CancelFunc) {
	t.Helper()
	a, err := New(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWatcher(a, WatchConfig{Debounce: debounce}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan WatchEvent, 64)
	var ready sync.WaitGroup
	ready.Add(1)
	go func() {
		ready.Done()
		_ = w.Run(ctx, sink)
	}()
	ready.Wait()
	// Give the recursive add a moment so fsnotify is actually armed.
	time.Sleep(150 * time.Millisecond)
	return sink, cancel
}

func waitFor(t *testing.T, sink <-chan WatchEvent, pred func(WatchEvent) bool, timeout time.Duration) WatchEvent {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-sink:
			if pred(ev) {
				return ev
			}
		case <-deadline:
			t.Fatal("watcher event timeout")
			return WatchEvent{}
		}
	}
}

func TestWatcher_NotifyOnWrite(t *testing.T) {
	root := t.TempDir()
	sink, cancel := runWatcher(t, root, 30*time.Millisecond)
	defer cancel()

	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	ev := waitFor(t, sink, func(ev WatchEvent) bool {
		return ev.Path == "note.md"
	}, 2*time.Second)
	if ev.Source != "fsnotify" {
		t.Errorf("Source=%q", ev.Source)
	}
	if ev.Kind != EventCreate && ev.Kind != EventWrite {
		t.Errorf("Kind=%v want create or write", ev.Kind)
	}
}

func TestWatcher_NotifyOnRemove(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "doomed.md")
	if err := os.WriteFile(target, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	sink, cancel := runWatcher(t, root, 30*time.Millisecond)
	defer cancel()

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	ev := waitFor(t, sink, func(ev WatchEvent) bool {
		return ev.Path == "doomed.md" && ev.Kind == EventRemove
	}, 2*time.Second)
	_ = ev
}

func TestWatcher_NewSubdirectoryGetsWatched(t *testing.T) {
	root := t.TempDir()
	sink, cancel := runWatcher(t, root, 30*time.Millisecond)
	defer cancel()

	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// Give the watcher a moment to add the new dir.
	time.Sleep(150 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(sub, "n.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, sink, func(ev WatchEvent) bool {
		return ev.Path == filepath.ToSlash(filepath.Join("sub", "n.md"))
	}, 2*time.Second)
}

func TestWatcher_IgnoresObsidianDotDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	sink, cancel := runWatcher(t, root, 30*time.Millisecond)
	defer cancel()

	// Writes inside .obsidian (except the sentinel) must not emit.
	if err := os.WriteFile(filepath.Join(root, ".obsidian", "plugins.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Sentinel writes MUST emit.
	if err := os.WriteFile(filepath.Join(root, ".obsidian", "claude-current.txt"), []byte("a.md"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(2 * time.Second)
	sawSentinel := false
	for !sawSentinel {
		select {
		case ev := <-sink:
			if ev.Path == "plugins.json" || ev.Path == ".obsidian/plugins.json" {
				t.Fatalf("got event for ignored path: %+v", ev)
			}
			if ev.Path == filepath.ToSlash(filepath.Join(".obsidian", "claude-current.txt")) {
				sawSentinel = true
			}
		case <-deadline:
			t.Fatal("did not observe sentinel event before timeout")
		}
	}
}

func TestWatcher_SymlinkLoopDoesNotCrash(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(root, loop); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	sink, cancel := runWatcher(t, root, 30*time.Millisecond)
	defer cancel()

	// Writing a normal file must still produce an event; the loop
	// must have been skipped without recursion.
	if err := os.WriteFile(filepath.Join(root, "ok.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, sink, func(ev WatchEvent) bool { return ev.Path == "ok.md" }, 2*time.Second)
}

func TestWatcher_DisabledIsNoOp(t *testing.T) {
	root := t.TempDir()
	a, err := New(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWatcher(a, WatchConfig{Disabled: true}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	sink := make(chan WatchEvent, 1)
	if err := w.Run(ctx, sink); err != nil {
		t.Fatalf("Run err=%v", err)
	}
	select {
	case ev := <-sink:
		t.Fatalf("disabled watcher emitted: %+v", ev)
	default:
	}
}
