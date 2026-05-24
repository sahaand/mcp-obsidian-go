// Package ide registers the IDE-only MCP tools that Claude Code
// expects over WebSocket (openDiff, close_tab, closeAllDiffTabs,
// getDiagnostics). Each is a no-op stub backed by internal/ide.
// Phase 0 stub; wiring arrives in Phase 2.
package ide
