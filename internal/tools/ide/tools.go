package ide

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/ide"
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

const (
	descOpenDiff = "Acknowledge an IDE openDiff request. A headless server cannot render a diff UI; " +
		"the call succeeds with a degraded result so Claude Code's diff flow does not error."
	descCloseTab = "Acknowledge an IDE close_tab request. A headless server has no tabs; " +
		"the call always succeeds."
	descCloseAllDiffTabs = "Acknowledge an IDE closeAllDiffTabs request. A headless server has no tabs; " +
		"the call always succeeds."
	descGetDiagnostics = "Return server-side diagnostic counts: vault file count and the timestamp of the snapshot. " +
		"This is not LSP diagnostics; a headless server has no language server."
)

// OpenDiffInput is the request shape mirrored from the TypeScript reference.
type OpenDiffInput struct {
	OldFilePath     string `json:"old_file_path,omitempty" jsonschema:"vault-relative path to the old version"`
	NewFilePath     string `json:"new_file_path,omitempty" jsonschema:"vault-relative path to the new version"`
	NewFileContents string `json:"new_file_contents,omitempty" jsonschema:"contents of the new version"`
	TabName         string `json:"tab_name,omitempty" jsonschema:"name for the diff tab"`
}

// CloseTabInput is the request shape for close_tab.
type CloseTabInput struct {
	TabName string `json:"tab_name,omitempty" jsonschema:"name of the tab to close"`
}

// CloseAllDiffTabsInput is the (empty) request shape for closeAllDiffTabs.
type CloseAllDiffTabsInput struct{}

// GetDiagnosticsInput is the (empty) request shape for getDiagnostics.
type GetDiagnosticsInput struct{}

// degradedReason is the string returned in OpenDiffResult.Reason when
// the headless server cannot render a UI.
const degradedReason = "headless server: diff UI not available"

// Registrations returns the four IDE stub tools wired against srv. All
// four are tagged TagIDE so they are only registered when the server
// runs under the WebSocket transport.
func Registrations(srv *mcpserver.Server) []mcpserver.ToolRegistration {
	return []mcpserver.ToolRegistration{
		{
			Name:        "openDiff",
			Description: descOpenDiff,
			Toolset:     "ide",
			Tags:        []mcpserver.ToolTag{mcpserver.TagIDE},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "openDiff", Description: descOpenDiff}, openDiffHandler(srv))
				return nil
			},
		},
		{
			Name:        "close_tab",
			Description: descCloseTab,
			Toolset:     "ide",
			Tags:        []mcpserver.ToolTag{mcpserver.TagIDE},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "close_tab", Description: descCloseTab}, closeTabHandler(srv))
				return nil
			},
		},
		{
			Name:        "closeAllDiffTabs",
			Description: descCloseAllDiffTabs,
			Toolset:     "ide",
			Tags:        []mcpserver.ToolTag{mcpserver.TagIDE},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "closeAllDiffTabs", Description: descCloseAllDiffTabs}, closeAllDiffTabsHandler(srv))
				return nil
			},
		},
		{
			Name:        "getDiagnostics",
			Description: descGetDiagnostics,
			Toolset:     "ide",
			Tags:        []mcpserver.ToolTag{mcpserver.TagIDE},
			Register: func(s *mcp.Server) error {
				mcp.AddTool(s, &mcp.Tool{Name: "getDiagnostics", Description: descGetDiagnostics}, getDiagnosticsHandler(srv))
				return nil
			},
		},
	}
}

// --- handlers -------------------------------------------------------

func openDiffHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[OpenDiffInput, ide.OpenDiffResult] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in OpenDiffInput) (*mcp.CallToolResult, ide.OpenDiffResult, error) {
		srv.Logger().Debug("ide.openDiff stub invoked",
			"old_file_path", in.OldFilePath,
			"new_file_path", in.NewFilePath,
			"tab_name", in.TabName,
		)
		return nil, ide.OpenDiffResult{Accepted: true, Reason: degradedReason}, nil
	}
}

func closeTabHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[CloseTabInput, ide.CloseTabResult] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in CloseTabInput) (*mcp.CallToolResult, ide.CloseTabResult, error) {
		srv.Logger().Debug("ide.close_tab stub invoked", "tab_name", in.TabName)
		return nil, ide.CloseTabResult{OK: true}, nil
	}
}

func closeAllDiffTabsHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[CloseAllDiffTabsInput, ide.CloseAllDiffTabsResult] {
	return func(_ context.Context, _ *mcp.CallToolRequest, _ CloseAllDiffTabsInput) (*mcp.CallToolResult, ide.CloseAllDiffTabsResult, error) {
		srv.Logger().Debug("ide.closeAllDiffTabs stub invoked")
		return nil, ide.CloseAllDiffTabsResult{OK: true}, nil
	}
}

func getDiagnosticsHandler(srv *mcpserver.Server) mcp.ToolHandlerFor[GetDiagnosticsInput, ide.GetDiagnosticsResult] {
	return func(_ context.Context, _ *mcp.CallToolRequest, _ GetDiagnosticsInput) (*mcp.CallToolResult, ide.GetDiagnosticsResult, error) {
		cfg := srv.Config()
		count := vaultFileCount(srv, cfg)
		return nil, ide.GetDiagnosticsResult{
			Files:      count,
			LastChange: time.Now().UTC().Format(time.RFC3339),
		}, nil
	}
}

// vaultFileCount runs the same listing pipeline the workspace tool
// uses; on error we return -1 so the caller can distinguish "no files"
// from "could not enumerate". Errors are logged at DEBUG; this handler
// must not propagate them because the stub is supposed to always
// succeed.
func vaultFileCount(srv *mcpserver.Server, cfg *config.AppConfig) int {
	files, err := srv.Vault().Listing(vault.ListOptions{
		IncludeGlobs:    cfg.IncludeGlobs,
		ExcludeGlobs:    cfg.ExcludeGlobs,
		ExcludePrefixes: derivePrefixes(cfg.ExcludeGlobs),
	})
	if err != nil {
		srv.Logger().Debug("ide.getDiagnostics: listing failed", "err", err)
		return -1
	}
	return len(files)
}

// derivePrefixes mirrors the helper used by tools/files; copied here to
// keep the ide package independent of internal/tools/files.
func derivePrefixes(globs []string) []string {
	out := make([]string, 0, len(globs))
	for _, g := range globs {
		if len(g) >= 3 && g[len(g)-3:] == "/**" {
			out = append(out, g[:len(g)-3]+"/")
		}
	}
	return out
}
