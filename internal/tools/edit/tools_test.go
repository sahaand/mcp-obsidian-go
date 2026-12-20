package edit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

func setupServer(t *testing.T) (*mcpserver.Server, string) {
	t.Helper()
	root := t.TempDir()
	v, err := vault.New(vault.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.AppConfig{
		VaultPath:       root,
		EnabledToolsets: []string{"files", "edit"},
	}
	s, err := mcpserver.New(mcpserver.Config{Cfg: cfg, Vault: v})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrations(t *testing.T) {
	s, _ := setupServer(t)
	rs := Registrations(s)
	want := map[string]bool{"str_replace": true, "create": true, "insert": true}
	if len(rs) != 3 {
		t.Fatalf("got %d, want 3", len(rs))
	}
	for _, r := range rs {
		if !want[r.Name] {
			t.Errorf("unexpected name %q", r.Name)
		}
		if r.Toolset != "edit" {
			t.Errorf("%s toolset=%q", r.Name, r.Toolset)
		}
		var sawWrite bool
		for _, tag := range r.Tags {
			if tag == mcpserver.TagWrite {
				sawWrite = true
			}
		}
		if !sawWrite {
			t.Errorf("%s missing TagWrite", r.Name)
		}
	}
}

func TestCreate_handler(t *testing.T) {
	s, _ := setupServer(t)
	_, out, err := createHandler(s)(context.Background(), nil, CreateInput{Path: "a/b/c.md", Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Created || out.Bytes != 2 {
		t.Fatalf("out=%+v", out)
	}
	// re-create without overwrite -> error
	if _, _, err := createHandler(s)(context.Background(), nil, CreateInput{Path: "a/b/c.md", Content: "x"}); err == nil {
		t.Fatal("want conflict")
	}
}

func TestInsert_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "f.md", "a\nb\nc\n")
	_, out, err := insertHandler(s)(context.Background(), nil, InsertInput{Path: "f.md", LineNumber: 2, Content: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if out.NewLines != 1 || out.TotalLines != 4 {
		t.Fatalf("out=%+v", out)
	}
}

func TestStrReplace_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "f.md", "alpha beta gamma\n")
	_, out, err := strReplaceHandler(s)(context.Background(), nil, StrReplaceInput{Path: "f.md", OldStr: "beta", NewStr: "BETA"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Diff, "+alpha BETA gamma") {
		t.Fatalf("diff missing: %s", out.Diff)
	}
}

func TestStrReplace_noMatch(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "f.md", "alpha\n")
	if _, _, err := strReplaceHandler(s)(context.Background(), nil, StrReplaceInput{Path: "f.md", OldStr: "ZZZ"}); err == nil {
		t.Fatal("want error")
	} else if !errors.Is(err, vault.ErrNoMatch) {
		t.Fatalf("err=%v want ErrNoMatch", err)
	}
}

// Negative matrix from the vault-path-safety skill — applies to every
// path-taking handler.
func TestPathSafety_negativeMatrix(t *testing.T) {
	s, _ := setupServer(t)
	cases := []struct{ name, path string }{
		{"traversal_relative", "../etc/passwd"},
		{"traversal_double", "a/../../etc/passwd"},
		{"absolute_path", "/etc/passwd"},
		{"tilde_expansion", "~/secrets"},
		{"null_byte", "a\x00b"},
	}
	for _, tc := range cases {
		t.Run("create_"+tc.name, func(t *testing.T) {
			if _, _, err := createHandler(s)(context.Background(), nil, CreateInput{Path: tc.path, Content: "x"}); err == nil {
				t.Fatal("want error")
			}
		})
		t.Run("insert_"+tc.name, func(t *testing.T) {
			if _, _, err := insertHandler(s)(context.Background(), nil, InsertInput{Path: tc.path, LineNumber: 1, Content: "x"}); err == nil {
				t.Fatal("want error")
			}
		})
		t.Run("strreplace_"+tc.name, func(t *testing.T) {
			if _, _, err := strReplaceHandler(s)(context.Background(), nil, StrReplaceInput{Path: tc.path, OldStr: "x", NewStr: "y"}); err == nil {
				t.Fatal("want error")
			}
		})
	}
}
