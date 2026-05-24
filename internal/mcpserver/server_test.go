package mcpserver

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

func newTestServer(t *testing.T, cfg *config.AppConfig) *Server {
	t.Helper()
	root := t.TempDir()
	v, err := vault.New(vault.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		cfg = &config.AppConfig{
			VaultPath:       root,
			Transport:       config.TransportStdio,
			EnabledToolsets: []string{"files", "edit", "ide"},
		}
	}
	s, err := New(Config{Cfg: cfg, Vault: v})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNew_requiresConfig(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("want error for nil config")
	}
}

func TestNew_requiresVault(t *testing.T) {
	if _, err := New(Config{Cfg: &config.AppConfig{}}); err == nil {
		t.Fatal("want error for nil vault")
	}
}

func TestAllowed_readOnlyHidesWrite(t *testing.T) {
	s := newTestServer(t, &config.AppConfig{
		EnabledToolsets: []string{"files", "edit", "ide"},
		ReadOnly:        true,
	})
	if s.Allowed(ToolRegistration{Name: "create", Toolset: "edit", Tags: []ToolTag{TagWrite}}) {
		t.Fatal("write tool allowed in read-only mode")
	}
	if !s.Allowed(ToolRegistration{Name: "view", Toolset: "files", Tags: []ToolTag{TagRead}}) {
		t.Fatal("read tool blocked in read-only mode")
	}
}

func TestAllowed_toolsetFilter(t *testing.T) {
	s := newTestServer(t, &config.AppConfig{
		EnabledToolsets: []string{"files"},
	})
	if !s.Allowed(ToolRegistration{Name: "view", Toolset: "files"}) {
		t.Fatal("files-toolset tool blocked")
	}
	if s.Allowed(ToolRegistration{Name: "create", Toolset: "edit"}) {
		t.Fatal("edit-toolset tool allowed when not in OBSIDIAN_ENABLED_TOOLSETS")
	}
}

func TestAllowed_ideOnlyOnIDETransport(t *testing.T) {
	cfg := &config.AppConfig{EnabledToolsets: []string{"files", "edit", "ide"}}
	root := t.TempDir()
	v, _ := vault.New(vault.Options{Root: root})

	notIDE, _ := New(Config{Cfg: cfg, Vault: v, IsIDETransport: false})
	if notIDE.Allowed(ToolRegistration{Name: "openDiff", Toolset: "ide", Tags: []ToolTag{TagIDE}}) {
		t.Fatal("ide tool allowed on non-ide transport")
	}

	ide, _ := New(Config{Cfg: cfg, Vault: v, IsIDETransport: true})
	if !ide.Allowed(ToolRegistration{Name: "openDiff", Toolset: "ide", Tags: []ToolTag{TagIDE}}) {
		t.Fatal("ide tool blocked on ide transport")
	}
}

func TestRegister_andInstall(t *testing.T) {
	s := newTestServer(t, nil)
	calls := 0
	s.Register(ToolRegistration{
		Name:    "view",
		Toolset: "files",
		Tags:    []ToolTag{TagRead},
		Register: func(_ *mcp.Server) error {
			calls++
			return nil
		},
	})
	s.Register(ToolRegistration{
		Name:    "create",
		Toolset: "edit",
		Tags:    []ToolTag{TagWrite},
		Register: func(_ *mcp.Server) error {
			calls++
			return nil
		},
	})
	if err := s.InstallTools(); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls=%d want 2", calls)
	}
}

func TestRegister_filteredOutNotCalled(t *testing.T) {
	cfg := &config.AppConfig{EnabledToolsets: []string{"files"}}
	root := t.TempDir()
	v, _ := vault.New(vault.Options{Root: root})
	s, _ := New(Config{Cfg: cfg, Vault: v})
	called := false
	s.Register(ToolRegistration{
		Name:     "create",
		Toolset:  "edit",
		Register: func(_ *mcp.Server) error { called = true; return nil },
	})
	if err := s.InstallTools(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("filtered registration was called")
	}
}
