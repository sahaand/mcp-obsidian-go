package vault

import "errors"

// Options configure an Adapter.
type Options struct {
	Root string
}

// Adapter is the path-safe filesystem façade. Phase 0 stub; the full
// implementation lands in Phase 1b together with safepath_test.go and
// safepath_fuzz_test.go.
type Adapter struct {
	root string
}

// New returns an Adapter rooted at opts.Root. Phase 0 stub: it does
// no validation; Phase 1 will require an existing directory and
// resolve symlinks once at construction time.
func New(opts Options) (*Adapter, error) {
	if opts.Root == "" {
		return nil, ErrInvalidPath
	}
	return &Adapter{root: opts.Root}, nil
}

// Root returns the configured vault root.
func (a *Adapter) Root() string { return a.root }

// Typed errors. Callers compare with errors.Is.
var (
	ErrInvalidPath = errors.New("vault: invalid path")
	ErrEscape      = errors.New("vault: path escapes vault root")
	ErrNotFound    = errors.New("vault: not found")
	ErrConflict    = errors.New("vault: would clobber existing file")
)
