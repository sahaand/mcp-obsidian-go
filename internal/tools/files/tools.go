package files

import (
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

// Registrations returns the MCP tool registrations owned by this
// package. Phase 0 stub: it returns an empty slice. Phase 1d will
// return three rows (get_current_file, get_workspace_files, view),
// each tagged TagRead.
func Registrations(_ *vault.Adapter) []mcpserver.ToolRegistration {
	return nil
}
