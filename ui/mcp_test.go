package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"api-z/app"
)

// mcpTestFolder creates a collection, then uses the import dialog to create an
// MCP folder. A nil window makes the catalog refresh synchronous.
func mcpTestFolder(t *testing.T, srvURL, token string) (*Root, *ui.Tester, string) {
	t.Helper()
	store, paths := collectionTestStore(t)
	if _, err := store.CreateCollection("Demo"); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	root.openMCPDialog()
	root.mcpName = "MCP Demo"
	root.mcpURL = srvURL
	root.mcpToken = token
	root.startMCPImport()
	tt.Frame()
	if root.err != "" {
		t.Fatalf("import error: %s", root.err)
	}
	if len(root.tree.Folders) != 1 {
		t.Fatalf("folders = %d", len(root.tree.Folders))
	}
	if len(root.tree.Requests) != 0 {
		t.Fatalf("catalog must not create requests: %d", len(root.tree.Requests))
	}
	return root, tt, root.tree.Folders[0].ID
}

func mcpItemByName(t *testing.T, root *Root, folderID, name string) app.MCPItem {
	t.Helper()
	for _, item := range root.mcpCatalogs[folderID].Items {
		if item.DisplayName() == name {
			return item
		}
	}
	t.Fatalf("item %q not in catalog", name)
	return app.MCPItem{}
}

func TestMCPDialogTokenIcons(t *testing.T) {
	store, paths := collectionTestStore(t)
	if _, err := store.CreateCollection("Demo"); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	root.openMCPDialog()
	root.mcpToken = "dialog-token"
	tt.Frame()
	field, ok := tt.AccessByRole(ui.RoleTextField, "访问令牌")
	if !ok || !field.Password {
		t.Fatalf("token field = %#v ok=%v", field, ok)
	}
	eye, ok := tt.Find("显示 访问令牌")
	if !ok {
		t.Fatalf("eye action missing: %v", tt.Texts())
	}
	tt.Move(eye.X+eye.W/2, eye.Y+eye.H/2)
	tt.Frame()
	tt.ClickAt(eye.X+eye.W/2, eye.Y+eye.H/2)
	tt.Frame()
	if field, _ = tt.AccessByRole(ui.RoleTextField, "访问令牌"); field.Password || field.Value != "dialog-token" {
		t.Fatalf("revealed token = %#v", field)
	}
	copyBtn, ok := tt.Find("复制 访问令牌")
	if !ok {
		t.Fatalf("copy action missing: %v", tt.Texts())
	}
	tt.Move(copyBtn.X+copyBtn.W/2, copyBtn.Y+copyBtn.H/2)
	tt.Frame()
	tt.ClickAt(copyBtn.X+copyBtn.W/2, copyBtn.Y+copyBtn.H/2)
	tt.Frame()
	if got := tt.Clipboard(); got != "dialog-token" {
		t.Fatalf("clipboard = %q", got)
	}
}

func TestMCPFolderCatalogAndCall(t *testing.T) {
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

	root, tt, folderID := mcpTestFolder(t, httpSrv.URL, "")
	if len(root.mcpCatalogs[folderID].Items) != 3 {
		t.Fatalf("catalog = %#v", root.mcpCatalogs[folderID])
	}
	if folder, ok := root.tree.Folder(folderID); !ok {
		t.Fatal("folder missing")
	} else if cfg, ok := app.FolderMCPInfo(folder.MetaJSON); !ok || cfg.ResolvedVersion == "" {
		t.Fatalf("folder mcp meta = %#v / %#v", cfg, ok)
	}
	rows := root.visibleRows()
	var leaf *treeRow
	for i := range rows {
		if rows[i].kind == rowMCPItem && rows[i].name == "echo" {
			leaf = &rows[i]
		}
	}
	if leaf == nil || leaf.folder != folderID {
		t.Fatalf("virtual leaf missing: %#v", rows)
	}

	logs := root.mcpService.Logs(mcpFolderKey(folderID))
	hasList := false
	for _, e := range logs {
		if e.Method == "tools/list" || e.Method == "server/discover" {
			hasList = true
		}
	}
	if !hasList {
		t.Fatalf("catalog protocol log = %#v", logs)
	}
	root.openMCPLog(mcpFolderKey(folderID))
	tt.Frame()
	if !tt.HasText("MCP 协议日志") {
		t.Fatalf("log modal = %v", tt.Texts())
	}
	root.mcpLogOpen = false

	item := mcpItemByName(t, root, folderID, "echo")
	root.openMCPItem(folderID, item)
	ed := root.tabs[0]
	if !ed.Virtual {
		t.Fatal("catalog leaf editor must be virtual")
	}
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
	root.session(ed.ID).Wait()
	tt.Frame()
	snap := root.session(ed.ID).Snapshot()
	if snap.Status != 200 || snap.Error != "" {
		t.Fatalf("call = status %d err %q", snap.Status, snap.Error)
	}
	if !strings.Contains(root.session(ed.ID).CopyText(), "ok") {
		t.Fatalf("response = %q", root.session(ed.ID).CopyText())
	}
	if spec, _ := root.session(ed.ID).Spec(); !strings.Contains(string(spec.Body), `"text":"hello"`) {
		t.Fatalf("sent form body = %s", spec.Body)
	}
	if len(ed.mcpMsgs) == 0 || !strings.Contains(ed.mcpMsgs[0].Summary, "ok") {
		t.Fatalf("MCP response messages = %#v", ed.mcpMsgs)
	}
	// Sending a virtual leaf must not write a request row.
	if reloaded, _ := root.store.LoadTree(); len(reloaded.Requests) != 0 {
		t.Fatalf("virtual leaf persisted %d requests", len(reloaded.Requests))
	}
	// Explicit save points are no-ops for virtual editors.
	ed.Body = `{"jsonrpc":"2.0","method":"tools/list"}`
	if err := ed.Save(); err != nil {
		t.Fatalf("virtual save: %v", err)
	}
	root.saveEditor(ed)
	if reloaded, _ := root.store.LoadTree(); len(reloaded.Requests) != 0 {
		t.Fatalf("virtual save wrote requests: %d", len(reloaded.Requests))
	}
}

