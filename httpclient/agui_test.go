package httpclient

import (
	"testing"
	"time"
)

func TestSSEParserMultiline(t *testing.T) {
	var p SSEParser
	at := time.Unix(1, 0)
	lines := []string{"event: message", `data: {"a":1}`, "data: second", "", "data: [DONE]", ""}
	var events []SSEEvent
	for _, line := range lines {
		if ev, ok := p.Line(line, at); ok {
			events = append(events, ev)
		}
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2", len(events))
	}
	if events[0].Event != "message" || events[0].Data != "{\"a\":1}\nsecond" {
		t.Fatalf("first event = %#v", events[0])
	}
	if events[1].Data != "[DONE]" {
		t.Fatalf("second event = %#v", events[1])
	}
}

func TestAguiIncremental(t *testing.T) {
	st := NewAguiState()
	feed := func(data string) {
		st.Apply(SSEEvent{Data: data, At: time.Unix(0, 0)})
	}
	feed(`{"type":"RUN_STARTED","runId":"r1","threadId":"t1"}`)
	feed(`{"type":"TEXT_MESSAGE_START","messageId":"m1","role":"assistant"}`)
	for _, s := range []string{"hel", "lo ", "world"} {
		feed(`{"type":"TEXT_MESSAGE_CONTENT","messageId":"m1","delta":"` + s + `"}`)
	}
	feed(`{"type":"TEXT_MESSAGE_END","messageId":"m1"}`)
	feed(`{"type":"TOOL_CALL_START","toolCallId":"tc1","toolCallName":"search"}`)
	feed(`{"type":"TOOL_CALL_ARGS","toolCallId":"tc1","delta":"{\"q\":\"go\"}"}`)
	feed(`{"type":"TOOL_CALL_RESULT","toolCallId":"tc1","content":"ok"}`)
	feed(`{"type":"RUN_FINISHED","runId":"r1"}`)

	snap := st.Snapshot()
	if snap.Status != AguiFinished || snap.RunID != "r1" || snap.ThreadID != "t1" {
		t.Fatalf("status = %#v", snap)
	}
	if len(snap.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(snap.Messages))
	}
	if snap.Messages[0].Text != "hello world" || !snap.Messages[0].Complete {
		t.Fatalf("text = %#v", snap.Messages[0])
	}
	if snap.Messages[1].ToolName != "search" || snap.Messages[1].Result != "ok" {
		t.Fatalf("tool = %#v", snap.Messages[1])
	}

	model := &ModelState{}
	model.Apply(SSEEvent{Data: `{"choices":[{"delta":{"content":"A"}}]}`})
	model.Apply(SSEEvent{Data: `{"choices":[{"delta":{"content":"B"}}]}`})
	if got := model.Text(); got != "AB" {
		t.Fatalf("model text = %q", got)
	}
}

