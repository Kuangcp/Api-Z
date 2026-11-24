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

func TestOpenAINativeChatAGUIView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"reasoning_content\":\"先查天气。\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"我来看看。\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"{\\\"city\\\":\\\"Paris\\\"}\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Agent")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Agent", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("AGUI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	snap := root.session(rid).AguiSnapshot()
	if len(snap.Messages) != 3 {
		t.Fatalf("messages = %d: %#v", len(snap.Messages), snap.Messages)
	}
	if !tt.HasText("思考") || !tt.HasText("get_weather") || !tt.HasText("call_1") || !tt.HasText("我来看看。") {
		t.Fatalf("native AGUI view = %v", tt.Texts())
	}

	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	ed.openHistory(list[0].HARPath)
	ed.histStreamMode = 2
	tt.Frame()
	kinds := map[httpclient.AguiKind]bool{}
	for _, row := range ed.histAguiRows {
		kinds[row.kind] = true
	}
	if !kinds[httpclient.AguiReasoning] || !kinds[httpclient.AguiToolCall] || !kinds[httpclient.AguiText] {
		t.Fatalf("history kinds = %v", kinds)
	}
	if !tt.HasText("get_weather") || !tt.HasText("先查天气。") {
		t.Fatalf("history native AGUI view = %v", tt.Texts())
	}
}

func TestToolResultFromNextRequestUpdatesToolCard(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"我来看看。\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{\\\"city\\\":\\\"Paris\\\"}\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":3,\"total_tokens\":15}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srvB.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	aID, _ := store.CreateRequest(cid, "", "Agent A")
	_ = store.SaveRequest(app.Request{
		ID: aID, Name: "Agent A", Method: "GET", URL: srvA.URL,
		HeadersText: "Accept: text/event-stream",
	})
	bID, _ := store.CreateRequest(cid, "", "Agent B")
	_ = store.SaveRequest(app.Request{
		ID: bID, Name: "Agent B", Method: "POST", URL: srvB.URL,
		HeadersText: "Content-Type: application/json",
		BodyText:    `{"messages":[{"role":"tool","tool_call_id":"call_1","content":"22C"}]}`,
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)

	root.openRequest(aID)
	edA := root.activeEditor()
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(aID).Wait()
	if got := root.session(aID).Snapshot().Usage; got.PromptTokens != 12 || got.CompletionTokens != 3 || got.TotalTokens != 15 {
		t.Fatalf("live usage = %#v", got)
	}

	root.openRequest(bID)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(bID).Wait()

	snap := root.session(aID).AguiSnapshot()
	var tool httpclient.AguiMessage
	found := false
	for _, msg := range snap.Messages {
		if msg.Kind == httpclient.AguiToolCall && msg.ToolCallID == "call_1" {
			tool, found = msg, true
			break
		}
	}
	if !found {
		t.Fatalf("tool call missing: %#v", snap.Messages)
	}
	if tool.Result != "22C" || !tool.Complete {
		t.Fatalf("tool result not attached: %#v", tool)
	}

	root.openRequest(aID)
	tt.Frame()
	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("AGUI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("结果") || !tt.HasText("22C") || !tt.HasText("Token 12/3 (15)") {
		t.Fatalf("attached result or usage not visible: %v", tt.Texts())
	}

	stored, err := store.ListAgentToolResults(aID)
	if err != nil || len(stored) != 1 || stored[0].Result != "22C" {
		t.Fatalf("stored results = %#v err = %v", stored, err)
	}
	list, _ := store.ListExchanges(aID, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	edA.openHistory(list[0].HARPath)
	edA.histStreamMode = 2
	tt.Frame()
	if !tt.HasText("22C") || !tt.HasText("Token 12/3 (15)") {
		t.Fatalf("history did not rebuild result/usage: %v", tt.Texts())
	}
	if edA.histUsage.PromptTokens != 12 || edA.histUsage.TotalTokens != 15 {
		t.Fatalf("history usage = %#v", edA.histUsage)
	}
}

func TestFixtureMenuRecordAndReplay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"reasoning_content\":\"先想。\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Agent")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Agent", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: text/event-stream"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	if err := tt.Click("Fixture"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("保存当前响应为 Fixture"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	list, err := app.ListFixtures(paths)
	if err != nil || len(list) != 1 {
		t.Fatalf("fixtures = %#v err = %v", list, err)
	}

	if err := tt.Click("Fixture"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("回放 " + list[0].Name); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	snap := root.session(rid).Snapshot()
	if snap.Status != 200 || !snap.IsSSE || snap.Usage.TotalTokens != 7 {
		t.Fatalf("replay snapshot = %#v", snap)
	}

	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("AGUI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("先想。") || !tt.HasText("get_weather") || !tt.HasText("Token 5/2 (7)") {
		t.Fatalf("replay AGUI view = %v", tt.Texts())
	}
}

func TestAnthropicNativeAGUIView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"role\":\"assistant\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"thinking\",\"thinking\":\"\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"先想一下。\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_1\",\"name\":\"get_weather\",\"input\":{}}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"city\\\":\\\"Paris\\\"}\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_stop\",\"index\":1}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":9}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Anthropic")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Anthropic", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("AGUI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"思考", "先想一下。", "get_weather", "toolu_1", "Token 10/9 (19)"} {
		if !tt.HasText(text) {
			t.Fatalf("Anthropic AGUI view missing %q: %v", text, tt.Texts())
		}
	}
}
