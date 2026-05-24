// Package vault is the path-safe filesystem façade. Every filesystem
// access for the MCP server flows through Adapter so the load-bearing
// Resolve invariant cannot be bypassed.
package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Options configure an Adapter.
type Options struct {
	// Root is the vault directory. It must exist and be a directory.
	Root string
}

// Adapter is the path-safe filesystem façade.
type Adapter struct {
	root     string
	rootReal string

	mu    sync.Mutex
	locks map[string]*sync.Mutex // per-resolved-path serialization for mutating ops
}

// New returns an Adapter rooted at opts.Root. The root must already
// exist and be a directory; the resolved (symlink-evaluated) root is
// cached for the life of the adapter so later operations cannot be
// fooled by a swapped vault.
func New(opts Options) (*Adapter, error) {
	if opts.Root == "" {
		return nil, ErrInvalidPath
	}
	abs, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("vault: abs: %w", err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("vault: stat root: %w", err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("vault: root %q is not a directory", abs)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("vault: eval root symlinks: %w", err)
	}
	return &Adapter{root: abs, rootReal: real, locks: map[string]*sync.Mutex{}}, nil
}

// Root returns the configured vault root (unresolved). Use Root() when
// reporting paths back to a human; use Resolve() internally before any
// filesystem operation.
func (a *Adapter) Root() string { return a.root }

// RootResolved returns the symlink-resolved vault root.
func (a *Adapter) RootResolved() string { return a.rootReal }

// lockFor returns the mutex guarding a resolved absolute path. Used by
// mutating operations (write/insert/str_replace/create) so two
// concurrent edits to the same file do not interleave.
func (a *Adapter) lockFor(abs string) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	if m, ok := a.locks[abs]; ok {
		return m
	}
	m := &sync.Mutex{}
	a.locks[abs] = m
	return m
}

// Typed errors. Callers compare with errors.Is.
var (
	// ErrInvalidPath signals syntactic problems with the input
	// (empty, null bytes, malformed). Distinct from ErrEscape, which
	// is reserved for paths that resolve outside the vault.
	ErrInvalidPath = errors.New("vault: invalid path")
	// ErrEscape signals the input would, after resolution, point
	// outside the vault root. Returned for absolute paths, ~ home
	// expansion, .. traversal, and out-of-root symlinks.
	ErrEscape = errors.New("vault: path escapes vault root")
	// ErrNotFound is returned by operations that require an existing
	// path (Read, View, StrReplace, Insert).
	ErrNotFound = errors.New("vault: not found")
	// ErrConflict is returned by Create when the target exists and
	// overwrite=false.
	ErrConflict = errors.New("vault: would clobber existing file")
	// ErrIsDirectory is returned when a file operation targets a
	// directory.
	ErrIsDirectory = errors.New("vault: path is a directory")
	// ErrBinary is returned when a tool refuses to operate on a file
	// that looks binary.
	ErrBinary = errors.New("vault: file appears to be binary")
	// ErrTooLarge is returned by View when the file exceeds the
	// configured size cap.
	ErrTooLarge = errors.New("vault: file too large")
	// ErrNoMatch is returned by StrReplace when the search string
	// does not match any substring of the file.
	ErrNoMatch = errors.New("vault: no match for old_str")
	// ErrAmbiguousMatch is returned by StrReplace when the search
	// string matches more than once.
	ErrAmbiguousMatch = errors.New("vault: old_str matches more than once")
	// ErrLineOutOfRange is returned by View and Insert for line
	// arithmetic that falls outside the file.
	ErrLineOutOfRange = errors.New("vault: line out of range")
)
