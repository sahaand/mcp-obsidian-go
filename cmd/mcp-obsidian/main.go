// Command mcp-obsidian is the entrypoint for the Go implementation of
// the obsidian-claude-code MCP server. Phase 0 only exposes --version;
// transport selection and tool wiring arrive in Phase 1+.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Version is set at build time via -ldflags "-X main.Version=...".
var Version = "dev"

func main() {
	var (
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println("mcp-obsidian", Version)
		return
	}

	// Phase 0: stub. Real transport wiring lands in Phase 1.
	if _, err := mcpserver.New(mcpserver.Config{}); err != nil {
		fmt.Fprintln(os.Stderr, "mcpserver init:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "mcp-obsidian "+Version+": Phase 0 scaffold. "+
		"Set OBSIDIAN_VAULT_PATH and rebuild after Phase 1 lands.")
}
