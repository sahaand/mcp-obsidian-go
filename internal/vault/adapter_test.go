package vault

import (
	"errors"
	"testing"
)

func TestNew(t *testing.T) {
	cases := []struct {
		name    string
		opts    Options
		wantErr error
	}{
		{name: "empty_root", opts: Options{}, wantErr: ErrInvalidPath},
		{name: "valid_root", opts: Options{Root: "/tmp/example"}, wantErr: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := New(tc.opts)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && a.Root() != tc.opts.Root {
				t.Fatalf("Root=%q want %q", a.Root(), tc.opts.Root)
			}
		})
	}
}
