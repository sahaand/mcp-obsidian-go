//go:build pty

// Package terminal is a placeholder for an optional PTY-backed
// terminal MCP tool. The TypeScript plugin shipped an in-Obsidian
// xterm view; a headless port cannot replicate the UI. If we ever
// add a `terminal_exec` tool, the build tag `pty` guards it so the
// default build stays free of PTY deps and the security surface
// stays narrow.
//
// Build with:  go build -tags=pty ./cmd/mcp-obsidian
package terminal

// Sentinel keeps the package non-empty under the build tag.
const Available = false
