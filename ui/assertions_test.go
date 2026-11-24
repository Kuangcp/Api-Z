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

func TestAgentAssertionsUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"search\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Agent Assert")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Agent Assert", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.Assertions = []app.Assertion{
		{Enabled: true, Source: "tool_sequence", Op: "contains", Value: "search"},
		{Enabled: true, Source: "tool_count", Op: "eq", Value: "1"},
		{Enabled: true, Source: "tokens", Path: "total", Op: "lt", Value: "100"},
		{Enabled: true, Source: "run_status", Op: "eq", Value: "finished"},
	}
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	root.session(rid).Wait()
	tt.Frame()
	if len(ed.AssertionResults) != 4 {
		t.Fatalf("results = %#v", ed.AssertionResults)
	}
	for _, r := range ed.AssertionResults {
		if !r.Pass || r.Error != "" {
			t.Fatalf("assertion failed = %#v", r)
		}
	}
	ed.RespTab = 3
	tt.Frame()
	if !tt.HasText("断言 4 / 4 通过") {
		t.Fatalf("assertion summary = %v", tt.Texts())
	}
}
