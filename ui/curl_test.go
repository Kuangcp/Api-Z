package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestCurlImportUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	if err := store.UpdateNodeMeta(app.NodeCollection, cid, app.MergeAuth("", app.Auth{
		Type:   "bearer",
		Bearer: []app.AuthProperty{{Key: "token", Value: "collection-token", Type: "string"}},
	})); err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	root.reloadTree()
	root.selected = "c:" + cid
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	cmd := `curl 'https://api.test/pets?x=1' -H 'Accept: application/json' -d 'a=1'`
	id, err := root.importCurlText(cmd)
	if err != nil {
		t.Fatal(err)
	}
	root.openRequest(id)
	tt.Frame()
	tree, _ := store.LoadTree()
	req, ok := tree.Request(id)
	if !ok || req.Method != "POST" || req.URL != "https://api.test/pets?x=1" ||
		req.HeadersText != "Accept: application/json" || req.BodyText != "a=1" {
		t.Fatalf("request = %#v", req)
	}
	if got := app.ParseAuth(req.MetaJSON).Type; got != "noauth" {
		t.Fatalf("imported auth = %q, want noauth", got)
	}
	if got := tree.EffectiveAuth(req.ID).Type; got != "noauth" {
		t.Fatalf("effective auth = %q, want noauth", got)
	}
	if !tt.HasText("POST") {
		t.Fatalf("editor = %v", tt.Texts())
	}
}

func TestCurlDialog(t *testing.T) {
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
	if err := tt.ChooseMenuItem("cURL…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !root.curlOpen || !tt.HasText("导入 cURL") {
		t.Fatalf("dialog = %v", tt.Texts())
	}
	if !strings.Contains(root.curlErr, "") {
		t.Fatalf("unexpected err %q", root.curlErr)
	}
}

func TestCurlImportFromClipboardTitlebar(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	fid, _ := store.CreateFolder(cid, "", "Pets")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.selected = "f:" + fid
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/pets?x=1' -H 'Accept: application/json' -d 'a=1'`)
	if err := tt.Click("从剪贴板导入 cURL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tree, _ = store.LoadTree()
	if len(tree.Requests) != 1 {
		t.Fatalf("requests = %#v", tree.Requests)
	}
	req := tree.Requests[0]
	if req.FolderID != fid || req.Method != "POST" || req.URL != "https://api.example.com/pets?x=1" ||
		req.HeadersText != "Accept: application/json" || req.BodyText != "a=1" {
		t.Fatalf("request = %#v", req)
	}
	if len(root.tabs) != 1 || root.tabs[0].ID != req.ID {
		t.Fatalf("tabs = %#v", root.tabs)
	}
}

func TestCurlImportFromClipboardRoot(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.selected = ""
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/root'`)
	if err := tt.Click("从剪贴板导入 cURL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tree, _ = store.LoadTree()
	if len(tree.Requests) != 1 || tree.Requests[0].FolderID != "" || tree.Requests[0].CollectionID != cid {
		t.Fatalf("requests = %#v", tree.Requests)
	}
}

func TestCurlImportFromFolderContextMenu(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	fid, _ := store.CreateFolder(cid, "", "Pets")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/ctx'`)
	if err := tt.RightClick("Pets"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("解析 cURL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tree, _ = store.LoadTree()
	if len(tree.Requests) != 1 || tree.Requests[0].FolderID != fid {
		t.Fatalf("requests = %#v", tree.Requests)
	}
}

func TestCurlImportBelowSelectedRequest(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	r1, _ := store.CreateRequest(cid, "", "First")
	r2, _ := store.CreateRequest(cid, "", "Second")
	_ = store.SaveRequest(app.Request{ID: r1, Name: "First", Method: "GET", URL: "https://example.com/1"})
	_ = store.SaveRequest(app.Request{ID: r2, Name: "Second", Method: "GET", URL: "https://example.com/2"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.selected = r1
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/imported'`)
	if err := tt.Click("从剪贴板导入 cURL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tree, _ = store.LoadTree()
	var names []string
	for _, req := range tree.Requests {
		if req.CollectionID == cid && req.FolderID == "" {
			names = append(names, req.Name)
		}
	}
	if len(names) != 3 || names[0] != "First" || names[1] != "imported" || names[2] != "Second" {
		t.Fatalf("order = %v (requests %#v)", names, tree.Requests)
	}
}

func TestCurlImportMiddleClick(t *testing.T) {
	if got := defaultKeymap()["curl_import"]; got != mouseMiddleChord {
		t.Fatalf("default curl_import = %q", got)
	}
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.selected = ""
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/middle' -X POST`)
	tt.PressButton(2, 600, 400)
	tt.ReleaseButton(2, 600, 400)
	tt.Frame()
	tree, _ = store.LoadTree()
	if len(tree.Requests) != 1 {
		t.Fatalf("requests = %#v", tree.Requests)
	}
	req := tree.Requests[0]
	if req.CollectionID != cid || req.Method != "POST" || req.URL != "https://api.example.com/middle" {
		t.Fatalf("request = %#v", req)
	}
	if len(root.tabs) != 1 || root.tabs[0].ID != req.ID {
		t.Fatalf("tabs = %#v", root.tabs)
	}
}

func TestCurlImportMouseBindingRemappable(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.keymap["curl_import"] = "F2"
	root.selected = ""
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.SetClipboard(`curl 'https://api.example.com/remap'`)
	tt.PressButton(2, 600, 400)
	tt.ReleaseButton(2, 600, 400)
	tt.Frame()
	if tree, _ = store.LoadTree(); len(tree.Requests) != 0 {
		t.Fatalf("middle click should not import after remap: %#v", tree.Requests)
	}
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	tree, _ = store.LoadTree()
	if len(tree.Requests) != 1 || tree.Requests[0].CollectionID != cid || tree.Requests[0].URL != "https://api.example.com/remap" {
		t.Fatalf("requests = %#v", tree.Requests)
	}
}

func TestCurlImportRecordsMiddleMouse(t *testing.T) {
	store, paths := collectionTestStore(t)
	store.CreateCollection("Demo")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.settingsOpen = true
	root.settingsTab = settingsSectionIndex("快捷键")
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	root.keymap["curl_import"] = "F2"
	root.recording = "curl_import"
	tt.Frame()
	rect, ok := tt.Find("按下快捷键…")
	if !ok {
		t.Fatalf("recording row not shown: %v", tt.Texts())
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.PressButton(2, x, y)
	tt.ReleaseButton(2, x, y)
	tt.Frame()
	if root.recording != "" {
		t.Fatalf("still recording %q", root.recording)
	}
	if root.keymap["curl_import"] != mouseMiddleChord {
		t.Fatalf("keymap = %#v", root.keymap)
	}
	if !tt.HasText("已设置为 鼠标中键") {
		t.Fatalf("settings show %v", tt.Texts())
	}
}
