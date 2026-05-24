package vault

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestNew(t *testing.T) {
	t.Run("empty_root", func(t *testing.T) {
		if _, err := New(Options{}); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("err=%v want ErrInvalidPath", err)
		}
	})
	t.Run("missing_root", func(t *testing.T) {
		if _, err := New(Options{Root: filepath.Join(t.TempDir(), "does-not-exist")}); err == nil {
			t.Fatal("want error for non-existent root")
		}
	})
	t.Run("valid_root", func(t *testing.T) {
		dir := t.TempDir()
		a, err := New(Options{Root: dir})
		if err != nil {
			t.Fatal(err)
		}
		if a.Root() == "" {
			t.Fatal("Root empty")
		}
	})
}
