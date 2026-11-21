package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestTreeCreateRenameDelete(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.Click("新建集合"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重命名") {
		t.Fatalf("rename dialog not shown: %v", tt.Texts())
	}
	root.dlgName = "Demo"
	tt.Frame()
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.tree.Collections) != 1 || root.tree.Collections[0].Name != "Demo" {
		t.Fatalf("collections = %#v", root.tree.Collections)
	}

	if err := tt.RightClick("Demo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("新建请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重命名") {
		t.Fatalf("request rename dialog not shown: %v", tt.Texts())
	}
	root.dlgName = "Req"
	tt.Frame()
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.tree.Requests) != 1 || root.tree.Requests[0].Name != "Req" {
		t.Fatalf("requests = %#v", root.tree.Requests)
	}
	if len(root.tabs) != 1 || root.tabs[0].Name != "Req" {
		t.Fatalf("tabs = %#v", root.tabs)
	}

	if err := tt.RightClick("GET Req"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("删除…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("删除确认") {
		t.Fatalf("delete dialog not shown: %v", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.tree.Requests) != 0 || len(root.tabs) != 0 {
		t.Fatalf("after delete requests=%d tabs=%d", len(root.tree.Requests), len(root.tabs))
	}
}

func TestPostmanImportExportUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	in := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(in, []byte(fixtureCollection), 0o600); err != nil {
		t.Fatal(err)
	}
	id, name, err := root.importPostmanFile(in)
	if err != nil {
		t.Fatal(err)
	}
	if name != "UI Demo" || id == "" {
		t.Fatalf("imported name=%q id=%q", name, id)
	}
	tt.Frame()
	if !tt.HasText("UI Demo") || len(root.tree.Collections) != 1 || len(root.tree.Requests) != 1 {
		t.Fatalf("tree after import = %#v texts=%v", root.tree, tt.Texts())
	}

	out := filepath.Join(t.TempDir(), "out.json")
	if err := root.exportPostmanFile(id, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	portable, err := app.ParsePostmanCollection(data)
	if err != nil {
		t.Fatal(err)
	}
	if portable.Name != "UI Demo" || len(portable.Requests) != 1 {
		t.Fatalf("exported = %#v", portable)
	}
}

const fixtureCollection = `{
  "info": {"name": "UI Demo", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
  "item": [{"name": "Ping", "request": {"method": "GET", "header": [], "url": "https://example.com/ping"}}]
}`

func TestCtrlDDeletesFocusedRequestWithConfirmation(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Req")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Req", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.Click("GET Req"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.treeFocusID != rid || root.selected != rid {
		t.Fatalf("tree focus = %q selected = %q", root.treeFocusID, root.selected)
	}
	tt.Key(ui.Ctrl, ui.KeyD)
	tt.Frame()
	if !root.dialogOpen || root.dlgKind != app.NodeRequest || root.dlgID != rid {
		t.Fatalf("delete dialog = open:%v kind:%q id:%q", root.dialogOpen, root.dlgKind, root.dlgID)
	}
	if !tt.HasText("删除确认") {
		t.Fatalf("dialog texts = %v", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.tree.Requests) != 0 || len(root.tabs) != 0 {
		t.Fatalf("after delete requests=%d tabs=%d", len(root.tree.Requests), len(root.tabs))
	}
}

func TestCtrlDRequiresTreeFocus(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Req")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Req", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.Click("GET Req"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Params"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.treeFocusID != "" {
		t.Fatalf("tree still focused: %q", root.treeFocusID)
	}
	tt.Key(ui.Ctrl, ui.KeyD)
	tt.Frame()
	if root.dialogOpen || len(root.tree.Requests) != 1 {
		t.Fatalf("Ctrl+D deleted without tree focus: dialog=%v requests=%d", root.dialogOpen, len(root.tree.Requests))
	}
}

func TestOpenAPIExportUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Export Demo")
	rid, _ := store.CreateRequest(cid, "", "Ping")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Ping", Method: "GET", URL: "https://example.com/ping?x=1"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	out := filepath.Join(t.TempDir(), "out.json")
	if err := root.exportOpenAPIFile(cid, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := app.ParseOpenAPI(string(data), "", "Export Demo", cid, &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil || parsed.Requests != 1 {
		t.Fatalf("parsed = %#v, %v", parsed, err)
	}
}

func TestHARImportUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	file := filepath.Join(t.TempDir(), "session.har")
	data := `{"log":{"version":"1.2","pages":[{"title":"HAR Demo"}],"entries":[{"request":{"method":"GET","url":"https://example.com/ping","headers":[]}}]}}`
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	id, name, err := root.importHARFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if id == "" || name != "HAR Demo" || len(root.tree.Requests) != 1 {
		t.Fatalf("imported id=%q name=%q tree=%#v", id, name, root.tree)
	}
	if !strings.Contains(root.status, "1 个请求") {
		t.Fatalf("status = %q", root.status)
	}
}
