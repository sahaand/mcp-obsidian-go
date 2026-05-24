package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "a.md", "hello")
	r, err := a.Read("a.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(r.Bytes) != "hello" {
		t.Fatalf("bytes=%q", r.Bytes)
	}
	if r.Size != 5 {
		t.Fatalf("size=%d", r.Size)
	}
}

func TestRead_notFound(t *testing.T) {
	a, _ := newTestVault(t)
	if _, err := a.Read("missing.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestRead_isDir(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Read("d"); !errors.Is(err, ErrIsDirectory) {
		t.Fatalf("err=%v", err)
	}
}

func TestView_full(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "n.md", "line1\nline2\nline3\n")
	v, err := a.View("n.md", ViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Content != "line1\nline2\nline3" {
		t.Fatalf("content=%q", v.Content)
	}
	if v.TotalLines != 3 {
		t.Fatalf("total=%d", v.TotalLines)
	}
}

func TestView_range(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "n.md", "a\nb\nc\nd\n")
	v, err := a.View("n.md", ViewOptions{StartLine: 2, EndLine: 3})
	if err != nil {
		t.Fatal(err)
	}
	if v.Content != "b\nc" {
		t.Fatalf("content=%q", v.Content)
	}
}

func TestView_outOfRange(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "n.md", "a\nb\n")
	if _, err := a.View("n.md", ViewOptions{StartLine: 5}); !errors.Is(err, ErrLineOutOfRange) {
		t.Fatalf("err=%v", err)
	}
}

func TestView_binary(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "bin", string([]byte{0x00, 0x01, 0x02}))
	if _, err := a.View("bin", ViewOptions{}); !errors.Is(err, ErrBinary) {
		t.Fatalf("err=%v", err)
	}
}

func TestCreate(t *testing.T) {
	a, _ := newTestVault(t)
	r, err := a.Create("a/b/c.md", []byte("hi"), CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Created {
		t.Fatal("Created false")
	}
	// Re-create without overwrite -> conflict.
	if _, err := a.Create("a/b/c.md", []byte("again"), CreateOptions{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("err=%v", err)
	}
	// With overwrite=true succeeds and Created=false.
	r2, err := a.Create("a/b/c.md", []byte("again"), CreateOptions{Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Created {
		t.Fatal("Created true on overwrite")
	}
	got, err := a.Read("a/b/c.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Bytes) != "again" {
		t.Fatalf("got %q", got.Bytes)
	}
}

func TestCreate_dirTarget(t *testing.T) {
	a, root := newTestVault(t)
	if err := os.MkdirAll(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Create("d", []byte("x"), CreateOptions{Overwrite: true}); !errors.Is(err, ErrIsDirectory) {
		t.Fatalf("err=%v", err)
	}
}

func TestInsert(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "a\nb\nc\n")
	r, err := a.Insert("f.md", InsertOptions{LineNumber: 2, Content: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if r.NewLines != 1 || r.TotalLines != 4 {
		t.Fatalf("counts: new=%d total=%d", r.NewLines, r.TotalLines)
	}
	got, err := a.Read("f.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Bytes) != "a\nX\nb\nc\n" {
		t.Fatalf("got %q", got.Bytes)
	}
}

func TestInsert_prependAndAppend(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "a\nb\n")
	if _, err := a.Insert("f.md", InsertOptions{LineNumber: 0, Content: "Z"}); err != nil {
		t.Fatal(err)
	}
	got, _ := a.Read("f.md")
	if string(got.Bytes) != "Z\na\nb\n" {
		t.Fatalf("prepend: got %q", got.Bytes)
	}
	// Append: file now has 3 lines; line 4 means after the last.
	if _, err := a.Insert("f.md", InsertOptions{LineNumber: 4, Content: "Y"}); err != nil {
		t.Fatal(err)
	}
	got, _ = a.Read("f.md")
	if string(got.Bytes) != "Z\na\nb\nY\n" {
		t.Fatalf("append: got %q", got.Bytes)
	}
}

func TestInsert_outOfRange(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "a\n")
	if _, err := a.Insert("f.md", InsertOptions{LineNumber: 99, Content: "X"}); !errors.Is(err, ErrLineOutOfRange) {
		t.Fatalf("err=%v", err)
	}
}

func TestStrReplace(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "alpha beta gamma\n")
	r, err := a.StrReplace("f.md", StrReplaceOptions{OldStr: "beta", NewStr: "BETA"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Diff, "-alpha beta gamma") || !strings.Contains(r.Diff, "+alpha BETA gamma") {
		t.Fatalf("diff missing hunk: %s", r.Diff)
	}
	got, _ := a.Read("f.md")
	if string(got.Bytes) != "alpha BETA gamma\n" {
		t.Fatalf("got %q", got.Bytes)
	}
}

func TestStrReplace_noMatch(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "alpha\n")
	if _, err := a.StrReplace("f.md", StrReplaceOptions{OldStr: "ZZZ"}); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("err=%v", err)
	}
}

func TestStrReplace_ambiguous(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "a a a\n")
	if _, err := a.StrReplace("f.md", StrReplaceOptions{OldStr: "a"}); !errors.Is(err, ErrAmbiguousMatch) {
		t.Fatalf("err=%v", err)
	}
}

func TestListing(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "a.md", "a")
	writeFile(t, root, "b.canvas", "b")
	writeFile(t, root, "notes/c.md", "c")
	writeFile(t, root, ".obsidian/plugins.json", "{}")
	writeFile(t, root, ".git/HEAD", "ref")

	got, err := a.Listing(ListOptions{
		IncludeGlobs:    []string{"*.md", "*.canvas"},
		ExcludePrefixes: []string{".obsidian/", ".git/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"a.md": true, "b.canvas": true, "notes/c.md": true}
	if len(got) != 3 {
		t.Fatalf("got=%v", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Fatalf("unexpected %q in %v", p, got)
		}
	}
}

func TestCurrentFile(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, ".obsidian/claude-current.txt", "notes/today.md\n")
	writeFile(t, root, "notes/today.md", "ok")
	got, err := a.CurrentFile(".obsidian/claude-current.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != "notes/today.md" {
		t.Fatalf("got=%q", got)
	}
}

func TestCurrentFile_missing(t *testing.T) {
	a, _ := newTestVault(t)
	if _, err := a.CurrentFile(".obsidian/claude-current.txt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestCurrentFile_escape(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, ".obsidian/claude-current.txt", "../etc/passwd\n")
	if _, err := a.CurrentFile(".obsidian/claude-current.txt"); !errors.Is(err, ErrEscape) {
		t.Fatalf("err=%v", err)
	}
}

func TestPerFileMutex_serializesWrites(t *testing.T) {
	a, root := newTestVault(t)
	writeFile(t, root, "f.md", "a\n")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, _ = a.Insert("f.md", InsertOptions{LineNumber: 1, Content: "X"})
		})
	}
	wg.Wait()
	// The file must be readable and well-formed (every line is X or
	// "a"); no torn lines.
	got, err := a.Read("f.md")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimRight(string(got.Bytes), "\n"), "\n") {
		if line != "X" && line != "a" {
			t.Fatalf("torn line %q in %q", line, got.Bytes)
		}
	}
}

func TestResolve_anyEscapeRejected(t *testing.T) {
	a, _ := newTestVault(t)
	// View on traversal returns ErrEscape (path validation happens
	// before file IO).
	if _, err := a.View("../escape", ViewOptions{}); !errors.Is(err, ErrEscape) {
		t.Fatalf("err=%v", err)
	}
}
