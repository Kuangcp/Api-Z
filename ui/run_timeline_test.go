package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestRunTimelineViewAndHistory(t *testing.T) {
	server := func(tool string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fl := w.(http.Flusher)
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_%s\",\"type\":\"function\",\"function\":{\"name\":\"%s\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n", tool, tool)
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			fl.Flush()
		}))
	}
	srvA := server("get_weather")
	defer srvA.Close()
	srvB := server("search")
	defer srvB.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	aID, _ := store.CreateRequest(cid, "", "Agent A")
	_ = store.SaveRequest(app.Request{ID: aID, Name: "Agent A", Method: "GET", URL: srvA.URL,
		HeadersText: "Accept: text/event-stream\nX-Thread-Id: T1"})
	bID, _ := store.CreateRequest(cid, "", "Agent B")
	_ = store.SaveRequest(app.Request{ID: bID, Name: "Agent B", Method: "GET", URL: srvB.URL,
		HeadersText: "Accept: text/event-stream\nX-Thread-Id: T1"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)

	root.openRequest(aID)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(aID).Wait()
	root.openRequest(bID)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(bID).Wait()

	root.openRequest(aID)
	tt.Frame()
	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Run"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"Thread T1", "Agent A", "Agent B", "get_weather", "search", "Token 5/2 (7)"} {
		if !tt.HasText(text) {
			t.Fatalf("run view missing %q: %v", text, tt.Texts())
		}
	}
	if err := tt.Click("跳转 search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed := root.activeEditor(); ed.ID != bID || ed.StreamMode != 2 || ed.aguiFocus != "call_search" {
		t.Fatalf("step jump = id:%s mode:%d focus:%q", ed.ID, ed.StreamMode, ed.aguiFocus)
	}
	if !tt.HasText("search") {
		t.Fatalf("step jump target missing: %v", tt.Texts())
	}
	root.openRequest(aID)
	tt.Frame()

	exchanges, err := store.ListExchangesByRun("thread:T1")
	if err != nil || len(exchanges) != 2 {
		t.Fatalf("run exchanges = %#v err = %v", exchanges, err)
	}
	var aExchange app.Exchange
	for _, ex := range exchanges {
		if ex.RequestID == aID {
			aExchange = ex
		}
	}
	if aExchange.HARPath == "" {
		t.Fatal("missing A exchange")
	}
	steps, err := store.ListRunSteps("thread:T1")
	if err != nil || len(steps) != 2 {
		t.Fatalf("run steps = %#v err = %v", steps, err)
	}
	ed := root.activeEditor()
	ed.openHistory(aExchange.HARPath)
	ed.histStreamMode = 3
	tt.Frame()
	for _, text := range []string{"Thread T1", "Agent A", "Agent B", "历史步骤可跳转", "get_weather", "search"} {
		if !tt.HasText(text) {
			t.Fatalf("history run view missing %q: %v", text, tt.Texts())
		}
	}
	if err := tt.Click("跳转 search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed := root.activeEditor(); ed.ID != bID || ed.histStreamMode != 2 || ed.aguiFocus != "call_search" {
		t.Fatalf("history step jump = id:%s mode:%d focus:%q", ed.ID, ed.histStreamMode, ed.aguiFocus)
	}
	if !tt.HasText("search") {
		t.Fatalf("history step target missing: %v", tt.Texts())
	}
}
