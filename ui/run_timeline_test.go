package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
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

func TestRunTimelineCache(t *testing.T) {
	runs := app.NewAgentRuns(nil)
	group := runs.BeginRequest("req-a", app.RunHint{RunID: "r"})
	root := &Root{agentRuns: runs}
	ed := &Editor{root: root, ID: "req-a"}
	snap := app.SessionSnapshot{RunID: group}

	first, ok := ed.runTimeline(snap)
	if !ok || len(first.rows) != 1 || first.rows[0].request.RequestID != "req-a" {
		t.Fatalf("first timeline = %#v", first)
	}
	second, ok := ed.runTimeline(snap)
	if !ok || second.version != first.version {
		t.Fatalf("cached timeline version = %d, want %d", second.version, first.version)
	}
	if &second.rows[0] != &first.rows[0] {
		t.Fatal("cache hit rebuilt the rows")
	}

	runs.FinishRequest("req-a", app.RunHint{RunID: "r"}, 201, 7, app.AgentMetrics{}, "ex", "")
	third, ok := ed.runTimeline(snap)
	if !ok || third.version == first.version {
		t.Fatalf("timeline version = %d, want != %d", third.version, first.version)
	}
	if got := third.rows[0].request.Status; got != 201 {
		t.Fatalf("cached status = %d, want 201", got)
	}
}

func TestSyncSessionNotifyUsesActiveTab(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	a := app.NewSession("a", paths, nil, nil)
	b := app.NewSession("b", paths, nil, nil)
	root := &Root{
		tabs:     []*Editor{{ID: "a"}, {ID: "b"}},
		active:   0,
		sessions: map[string]*app.Session{"a": a, "b": b},
	}
	root.syncSessionNotify()
	if got := a.NotifyInterval(); got != app.NotifyIntervalActive {
		t.Fatalf("active interval = %s", got)
	}
	if got := b.NotifyInterval(); got != app.NotifyIntervalBackground {
		t.Fatalf("background interval = %s", got)
	}
	root.active = 1
	root.syncSessionNotify()
	if got := a.NotifyInterval(); got != app.NotifyIntervalBackground {
		t.Fatalf("previous tab interval = %s", got)
	}
	if got := b.NotifyInterval(); got != app.NotifyIntervalActive {
		t.Fatalf("new active interval = %s", got)
	}
}

func TestRunTimelineCacheAllocs(t *testing.T) {
	runs := app.NewAgentRuns(nil)
	group := runs.BeginRequest("req-0", app.RunHint{RunID: "big"})
	steps := make([]httpclient.ToolCallRef, 5)
	for i := range steps {
		steps[i] = httpclient.ToolCallRef{ID: fmt.Sprintf("step-%d", i), Name: "tool"}
	}
	metrics := app.AgentMetrics{ToolCalls: steps}
	for i := 0; i < 200; i++ {
		id := fmt.Sprintf("req-%d", i)
		if i > 0 {
			runs.BeginRequest(id, app.RunHint{RunID: "big"})
		}
		runs.FinishRequest(id, app.RunHint{RunID: "big"}, 200, 5, metrics, "ex-"+id, "")
	}
	ed := &Editor{root: &Root{agentRuns: runs}, ID: "req-0"}
	snap := app.SessionSnapshot{RunID: group}
	first, ok := ed.runTimeline(snap)
	if !ok || len(first.rows) != 200*6 {
		t.Fatalf("rows = %d", len(first.rows))
	}
	allocs := testing.AllocsPerRun(100, func() {
		if _, ok := ed.runTimeline(snap); !ok {
			t.Fatal("cached timeline missing")
		}
	})
	if allocs != 0 {
		t.Fatalf("cache hit allocates %.1f objects per frame", allocs)
	}
}
