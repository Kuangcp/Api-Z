package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestJSONTreeResponseView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"a":1,"b":{"c":2},"arr":[1,2]}`)
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "JSON")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "JSON", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	root.session(rid).Wait()
	tt.Frame()
	if !ed.jsonOpen {
		t.Fatal("JSON view did not auto-open")
	}
	ed.jsonTreeMode = 1
	tt.Frame()
	if !tt.HasText("root") || !tt.HasText("a") || !tt.HasText("arr") {
		t.Fatalf("tree texts = %v", tt.Texts())
	}
	ed.jsonTreeExpanded["/b"] = true
	ed.rebuildJSONTreeRows()
	tt.Frame()
	if !tt.HasText("c") {
		t.Fatalf("expanded tree = %v", tt.Texts())
	}
	ed.expandAllJSONTree(true)
	if len(ed.jsonTreeRows) < 7 {
		t.Fatalf("all expanded rows = %#v", ed.jsonTreeRows)
	}
}

func TestBuildJSONTreeTruncationLimit(t *testing.T) {
	root, truncated, err := buildJSONTree([]byte(`{"a":{"b":{"c":1}}}`))
	if err != nil || root == nil || truncated {
		t.Fatalf("tree = %v %v %v", root, truncated, err)
	}
	ed := &Editor{jsonTreeRoot: root, jsonTreeExpanded: map[string]bool{"": true}}
	ed.rebuildJSONTreeRows()
	if len(ed.jsonTreeRows) < 2 {
		t.Fatalf("rows = %#v", ed.jsonTreeRows)
	}
}
