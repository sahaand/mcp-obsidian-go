package vault

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func newTestWatcher(t *testing.T) *Watcher {
	t.Helper()
	root := t.TempDir()
	a, err := New(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWatcher(a, WatchConfig{Debounce: 25 * time.Millisecond}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestNewWatcher_NilAdapter(t *testing.T) {
	if _, err := NewWatcher(nil, WatchConfig{}, nil); err == nil {
		t.Fatal("want error")
	}
}

func TestNewWatcher_DefaultsApplied(t *testing.T) {
	root := t.TempDir()
	a, _ := New(Options{Root: root})
	w, err := NewWatcher(a, WatchConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.cfg.MaxDirs != defaultWatchMaxDirs {
		t.Errorf("MaxDirs=%d want %d", w.cfg.MaxDirs, defaultWatchMaxDirs)
	}
	if w.cfg.Debounce != defaultWatchDebounce {
		t.Errorf("Debounce=%v want %v", w.cfg.Debounce, defaultWatchDebounce)
	}
}

func TestWatcher_Disabled(t *testing.T) {
	root := t.TempDir()
	a, _ := New(Options{Root: root})
	w, _ := NewWatcher(a, WatchConfig{Disabled: true}, nil)
	if !w.Disabled() {
		t.Fatal("Disabled() want true")
	}
}

func TestShouldIgnore_Patterns(t *testing.T) {
	w := newTestWatcher(t)
	root := w.adapter.RootResolved()
	cases := []struct {
		rel    string
		ignore bool
	}{
		{"note.md", false},
		{"notes/sub/file.md", false},
		{".obsidian/plugins.json", true},
		{".obsidian/claude-current.txt", false}, // sentinel must NOT be ignored
		{".hidden", true},
		{"swap~", true},
		{"notes/inner~", true},
	}
	for _, tc := range cases {
		got := w.shouldIgnore(filepath.Join(root, tc.rel))
		if got != tc.ignore {
			t.Errorf("shouldIgnore(%q)=%v want %v", tc.rel, got, tc.ignore)
		}
	}
}

func TestShouldIgnoreDir(t *testing.T) {
	w := newTestWatcher(t)
	root := w.adapter.RootResolved()
	cases := []struct {
		rel    string
		ignore bool
	}{
		{".", false},
		{"notes", false},
		{".obsidian", false}, // top-level watched for sentinel
		{".obsidian/themes", true},
		{".git", true},
		{".cache", true},
	}
	for _, tc := range cases {
		got := w.shouldIgnoreDir(filepath.Join(root, tc.rel))
		if got != tc.ignore {
			t.Errorf("shouldIgnoreDir(%q)=%v want %v", tc.rel, got, tc.ignore)
		}
	}
}

func TestRelativize_OutsideVault(t *testing.T) {
	w := newTestWatcher(t)
	if _, err := w.relativize("/tmp/somewhere/else/file.md"); err == nil {
		t.Fatal("want error for path outside vault")
	}
}

func TestRelativize_ForwardSlashes(t *testing.T) {
	w := newTestWatcher(t)
	abs := filepath.Join(w.adapter.RootResolved(), "a", "b", "c.md")
	rel, err := w.relativize(abs)
	if err != nil {
		t.Fatal(err)
	}
	if rel != "a/b/c.md" {
		t.Fatalf("rel=%q want a/b/c.md", rel)
	}
}

func TestMapOp(t *testing.T) {
	cases := []struct {
		op   fsnotify.Op
		want EventKind
	}{
		{fsnotify.Create, EventCreate},
		{fsnotify.Write, EventWrite},
		{fsnotify.Remove, EventRemove},
		{fsnotify.Rename, EventRename},
		{fsnotify.Chmod, EventChmod},
		{fsnotify.Create | fsnotify.Write, EventCreate}, // create trumps write
		{fsnotify.Remove | fsnotify.Write, EventRemove}, // remove trumps write
		{0, ""},
	}
	for _, tc := range cases {
		if got := mapOp(tc.op); got != tc.want {
			t.Errorf("mapOp(%v)=%v want %v", tc.op, got, tc.want)
		}
	}
}

func TestDebouncer_CoalescesRapidEvents(t *testing.T) {
	var (
		mu      sync.Mutex
		fired   []string
		fireKey []EventKind
	)
	emit := func(p string, k EventKind) {
		mu.Lock()
		defer mu.Unlock()
		fired = append(fired, p)
		fireKey = append(fireKey, k)
	}
	d := newDebouncer(20*time.Millisecond, emit)
	defer d.stop()

	for range 10 {
		d.fire("a.md", EventWrite)
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if len(fired) != 1 {
		t.Fatalf("emitted %d times: %v", len(fired), fired)
	}
	if fired[0] != "a.md" || fireKey[0] != EventWrite {
		t.Fatalf("got %v / %v", fired, fireKey)
	}
}

func TestDebouncer_LastKindWins(t *testing.T) {
	var (
		mu  sync.Mutex
		got EventKind
	)
	d := newDebouncer(20*time.Millisecond, func(_ string, k EventKind) {
		mu.Lock()
		got = k
		mu.Unlock()
	})
	defer d.stop()

	d.fire("a.md", EventWrite)
	d.fire("a.md", EventRemove)
	time.Sleep(60 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if got != EventRemove {
		t.Fatalf("got %v want EventRemove", got)
	}
}

func TestDebouncer_StopCancelsPending(t *testing.T) {
	var fired bool
	d := newDebouncer(30*time.Millisecond, func(_ string, _ EventKind) { fired = true })
	d.fire("a.md", EventWrite)
	d.stop()
	time.Sleep(60 * time.Millisecond)
	if fired {
		t.Fatal("debouncer fired after stop")
	}
	// fire-after-stop is a no-op.
	d.fire("b.md", EventWrite)
}

func TestAddRecursive_Ignored(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "notes"))
	mustMkdir(t, filepath.Join(root, ".obsidian", "plugins"))
	mustMkdir(t, filepath.Join(root, ".git", "objects"))
	a, _ := New(Options{Root: root})
	w, _ := NewWatcher(a, WatchConfig{Debounce: 10 * time.Millisecond}, nil)

	fw, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fw.Close() }()

	count, err := w.addRecursive(fw, w.adapter.RootResolved(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// expected: root + notes + .obsidian (no plugins, no .git) = 3
	if count != 3 {
		t.Fatalf("watched dirs=%d want 3 (root + notes + .obsidian top-level); .obsidian/plugins and .git must be skipped", count)
	}
}

func TestAddRecursive_RespectsMaxDirs(t *testing.T) {
	root := t.TempDir()
	for i := range 5 {
		mustMkdir(t, filepath.Join(root, "d"+string(rune('a'+i))))
	}
	a, _ := New(Options{Root: root})
	w, _ := NewWatcher(a, WatchConfig{MaxDirs: 3, Debounce: 10 * time.Millisecond}, nil)
	fw, _ := fsnotify.NewWatcher()
	defer func() { _ = fw.Close() }()
	count, err := w.addRecursive(fw, w.adapter.RootResolved(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count=%d want 3 (cap)", count)
	}
}

func TestAddRecursive_SkipsSymlinkedDir(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	mustMkdir(t, filepath.Join(target, "inside"))
	if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	a, _ := New(Options{Root: root})
	w, _ := NewWatcher(a, WatchConfig{Debounce: 10 * time.Millisecond}, nil)
	fw, _ := fsnotify.NewWatcher()
	defer func() { _ = fw.Close() }()
	count, err := w.addRecursive(fw, w.adapter.RootResolved(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// Only the root itself should be watched; the symlink must not be
	// followed into target.
	if count != 1 {
		t.Fatalf("count=%d want 1 (root only)", count)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}