func TestMCPFolderWithBearerToken(t *testing.T) {
	srv := server.NewMCPServer("Auth", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("auth-ok"), nil
	})
	inner := server.NewStreamableHTTPServer(srv)
	var sawAuth atomic.Bool
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"MCP key 无效或已删除"}}`))
			return
		}
		sawAuth.Store(true)
		inner.ServeHTTP(w, r)
	}))
	defer httpSrv.Close()

	root, tt, folderID := mcpTestFolder(t, httpSrv.URL, "secret-token")
	if !sawAuth.Load() {
		t.Fatal("refresh did not send Authorization")
	}
	folder, _ := root.tree.Folder(folderID)
	auth := app.ParseAuth(folder.MetaJSON)
	if auth.Type != "bearer" || auth.Property(auth.Bearer, "token") != "secret-token" {
		t.Fatalf("folder auth = %#v", auth)
	}
	item := mcpItemByName(t, root, folderID, "echo")
	root.openMCPItem(folderID, item)
	ed := root.tabs[0]
	tt.Frame()
	ed.send()
	root.session(ed.ID).Wait()
	tt.Frame()
	if snap := root.session(ed.ID).Snapshot(); snap.Status != 200 || snap.Error != "" {
		t.Fatalf("authorized call = %d %q", snap.Status, snap.Error)
	}
	if !strings.Contains(root.session(ed.ID).CopyText(), "auth-ok") {
		t.Fatalf("authorized response = %q", root.session(ed.ID).CopyText())
	}
}

func TestMCPFolderRefreshAuthRequiredHint(t *testing.T) {
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"unauthorized"}}`))
	}))
	defer httpSrv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	fid, _ := store.CreateFolder(cid, "", "MCP")
	_ = store.UpdateNodeMeta(app.NodeFolder, fid,
		app.SetFolderMCP("{}", app.MCPServerConfig{Endpoint: httpSrv.URL, Transport: "http"}))
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	root.refreshMCPFolderAsync(fid)
	tt.Frame()
	if !strings.Contains(root.err, "认证") || !strings.Contains(root.err, "Bearer") {
		t.Fatalf("refresh error = %q", root.err)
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
	if _, err := store.CreateCollection("Demo"); err != nil {
		t.Fatal(err)
	}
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
	folderID := root.tree.Folders[0].ID
	if _, ok := root.mcpService.Cached(mcpFolderKey(folderID)); !ok {
		t.Fatal("legacy MCP session not cached")
	}
	item := mcpItemByName(t, root, folderID, "echo")
	root.openMCPItem(folderID, item)
	ed := root.tabs[0]
	tt.Frame()
	ed.send()
	root.session(ed.ID).Wait()
	tt.Frame()
	if snap := root.session(ed.ID).Snapshot(); snap.Status != 200 || snap.Error != "" {
		t.Fatalf("legacy call = %d %q", snap.Status, snap.Error)
	}
	if err := tt.RightClick("MCP echo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("复制 cURL"); err != nil {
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

func TestMCPFolderRejectsRequestCreationAndMoveTarget(t *testing.T) {
	srv := server.NewMCPServer("Demo", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("ok"), nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	root, _, folderID := mcpTestFolder(t, httpSrv.URL, "")
	cid := root.tree.Folders[0].CollectionID
	root.err = ""
	root.createRequest(cid, folderID)
	if !strings.Contains(root.err, "不能新增普通请求") {
		t.Fatalf("create request error = %q", root.err)
	}
	if reloaded, _ := root.store.LoadTree(); len(reloaded.Requests) != 0 {
		t.Fatalf("request created inside MCP folder: %d", len(reloaded.Requests))
	}
	for _, dest := range root.moveDestinations() {
		if dest.FolderID == folderID {
			t.Fatalf("MCP folder offered as move target: %#v", dest)
		}
	}
}

func TestMCPFolderDeleteClosesVirtualTabs(t *testing.T) {
	srv := server.NewMCPServer("Demo", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("ok"), nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	root, tt, folderID := mcpTestFolder(t, httpSrv.URL, "")
	item := mcpItemByName(t, root, folderID, "echo")
	root.openMCPItem(folderID, item)
	tt.Frame()
	if len(root.tabs) != 1 || !root.tabs[0].Virtual {
		t.Fatalf("tabs = %#v", root.tabs)
	}
	id := root.tabs[0].ID
	if _, ok := root.mcpService.Cached(mcpFolderKey(folderID)); !ok {
		t.Fatal("session not cached")
	}
	if err := root.store.DeleteFolder(folderID); err != nil {
		t.Fatal(err)
	}
	root.reloadTree()
	tt.Frame()
	if len(root.tabs) != 0 {
		t.Fatalf("virtual tab survived folder delete: %#v", root.tabs)
	}
	if _, ok := root.sessions[id]; ok {
		t.Fatal("virtual session survived folder delete")
	}
	if _, ok := root.mcpCatalogs[folderID]; ok {
		t.Fatal("catalog survived folder delete")
	}
}
