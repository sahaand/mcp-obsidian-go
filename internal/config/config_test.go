package config

import "testing"

func TestMask(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"short", "abc", "***"},
		{"exact_four", "abcd", "****"},
		{"normal", "supersecret", "su*******et"},
		{"token_like", "ghp_1234567890abcdef", "gh****************ef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in); got != tc.want {
				t.Fatalf("Mask(%q)=%q want %q", tc.in, got, tc.want)
			}
		})
	}
}
