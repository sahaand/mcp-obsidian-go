// Package edit implements the mutating vault tools: str_replace,
// create, and insert. Every handler routes through the vault.Adapter
// so path safety is non-negotiable.
package edit

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

const (
	descStrReplace = "Replace exactly one occurrence of old_str with new_str in the file at path. " +
		"Errors if old_str appears zero or more than one times. Returns a unified diff."
	descCreate = "Create a file at path with the given content. Parent directories are created as needed. " +
		"Refuses to overwrite an existing file unless overwrite=true."
	descInsert = "Insert content at the 1-indexed line_number in the file at path. " +
		"line_number=0 prepends; line_number=total_lines+1 appends. Bounds-checked."
)

// StrReplaceInput is the request shape.
type StrReplaceInput struct {
	Path   string `json:"path" jsonschema:"vault-relative path"`
	OldStr string `json:"old_str" jsonschema:"exact substring to replace; must match exactly once"`
	NewStr string `json:"new_str" jsonschema:"replacement substring"`
}

// StrReplaceOutput is the tool result.
type StrReplaceOutput struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
}

// CreateInput is the request shape.
type CreateInput struct {
	Path      string `json:"path" jsonschema:"vault-relative path"`
	Content   string `json:"content"`
	Overwrite bool   `json:"overwrite,omitempty" jsonschema:"set true to replace an existing file"`
}

// CreateOutput is the tool result.
type CreateOutput struct {
	Path    string `json:"path"`
	Created bool   `json:"created"`
	Bytes   int    `json:"bytes"`
}

// InsertInput is the request shape.
type InsertInput struct {
	Path       string `json:"path" jsonschema:"vault-relative path"`
	LineNumber int    `json:"line_number" jsonschema:"1-indexed insertion point; 0 prepends"`
	Content    string `json:"content"`
}

// InsertOutput is the tool result.
type InsertOutput struct {
	Path       string `json:"path"`
	LineNumber int    `json:"line_number"`
	NewLines   int    `json:"new_lines"`
	TotalLines int    `json:"total_lines"`
}

// Registrations returns the three edit tools wired against srv.
func Registrations(srv *mcpserver.Server) []mcpserver.ToolRegistration {
	return []mcpserver.ToolRegistration{
		{
			Name:        "str_replace",
			Description: descStrReplace,
			Toolset:     "edit",
			Tags:        []mcpserver.ToolTag{mcpserver.TagWrite},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "str_replace", Description: descStrReplace}, strReplaceHandler(srv))
				return nil
			},
		},
		{
			Name:        "create",
			Description: descCreate,
			Toolset:     "edit",
			Tags:        []mcpserver.ToolTag{mcpserver.TagWrite},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "create", Description: descCreate}, createHandler(srv))
				return nil
			},
		},
		{
			Name:        "insert",
			Description: descInsert,
			Toolset:     "edit",
			Tags:        []mcpserver.ToolTag{mcpserver.TagWrite},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "insert", Description: descInsert}, insertHandler(srv))
				return nil
			},
		},
	}
}

// --- handlers -------------------------------------------------------

func strReplaceHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[StrReplaceInput, StrReplaceOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in StrReplaceInput) (*mcp.CallToolResult, StrReplaceOutput, error) {
		r, err := srv.Vault().StrReplace(in.Path, vault.StrReplaceOptions{OldStr: in.OldStr, NewStr: in.NewStr})
		if err != nil {
			return nil, StrReplaceOutput{}, classifyVaultErr(err)
		}
		return nil, StrReplaceOutput{Path: r.Path, Diff: r.Diff}, nil
	}
}

func createHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[CreateInput, CreateOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in CreateInput) (*mcp.CallToolResult, CreateOutput, error) {
		r, err := srv.Vault().Create(in.Path, []byte(in.Content), vault.CreateOptions{Overwrite: in.Overwrite})
		if err != nil {
			return nil, CreateOutput{}, classifyVaultErr(err)
		}
		return nil, CreateOutput{Path: r.Path, Created: r.Created, Bytes: r.Bytes}, nil
	}
}

func insertHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[InsertInput, InsertOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in InsertInput) (*mcp.CallToolResult, InsertOutput, error) {
		r, err := srv.Vault().Insert(in.Path, vault.InsertOptions{LineNumber: in.LineNumber, Content: in.Content})
		if err != nil {
			return nil, InsertOutput{}, classifyVaultErr(err)
		}
		return nil, InsertOutput{
			Path:       r.Path,
			LineNumber: r.LineNumber,
			NewLines:   r.NewLines,
			TotalLines: r.TotalLines,
		}, nil
	}
}

// classifyVaultErr maps vault sentinel errors to user-facing tool errors.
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
	case errors.Is(err, vault.ErrConflict):
		return fmt.Errorf("would overwrite existing file; set overwrite=true: %w", err)
	case errors.Is(err, vault.ErrNoMatch):
		return fmt.Errorf("old_str not found: %w", err)
	case errors.Is(err, vault.ErrAmbiguousMatch):
		return fmt.Errorf("old_str matched more than once: %w", err)
	case errors.Is(err, vault.ErrLineOutOfRange):
		return fmt.Errorf("line out of range: %w", err)
	case errors.Is(err, vault.ErrBinary):
		return fmt.Errorf("file appears to be binary: %w", err)
	case errors.Is(err, vault.ErrTooLarge):
		return fmt.Errorf("file too large: %w", err)
	default:
		return err
	}
}
