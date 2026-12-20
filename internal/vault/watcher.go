package vault

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// EventKind is the normalized kind reported by the watcher. The string
// values match notify.Event.Kind so transports can publish them as-is.
type EventKind string

// Normalized event kinds.
const (
	EventCreate EventKind = "create"
	EventWrite  EventKind = "write"
	EventRemove EventKind = "remove"
	EventRename EventKind = "rename"
	EventChmod  EventKind = "chmod"
)

// WatchEvent is a single normalized vault change.
type WatchEvent struct {
	Kind   EventKind
	Path   string // vault-relative
	Source string // "fsnotify"
}

// WatchConfig configures NewWatcher. Zero values mean "use the default":
// MaxDirs falls back to 8000, Debounce to 200ms.
type WatchConfig struct {
	Disabled bool
	MaxDirs  int
	Debounce time.Duration
}

const (
	defaultWatchMaxDirs  = 8000
	defaultWatchDebounce = 200 * time.Millisecond
)

// Watcher observes the vault directory tree and emits WatchEvent
// values for create / write / remove / rename. Use NewWatcher to
// construct and Run to drive.
type Watcher struct {
	adapter *Adapter
	cfg     WatchConfig
	log     *slog.Logger
}

// NewWatcher constructs a Watcher rooted on adapter's vault. The
// returned watcher is inert until Run is called. log may be nil; a
// discarding logger is used in that case.
func NewWatcher(adapter *Adapter, cfg WatchConfig, log *slog.Logger) (*Watcher, error) {
	if adapter == nil {
		return nil, errors.New("vault: NewWatcher requires a non-nil Adapter")
	}
	if cfg.MaxDirs <= 0 {
		cfg.MaxDirs = defaultWatchMaxDirs
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = defaultWatchDebounce
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Watcher{adapter: adapter, cfg: cfg, log: log}, nil
}

// Disabled reports whether the watcher will no-op on Run.
func (w *Watcher) Disabled() bool { return w.cfg.Disabled }

// Run starts the watcher and blocks until ctx is cancelled or the
// underlying fsnotify watcher closes. Normalized events are sent on
// sink; if sink is nil, events are dropped after debouncing (useful
// for soak tests). Returns nil on clean shutdown.
func (w *Watcher) Run(ctx context.Context, sink chan<- WatchEvent) error {
	if w.cfg.Disabled {
		w.log.Info("vault watcher disabled by config")
		return nil
	}

	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer func() { _ = fw.Close() }()

	root := w.adapter.RootResolved()
	count, err := w.addRecursive(fw, root)
	if err != nil {
		return err
	}
	w.log.Info("vault watcher started", "watched_dirs", count, "debounce_ms", w.cfg.Debounce.Milliseconds())

	deb := newDebouncer(w.cfg.Debounce, func(p string, k EventKind) {
		if sink == nil {
			return
		}
		select {
		case sink <- WatchEvent{Kind: k, Path: p, Source: "fsnotify"}:
		case <-ctx.Done():
		}
	})
	defer deb.stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-fw.Events:
			if !ok {
				return nil
			}
			w.handleEvent(fw, ev, deb)
		case ferr, ok := <-fw.Errors:
			if !ok {
				return nil
			}
			w.log.Warn("vault watcher error", "err", ferr)
		}
	}
}

func (w *Watcher) handleEvent(fw *fsnotify.Watcher, ev fsnotify.Event, deb *debouncer) {
	if w.shouldIgnore(ev.Name) {
		return
	}
	// Expand into newly created directories so they are watched too.
	if ev.Op&fsnotify.Create != 0 {
		if fi, err := os.Lstat(ev.Name); err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			_, _ = w.addRecursive(fw, ev.Name)
		}
	}
	rel, err := w.relativize(ev.Name)
	if err != nil {
		return
	}
	kind := mapOp(ev.Op)
	if kind == "" {
		return
	}
	deb.fire(rel, kind)
}

// addRecursive walks root and adds every directory to fw, stopping at
// MaxDirs. Symlinks are not followed. Returns the dir count actually
// watched. The error return is for I/O failures on the root itself;
// per-entry permission errors are swallowed.
func (w *Watcher) addRecursive(fw *fsnotify.Watcher, root string) (int, error) {
	var count int
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// Permission or transient I/O on this entry: log and skip,
			// then let WalkDir keep going (returning nil here on a
			// directory makes it skip the subtree implicitly).
			w.log.Debug("vault watcher: walk error", "err", err, "at", w.relativizeOrEmpty(p))
			return filepath.SkipDir
		}
		if !d.IsDir() {
			return nil
		}
		// Refuse to follow symlinked directories.
		if info, ierr := d.Info(); ierr == nil && info.Mode()&os.ModeSymlink != 0 {
			return filepath.SkipDir
		}
		if w.shouldIgnoreDir(p) {
			return filepath.SkipDir
		}
		if count >= w.cfg.MaxDirs {
			w.log.Warn("vault watcher: dir cap reached; remaining dirs unwatched",
				"cap", w.cfg.MaxDirs,
				"at", w.relativizeOrEmpty(p),
			)
			return filepath.SkipDir
		}
		if aerr := fw.Add(p); aerr != nil {
			// Common case: ulimit exhaustion on Linux.
			w.log.Warn("vault watcher: add dir failed",
				"err", aerr,
				"at", w.relativizeOrEmpty(p),
			)
			return nil
		}
		count++
		return nil
	})
	if walkErr != nil {
		return count, walkErr
	}
	return count, nil
}

