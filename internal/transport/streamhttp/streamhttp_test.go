package streamhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sahaand/mcp-obsidian-go/internal/config"
	"github.com/sahaand/mcp-obsidian-go/internal/mcpserver"
	"github.com/sahaand/mcp-obsidian-go/internal/tools/edit"
	"github.com/sahaand/mcp-obsidian-go/internal/tools/files"
	"github.com/sahaand/mcp-obsidian-go/internal/vault"
)

func newTestServer(t *testing.T, readOnly bool) *mcpserver.Server {
	t.Helper()
	root := t.TempDir()
	v, err := vault.New(vault.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := mcpserver.New(mcpserver.Config{
		Cfg: &config.AppConfig{
			VaultPath:       root,
			Transport:       config.TransportHTTP,
			ReadOnly:        readOnly,
			EnabledToolsets: []string{"files", "edit"},
		},
		Vault: v,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range files.Registrations(srv) {
		srv.Register(tr)
	}
	for _, tr := range edit.Registrations(srv) {
		srv.Register(tr)
	}
	return srv
}

// installAndHandle mirrors Serve's setup without binding a port.
func installAndHandle(t *testing.T, srv *mcpserver.Server, cfg Config) *httptest.Server {
	t.Helper()
	if err := srv.InstallTools(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(Handler(srv, cfg))
	t.Cleanup(ts.Close)
	return ts
}

func connect(t *testing.T, ctx context.Context, url string, httpClient *http.Client) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "streamhttp-test", Version: "0.0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   url + "/mcp",
		HTTPClient: httpClient,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestRoundTrip exercises initialize -> tools/list -> create -> view
// over the streamable HTTP transport.
func TestRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv := newTestServer(t, false)
	ts := installAndHandle(t, srv, Config{Bind: "unused"})
	session := connect(t, ctx, ts.URL, ts.Client())

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"view", "get_workspace_files", "create", "str_replace", "insert"} {
		if !names[want] {
			t.Errorf("tools/list missing %q (got %v)", want, names)
		}
	}
	if names["openDiff"] {
		t.Error("IDE tool openDiff exposed over HTTP transport")
	}

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create",
		Arguments: map[string]any{
			"path":    "KB/notes/hello.md",
			"content": "# Hello\n\nround trip\n",
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.IsError {
		t.Fatalf("create returned tool error: %+v", res.Content)
	}

	view, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "view",
		Arguments: map[string]any{"path": "KB/notes/hello.md"},
	})
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	var text string
	for _, c := range view.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	if !strings.Contains(text, "round trip") {
		t.Fatalf("view content = %q, want it to contain %q", text, "round trip")
	}
}

// TestAuthToken verifies the bearer gate: wrong/absent token is 401,
// correct token connects.
func TestAuthToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv := newTestServer(t, false)
	ts := installAndHandle(t, srv, Config{Bind: "unused", AuthToken: "sekrit"})

	// No token: plain POST must 401.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /mcp = %d, want 401", resp.StatusCode)
	}

	// Correct token: full MCP handshake must succeed.
	authed := &http.Client{Transport: &bearerTransport{token: "sekrit", base: ts.Client().Transport}}
	session := connect(t, ctx, ts.URL, authed)
	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatalf("tools/list with valid token: %v", err)
	}
}

// TestHealthz verifies the liveness endpoint is open (no auth).
func TestHealthz(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv := newTestServer(t, false)
	ts := installAndHandle(t, srv, Config{Bind: "unused", AuthToken: "sekrit"})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("healthz Content-Type = %q, want application/json", ct)
	}
}

// TestReadOnlyHidesWriteTools verifies OBSIDIAN_READ_ONLY filtering
// applies over this transport.
func TestReadOnlyHidesWriteTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	srv := newTestServer(t, true)
	ts := installAndHandle(t, srv, Config{Bind: "unused"})
	session := connect(t, ctx, ts.URL, ts.Client())

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "create" || tool.Name == "str_replace" || tool.Name == "insert" {
			t.Errorf("write tool %q exposed in read-only mode", tool.Name)
		}
	}
}

// TestServeCancelExits verifies Serve binds a real port and exits
// cleanly on ctx cancel.
func TestServeCancelExits(t *testing.T) {
	srv := newTestServer(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, srv, Config{Bind: "127.0.0.1:0"})
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned %v on cancel", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (bt *bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+bt.token)
	base := bt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}
