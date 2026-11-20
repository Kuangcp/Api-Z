package ui

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"api-z/app"
)

func TestMCPImportCatalogAndCall(t *testing.T) {
	srv := server.NewMCPServer("Demo", "1.0.0",
		server.WithToolCapabilities(false),
		server.WithResourceCapabilities(false, false),
		server.WithPromptCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo", mcpsdk.WithDescription("Echo"), mcpsdk.WithString("text", mcpsdk.Required())),
		func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return mcpsdk.NewToolResultText("ok"), nil
		})
	srv.AddResource(mcpsdk.NewResource("file:///a", "a"), func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
		return []mcpsdk.ResourceContents{}, nil
	})
	srv.AddPrompt(mcpsdk.NewPrompt("sum"), func(ctx context.Context, req mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{}, nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	root.openMCPDialog()
	root.mcpName = "MCP Demo"
	root.mcpURL = httpSrv.URL
	root.startMCPImport()
	tt.Frame()
	if root.err != "" {
		t.Fatalf("import error: %s", root.err)
	}
	if len(root.tree.Collections) != 1 || len(root.tree.Folders) != 3 || len(root.tree.Requests) != 3 {
		t.Fatalf("tree = collections %d folders %d requests %d", len(root.tree.Collections), len(root.tree.Folders), len(root.tree.Requests))
	}
	var toolReq app.Request
	for _, req := range root.tree.Requests {
		if req.Name == "echo" {
			toolReq = req
		}
	}
	if toolReq.ID == "" || toolReq.Method != "MCP" || !strings.Contains(toolReq.MetaJSON, `"syncKey":"tool:echo"`) {
		t.Fatalf("tool = %#v", toolReq)
	}
	logs := root.mcpService.Logs(toolReq.CollectionID)
	if len(logs) == 0 {
		t.Fatal("MCP protocol log empty after catalog")
	}
	hasList := false
	for _, e := range logs {
		if e.Method == "tools/list" || e.Method == "server/discover" {
			hasList = true
		}
	}
	if !hasList {
		t.Fatalf("catalog protocol log = %#v", logs)
	}
	root.openMCPLog(toolReq.CollectionID)
	tt.Frame()
	if !tt.HasText("MCP 协议日志") {
		t.Fatalf("log modal = %v", tt.Texts())
	}
	root.mcpLogOpen = false
	root.openRequest(toolReq.ID)
	ed := root.tabs[0]
	tt.Frame()
	if len(ed.mcpForm.Fields) != 1 || ed.mcpForm.Fields[0].Name != "text" {
		t.Fatalf("form fields = %#v", ed.mcpForm.Fields)
	}
	ed.mcpForm.Fields[0].Value = "hello"
	ed.applyMCPForm()
	if !strings.Contains(ed.Body, `"text": "hello"`) {
		t.Fatalf("form body = %s", ed.Body)
	}
	ed.send()
	root.session(toolReq.ID).Wait()
	tt.Frame()
	snap := root.session(toolReq.ID).Snapshot()
	if snap.Status != 200 || snap.Error != "" {
		t.Fatalf("call = status %d err %q", snap.Status, snap.Error)
	}
	if !strings.Contains(root.session(toolReq.ID).CopyText(), "ok") {
		t.Fatalf("response = %q", root.session(toolReq.ID).CopyText())
	}
	if spec, _ := root.session(toolReq.ID).Spec(); !strings.Contains(string(spec.Body), `"text":"hello"`) {
		t.Fatalf("sent form body = %s", spec.Body)
	}
	if len(ed.mcpMsgs) == 0 || !strings.Contains(ed.mcpMsgs[0].Summary, "ok") {
		t.Fatalf("MCP response messages = %#v body=%q", ed.mcpMsgs, root.session(toolReq.ID).CopyText())
	}
	if err := tt.Click("结果"); err != nil {
		t.Fatalf("click MCP result: %v", err)
	}
	tt.Frame()
	if ed.mcpMsgEd == nil || !strings.Contains(ed.mcpMsgEd.Buffer.String(), `"ok"`) {
		t.Fatalf("MCP result detail = %v", ed.mcpMsgEd)
	}
	spec, ok := root.session(toolReq.ID).Spec()
	if !ok || spec.Method != "POST" {
		t.Fatalf("spec = %#v", spec)
	}
	hasCall := false
	for _, e := range root.mcpService.Logs(toolReq.CollectionID) {
		if e.Method == "tools/call" {
			hasCall = true
		}
	}
	if !hasCall {
		t.Fatal("raw MCP call missing from protocol log")
	}
}

func TestMCPLegacySessionCallAndCurl(t *testing.T) {
	srv := server.NewMCPServer("Legacy", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("legacy-ok"), nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	root.openMCPDialog()
	root.mcpName = "MCP Legacy"
	root.mcpURL = httpSrv.URL
	root.mcpProtocol = "2025-11-25"
	root.startMCPImport()
	tt.Frame()
	if root.err != "" {
		t.Fatalf("import error: %s", root.err)
	}
	var req app.Request
	for _, r := range root.tree.Requests {
		if r.Name == "echo" {
			req = r
		}
	}
	root.openRequest(req.ID)
	ed := root.tabs[0]
	tt.Frame()
	if _, ok := root.mcpService.Cached(req.CollectionID); !ok {
		t.Fatal("legacy MCP session not cached")
	}
	ed.send()
	root.session(req.ID).Wait()
	tt.Frame()
	if snap := root.session(req.ID).Snapshot(); snap.Status != 200 || snap.Error != "" {
		t.Fatalf("legacy call = %d %q", snap.Status, snap.Error)
	}
	if err := tt.Click("复制 cURL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := tt.Clipboard()
	for _, want := range []string{"curl -X POST", "Mcp-Protocol-Version: 2025-11-25", "Mcp-Session-Id:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("cURL = %q, want %q", got, want)
		}
	}
}

func TestManualMCPRequest(t *testing.T) {
	srv := server.NewMCPServer("Manual", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("manual-ok"), nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Manual")
	rid, _ := store.CreateRequest(cid, "", "Manual MCP")
	body := `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`
	_ = store.SaveRequest(app.Request{
		ID: rid, Name: "Manual MCP", Method: "MCP", URL: httpSrv.URL,
		HeadersText: "Content-Type: application/json", BodyText: body,
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	root.session(rid).Wait()
	tt.Frame()
	if snap := root.session(rid).Snapshot(); snap.Status != 200 || snap.Error != "" {
		t.Fatalf("manual MCP call = %d %q", snap.Status, snap.Error)
	}
	if !strings.Contains(root.session(rid).CopyText(), "manual-ok") {
		t.Fatalf("manual response = %q", root.session(rid).CopyText())
	}
	if len(ed.mcpMsgs) == 0 {
		t.Fatal("manual MCP response timeline empty")
	}
	if !tt.HasText("MCP") || !tt.HasText("Raw") {
		t.Fatalf("MCP response toggle missing: %v", tt.Texts())
	}
}
