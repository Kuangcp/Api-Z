package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestResponseAssertionsUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"id":7}`)
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Assert")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Assert", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.Assertions = []app.Assertion{
		{Enabled: true, Source: "status", Op: "eq", Value: "200"},
		{Enabled: true, Source: "jsonpath", Path: "$.id", Op: "eq", Value: "7"},
	}
	ed.Extractions = []app.Extraction{{Enabled: true, Source: "jsonpath", Path: "$.id", Name: "id"}}
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	root.session(rid).Wait()
	tt.Frame()
	if len(ed.AssertionResults) != 2 {
		t.Fatalf("results = %#v", ed.AssertionResults)
	}
	if len(ed.ExtractionResults) != 1 || ed.ExtractionResults[0].Value != "7" {
		t.Fatalf("extractions = %#v", ed.ExtractionResults)
	}
	ed.SchemaResult = app.SchemaValidation{Checked: true, Pass: true}
	for _, r := range ed.AssertionResults {
		if !r.Pass {
			t.Fatalf("assertion failed = %#v", r)
		}
	}
	ed.RespTab = 3
	tt.Frame()
	if !tt.HasText("断言 2 / 2 通过") || !tt.HasText("提取 1 / 1 成功") || !tt.HasText("{{id}} = 7") || !tt.HasText("Schema ✓") {
		t.Fatalf("assertion tab = %v", tt.Texts())
	}
	ed.RespTab = 0
	if err := tt.Click("断言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("添加断言") || !tt.HasText("JSONPath") {
		t.Fatalf("request assertion editor = %v", tt.Texts())
	}
}
