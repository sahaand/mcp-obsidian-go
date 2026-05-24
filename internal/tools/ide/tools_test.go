package ide

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
		Transport:           config.TransportWS,
		EnabledToolsets:     []string{"files", "edit", "ide"},
		IncludeGlobs:        []string{"*.md", "*.canvas"},
		ExcludeGlobs:        []string{".obsidian/**", ".git/**"},
		CurrentFileSentinel: ".obsidian/claude-current.txt",
	}
	s, err := mcpserver.New(mcpserver.Config{Cfg: cfg, Vault: v, IsIDETransport: true})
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
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrations(t *testing.T) {
	s, _ := setupServer(t)
	rs := Registrations(s)
	if len(rs) != 4 {
		t.Fatalf("registrations=%d want 4", len(rs))
	}
	want := map[string]bool{
		"openDiff":         true,
		"close_tab":        true,
		"closeAllDiffTabs": true,
		"getDiagnostics":   true,
	}
	for _, r := range rs {
		if !want[r.Name] {
			t.Errorf("unexpected name %q", r.Name)
		}
		if r.Toolset != "ide" {
			t.Errorf("%s toolset=%q want ide", r.Name, r.Toolset)
		}
		if len(r.Tags) != 1 || r.Tags[0] != mcpserver.TagIDE {
			t.Errorf("%s tags=%v want [TagIDE]", r.Name, r.Tags)
		}
		if r.Register == nil {
			t.Errorf("%s missing Register", r.Name)
		}
	}
}

func TestRegistrations_FilteredOutWhenNotIDETransport(t *testing.T) {
	root := t.TempDir()
	v, err := vault.New(vault.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.AppConfig{
		VaultPath:       root,
		Transport:       config.TransportStdio,
		EnabledToolsets: []string{"ide"},
	}
	s, err := mcpserver.New(mcpserver.Config{Cfg: cfg, Vault: v, IsIDETransport: false})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range Registrations(s) {
		if s.Allowed(r) {
			t.Errorf("registration %s allowed under non-IDE transport", r.Name)
		}
	}
}

func TestOpenDiff_handler(t *testing.T) {
	s, _ := setupServer(t)
	_, out, err := openDiffHandler(s)(context.Background(), nil, OpenDiffInput{
		OldFilePath: "old.md",
		NewFilePath: "new.md",
		TabName:     "diff",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Accepted {
		t.Fatalf("Accepted=false")
	}
	if out.Reason == "" {
		t.Fatalf("Reason empty; want degraded explanation")
	}
}

func TestCloseTab_handler(t *testing.T) {
	s, _ := setupServer(t)
	_, out, err := closeTabHandler(s)(context.Background(), nil, CloseTabInput{TabName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatal("OK=false")
	}
}

func TestCloseAllDiffTabs_handler(t *testing.T) {
	s, _ := setupServer(t)
	_, out, err := closeAllDiffTabsHandler(s)(context.Background(), nil, CloseAllDiffTabsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatal("OK=false")
	}
}

func TestGetDiagnostics_handler(t *testing.T) {
	s, root := setupServer(t)
	writeFile(t, root, "a.md", "")
	writeFile(t, root, "notes/b.md", "")
	writeFile(t, root, ".obsidian/plugins.json", "{}")

	_, out, err := getDiagnosticsHandler(s)(context.Background(), nil, GetDiagnosticsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Files != 2 {
		t.Fatalf("Files=%d want 2", out.Files)
	}
	if out.LastChange == "" {
		t.Fatal("LastChange empty; want RFC3339 timestamp")
	}
	if _, perr := time.Parse(time.RFC3339, out.LastChange); perr != nil {
		t.Fatalf("LastChange not RFC3339: %v", perr)
	}
}

func TestGetDiagnostics_emptyVault(t *testing.T) {
	s, _ := setupServer(t)
	_, out, err := getDiagnosticsHandler(s)(context.Background(), nil, GetDiagnosticsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Files != 0 {
		t.Fatalf("Files=%d want 0", out.Files)
	}
}

func TestDerivePrefixes(t *testing.T) {
	got := derivePrefixes([]string{".obsidian/**", ".git/**", "*.md"})
	want := []string{".obsidian/", ".git/"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %q want %q", i, got[i], want[i])
		}
	}
}
