// Package stdio implements the stdio MCP transport. Phase 0 stub;
// the Serve loop arrives in Phase 1c.
package stdio

import (
	"context"
	"errors"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Config carries the env-derived knobs for this transport. Phase 0
// keeps it empty; stdio has no bind address.
type Config struct{}

// ErrNotImplemented is returned by Serve until Phase 1c lands.
var ErrNotImplemented = errors.New("transport/stdio: not implemented (Phase 1c)")

// Serve starts the stdio transport. Phase 0 stub.
func Serve(ctx context.Context, srv *mcpserver.Server, cfg Config) error {
	_ = srv
	_ = cfg
	<-ctx.Done()
	return ErrNotImplemented
}
