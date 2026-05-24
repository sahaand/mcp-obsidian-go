// Package mcpserver wraps the official MCP SDK server. It owns the
// tool registry, the per-tag filter, and the bootstrap path the
// transport packages call into.
//
// Layering rule: this package may import internal/vault and
// internal/config. It must not import internal/tools/* or
// internal/transport/* — those depend on it.
package mcpserver

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/notify"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

// Version is the server's advertised implementation version. Set at
// build time via -ldflags "-X mcpserver.Version=...".
var Version = "0.1.0-dev"

// Config carries the runtime configuration consumed by the server.
type Config struct {
	Cfg    *config.AppConfig
	Vault  *vault.Adapter
	Notify *notify.Broadcaster
	// IsIDETransport reports true when the server is being driven by
	// the WebSocket transport; tools tagged TagIDE are only registered
	// in that case.
	IsIDETransport bool
}

// Server is the mcp-obsidian-go MCP server. It composes the vault
// adapter, the tool registry, and the underlying mcp.Server.
type Server struct {
	cfg *config.AppConfig
	log *slog.Logger
	mcp *mcp.Server

	vault   *vault.Adapter
	notify  *notify.Broadcaster
	ideMode bool

	readOnly        bool
	enabledToolsets map[string]struct{}

	tools   []ToolRegistration
	started bool
}

// ToolTag classifies tools for filtering. A tool may carry multiple
// tags; the filter combines read/write classification with toolset
// allowlisting.
type ToolTag string

// Tags used by Phase 1 and beyond.
const (
	TagRead  ToolTag = "read"
	TagWrite ToolTag = "write"
	TagIDE   ToolTag = "ide" // WebSocket-only

	ToolsetFiles ToolTag = "files"
	ToolsetEdit  ToolTag = "edit"
	ToolsetIDE   ToolTag = "ide"
)

// ToolRegistration is the registration record produced by every tools
// subpackage. Register is invoked by the server at Run time with the
// underlying mcp.Server. Register must call mcp.AddTool or
// mcp.Server.AddTool to install the concrete handler.
type ToolRegistration struct {
	Name        string
	Description string
	// Tags is a flat list. Filtering treats the read/write tags
	// separately from the toolset tags.
	Tags []ToolTag
	// Toolset names this tool belongs to ("files", "edit", "ide").
	// A tool with no toolset is treated as infra and not gated.
	Toolset string
	// Register installs the concrete handler on the underlying mcp.Server.
	Register func(s *mcp.Server) error
}

// New builds a Server without wiring tools. log may be nil; a
// discarding logger is used in that case.
func New(c Config) (*Server, error) {
	if c.Cfg == nil {
		return nil, errors.New("mcpserver: nil config")
	}
	if c.Vault == nil {
		return nil, errors.New("mcpserver: nil vault adapter")
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	mcpSrv := mcp.NewServer(&mcp.Implementation{
		Name:    "mcp-obsidian",
		Version: Version,
	}, nil)

	return &Server{
		cfg:             c.Cfg,
		log:             log,
		mcp:             mcpSrv,
		vault:           c.Vault,
		notify:          c.Notify,
		ideMode:         c.IsIDETransport,
		readOnly:        c.Cfg.ReadOnly,
		enabledToolsets: normaliseToolsets(c.Cfg.EnabledToolsets),
	}, nil
}

// SetLogger replaces the server's structured logger. Pass nil to reset
// to the discarding default.
func (s *Server) SetLogger(l *slog.Logger) {
	if l == nil {
		s.log = slog.New(slog.NewTextHandler(io.Discard, nil))
		return
	}
	s.log = l
}

// Logger returns the active structured logger.
func (s *Server) Logger() *slog.Logger { return s.log }

// Config returns the loaded application config.
func (s *Server) Config() *config.AppConfig { return s.cfg }

// Vault returns the path-safe filesystem adapter.
func (s *Server) Vault() *vault.Adapter { return s.vault }

// Notify returns the change-notification broadcaster (may be nil if
// the watcher is disabled).
func (s *Server) Notify() *notify.Broadcaster { return s.notify }

// MCP returns the underlying SDK server handle. Used by ToolRegistration.Register.
func (s *Server) MCP() *mcp.Server { return s.mcp }

// Register appends a tool registration. Must be called before Run.
func (s *Server) Register(tr ToolRegistration) {
	if s.started {
		panic("mcpserver: Register called after Run")
	}
	s.tools = append(s.tools, tr)
}

// InstallTools applies filtering and runs each Register callback.
// Phase 1's stdio transport calls this then hands the server to
// mcp.Server.Run. Exported so transport-specific tests can drive it.
func (s *Server) InstallTools() error {
	if s.started {
		return errors.New("mcpserver: InstallTools called twice")
	}
	s.started = true
	for _, tr := range s.tools {
		if !s.Allowed(tr) {
			s.log.Debug("tool filtered out", "name", tr.Name, "toolset", tr.Toolset, "tags", tr.Tags)
			continue
		}
		if tr.Register == nil {
			s.log.Warn("tool registration missing Register callback", "name", tr.Name)
			continue
		}
		if err := tr.Register(s.mcp); err != nil {
			return fmt.Errorf("mcpserver: register %s: %w", tr.Name, err)
		}
		s.log.Debug("tool registered", "name", tr.Name)
	}
	return nil
}

// Allowed reports whether the registration passes the current filter
// (read-only mode, toolset allowlist, IDE-vs-non-IDE transport).
func (s *Server) Allowed(tr ToolRegistration) bool {
	if s.readOnly && hasTag(tr.Tags, TagWrite) {
		return false
	}
	if hasTag(tr.Tags, TagIDE) && !s.ideMode {
		return false
	}
	if tr.Toolset != "" {
		if _, ok := s.enabledToolsets[tr.Toolset]; !ok {
			return false
		}
	}
	return true
}

// ErrUnknownTransport is returned by transport orchestration when an
// unrecognized transport name is requested.
var ErrUnknownTransport = errors.New("mcpserver: unknown transport")

// --- private --------------------------------------------------------

func hasTag(tags []ToolTag, t ToolTag) bool {
	return slices.Contains(tags, t)
}

func normaliseToolsets(raw []string) map[string]struct{} {
	out := make(map[string]struct{}, len(raw))
	for _, name := range raw {
		if name == "" {
			continue
		}
		out[name] = struct{}{}
	}
	return out
}
