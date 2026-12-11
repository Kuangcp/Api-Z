package app

import (
	"testing"

	"api-z/httpclient"
)

func TestParseToolResults(t *testing.T) {
	cases := []struct {
		name string
		body string
		want map[string]string
	}{
		{
			name: "openai chat",
			body: `{"messages":[` +
				`{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{}"}}]},` +
				`{"role":"tool","tool_call_id":"call_1","content":"22C"}]}`,
			want: map[string]string{"call_1": "22C"},
		},
		{
			name: "openai chat content parts",
			body: `{"messages":[{"role":"tool","tool_call_id":"call_1","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}]}`,
			want: map[string]string{"call_1": "ab"},
		},
		{
			name: "openai responses",
			body: `{"input":[{"type":"function_call_output","call_id":"call_2","output":"done"}]}`,
			want: map[string]string{"call_2": "done"},
		},
		{
			name: "anthropic",
			body: `{"messages":[{"role":"user","content":[` +
				`{"type":"tool_result","tool_use_id":"toolu_1","content":[{"type":"text","text":"42"}]}]}]}`,
			want: map[string]string{"toolu_1": "42"},
		},
		{
			name: "agui camel case",
			body: `{"messages":[{"role":"tool","toolCallId":"call_3","content":"ok"}]}`,
			want: map[string]string{"call_3": "ok"},
		},
		{
			name: "no results",
			body: `{"messages":[{"role":"user","content":"hi"}]}`,
			want: map[string]string{},
		},
		{
			name: "not json",
			body: `hello`,
			want: map[string]string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := map[string]string{}
			for _, res := range parseToolResults([]byte(tc.body)) {
				got[res.id] = res.text
			}
			if len(got) != len(tc.want) {
				t.Fatalf("results = %#v, want %#v", got, tc.want)
			}
			for id, want := range tc.want {
				if got[id] != want {
					t.Fatalf("result %q = %q, want %q", id, got[id], want)
				}
			}
		})
	}
}

func TestAgentRunsAttachToolResult(t *testing.T) {
	sess := NewSession("req-a", testPaths(t), nil, nil)
	sess.agui.Apply(httpclient.SSEEvent{Data: `{"type":"TOOL_CALL_START","toolCallId":"call_1","toolCallName":"get_weather"}`})
	sess.agui.Apply(httpclient.SSEEvent{Data: `{"type":"TOOL_CALL_END","toolCallId":"call_1"}`})

	runs := NewAgentRuns(nil)
	runs.IndexToolCalls(sess, sess.agui.UnresolvedToolCalls())

	applied := runs.ApplyToolResults([]byte(`{"messages":[{"role":"tool","tool_call_id":"call_1","content":"22C"}]}`), "req-b")
	if applied != 1 {
		t.Fatalf("applied = %d, want 1", applied)
	}
	snap := sess.AguiSnapshot()
	if len(snap.Messages) != 1 {
		t.Fatalf("messages = %d", len(snap.Messages))
	}
	msg := snap.Messages[0]
	if msg.Kind != httpclient.AguiToolCall || msg.ToolName != "get_weather" || msg.Result != "22C" || !msg.Complete {
		t.Fatalf("tool = %#v", msg)
	}

	// A consumed result must not be applied twice.
	if got := runs.ApplyToolResults([]byte(`{"messages":[{"role":"tool","tool_call_id":"call_1","content":"again"}]}`), "req-b"); got != 0 {
		t.Fatalf("second apply = %d", got)
	}
	if got := sess.AguiSnapshot().Messages[0].Result; got != "22C" {
		t.Fatalf("result overwritten = %q", got)
	}
}

