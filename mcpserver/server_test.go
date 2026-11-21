package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"

	"api-z/app"
)

func testMCPServer(t *testing.T) (*Server, *app.Store, app.Paths, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	t.Cleanup(srv.Close)
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: srv.URL})
	cfg := DefaultConfig()
	cfg.Listen = "127.0.0.1:0"
	cfg.Token = "test-token"
	cfg.Permissions.Execute = true
	cfg.Permissions.Secrets = true
	m := New(Options{Store: store, Paths: paths, Config: cfg})
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = m.Stop(ctx)
	})
	return m, store, paths, rid
}

func mcpClientFor(t *testing.T, endpoint, token string) *mcpclient.Client {
	t.Helper()
	tr, err := transport.NewStreamableHTTP(endpoint, transport.WithHTTPHeaders(map[string]string{
		"Authorization": "Bearer " + token,
	}))
	if err != nil {
		t.Fatal(err)
	}
	cli := mcpclient.NewClient(tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cli.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Initialize(ctx, mcpsdk.InitializeRequest{Params: mcpsdk.InitializeParams{
		ClientInfo: mcpsdk.Implementation{Name: "test", Version: "1"},
	}}); err != nil {
		t.Fatal(err)
	}
	return cli
}

func TestMCPAuthAndReadTools(t *testing.T) {
	srv, _, _, _ := testMCPServer(t)
	// Missing token must be rejected before MCP handling.
	resp, err := http.Post(srv.Endpoint(), "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	cli := mcpClientFor(t, srv.Endpoint(), "test-token")
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tools, err := cli.ListTools(ctx, mcpsdk.ListToolsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) < 5 {
		t.Fatalf("tools = %#v", tools.Tools)
	}
	res, err := cli.CallTool(ctx, mcpsdk.CallToolRequest{Params: mcpsdk.CallToolParams{
		Name: "apiz_list_requests", Arguments: map[string]any{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %#v", res)
	}
	structured, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structured = %#v", res.StructuredContent)
	}
	if structured["total"].(float64) != 1 {
		t.Fatalf("structured = %#v", structured)
	}
}

func TestMCPSendRequest(t *testing.T) {
	srv, _, _, rid := testMCPServer(t)
	cli := mcpClientFor(t, srv.Endpoint(), "test-token")
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := cli.CallTool(ctx, mcpsdk.CallToolRequest{Params: mcpsdk.CallToolParams{
		Name: "apiz_send_request", Arguments: map[string]any{"request_id": rid, "response_mode": "body"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %#v", res)
	}
	structured, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structured = %#v", res.StructuredContent)
	}
	result, _ := structured["result"].(map[string]any)
	if result["status"].(float64) != 200 || result["body"] != `{"ok":true}` {
		t.Fatalf("result = %#v", structured)
	}
}

func TestMCPPermissionDenied(t *testing.T) {
	srv, _, _, rid := testMCPServer(t)
	cfg := srv.Config()
	cfg.Permissions.Execute = false
	// Restart with execute disabled.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Stop(ctx)
	m := New(Options{Store: srv.store, Paths: srv.paths, Config: cfg})
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Stop(context.Background())
	cli := mcpClientFor(t, m.Endpoint(), cfg.Token)
	defer cli.Close()
	cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer ccancel()
	res, err := cli.CallTool(cctx, mcpsdk.CallToolRequest{Params: mcpsdk.CallToolParams{
		Name: "apiz_send_request", Arguments: map[string]any{"request_id": rid},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("expected permission error, got %#v", res)
	}
}
