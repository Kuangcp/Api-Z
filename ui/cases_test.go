package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestRequestCasesUI(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("用例"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("保存当前为用例") {
		t.Fatalf("cases pane not shown: %v", tt.Texts())
	}
	if err := tt.Click("保存当前为用例"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(ed.Cases) != 1 || ed.Cases[0].Name != "用例 1" {
		t.Fatalf("cases = %#v", ed.Cases)
	}
	ed.URL = "https://example.com/changed"
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed.URL != "https://example.com/a" {
		t.Fatalf("apply did not restore URL: %q", ed.URL)
	}
}
