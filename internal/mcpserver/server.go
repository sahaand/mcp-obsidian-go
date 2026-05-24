package mcpserver

import "errors"

// Config carries the runtime configuration the server needs after
// env-var parsing. Phase 0 keeps it minimal; Phase 1 fills the rest.
type Config struct {
	VaultPath string
	ReadOnly  bool
}

// Server is the MCP server façade. Phase 0 stub.
type Server struct {
	cfg Config
}

// New returns a Server. Phase 0 stub: no transport, no tools wired.
func New(cfg Config) (*Server, error) {
	return &Server{cfg: cfg}, nil
}

// Config returns the active configuration.
func (s *Server) Config() Config { return s.cfg }

// ToolTag classifies tools for filtering (read-only mode, toolset
// allowlist, transport-specific surfaces).
type ToolTag string

const (
	TagRead  ToolTag = "read"
	TagWrite ToolTag = "write"
	TagIDE   ToolTag = "ide" // WebSocket-only surface
)

// ToolRegistration is the registration record produced by every tools
// subpackage. Phase 1 expands this with a Register callback that runs
// against the official MCP server handle.
type ToolRegistration struct {
	Name        string
	Description string
	Tags        []ToolTag
}

// ErrUnknownTransport is returned by Run when an unrecognized
// transport name is requested.
var ErrUnknownTransport = errors.New("mcpserver: unknown transport")