func TestModelStateProviderFormats(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"openai chat", `{"choices":[{"delta":{"content":"chat"}}]}`, "chat"},
		{"openai completions", `{"choices":[{"text":"completion"}]}`, "completion"},
		{"openai responses", `{"type":"response.output_text.delta","delta":"responses"}`, "responses"},
		{"anthropic messages", `{"type":"content_block_delta","delta":{"type":"text_delta","text":"anthropic"}}`, "anthropic"},
		{"custom content", `{"time":"14:48:44.801","id":"xdfsdfd2","event":"message","content":"大量"}`, "大量"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &ModelState{}
			m.Apply(SSEEvent{Data: tc.data})
			if got := m.Text(); got != tc.want {
				t.Fatalf("model text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAguiInterrupt(t *testing.T) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"RUN_FINISHED","outcome":{"type":"interrupt","interrupts":[{"id":"i1","reason":"confirm","message":"continue?","metadata":{"toolName":"deploy","ui":{"type":"form","content":"{\"field\":\"env\"}"}}}]}}`})
	snap := st.Snapshot()
	if snap.Status != AguiInterrupted {
		t.Fatalf("status = %q", snap.Status)
	}
	if len(snap.Messages) != 1 || snap.Messages[0].Kind != AguiInterrupt || snap.Messages[0].ToolName != "deploy" {
		t.Fatalf("messages = %#v", snap.Messages)
	}
	m := snap.Messages[0]
	if m.Reason != "confirm" || m.UIType != "form" || m.UIContent != `{"field":"env"}` {
		t.Fatalf("interrupt ui = %#v", m)
	}
}

func TestAguiMessagesSnapshot(t *testing.T) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"MESSAGES_SNAPSHOT","messages":[` +
		`{"id":"u1","role":"user","content":"hi"},` +
		`{"id":"a1","role":"assistant","content":[{"type":"text","text":"calling"},{"type":"tool-call","toolCallId":"tc1","toolName":"search","args":{"q":"go"}}]},` +
		`{"id":"t1","role":"tool","toolCallId":"tc1","content":"result-ok"}]}`})
	snap := st.Snapshot()
	if len(snap.Messages) != 4 {
		t.Fatalf("messages = %d: %#v", len(snap.Messages), snap.Messages)
	}
	if snap.Messages[0].Role != "user" || snap.Messages[0].Text != "hi" {
		t.Fatalf("user = %#v", snap.Messages[0])
	}
	if snap.Messages[1].Text != "calling" {
		t.Fatalf("assistant text = %#v", snap.Messages[1])
	}
	tc := snap.Messages[2]
	if tc.Kind != AguiToolCall || tc.ToolCallID != "tc1" || tc.ToolName != "search" || tc.Args != `{"q":"go"}` {
		t.Fatalf("tool call = %#v", tc)
	}
	res := snap.Messages[3]
	if res.Kind != AguiToolCall || res.ToolCallID != "tc1" || res.Result != "result-ok" {
		t.Fatalf("tool result = %#v", res)
	}

	// OpenAI-style tool_calls with a plain content string keep both.
	st.Apply(SSEEvent{Data: `{"type":"MESSAGES_SNAPSHOT","messages":[{"id":"a2","role":"assistant","content":"done",` +
		`"tool_calls":[{"id":"tc2","type":"function","function":{"name":"ping","arguments":"{}"}}]}]}`})
	snap = st.Snapshot()
	if len(snap.Messages) != 2 || snap.Messages[0].Text != "done" || snap.Messages[1].ToolName != "ping" {
		t.Fatalf("tool_calls snapshot = %#v", snap.Messages)
	}
}

