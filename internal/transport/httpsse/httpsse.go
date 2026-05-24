// Package httpsse implements the HTTP+SSE MCP transport on the
// configured bind (default 127.0.0.1:22360). Phase 0 stub; the real
// handlers and Origin allowlist arrive in Phase 3.
package httpsse

import (
	"context"
	"errors"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Config carries the env-derived knobs for this transport.
type Config struct {
	Bind           string   // default "127.0.0.1:22360"
	AllowedOrigins []string // default empty
}

// ErrNotImplemented is returned by Serve until Phase 3 lands.
var ErrNotImplemented = errors.New("transport/httpsse: not implemented (Phase 3)")

// Serve starts the HTTP/SSE transport.
func Serve(ctx context.Context, srv *mcpserver.Server, cfg Config) error {
	_ = srv
	_ = cfg
	<-ctx.Done()
	return ErrNotImplemented
}
