// Package config parses environment variables into typed structs used
// by the rest of the server. Phase 0 ships the type skeletons and
// Mask helper only; full parsing and .env support arrive in Phase 1a.
package config

import "strings"

// AppConfig is the root configuration assembled at startup.
type AppConfig struct {
	VaultPath  string
	Transport  string // "stdio", "ws", "http"
	ReadOnly   bool
	HTTPPort   int
	WSBind     string
	HTTPBind   string
	HTTPOrigin []string
}

// Mask returns a redacted form of secret-bearing values for logging.
// Empty input returns "" so callers can chain without conditionals.
func Mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return strings.Repeat("*", len(s))
	}
	return s[:2] + strings.Repeat("*", len(s)-4) + s[len(s)-2:]
}