func TestAguiOpenAIChatStream(t *testing.T) {
	st := NewAguiState()
	feed := func(data string) {
		st.Apply(SSEEvent{Data: data, At: time.Unix(0, 0)})
	}
	feed(`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"先查天气。"},"finish_reason":null}]}`)
	feed(`{"choices":[{"index":0,"delta":{"content":"我来看看。"},"finish_reason":null}]}`)
	feed(`{"choices":[{"index":0,"delta":{"tool_calls":[` +
		`{"index":0,"id":"call_1","type":"function","function":{"name":"get_weather","arguments":""}},` +
		`{"index":1,"id":"call_2","type":"function","function":{"name":"search","arguments":""}}]},"finish_reason":null}]}`)
	feed(`{"choices":[{"index":0,"delta":{"tool_calls":[` +
		`{"index":0,"function":{"arguments":"{\"city\":"}},` +
		`{"index":1,"function":{"arguments":"{\"q\":"}}]},"finish_reason":null}]}`)
	feed(`{"choices":[{"index":0,"delta":{"tool_calls":[` +
		`{"index":0,"function":{"arguments":"\"Paris\"}"}},` +
		`{"index":1,"function":{"arguments":"\"go\"}"}}]},"finish_reason":null}]}`)
	feed(`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`)
	feed(`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	feed(`[DONE]`)

	snap := st.Snapshot()
	if snap.Status != AguiFinished {
		t.Fatalf("status = %q, want finished", snap.Status)
	}
	if len(snap.Messages) != 4 {
		t.Fatalf("messages = %d: %#v", len(snap.Messages), snap.Messages)
	}
	if snap.Messages[0].Kind != AguiReasoning || snap.Messages[0].Text != "先查天气。" {
		t.Fatalf("reasoning = %#v", snap.Messages[0])
	}
	if snap.Messages[1].Kind != AguiText || snap.Messages[1].Text != "我来看看。" {
		t.Fatalf("text = %#v", snap.Messages[1])
	}
	want := []struct {
		id, name, args string
	}{
		{"call_1", "get_weather", `{"city":"Paris"}`},
		{"call_2", "search", `{"q":"go"}`},
	}
	for i, w := range want {
		msg := snap.Messages[2+i]
		if msg.Kind != AguiToolCall || msg.ToolCallID != w.id || msg.ToolName != w.name || msg.Args != w.args || !msg.Complete {
			t.Fatalf("tool %d = %#v, want %#v", i, msg, w)
		}
	}
}

func TestAguiOpenAIResponsesStream(t *testing.T) {
	st := NewAguiState()
	feed := func(data string) {
		st.Apply(SSEEvent{Data: data, At: time.Unix(0, 0)})
	}
	feed(`{"type":"response.output_item.added","item":{"id":"rs_1","type":"reasoning"}}`)
	feed(`{"type":"response.reasoning_summary_text.delta","item_id":"rs_1","delta":"先想一下。"}`)
	feed(`{"type":"response.output_item.added","item":{"id":"msg_1","type":"message","role":"assistant"}}`)
	feed(`{"type":"response.output_text.delta","item_id":"msg_1","delta":"我来查"}`)
	feed(`{"type":"response.output_text.delta","item_id":"msg_1","delta":"一下。"}`)
	feed(`{"type":"response.output_text.done","item_id":"msg_1","text":"我来查一下。"}`)
	feed(`{"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"get_weather","arguments":""}}`)
	feed(`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"city\":"}`)
	feed(`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"\"Paris\"}"}`)
	feed(`{"type":"response.function_call_arguments.done","item_id":"fc_1","arguments":"{\"city\":\"Paris\"}"}`)
	feed(`{"type":"response.output_item.done","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"}}`)
	feed(`{"type":"response.completed","response":{"id":"resp_1"}}`)

	snap := st.Snapshot()
	if snap.Status != AguiFinished {
		t.Fatalf("status = %q, want finished", snap.Status)
	}
	if len(snap.Messages) != 3 {
		t.Fatalf("messages = %d: %#v", len(snap.Messages), snap.Messages)
	}
	if snap.Messages[0].Kind != AguiReasoning || snap.Messages[0].Text != "先想一下。" {
		t.Fatalf("reasoning = %#v", snap.Messages[0])
	}
	if snap.Messages[1].Kind != AguiText || snap.Messages[1].Text != "我来查一下。" {
		t.Fatalf("text = %#v", snap.Messages[1])
	}
	tc := snap.Messages[2]
	if tc.Kind != AguiToolCall || tc.ToolCallID != "call_1" || tc.ToolName != "get_weather" ||
		tc.Args != `{"city":"Paris"}` || !tc.Complete {
		t.Fatalf("tool = %#v", tc)
	}
}

func TestAguiOpenAIResponsesFailure(t *testing.T) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"response.failed","response":{"error":{"message":"quota exceeded"}}}`})
	snap := st.Snapshot()
	if snap.Status != AguiError || snap.Error != "quota exceeded" {
		t.Fatalf("status = %q error = %q", snap.Status, snap.Error)
	}
}

func TestAguiUnresolvedToolCalls(t *testing.T) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"MESSAGES_SNAPSHOT","messages":[` +
		`{"id":"a1","role":"assistant","content":[{"type":"tool-call","toolCallId":"tc1","toolName":"search","args":"{}"}]},` +
		`{"id":"t1","role":"tool","toolCallId":"tc1","content":"ok"}]}`})
	if got := st.UnresolvedToolCalls(); len(got) != 0 {
		t.Fatalf("resolved call indexed: %v", got)
	}

	st = NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"TOOL_CALL_START","toolCallId":"tc2","toolCallName":"get_weather"}`})
	if got := st.UnresolvedToolCalls(); len(got) != 1 || got[0] != "tc2" {
		t.Fatalf("unresolved = %v", got)
	}
	if !st.ApplyToolResult("tc2", "22C") {
		t.Fatal("result not attached")
	}
	snap := st.Snapshot()
	if snap.Messages[0].Result != "22C" || !snap.Messages[0].Complete {
		t.Fatalf("tool = %#v", snap.Messages[0])
	}
	if got := st.UnresolvedToolCalls(); len(got) != 0 {
		t.Fatalf("resolved call still indexed: %v", got)
	}
}

func TestModelStateIgnoresResponsesToolAndReasoning(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"text delta", `{"type":"response.output_text.delta","delta":"answer"}`, "answer"},
		{"refusal delta", `{"type":"response.refusal.delta","delta":"no"}`, "no"},
		{"tool arguments", `{"type":"response.function_call_arguments.delta","delta":"{\"city\":"}`, ""},
		{"reasoning summary", `{"type":"response.reasoning_summary_text.delta","delta":"thinking"}`, ""},
		{"text done", `{"type":"response.output_text.done","text":"answer"}`, ""},
		{"chat tool call", `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]}}]}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &ModelState{}
			m.Apply(SSEEvent{Data: tc.data})
			if got := m.Text(); got != tc.want {
				t.Fatalf("model text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAguiUsage(t *testing.T) {
	cases := []struct {
		name string
		feed []string
		want TokenUsage
	}{
		{
			name: "openai chat",
			feed: []string{
				`{"choices":[{"index":0,"delta":{"content":"hi"}}]}`,
				`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,` +
					`"prompt_tokens_details":{"cached_tokens":3},"completion_tokens_details":{"reasoning_tokens":2}}}`,
			},
			want: TokenUsage{PromptTokens: 10, CompletionTokens: 4, TotalTokens: 14, CachedTokens: 3, ReasoningTokens: 2},
		},
		{
			name: "openai responses",
			feed: []string{
				`{"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":5,"total_tokens":25,` +
					`"input_tokens_details":{"cached_tokens":7},"output_tokens_details":{"reasoning_tokens":1}}}}`,
			},
			want: TokenUsage{PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25, CachedTokens: 7, ReasoningTokens: 1},
		},
		{
			name: "anthropic split",
			feed: []string{
				`{"type":"message_start","message":{"usage":{"input_tokens":30,"output_tokens":1,"cache_read_input_tokens":9}}}`,
				`{"type":"message_delta","usage":{"output_tokens":12}}`,
			},
			want: TokenUsage{PromptTokens: 39, CompletionTokens: 12, TotalTokens: 51, CachedTokens: 9},
		},
		{
			name: "usage only",
			feed: []string{
				`{"usage":{"prompt_tokens":3,"completion_tokens":2}}`,
			},
			want: TokenUsage{PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := NewAguiState()
			for _, data := range tc.feed {
				st.Apply(SSEEvent{Data: data})
			}
			if got := st.Snapshot().Usage; got != tc.want {
				t.Fatalf("usage = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func BenchmarkAguiApply(b *testing.B) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"TEXT_MESSAGE_START","messageId":"m","role":"assistant"}`})
	ev := SSEEvent{Data: `{"type":"TEXT_MESSAGE_CONTENT","messageId":"m","delta":"hello"}`}
	b.ReportAllocs()
	for b.Loop() {
		st.Apply(ev)
	}
}

func TestAguiAnthropicStream(t *testing.T) {
	st := NewAguiState()
	feed := func(data string) { st.Apply(SSEEvent{Data: data, At: time.Unix(0, 0)}) }
	feed(`{"type":"message_start","message":{"id":"msg_1","role":"assistant","usage":{"input_tokens":10,"output_tokens":1}}}`)
	feed(`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`)
	feed(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"先想"}}`)
	feed(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"一下。"}}`)
	feed(`{"type":"content_block_stop","index":0}`)
	feed(`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
	feed(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"我来"}}`)
	feed(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"查。"}}`)
	feed(`{"type":"content_block_stop","index":1}`)
	feed(`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{}}}`)
	feed(`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}`)
	feed(`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"Paris\"}"}}`)
	feed(`{"type":"content_block_stop","index":2}`)
	feed(`{"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"toolu_2","name":"search","input":{}}}`)
	feed(`{"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"{\"q\":\"go\"}"}}`)
	feed(`{"type":"content_block_stop","index":3}`)
	feed(`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`)
	feed(`{"type":"message_stop"}`)

	snap := st.Snapshot()
	if snap.Status != AguiFinished {
		t.Fatalf("status = %q", snap.Status)
	}
	if len(snap.Messages) != 4 {
		t.Fatalf("messages = %#v", snap.Messages)
	}
	if snap.Messages[0].Kind != AguiReasoning || snap.Messages[0].Text != "先想一下。" {
		t.Fatalf("thinking = %#v", snap.Messages[0])
	}
	if snap.Messages[1].Kind != AguiText || snap.Messages[1].Text != "我来查。" {
		t.Fatalf("text = %#v", snap.Messages[1])
	}
	want := []struct{ id, name, args string }{
		{"toolu_1", "get_weather", `{"city":"Paris"}`},
		{"toolu_2", "search", `{"q":"go"}`},
	}
	for i, w := range want {
		msg := snap.Messages[2+i]
		if msg.Kind != AguiToolCall || msg.ToolCallID != w.id || msg.ToolName != w.name ||
			msg.Args != w.args || !msg.Complete {
			t.Fatalf("tool %d = %#v", i, msg)
		}
	}
	if got := st.ToolSequence(); len(got) != 2 || got[0] != "get_weather" || got[1] != "search" {
		t.Fatalf("tool sequence = %#v", got)
	}
	if snap.Usage.PromptTokens != 10 || snap.Usage.CompletionTokens != 9 || snap.Usage.TotalTokens != 19 {
		t.Fatalf("usage = %#v", snap.Usage)
	}
}

