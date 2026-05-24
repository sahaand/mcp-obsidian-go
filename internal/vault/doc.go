// Package vault is the path-safe filesystem adapter for an Obsidian
// vault directory. Every filesystem operation in the rest of the
// server must route through Adapter.Resolve, which guarantees the
// resulting absolute path is a descendant of the configured vault
// root.
//
// Phase 0 only declares the public surface: Adapter, Options, and
// typed errors. The implementation of Resolve and the file
// operations lands in Phase 1b.
package vault
