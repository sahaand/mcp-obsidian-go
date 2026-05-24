package mcpserver

import "testing"

func TestNew(t *testing.T) {
	srv, err := New(Config{VaultPath: "/tmp/vault", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := srv.Config().VaultPath; got != "/tmp/vault" {
		t.Fatalf("VaultPath=%q", got)
	}
	if !srv.Config().ReadOnly {
		t.Fatal("ReadOnly false; want true")
	}
}
