package ide

import "github.com/sahaand/mcp-obsidian-go/internal/mcpserver"

// Registrations returns the MCP tool registrations owned by this
// package. Phase 0 stub; Phase 2 will return four rows, each tagged
// TagIDE so the HTTP/SSE transport can filter them out.
func Registrations() []mcpserver.ToolRegistration {
	return nil
}
