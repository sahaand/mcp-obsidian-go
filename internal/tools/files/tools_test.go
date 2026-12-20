package files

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
		VaultPath:           root,
		Transport:           config.TransportStdio,
		EnabledToolsets:     []string{"files", "edit"},
		IncludeGlobs:        []string{"*.md", "*.canvas"},
		ExcludeGlobs:        []string{".obsidian/**", ".git/**"},
		CurrentFileSentinel: ".obsidian/claude-current.txt",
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
	want := map[string]bool{"get_current_file": true, "get_workspace_files": true, "view": true}
	if len(rs) != 3 {
		t.Fatalf("registrations=%d want 3", len(rs))
	}
	for _, r := range rs {
		if !want[r.Name] {
			t.Errorf("unexpected name %q", r.Name)
		}
		if r.Toolset != "files" {
			t.Errorf("%s toolset=%q", r.Name, r.Toolset)
		}
	}
}

func TestGetCurrentFile_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, ".obsidian/claude-current.txt", "notes/today.md\n")
	writeFile(t, root, "notes/today.md", "ok")

	h := getCurrentFileHandler(s)
	_, out, err := h(context.Background(), nil, GetCurrentFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Path != "notes/today.md" {
		t.Fatalf("path=%q", out.Path)
	}
}

func TestGetCurrentFile_missingSentinel(t *testing.T) {
	s, _ := setupServer(t)
	_, _, err := getCurrentFileHandler(s)(context.Background(), nil, GetCurrentFileInput{})
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("err=%v want ErrNotFound", err)
	}
}

func TestGetWorkspaceFiles_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "a.md", "")
	writeFile(t, root, "b.canvas", "")
	writeFile(t, root, "notes/c.md", "")
	writeFile(t, root, ".obsidian/plugins.json", "{}")

	_, out, err := getWorkspaceFilesHandler(s)(context.Background(), nil, GetWorkspaceFilesInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 3 || len(out.Files) != 3 {
		t.Fatalf("got total=%d files=%v", out.Total, out.Files)
	}
}

func TestGetWorkspaceFiles_regex(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "a.md", "")
	writeFile(t, root, "notes/b.md", "")

	_, out, err := getWorkspaceFilesHandler(s)(context.Background(), nil, GetWorkspaceFilesInput{Regex: "^notes/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Files) != 1 || out.Files[0] != "notes/b.md" {
		t.Fatalf("files=%v", out.Files)
	}
}

func TestGetWorkspaceFiles_invalidRegex(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "a.md", "")
	if _, _, err := getWorkspaceFilesHandler(s)(context.Background(), nil, GetWorkspaceFilesInput{Regex: "("}); err == nil {
		t.Fatal("want error for bad regex")
	}
}

func TestGetWorkspaceFiles_limit(t *testing.T) {
	s, root := setupServer(t)
	for i := range 5 {
		writeFile(t, root, "n"+string(rune('a'+i))+".md", "")
	}
	_, out, err := getWorkspaceFilesHandler(s)(context.Background(), nil, GetWorkspaceFilesInput{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Files) != 2 {
		t.Fatalf("files=%v", out.Files)
	}
	if out.Total != 5 {
		t.Fatalf("total=%d", out.Total)
	}
}

func TestView_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "n.md", "alpha\nbeta\ngamma\n")
	_, out, err := viewHandler(s)(context.Background(), nil, ViewInput{Path: "n.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, "alpha") || out.TotalLines != 3 {
		t.Fatalf("out=%+v", out)
	}
}

// Negative matrix from the vault-path-safety skill.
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
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := viewHandler(s)(context.Background(), nil, ViewInput{Path: tc.path}); err == nil {
				t.Fatalf("view(%q) succeeded; want error", tc.path)
			}
		})
	}
}
