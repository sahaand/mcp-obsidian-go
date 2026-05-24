package stdio

import (
	"context"
	"testing"
	"time"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

// TestServe_cancelExits verifies Serve exits cleanly on ctx cancel.
// Stdin/stdout are inherited from the test process; we just exercise
// the install + cancel path.
func TestServe_cancelExits(t *testing.T) {
	root := t.TempDir()
	v, err := vault.New(vault.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := mcpserver.New(mcpserver.Config{
		Cfg: &config.AppConfig{
			VaultPath:       root,
			Transport:       config.TransportStdio,
			EnabledToolsets: []string{"files"},
		},
		Vault: v,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, srv, Config{})
	}()

	// Cancel almost immediately; Serve must return without error.
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned %v on cancel", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}
