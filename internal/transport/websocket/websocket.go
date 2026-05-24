// Package websocket implements the WebSocket MCP transport with
// Claude Code IDE lockfile discovery. Phase 0 stub; the real listener,
// token auth, and lockfile writer arrive in Phase 3.
package websocket

import (
	"context"
	"errors"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Config carries the env-derived knobs for this transport.
type Config struct {
	Bind string // default "127.0.0.1:0" (ephemeral)
}

// ErrNotImplemented is returned by Serve until Phase 3 lands.
var ErrNotImplemented = errors.New("transport/websocket: not implemented (Phase 3)")

// Serve starts the WebSocket transport.
func Serve(ctx context.Context, srv *mcpserver.Server, cfg Config) error {
	_ = srv
	_ = cfg
	<-ctx.Done()
	return ErrNotImplemented
}
