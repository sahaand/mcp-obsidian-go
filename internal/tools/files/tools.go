// Package files implements the read-only vault tools: get_current_file,
// get_workspace_files, and view. Every handler routes through the
// vault.Adapter so path safety is non-negotiable.
package files

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

const (
	descGetCurrentFile = "Return the vault-relative path of the file currently considered 'active'. " +
		"Reads the sentinel file configured by OBSIDIAN_CURRENT_FILE_SENTINEL " +
		"(default '.obsidian/claude-current.txt'). Errors if the sentinel is absent or empty."
	descGetWorkspaceFiles = "List files in the vault honoring the configured include/exclude globs. " +
		"Supports an optional regex filter on the vault-relative path. Returns paths only — no contents."
	descView = "Read a file from the vault. Optionally provide a 1-indexed start_line and end_line to " +
		"return only a range. Binary files return an error."
)

// GetCurrentFileInput has no fields; the path comes from server config.
type GetCurrentFileInput struct{}

// GetCurrentFileOutput is the tool result.
type GetCurrentFileOutput struct {
	Path string `json:"path"`
}

// GetWorkspaceFilesInput is the request shape.
type GetWorkspaceFilesInput struct {
	Regex string `json:"regex,omitempty" jsonschema:"optional Go RE2 regex applied to vault-relative paths"`
	Limit int    `json:"limit,omitempty" jsonschema:"max paths to return; 0 means no cap"`
}

// GetWorkspaceFilesOutput is the tool result.
type GetWorkspaceFilesOutput struct {
	Files []string `json:"files"`
	Total int      `json:"total"`
}

// ViewInput is the request shape.
type ViewInput struct {
	Path      string `json:"path" jsonschema:"vault-relative path"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"1-indexed inclusive start; 0 means from the top"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"1-indexed inclusive end; 0 means to the bottom"`
}

// ViewOutput is the tool result.
type ViewOutput struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	TotalLines int    `json:"total_lines"`
}

// Registrations returns the three file tools wired against srv.
func Registrations(srv *mcpserver.Server) []mcpserver.ToolRegistration {
	return []mcpserver.ToolRegistration{
		{
			Name:        "get_current_file",
			Description: descGetCurrentFile,
			Toolset:     "files",
			Tags:        []mcpserver.ToolTag{mcpserver.TagRead},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "get_current_file", Description: descGetCurrentFile}, getCurrentFileHandler(srv))
				return nil
			},
		},
		{
			Name:        "get_workspace_files",
			Description: descGetWorkspaceFiles,
			Toolset:     "files",
			Tags:        []mcpserver.ToolTag{mcpserver.TagRead},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "get_workspace_files", Description: descGetWorkspaceFiles}, getWorkspaceFilesHandler(srv))
				return nil
			},
		},
		{
			Name:        "view",
			Description: descView,
			Toolset:     "files",
			Tags:        []mcpserver.ToolTag{mcpserver.TagRead},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "view", Description: descView}, viewHandler(srv))
				return nil
			},
		},
	}
}

// --- handlers -------------------------------------------------------

func getCurrentFileHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[GetCurrentFileInput, GetCurrentFileOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, _ GetCurrentFileInput) (*mcp.CallToolResult, GetCurrentFileOutput, error) {
		sentinel := srv.Config().CurrentFileSentinel
		path, err := srv.Vault().CurrentFile(sentinel)
		if err != nil {
			return nil, GetCurrentFileOutput{}, classifyVaultErr(err)
		}
		return nil, GetCurrentFileOutput{Path: path}, nil
	}
}

func getWorkspaceFilesHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[GetWorkspaceFilesInput, GetWorkspaceFilesOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in GetWorkspaceFilesInput) (*mcp.CallToolResult, GetWorkspaceFilesOutput, error) {
		cfg := srv.Config()
		files, err := srv.Vault().Listing(vault.ListOptions{
			IncludeGlobs:    cfg.IncludeGlobs,
			ExcludeGlobs:    cfg.ExcludeGlobs,
			ExcludePrefixes: derivePrefixes(cfg.ExcludeGlobs),
		})
		if err != nil {
			return nil, GetWorkspaceFilesOutput{}, err
		}
		if in.Regex != "" {
			re, rerr := regexp.Compile(in.Regex)
			if rerr != nil {
				return nil, GetWorkspaceFilesOutput{}, fmt.Errorf("invalid regex: %w", rerr)
			}
			filtered := files[:0]
			for _, p := range files {
				if re.MatchString(p) {
					filtered = append(filtered, p)
				}
			}
			files = filtered
		}
		total := len(files)
		if in.Limit > 0 && len(files) > in.Limit {
			files = files[:in.Limit]
		}
		return nil, GetWorkspaceFilesOutput{Files: files, Total: total}, nil
	}
}

func viewHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[ViewInput, ViewOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in ViewInput) (*mcp.CallToolResult, ViewOutput, error) {
		r, err := srv.Vault().View(in.Path, vault.ViewOptions{StartLine: in.StartLine, EndLine: in.EndLine})
		if err != nil {
			return nil, ViewOutput{}, classifyVaultErr(err)
		}
		return nil, ViewOutput{
			Path:       r.Path,
			Content:    r.Content,
			StartLine:  r.StartLine,
			EndLine:    r.EndLine,
			TotalLines: r.TotalLines,
		}, nil
	}
}

// --- helpers --------------------------------------------------------

// derivePrefixes pulls "dir/**" globs into literal vault-relative
// prefixes used to short-circuit the walk at directory entry.
func derivePrefixes(globs []string) []string {
	out := make([]string, 0, len(globs))
	for _, g := range globs {
		if pref, ok := strings.CutSuffix(g, "/**"); ok {
			out = append(out, pref+"/")
		}
	}
	return out
}

// classifyVaultErr maps vault sentinel errors to readable tool errors
// without leaking absolute paths.
func classifyVaultErr(err error) error {
	switch {
	case errors.Is(err, vault.ErrInvalidPath):
		return fmt.Errorf("invalid path: %w", err)
	case errors.Is(err, vault.ErrEscape):
		return fmt.Errorf("path escapes vault root: %w", err)
	case errors.Is(err, vault.ErrNotFound):
		return fmt.Errorf("not found: %w", err)
	case errors.Is(err, vault.ErrIsDirectory):
		return fmt.Errorf("path is a directory: %w", err)
	case errors.Is(err, vault.ErrBinary):
		return fmt.Errorf("file appears to be binary: %w", err)
	case errors.Is(err, vault.ErrTooLarge):
		return fmt.Errorf("file too large; use a line range: %w", err)
	case errors.Is(err, vault.ErrLineOutOfRange):
		return fmt.Errorf("line out of range: %w", err)
	default:
		return err
	}
}
