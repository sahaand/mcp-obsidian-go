// Package streamhttp implements the streamable-HTTP MCP transport
// (spec 2025-03-26 "Streamable HTTP") on the configured bind, default
// 127.0.0.1:22360. It is the transport used when mcp-obsidian runs as
// a persistent network service (e.g. on a tailnet host).
//
// Endpoints:
//
//	POST/GET/DELETE /mcp  — the streamable MCP endpoint
//	GET             /healthz — liveness probe (JSON)
//
// Security: an optional static bearer token (OBSIDIAN_HTTP_AUTH_TOKEN)
// gates /mcp. When the token is empty the endpoint is open — the
// assumption is that the network perimeter (localhost or a private
// tailnet) provides isolation. Cross-origin protection is enforced by
// the SDK handler; trusted origins come from
// OBSIDIAN_HTTP_ALLOWED_ORIGINS.
package streamhttp

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
)

// Config carries the env-derived knobs for this transport.
type Config struct {
	Bind           string   // default "127.0.0.1:22360"
	AllowedOrigins []string // browser origins allowed to connect; default empty
	AuthToken      string   // optional static bearer token for /mcp; empty disables auth
	// SessionTimeout closes idle MCP sessions. Zero means the SDK
	// default of "never"; Serve applies DefaultSessionTimeout in that
	// case so abandoned clients do not leak sessions.
	SessionTimeout time.Duration
}

// DefaultSessionTimeout reaps sessions that have been idle for this
// long. Clients (librarian included) transparently reconnect.
const DefaultSessionTimeout = 30 * time.Minute

// drainTimeout bounds graceful shutdown, mirroring the stdio/ws
// contract documented in docs/transports.md.
const drainTimeout = 5 * time.Second

// Serve installs the registered tools and serves the streamable-HTTP
// transport until ctx is cancelled. Context cancellation is a clean
// shutdown: in-flight requests get up to drainTimeout to finish.
func Serve(ctx context.Context, srv *mcpserver.Server, cfg Config) error {
	if err := srv.InstallTools(); err != nil {
		return err
	}
	if cfg.Bind == "" {
		return errors.New("transport/streamhttp: empty bind address")
	}

	httpSrv := &http.Server{
		Addr:              cfg.Bind,
		Handler:           Handler(srv, cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		srv.Logger().Info("streamhttp: serving",
			"bind", cfg.Bind,
			"auth", cfg.AuthToken != "",
			"allowed_origins", cfg.AllowedOrigins,
		)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case err := <-errc:
		return fmt.Errorf("transport/streamhttp: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), drainTimeout)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			return httpSrv.Close()
		}
		return nil
	}
}

// Handler builds the transport's http.Handler. Exported so tests can
// mount it on an httptest.Server without binding a real port.
func Handler(srv *mcpserver.Server, cfg Config) http.Handler {
	cop := &http.CrossOriginProtection{}
	for _, origin := range cfg.AllowedOrigins {
		if origin = strings.TrimSpace(origin); origin != "" {
			// AddTrustedOrigin only errors on malformed input; a bad
			// entry should not take the server down, just be skipped.
			if err := cop.AddTrustedOrigin(origin); err != nil {
				srv.Logger().Warn("streamhttp: ignoring malformed allowed origin", "origin", origin, "err", err)
			}
		}
	}

	timeout := cfg.SessionTimeout
	if timeout == 0 {
		timeout = DefaultSessionTimeout
	}

	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv.MCP() },
		&mcp.StreamableHTTPOptions{
			Logger:                srv.Logger(),
			SessionTimeout:        timeout,
			CrossOriginProtection: cop,
		},
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireBearer(cfg.AuthToken, mcpHandler))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","server":"mcp-obsidian","version":%q}`+"\n", mcpserver.Version)
	})
	return mux
}

// requireBearer wraps next with a constant-time static bearer-token
// check. An empty token disables the check.
func requireBearer(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mcp-obsidian"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
