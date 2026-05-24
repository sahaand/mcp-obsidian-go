package vault

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzResolve(f *testing.F) {
	seeds := []string{
		"", ".", "./", "..", "../etc/passwd", "/etc/passwd",
		"~/secrets", "a\x00b", "a/b/../../c",
		strings.Repeat("a/", 64),
		"a/./././b", "a//b///c",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	root := f.TempDir()
	a, err := New(Options{Root: root})
	if err != nil {
		f.Fatal(err)
	}
	rootReal := a.RootResolved()
	f.Fuzz(func(t *testing.T, in string) {
		abs, err := a.Resolve(in)
		if err != nil {
			return
		}
		// Post-condition: abs must be a strict descendant of (or equal
		// to) the resolved root.
		rel, rerr := filepath.Rel(rootReal, abs)
		if rerr != nil {
			t.Fatalf("Rel failed for %q -> %q: %v", in, abs, rerr)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("Resolve(%q) returned %q which escapes root", in, abs)
		}
	})
}
