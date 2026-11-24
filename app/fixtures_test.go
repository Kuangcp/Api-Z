package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-z/httpclient"
)

func TestFixtureRecordAndReplay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"reasoning_content\":\"先想。\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{\\\"city\\\":\\\"Paris\\\"}\"}}]},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":9,\"completion_tokens\":2,\"total_tokens\":11}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	paths := testPaths(t)
	sess := NewSession("req-fx", paths, nil, nil)
	sess.Start(httpclient.Spec{
		Method: "GET", URL: srv.URL,
		Headers:        []httpclient.Header{{Name: "Accept", Value: "text/event-stream"}},
		RequestTimeout: 5 * time.Second,
	})
	sess.Wait()
	if snap := sess.Snapshot(); !snap.Done || !snap.IsSSE || snap.Status != 200 {
		t.Fatalf("source snapshot = %#v", snap)
	}

	fx := BuildFixture("req-fx", "Agent", sess)
	if len(fx.Events) == 0 || !fx.IsSSE || fx.Status != 200 {
		t.Fatalf("fixture = %#v", fx)
	}
	if err := SaveFixture(paths, fx); err != nil {
		t.Fatal(err)
	}
	list, err := ListFixtures(paths)
	if err != nil || len(list) != 1 || list[0].ID != fx.ID {
		t.Fatalf("list = %#v err = %v", list, err)
	}
	loaded, err := LoadFixture(paths, fx.ID)
	if err != nil {
		t.Fatal(err)
	}

	replay := NewSession("req-replay", paths, nil, nil)
	replay.StartFixture(httpclient.Spec{
		Method: "GET", URL: "http://127.0.0.1:1/offline",
		RequestTimeout: 5 * time.Second,
	}, loaded)
	replay.Wait()
	snap := replay.Snapshot()
	if snap.Status != 200 || !snap.IsSSE || snap.Error != "" {
		t.Fatalf("replay snapshot = %#v", snap)
	}
	if snap.Events != len(fx.Events) {
		t.Fatalf("replay events = %d, want %d", snap.Events, len(fx.Events))
	}
	metrics := replay.AgentMetrics()
	if len(metrics.Tools) != 1 || metrics.Tools[0] != "get_weather" {
		t.Fatalf("replay tools = %#v", metrics.Tools)
	}
	if metrics.Usage.TotalTokens != 11 || metrics.Usage.PromptTokens != 9 {
		t.Fatalf("replay usage = %#v", metrics.Usage)
	}
	if !strings.Contains(replay.CopyText(), "先想。") {
		t.Fatalf("replay body missing reasoning: %q", replay.CopyText())
	}
}
