// Package stdio implements the stdio MCP transport. It reads JSON-RPC
// requests from stdin and writes responses to stdout. The transport
// owns no listeners — the parent process owns the lifecycle.
package stdio

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Config carries the env-derived knobs for this transport. stdio has
// no bind address; the type is kept for symmetry with the other
// transports.
type Config struct{}

// Serve installs the registered tools on the underlying mcp.Server and
// runs the stdio loop until ctx is cancelled or the client closes
// stdin. Treats context cancellation as a clean shutdown.
func Serve(ctx context.Context, srv *mcpserver.Server, _ Config) error {
	if err := srv.InstallTools(); err != nil {
		return err
	}
	srv.Logger().Info("stdio: serving")
	if err := srv.MCP().Run(ctx, &mcp.StdioTransport{}); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	return nil
}
