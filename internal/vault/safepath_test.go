package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestVault(t *testing.T) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	return a, dir
}

func TestResolve_negativeMatrix(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "note.md"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		in      string
		wantErr error
	}{
		{"empty", "", ErrInvalidPath},
		{"null_byte", "a\x00b", ErrInvalidPath},
		{"traversal_relative", "../etc/passwd", ErrEscape},
		{"traversal_double", "a/../../etc/passwd", ErrEscape},
		{"absolute_path", "/etc/passwd", ErrEscape},
		{"tilde_expansion", "~/secrets", ErrEscape},
		{"tilde_no_slash", "~root", ErrEscape},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, struct {
			name    string
			in      string
			wantErr error
		}{"windows_drive", `C:\windows`, ErrEscape})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := a.Resolve(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Resolve(%q) err=%v want %v", tc.in, err, tc.wantErr)
			}
		})
	}
}

func TestResolve_dotAndRoot(t *testing.T) {
	a, _ := newTestVault(t)
	rr := a.RootResolved()
	cases := []struct {
		name, in string
	}{
		{"dot", "."},
		{"dot_slash", "./"},
		{"dot_subdir", "./sub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			abs, err := a.Resolve(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(abs, rr) {
				t.Fatalf("abs=%q not under resolved root %q", abs, rr)
			}
		})
	}
}

func TestResolve_acceptsNonexistentTail(t *testing.T) {
	a, _ := newTestVault(t)
	abs, err := a.Resolve("not-yet/here.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(abs, filepath.Join("not-yet", "here.md")) {
		t.Fatalf("abs=%q", abs)
	}
}

func TestResolve_symlinkInsideOK(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require admin on windows")
	}
	a, root := newTestVault(t)
	if err := os.MkdirAll(filepath.Join(root, "target-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "target-dir"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	abs, err := a.Resolve("link")
	if err != nil {
		t.Fatalf("Resolve(link) err=%v", err)
	}
	if !strings.HasPrefix(abs, a.RootResolved()) {
		t.Fatalf("abs=%q not under %q", abs, a.RootResolved())
	}
}

func TestResolve_symlinkEscapeRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require admin on windows")
	}
	a, root := newTestVault(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Resolve("escape/secret"); !errors.Is(err, ErrEscape) {
		t.Fatalf("err=%v want ErrEscape", err)
	}
}

func TestResolve_idempotent(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.WriteFile(filepath.Join(root, "x.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	a1, err := a.Resolve("x.md")
	if err != nil {
		t.Fatal(err)
	}
	// Resolve again via the vault-relative form derived from a1.
	rel, err := filepath.Rel(a.RootResolved(), a1)
	if err != nil {
		t.Fatal(err)
	}
	a2, err := a.Resolve(rel)
	if err != nil {
		t.Fatal(err)
	}
	if a1 != a2 {
		t.Fatalf("non-idempotent: %q vs %q", a1, a2)
	}
}

func TestResolveRel(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.WriteFile(filepath.Join(root, "x.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rel, err := a.ResolveRel("x.md")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(rel) != "x.md" {
		t.Fatalf("rel=%q want x.md", rel)
	}
}

func TestResolveRel_propagatesError(t *testing.T) {
	a, _ := newTestVault(t)
	if _, _, err := a.ResolveRel("../escape"); !errors.Is(err, ErrEscape) {
		t.Fatalf("err=%v want ErrEscape", err)
	}
}

func TestResolve_throughExistingPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require admin on windows")
	}
	a, root := newTestVault(t)
	// Create a real file so the "exists" branch of evalSymlinksTolerant runs.
	if err := os.WriteFile(filepath.Join(root, "real.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Resolve("real.md"); err != nil {
		t.Fatal(err)
	}
}

func TestResolve_parentIsFile(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.WriteFile(filepath.Join(root, "blocker"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Asking for blocker/child.md must fail: parent isn't a directory.
	if _, err := a.Resolve("blocker/child.md"); !errors.Is(err, ErrEscape) {
		t.Fatalf("err=%v want ErrEscape", err)
	}
}

func TestResolve_brokenSymlinkInVault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require admin on windows")
	}
	a, root := newTestVault(t)
	// Create a symlink whose target does not exist, and resolve a
	// path that lands on the broken symlink.
	if err := os.Symlink(filepath.Join(root, "missing-target"), filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Resolve("broken"); err == nil {
		t.Fatal("want error resolving broken symlink")
	}
}

func TestResolve_deepNonexistent(t *testing.T) {
	a, _ := newTestVault(t)
	abs, err := a.Resolve("a/b/c/d/e.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(filepath.ToSlash(abs), "/a/b/c/d/e.md") {
		t.Fatalf("abs=%q", abs)
	}
}
