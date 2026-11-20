package mcp

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	mcpsdk "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func TestSessionCatalogHTTP(t *testing.T) {
	srv := server.NewMCPServer("Demo", "1.0.0",
		server.WithToolCapabilities(false),
		server.WithResourceCapabilities(false, false),
		server.WithPromptCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo", mcpsdk.WithDescription("Echo"), mcpsdk.WithString("text", mcpsdk.Required())),
		func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return mcpsdk.NewToolResultText("ok"), nil
		})
	srv.AddResource(mcpsdk.NewResource("file:///demo.txt", "demo", mcpsdk.WithMIMEType("text/plain")),
		func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
			return []mcpsdk.ResourceContents{mcpsdk.TextResourceContents{URI: "file:///demo.txt", MIMEType: "text/plain", Text: "hi"}}, nil
		})
	srv.AddResourceTemplate(mcpsdk.NewResourceTemplate("file:///{path}", "file"), func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
		return []mcpsdk.ResourceContents{}, nil
	})
	srv.AddPrompt(mcpsdk.NewPrompt("summarize", mcpsdk.WithPromptDescription("Summarize")),
		func(ctx context.Context, req mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
			return &mcpsdk.GetPromptResult{}, nil
		})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sess, err := NewSession(ctx, Config{Endpoint: httpSrv.URL, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if sess.ProtocolVersion() == "" || sess.ServerInfo().Name != "Demo" {
		t.Fatalf("session = version %q info %#v", sess.ProtocolVersion(), sess.ServerInfo())
	}
	cat, err := sess.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) != 4 {
		t.Fatalf("items = %#v", cat.Items)
	}
	seen := map[Kind]bool{}
	for _, item := range cat.Items {
		seen[item.Kind] = true
		if item.Kind == KindTool {
			if item.Identity != "echo" || len(item.Schema) == 0 {
				t.Fatalf("tool = %#v", item)
			}
		}
	}
	if !seen[KindTool] || !seen[KindResource] || !seen[KindResourceTemplate] || !seen[KindPrompt] {
		t.Fatalf("missing kinds: %#v", seen)
	}
}