func TestAguiAnthropicRedactedThinkingAndError(t *testing.T) {
	st := NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"content_block_start","index":0,"content_block":{"type":"redacted_thinking","data":"abc"}}`})
	st.Apply(SSEEvent{Data: `{"type":"content_block_stop","index":0}`})
	st.Apply(SSEEvent{Data: `{"type":"message_stop"}`})
	snap := st.Snapshot()
	if len(snap.Messages) != 1 || snap.Messages[0].Kind != AguiReasoning ||
		snap.Messages[0].Text != "[redacted thinking]" || !snap.Messages[0].Complete {
		t.Fatalf("redacted = %#v", snap.Messages)
	}

	st = NewAguiState()
	st.Apply(SSEEvent{Data: `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`})
	st.Apply(SSEEvent{Data: `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`})
	snap = st.Snapshot()
	if snap.Status != AguiError || snap.Error != "busy" {
		t.Fatalf("error = %#v", snap)
	}
}

func TestAguiModelExtraction(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"chat", `{"model":"gpt-4o-mini","choices":[{"delta":{"content":"hi"}}]}`},
		{"responses", `{"type":"response.completed","response":{"id":"r1","model":"gpt-5"}}`},
		{"anthropic", `{"type":"message_start","message":{"id":"m1","model":"claude-3-5-sonnet","usage":{"input_tokens":1}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := NewAguiState()
			st.Apply(SSEEvent{Data: tc.data})
			if got := st.Model(); got == "" || st.Snapshot().Model != got {
				t.Fatalf("model = %q snapshot = %q", got, st.Snapshot().Model)
			}
		})
	}
}
