// Command mcp-obsidian is the entrypoint for the Go implementation of
// the obsidian-claude-code MCP server. It loads configuration, builds
// the vault adapter, registers the configured tool packages, and runs
// the selected transport until the parent process closes stdin or a
// signal arrives.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/tools/edit"
	"github.com/sahaand/mcp-obsidian-go/internal/tools/files"
	"github.com/sahaand/mcp-obsidian-go/internal/transport/stdio"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

// Version is set at build time via -ldflags "-X main.Version=...".
var Version = "dev"

func main() {
	var (
		showVersion = flag.Bool("version", false, "print version and exit")
		envFile     = flag.String("env-file", ".env", "path to an optional dotenv file to merge into the environment")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println("mcp-obsidian", Version)
		return
	}

	if err := run(*envFile); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-obsidian:", err)
		os.Exit(1)
	}
}

func run(envFile string) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}

	log := newLogger(cfg)
	log.Info("mcp-obsidian starting",
		"version", Version,
		"transport", cfg.Transport,
		"read_only", cfg.ReadOnly,
		"toolsets", cfg.EnabledToolsets,
	)

	v, err := vault.New(vault.Options{Root: cfg.VaultPath})
	if err != nil {
		return fmt.Errorf("vault: %w", err)
	}

	isIDE := cfg.Transport == config.TransportWS
	srv, err := mcpserver.New(mcpserver.Config{
		Cfg:            cfg,
		Vault:          v,
		IsIDETransport: isIDE,
	})
	if err != nil {
		return fmt.Errorf("mcpserver: %w", err)
	}
	srv.SetLogger(log)

	for _, tr := range files.Registrations(srv) {
		srv.Register(tr)
	}
	for _, tr := range edit.Registrations(srv) {
		srv.Register(tr)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch cfg.Transport {
	case config.TransportStdio:
		return stdio.Serve(ctx, srv, stdio.Config{})
	case config.TransportWS, config.TransportHTTP:
		return fmt.Errorf("transport %q is not implemented until Phase 3 (%w)", cfg.Transport, mcpserver.ErrUnknownTransport)
	default:
		return errors.New("config: unknown transport")
	}
}

// newLogger returns a slog.Logger configured per cfg. stdio output goes
// to stderr so it does not interleave with the JSON-RPC stream on stdout.
func newLogger(cfg *config.AppConfig) *slog.Logger {
	lvl := slog.LevelInfo
	switch cfg.LogLevel {
	case config.LogDebug:
		lvl = slog.LevelDebug
	case config.LogInfo:
		lvl = slog.LevelInfo
	case config.LogWarn:
		lvl = slog.LevelWarn
	case config.LogError:
		lvl = slog.LevelError
	}
	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if cfg.LogFormat == config.LogFormatJSON {
		h = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	return slog.New(h)
}
