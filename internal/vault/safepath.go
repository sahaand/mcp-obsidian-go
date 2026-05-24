package vault

import (
	"os"
	"path/filepath"
	"strings"
)

// Resolve takes a vault-relative path and returns a cleaned absolute
// path guaranteed to live under the symlink-resolved vault root.
//
// It rejects:
//   - empty input or null bytes;
//   - absolute paths or ~/ home references;
//   - any input that, after Clean + Join + EvalSymlinks, is not a
//     strict-prefix descendant of the resolved vault root.
//
// Non-existent targets are accepted so write tools can use Resolve;
// the parent directory's nearest existing ancestor is symlink-resolved
// and rechecked, and the unresolved tail (already Clean'd) is appended.
func (a *Adapter) Resolve(rel string) (string, error) {
	// 1. Reject empty input and null bytes.
	if rel == "" {
		return "", ErrInvalidPath
	}
	if strings.ContainsRune(rel, 0) {
		return "", ErrInvalidPath
	}

	// 2. Reject absolutes and tilde expansions.
	if filepath.IsAbs(rel) {
		return "", ErrEscape
	}
	if strings.HasPrefix(rel, "~") {
		return "", ErrEscape
	}

	// 3. Clean and join under the resolved root.
	cleaned := filepath.Clean(filepath.Join(a.rootReal, rel))

	// 4. Resolve symlinks tolerantly so writes to not-yet-existent
	//    files are accepted.
	resolved, err := evalSymlinksTolerant(cleaned)
	if err != nil {
		return "", err
	}

	// 5. Strict-prefix check via filepath.Rel.
	rel2, err := filepath.Rel(a.rootReal, resolved)
	if err != nil {
		return "", ErrEscape
	}
	if rel2 == ".." || strings.HasPrefix(rel2, ".."+string(filepath.Separator)) {
		return "", ErrEscape
	}
	return resolved, nil
}

// ResolveRel is a convenience: Resolve plus the relative form for log
// lines (so we never log full vault paths to stdout). Returns the same
// errors as Resolve.
func (a *Adapter) ResolveRel(rel string) (abs, relOut string, err error) {
	abs, err = a.Resolve(rel)
	if err != nil {
		return "", "", err
	}
	r, err := filepath.Rel(a.rootReal, abs)
	if err != nil {
		return "", "", ErrEscape
	}
	return abs, r, nil
}

// evalSymlinksTolerant walks parents until it finds an existing
// directory, evaluates symlinks there, then appends the (already
// Clean'd) tail. This lets Resolve work for paths whose final element
// does not yet exist.
//
// The returned absolute path is symlink-resolved on every existing
// ancestor; the not-yet-existing tail cannot, by construction, contain
// `..` because the caller already Clean'd the joined path.
func evalSymlinksTolerant(abs string) (string, error) {
	if _, err := os.Lstat(abs); err == nil {
		// path exists: full resolve.
		resolved, lerr := filepath.EvalSymlinks(abs)
		if lerr != nil {
			return "", ErrEscape
		}
		return resolved, nil
	}

	parent := filepath.Dir(abs)
	tail := []string{filepath.Base(abs)}

	for {
		if parent == "" {
			return "", ErrEscape
		}
		st, err := os.Lstat(parent)
		if err == nil {
			if !st.IsDir() {
				// An ancestor is a regular file; the descendant cannot
				// exist as written.
				return "", ErrEscape
			}
			realParent, lerr := filepath.EvalSymlinks(parent)
			if lerr != nil {
				return "", ErrEscape
			}
			// Reattach tail in original order.
			for i := len(tail) - 1; i >= 0; i-- {
				realParent = filepath.Join(realParent, tail[i])
			}
			return filepath.Clean(realParent), nil
		}
		// Move up one level.
		next := filepath.Dir(parent)
		if next == parent {
			return "", ErrEscape
		}
		tail = append(tail, filepath.Base(parent))
		parent = next
	}
}
