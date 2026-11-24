package ui

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"api-z/app"
)

func TestCollectionSettingsDialog(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	_ = store.UpdateNodeMeta(app.NodeCollection, cid,
		`{"color":"#123456","openapi":{"sourceUrl":"https://example.com/v3/api-docs","baseUrl":"https://api.example.com","root":{"mode":"baseUrl"}}}`)
	_ = store.SaveEnvironments(app.EnvState{Version: 1, ActiveEnvironmentID: "e1", Environments: []app.Environment{{
		ID: "e1", Name: "Local", Tag: "Local", Variables: []app.EnvVariable{{Key: "host", Value: "http://localhost"}},
	}}})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("Demo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("设置…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("集合设置") || !tt.HasText("认证 (Auth)") || !tt.HasText("OpenAPI") {
		t.Fatalf("settings dialog = %v", tt.Texts())
	}
	if root.nodeSettingsSource != "https://example.com/v3/api-docs" || len(root.nodeSettingsAuth.Bearer) != 0 {
		t.Fatalf("draft = %#v source=%q", root.nodeSettingsAuth, root.nodeSettingsSource)
	}

	root.nodeSettingsAuth = app.Auth{Type: "bearer", Bearer: []app.AuthProperty{{Key: "token", Value: "secret", Type: "string"}}}
	tt.Frame()
	if !tt.HasText("显示 Token") || !tt.HasText("复制 Token") {
		t.Fatalf("collection token actions missing: %v", tt.Texts())
	}
	root.nodeSettingsSource = "localhost:8080/v3/api-docs"
	root.nodeSettingsRootMode = 1
	root.nodeSettingsEnvKey = "host"
	root.saveNodeSettings()
	if root.nodeSettingsOpen {
		t.Fatal("settings still open")
	}
	tree, _ = store.LoadTree()
	col, ok := tree.Collection(cid)
	if !ok {
		t.Fatal("collection missing")
	}
	auth := app.ParseAuth(col.MetaJSON)
	if auth.Type != "bearer" || authValue(auth.Bearer, "token") != "secret" {
		t.Fatalf("saved auth = %#v", auth)
	}
	source, oaRoot := app.CollectionOpenAPIInfo(col.MetaJSON)
	if source != "localhost:8080/v3/api-docs" || oaRoot == nil || oaRoot.Mode != app.OpenAPIRootEnv || oaRoot.EnvKey != "host" {
		t.Fatalf("openapi = %q %#v", source, oaRoot)
	}
	if !strings.Contains(col.MetaJSON, `"color":"#123456"`) {
		t.Fatalf("color lost: %s", col.MetaJSON)
	}
}

func TestFolderMCPBindingSettings(t *testing.T) {
	srv := server.NewMCPServer("Folder", "1.0.0", server.WithToolCapabilities(false))
	srv.AddTool(mcpsdk.NewTool("echo"), func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		return mcpsdk.NewToolResultText("ok"), nil
	})
	httpSrv := httptest.NewServer(server.NewStreamableHTTPServer(srv))
	defer httpSrv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("MCP")
	fid, _ := store.CreateFolder(cid, "", "DrugStat")
	cfg := app.MCPServerConfig{Endpoint: "http://localhost:9999/mcp", Transport: "http", Protocol: "2026-07-28"}
	_ = store.UpdateNodeMeta(app.NodeFolder, fid, app.SetFolderMCP("{}", cfg))
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("DrugStat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("设置…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("文件夹设置") || !tt.HasText("MCP") || !tt.HasText("认证 (Auth)") {
		t.Fatalf("folder settings = %v", tt.Texts())
	}
	if root.nodeSettingsMCPEndpoint != cfg.Endpoint || root.nodeSettingsMCPProtocol != "2026-07-28" {
		t.Fatalf("mcp draft = %q / %q", root.nodeSettingsMCPEndpoint, root.nodeSettingsMCPProtocol)
	}
	// Saving a live endpoint rebuilds the session and refreshes the catalog.
	root.nodeSettingsMCPEndpoint = httpSrv.URL
	root.nodeSettingsMCPProtocol = "自动"
	root.saveNodeSettings()
	if root.err != "" {
		t.Fatalf("refresh error = %q", root.err)
	}
	if items := root.mcpCatalogs[fid].Items; len(items) != 1 || items[0].DisplayName() != "echo" {
		t.Fatalf("catalog after settings save = %#v", items)
	}
	if leaves := len(root.visibleRows()); leaves == 0 {
		t.Fatal("virtual leaves missing after settings refresh")
	}
	root.openNodeSettings(app.NodeFolder, fid)
	root.nodeSettingsMCPEndpoint = ""
	root.nodeSettingsMCPProtocol = "自动"
	root.saveNodeSettings()
	tree, _ = store.LoadTree()
	folder, _ := tree.Folder(fid)
	if cfg2, ok := app.FolderMCPInfo(folder.MetaJSON); ok || cfg2.Endpoint != "" {
		t.Fatalf("MCP binding not removed: %#v", cfg2)
	}
	if _, ok := root.mcpCatalogs[fid]; ok {
		t.Fatal("catalog kept after unbind")
	}
}

func TestFolderDescriptionAndAuthIcons(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	fid, _ := store.CreateFolder(cid, "", "DrugStat")
	meta := app.SetFolderMCP("{}", app.MCPServerConfig{Endpoint: "http://localhost:9999/mcp", Transport: "http"})
	meta = app.MergeAuth(meta, app.Auth{Type: "bearer", Bearer: []app.AuthProperty{{Key: "token", Value: "secret", Type: "string"}}})
	meta = app.SetFolderDescription(meta, "药物统计 MCP：先 resolve_entity 再查管线")
	if err := store.UpdateNodeMeta(app.NodeFolder, fid, meta); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	rect, ok := tt.Find("DrugStat")
	if !ok {
		t.Fatalf("folder row missing: %v", tt.Texts())
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("药物统计 MCP：先 resolve_entity 再查管线") {
		t.Fatalf("folder description tooltip missing: %v", tt.Texts())
	}

	root.openNodeSettings(app.NodeFolder, fid)
	tt.Frame()
	field, ok := tt.AccessByRole(ui.RoleTextField, "Token")
	if !ok || !field.Password || field.Value == "secret" {
		t.Fatalf("token field = %#v ok=%v", field, ok)
	}
	eye, ok := tt.Find("显示 Token")
	if !ok {
		t.Fatalf("eye action missing: %v", tt.Texts())
	}
	// The pointer must move onto the modal before it takes clicks in the
	// headless tester.
	tt.Move(eye.X+eye.W/2, eye.Y+eye.H/2)
	tt.Frame()
	tt.ClickAt(eye.X+eye.W/2, eye.Y+eye.H/2)
	tt.Frame()
	field, _ = tt.AccessByRole(ui.RoleTextField, "Token")
	if field.Password || field.Value != "secret" {
		t.Fatalf("revealed token = %#v", field)
	}
	if err := tt.Click("复制 Token"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "secret" {
		t.Fatalf("clipboard = %q", got)
	}

	if err := tt.Click("说明"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("文件夹说明") {
		t.Fatalf("description tab missing: %v", tt.Texts())
	}
	root.nodeSettingsDesc = "更新后的说明"
	root.saveNodeSettings()
	tree, _ = store.LoadTree()
	folder, _ := tree.Folder(fid)
	if got := app.FolderDescription(folder.MetaJSON); got != "更新后的说明" {
		t.Fatalf("saved description = %q", got)
	}
}
