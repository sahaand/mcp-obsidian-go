// Package ide provides no-op stub responses for the IDE-only MCP
// tools that the TypeScript plugin exposes to Claude Code over
// WebSocket (openDiff, close_tab, closeAllDiffTabs, getDiagnostics).
// A headless Go server cannot drive Obsidian UI, so each tool
// acknowledges the call and reports a degraded result. Phase 0 ships
// the response types; the wiring lives in internal/tools/ide
// (Phase 2).
package ide

// OpenDiffResult is the response shape for the openDiff stub.
type OpenDiffResult struct {
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason,omitempty"`
}

// CloseTabResult is the response shape for the close_tab stub.
type CloseTabResult struct {
	OK bool `json:"ok"`
}

// CloseAllDiffTabsResult is the response shape for the
// closeAllDiffTabs stub.
type CloseAllDiffTabsResult struct {
	OK bool `json:"ok"`
}

// GetDiagnosticsResult is the response shape for the getDiagnostics
// stub. A headless server has no editor-level diagnostics; we
// surface counts that are still useful (vault file count, last
// observed change timestamp).
type GetDiagnosticsResult struct {
	Files      int    `json:"files"`
	LastChange string `json:"lastChange,omitempty"` // RFC 3339
}
