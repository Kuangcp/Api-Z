package ui

import (
	"testing"

	"api-z/app"
)

func TestEditorSaveNow(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]

	ed.URL = "https://example.com/b"
	ed.Dirty = true
	if err := ed.saveNow(); err != nil {
		t.Fatal(err)
	}
	if ed.Dirty {
		t.Fatal("dirty after save")
	}
	got, ok, err := store.GetRequest(rid)
	if err != nil || !ok || got.URL != "https://example.com/b" {
		t.Fatalf("saved request = %#v, %v, %v", got, ok, err)
	}

	// An older snapshot must not overwrite a newer one.
	ed.URL = "https://example.com/c"
	old, oldGen := ed.snapshotRequest()
	ed.URL = "https://example.com/d"
	newReq, newGen := ed.snapshotRequest()
	if err := ed.writeSnapshot(old, oldGen); err != nil {
		t.Fatal(err)
	}
	if err := ed.writeSnapshot(newReq, newGen); err != nil {
		t.Fatal(err)
	}
	got, _, _ = store.GetRequest(rid)
	if got.URL != "https://example.com/d" {
		t.Fatalf("stale save won: %q", got.URL)
	}
}

func TestSaveWhenSwitchingRequest(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	a, _ := store.CreateRequest(cid, "", "Alpha")
	b, _ := store.CreateRequest(cid, "", "Beta")
	_ = store.SaveRequest(app.Request{ID: a, Name: "Alpha", Method: "GET", URL: "https://example.com/a"})
	_ = store.SaveRequest(app.Request{ID: b, Name: "Beta", Method: "GET", URL: "https://example.com/b"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(a)
	ed := root.tabs[0]
	ed.URL = "https://example.com/a-edited"
	ed.Name = "Alpha Edited"
	ed.Dirty = true
	root.openRequest(b)
	if ed.Dirty {
		t.Fatal("previous editor still dirty after switching")
	}
	got, ok, err := store.GetRequest(a)
	if err != nil || !ok || got.URL != "https://example.com/a-edited" || got.Name != "Alpha Edited" {
		t.Fatalf("saved previous request = %#v, %v, %v", got, ok, err)
	}
}

func TestEditorCasesSaveAndApply(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.URL = "https://example.com/b"
	ed.Headers = "X-Test: 1"
	ed.Cases = append(ed.Cases, ed.captureCase("alt"))
	ed.Dirty = true
	if err := ed.saveNow(); err != nil {
		t.Fatal(err)
	}
	got, _, _ := store.GetRequest(rid)
	cases := app.ParseCases(got.MetaJSON)
	if len(cases) != 1 || cases[0].Name != "alt" || cases[0].URL != "https://example.com/b" {
		t.Fatalf("cases = %#v", cases)
	}
	ed.URL = "https://example.com/c"
	ed.applyCase(cases[0])
	if ed.URL != "https://example.com/b" || ed.Headers != "X-Test: 1" || !ed.Dirty {
		t.Fatalf("applied editor = %#v", ed)
	}
}

func TestSaveEditorRefreshesTreeRow(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.Name = "Renamed"
	ed.Method = "POST"
	ed.URL = "https://example.com/b"
	ed.Dirty = true
	root.saveEditor(ed)
	req, ok := root.tree.Request(rid)
	if !ok || req.Name != "Renamed" || req.Method != "POST" || req.URL != "https://example.com/b" {
		t.Fatalf("tree row = %#v, %v", req, ok)
	}
	if ed.UpdatedAt == 0 {
		t.Fatal("editor updated_at not refreshed")
	}
}

func TestReloadTreeReconcilesCleanEditor(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Remote", Method: "PUT", URL: "https://example.com/remote"})
	root.reloadTree()
	if ed.Name != "Remote" || ed.Method != "PUT" || ed.URL != "https://example.com/remote" {
		t.Fatalf("clean editor not reconciled: %#v", ed)
	}

	ed.Name = "Local"
	ed.Dirty = true
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Remote 2", Method: "PUT", URL: "https://example.com/two"})
	root.reloadTree()
	if ed.Name != "Local" {
		t.Fatalf("dirty editor overwritten: %#v", ed)
	}
}
