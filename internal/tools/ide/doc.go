// Package ide registers the IDE-only MCP tools that Claude Code
// expects over WebSocket: openDiff, close_tab, closeAllDiffTabs, and
// getDiagnostics. Each is a no-op stub backed by internal/ide. The
// stubs exist to keep Claude Code's IDE flows from erroring when no
// real editor is present; they always succeed and return a degraded
// result.
package ide