func TestAgentRunsCapsIndex(t *testing.T) {
	runs := NewAgentRuns(nil)
	sess := NewSession("req", testPaths(t), nil, nil)
	ids := make([]string, maxAgentToolCalls+10)
	for i := range ids {
		ids[i] = "call_" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	runs.IndexToolCalls(sess, ids)
	runs.mu.Lock()
	size := len(runs.calls)
	runs.mu.Unlock()
	if size > maxAgentToolCalls {
		t.Fatalf("index size = %d, max %d", size, maxAgentToolCalls)
	}
}

func TestAgentRunsParallelToolResults(t *testing.T) {
	sess := NewSession("req-p", testPaths(t), nil, nil)
	for _, id := range []string{"call_1", "call_2"} {
		sess.agui.Apply(httpclient.SSEEvent{Data: `{"type":"TOOL_CALL_START","toolCallId":"` + id + `","toolCallName":"tool"}`})
		sess.agui.Apply(httpclient.SSEEvent{Data: `{"type":"TOOL_CALL_END","toolCallId":"` + id + `"}`})
	}
	runs := NewAgentRuns(nil)
	runs.IndexToolCalls(sess, sess.agui.UnresolvedToolCalls())
	body := []byte(`{"messages":[` +
		`{"role":"tool","tool_call_id":"call_1","content":"one"},` +
		`{"role":"tool","tool_call_id":"call_2","content":"two"}]}`)
	if got := runs.ApplyToolResults(body, "req-b"); got != 2 {
		t.Fatalf("applied = %d, want 2", got)
	}
	results := map[string]string{}
	for _, msg := range sess.AguiSnapshot().Messages {
		results[msg.ToolCallID] = msg.Result
	}
	if results["call_1"] != "one" || results["call_2"] != "two" {
		t.Fatalf("results = %#v", results)
	}
}

func TestAgentRunsStoreFallback(t *testing.T) {
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Agent A")
	if err := store.SaveAgentToolCalls(rid, []string{"call_1"}); err != nil {
		t.Fatal(err)
	}

	// A fresh registry (simulating restart) has no in-memory entries.
	runs := NewAgentRuns(store)
	if got := runs.ApplyToolResults([]byte(`{"messages":[{"role":"tool","tool_call_id":"call_1","content":"22C"}]}`), "req-b"); got != 1 {
		t.Fatalf("matched = %d, want 1", got)
	}
	results, err := store.ListAgentToolResults(rid)
	if err != nil || len(results) != 1 || results[0].Result != "22C" || results[0].SourceRequestID != "req-b" {
		t.Fatalf("results = %#v err = %v", results, err)
	}
	if _, ok, _ := store.FindUnresolvedAgentToolCall("call_1"); ok {
		t.Fatal("call still unresolved")
	}
}

func TestAgentRunsRunTimeline(t *testing.T) {
	runs := NewAgentRuns(nil)
	hint := RunHint{ThreadID: "T1", RunID: "R1"}
	if got := runs.BeginRequest("a", hint); got != "thread:T1" {
		t.Fatalf("begin a = %q", got)
	}
	runs.FinishRequest("a", RunHint{}, 200, 10, AgentMetrics{Model: "m1", Usage: httpclient.TokenUsage{TotalTokens: 12}, Tools: []string{"lookup"}}, "ex-a", "")
	if got := runs.BeginRequest("b", hint); got != "thread:T1" {
		t.Fatalf("begin b = %q", got)
	}
	runs.FinishRequest("b", RunHint{}, 500, 20, AgentMetrics{Usage: httpclient.TokenUsage{TotalTokens: 8}, Tools: []string{"write"}}, "ex-b", "boom")

	run, ok := runs.Run("thread:T1")
	if !ok || run.ThreadID != "T1" || len(run.Requests) != 2 {
		t.Fatalf("run = %#v ok=%v", run, ok)
	}
	if run.Requests[0].RequestID != "a" || run.Requests[0].Model != "m1" || run.Requests[0].Tools[0] != "lookup" || run.Requests[0].Usage.TotalTokens != 12 {
		t.Fatalf("first = %#v", run.Requests[0])
	}
	if run.Requests[1].Status != 500 || run.Requests[1].Error != "boom" {
		t.Fatalf("second = %#v", run.Requests[1])
	}

	// A request without a hint is moved to the response thread id.
	runs.BeginRequest("c", RunHint{})
	runs.FinishRequest("c", RunHint{ThreadID: "T2"}, 200, 1, AgentMetrics{}, "ex-c", "")
	if got := runs.RunIDForRequest("c"); got != "thread:T2" {
		t.Fatalf("refined run = %q", got)
	}

	// previous_response_id chains Responses API turns.
	runs.BeginRequest("d", RunHint{})
	runs.FinishRequest("d", RunHint{RunID: "resp_1"}, 200, 1, AgentMetrics{}, "ex-d", "")
	if got := runs.RunIDForRequest("d"); got != "run:resp_1" {
		t.Fatalf("response root = %q", got)
	}
	if got := runs.BeginRequest("e", RunHint{PreviousResponseID: "resp_1"}); got != "run:resp_1" {
		t.Fatalf("previous chain = %q", got)
	}
	runs.FinishRequest("e", RunHint{RunID: "resp_2"}, 200, 1, AgentMetrics{}, "ex-e", "")
	if got := runs.RunIDForRequest("e"); got != "run:resp_1" {
		t.Fatalf("chain moved = %q", got)
	}
	if run, ok := runs.Run("run:resp_1"); !ok || len(run.Requests) != 2 {
		t.Fatalf("chain run = %#v ok=%v", run, ok)
	}
}

func TestAgentRunsUngroupedRequestDropped(t *testing.T) {
	runs := NewAgentRuns(nil)
	if got := runs.BeginRequest("z", RunHint{}); got == "" {
		t.Fatal("pending run should exist while running")
	}
	runID, _ := runs.FinishRequest("z", RunHint{}, 200, 1, AgentMetrics{}, "ex-z", "")
	if runID != "" || runs.RunIDForRequest("z") != "" {
		t.Fatalf("ungrouped run persisted: %q", runID)
	}
}

func TestAgentRunsVersionChanges(t *testing.T) {
	runs := NewAgentRuns(nil)
	group := runs.BeginRequest("req", RunHint{RunID: "r"})
	v1, ok := runs.RunVersion(group)
	if !ok || v1 == 0 {
		t.Fatalf("version after begin = %d, %v", v1, ok)
	}
	run, ok := runs.Run(group)
	if !ok || run.Version != v1 {
		t.Fatalf("run version = %d, want %d", run.Version, v1)
	}
	if v, _ := runs.RunVersion(group); v != v1 {
		t.Fatalf("version changed without an update: %d -> %d", v1, v)
	}
	runs.FinishRequest("req", RunHint{RunID: "r"}, 200, 5, AgentMetrics{}, "ex", "")
	v2, ok := runs.RunVersion(group)
	if !ok || v2 <= v1 {
		t.Fatalf("version after finish = %d, want > %d", v2, v1)
	}
	run, _ = runs.Run(group)
	if run.Version != v2 || len(run.Requests) != 1 || run.Requests[0].Status != 200 {
		t.Fatalf("finished run = %#v", run)
	}
}