// shouldIgnore decides whether an absolute event path should be
// ignored. Used for files and directories alike.
func (w *Watcher) shouldIgnore(abs string) bool {
	name := filepath.Base(abs)
	if name == "" {
		return true
	}
	if strings.HasSuffix(name, "~") {
		return true
	}
	rel, err := w.relativize(abs)
	if err != nil {
		return true
	}
	// .obsidian/* is ignored except the claude-current.txt sentinel,
	// which the get_current_file tool relies on.
	if rel == ".obsidian" || strings.HasPrefix(rel, ".obsidian"+string(filepath.Separator)) {
		return rel != filepath.Join(".obsidian", "claude-current.txt")
	}
	// All other dotfiles at any depth.
	if strings.HasPrefix(name, ".") {
		return true
	}
	return false
}

// shouldIgnoreDir is the directory-only fast path used during the
// recursive add. It skips all dot-prefixed directories EXCEPT the top
// of .obsidian itself, which has to be watched (without recursion) so
// the claude-current.txt sentinel emits change events. Subdirectories
// of .obsidian are not watched — the rest of the plugin's noisy state
// is filtered out at the source.
func (w *Watcher) shouldIgnoreDir(abs string) bool {
	rel, err := w.relativize(abs)
	if err != nil {
		return true
	}
	if rel == "." {
		return false
	}
	// Watch .obsidian itself but not anything inside it.
	if rel == ".obsidian" {
		return false
	}
	if strings.HasPrefix(rel, ".obsidian"+string(filepath.Separator)) {
		return true
	}
	return strings.HasPrefix(filepath.Base(abs), ".")
}

// relativize converts an absolute event path to a vault-relative
// forward-slash path, or returns an error if the path is outside the
// vault root.
func (w *Watcher) relativize(abs string) (string, error) {
	root := w.adapter.RootResolved()
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("outside vault")
	}
	return filepath.ToSlash(rel), nil
}

// relativizeOrEmpty is the log-friendly variant.
func (w *Watcher) relativizeOrEmpty(abs string) string {
	rel, err := w.relativize(abs)
	if err != nil {
		return ""
	}
	return rel
}

// mapOp picks the dominant kind for a (possibly composite) fsnotify Op.
// Order matters: Remove and Rename trump Write/Create because the file
// may already be gone by the time we read.
func mapOp(op fsnotify.Op) EventKind {
	switch {
	case op&fsnotify.Remove != 0:
		return EventRemove
	case op&fsnotify.Rename != 0:
		return EventRename
	case op&fsnotify.Create != 0:
		return EventCreate
	case op&fsnotify.Write != 0:
		return EventWrite
	case op&fsnotify.Chmod != 0:
		return EventChmod
	}
	return ""
}

// --- debouncer ------------------------------------------------------

// debouncer coalesces rapid same-path events into a single emit
// scheduled `window` after the last fire for that key.
type debouncer struct {
	window time.Duration
	emit   func(path string, kind EventKind)

	mu     sync.Mutex
	timers map[string]*time.Timer
	last   map[string]EventKind
	closed bool
}

func newDebouncer(window time.Duration, emit func(string, EventKind)) *debouncer {
	return &debouncer{
		window: window,
		emit:   emit,
		timers: map[string]*time.Timer{},
		last:   map[string]EventKind{},
	}
}

func (d *debouncer) fire(key string, kind EventKind) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.last[key] = kind
	if t, ok := d.timers[key]; ok {
		t.Stop()
	}
	d.timers[key] = time.AfterFunc(d.window, func() {
		d.mu.Lock()
		if d.closed {
			d.mu.Unlock()
			return
		}
		k := d.last[key]
		delete(d.timers, key)
		delete(d.last, key)
		d.mu.Unlock()
		d.emit(key, k)
	})
}

// stop cancels all pending timers and prevents future fires.
func (d *debouncer) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	for _, t := range d.timers {
		t.Stop()
	}
	d.timers = nil
	d.last = nil
}
