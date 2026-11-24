package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

const uiOpenAPIFixture = `{
  "openapi": "3.0.0",
  "info": {"title": "Demo"},
  "servers": [{"url": "http://api.test"}],
  "paths": {
    "/pets/{id}": {"get": {"tags": ["Pets"], "summary": "Get Pet"}},
    "/health": {"get": {"summary": "Health"}}
  }
}`

func TestOpenAPIImportAndRefreshUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, uiOpenAPIFixture)
	}))
	defer srv.Close()

	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	id, stats, err := root.importOpenAPIText(uiOpenAPIFixture, srv.URL, "Demo", &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Added != 2 || stats.Folders != 2 {
		t.Fatalf("stats = %#v", stats)
	}
	root.reloadTree()
	root.expanded["c:"+id] = true
	for _, f := range root.tree.Folders {
		root.expanded["f:"+f.ID] = true
	}
	tt.Frame()
	if !tt.HasText("Demo") || !tt.HasText("Pets") || !tt.HasText("Get Pet") {
		t.Fatalf("tree = %v", tt.Texts())
	}

	// Local edits survive refresh.
	tree, _ := store.LoadTree()
	var req app.Request
	for _, r := range tree.Requests {
		if r.Name == "Get Pet" {
			req = r
		}
	}
	req.URL = "http://local/edited"
	if err := store.SaveRequest(req); err != nil {
		t.Fatal(err)
	}
	root.refreshOpenAPIAsync(id)
	tt.Frame()
	if !tt.HasText("OpenAPI 已刷新：新增") {
		t.Fatalf("missing refresh toast: %v", tt.Texts())
	}
	tree, _ = store.LoadTree()
	for _, r := range tree.Requests {
		if r.ID == req.ID && r.URL != "http://local/edited" {
			t.Fatalf("refresh overwrote URL: %#v", r)
		}
	}
	if source, _ := app.CollectionOpenAPIInfo(tree.Collections[0].MetaJSON); source != srv.URL {
		t.Fatalf("source = %q", source)
	}
}

func TestOpenAPIRefreshFailureToast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, uiOpenAPIFixture)
	}))
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	id, _, err := root.importOpenAPIText(uiOpenAPIFixture, srv.URL, "Demo", &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil {
		t.Fatal(err)
	}
	root.reloadTree()
	srv.Close()

	root.refreshOpenAPIAsync(id)
	tt.Frame()
	if !tt.HasText("OpenAPI 刷新失败:") {
		t.Fatalf("missing failure toast: %v", tt.Texts())
	}
	if root.toastMsg != "" {
		t.Fatalf("toast not consumed: %q", root.toastMsg)
	}
}

func TestOpenAPIImportDialog(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("导入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("OpenAPI…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !root.openAPIOpen || !tt.HasText("导入 OpenAPI") || !tt.HasText("OpenAPI 地址") {
		t.Fatalf("dialog = %v", tt.Texts())
	}
	if !strings.Contains(root.openAPIName, "新集合") {
		t.Fatalf("default name = %q", root.openAPIName)
	}
}

func TestOpenAPIRefreshKeepsEditorEditsAndMeta(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, uiOpenAPIFixture)
	}))
	defer srv.Close()

	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	id, _, err := root.importOpenAPIText(uiOpenAPIFixture, srv.URL, "Demo", &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil {
		t.Fatal(err)
	}
	root.reloadTree()
	var req app.Request
	for _, r := range root.tree.Requests {
		if r.Name == "Get Pet" {
			req = r
		}
	}
	if req.ID == "" {
		t.Fatal("Get Pet not imported")
	}
	root.openRequest(req.ID)
	ed := root.tabs[0]
	staleMeta := ed.MetaJSON
	ed.URL = "http://api.test/pets/42"
	ed.Dirty = true

	root.refreshOpenAPIAsync(id)
	if len(root.tree.Requests) != 2 {
		t.Fatalf("requests = %d, want 2 (no server copy)", len(root.tree.Requests))
	}
	if ed.URL != "http://api.test/pets/42" || ed.Dirty {
		t.Fatalf("editor after refresh = url %q dirty %v", ed.URL, ed.Dirty)
	}
	if root.selected != req.ID {
		t.Fatalf("selection after refresh = %q, want %q", root.selected, req.ID)
	}
	if !strings.Contains(ed.MetaJSON, `"syncKey":"GET /pets/{}"`) {
		t.Fatalf("editor meta = %s", ed.MetaJSON)
	}

	// Simulate an autosave snapshot captured before the refresh.
	ed.MetaJSON = staleMeta
	ed.Headers = "X-Local: 1"
	ed.Dirty = true
	if err := ed.saveNow(); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetRequest(req.ID)
	if err != nil || !ok {
		t.Fatalf("get request: %v %v", ok, err)
	}
	if !strings.Contains(got.MetaJSON, `"syncKey":"GET /pets/{}"`) {
		t.Fatalf("stale autosave removed openapi meta: %s", got.MetaJSON)
	}
	if got.HeadersText != "X-Local: 1" {
		t.Fatalf("header edit lost: %q", got.HeadersText)
	}
}

func TestOpenAPIRefreshUpdatesCleanEditorAndAddsEndpoint(t *testing.T) {
	initial := uiOpenAPIFixture
	updated := `{
	  "openapi": "3.0.0",
	  "info": {"title": "Demo"},
	  "servers": [{"url": "http://api.test"}],
	  "paths": {
	    "/pets/{id}": {"get": {"tags": ["Pets"], "summary": "Get Pet v2"}},
	    "/new": {"post": {"tags": ["New"], "summary": "New Endpoint"}}
	  }
	}`
	current := initial
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, current)
	}))
	defer srv.Close()
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	id, _, err := root.importOpenAPIText(initial, srv.URL, "Demo", &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil {
		t.Fatal(err)
	}
	root.reloadTree()
	var req app.Request
	for _, r := range root.tree.Requests {
		if r.Name == "Get Pet" {
			req = r
		}
	}
	req.URL = "http://local/pets/42"
	req.HeadersText = "X-Local: 1"
	req.BodyText = `{"local":true}`
	if err := store.SaveRequest(req); err != nil {
		t.Fatal(err)
	}
	root.reloadTree()
	root.openRequest(req.ID)
	ed := root.tabs[0]
	current = updated
	root.refreshOpenAPIAsync(id)
	tree, _ := store.LoadTree()
	if len(tree.Requests) != 3 {
		t.Fatalf("requests after add = %d, want 3", len(tree.Requests))
	}
	if ed.Name != "Get Pet v2" {
		t.Fatalf("clean editor name = %q", ed.Name)
	}
	if ed.URL != "http://local/pets/42" || ed.Headers != "X-Local: 1" || ed.Body != `{"local":true}` {
		t.Fatalf("local fields lost: %#v", ed)
	}
	foundNew := false
	for _, r := range root.tree.Requests {
		if r.Name == "New Endpoint" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("new endpoint missing from tree: %#v", root.tree.Requests)
	}
}
