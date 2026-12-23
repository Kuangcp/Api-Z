package httpclient

import "testing"

func TestSniffSSEView(t *testing.T) {
	cases := []struct {
		name string
		data []string
		want SSEViewKind
	}{
		{"agui", []string{
			`{"type":"RUN_STARTED","runId":"r","threadId":"t"}`,
			`{"type":"TEXT_MESSAGE_START","messageId":"m"}`,
			`{"type":"TEXT_MESSAGE_CONTENT","messageId":"m","delta":"hi"}`,
			`{"type":"RUN_FINISHED"}`,
		}, SSEViewAgui},
		{"openai chat", []string{
			`{"choices":[{"index":0,"delta":{"content":"hi"},"finish_reason":null}]}`,
			`{"choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1}}`,
		}, SSEViewModel},
		{"openai responses", []string{
			`{"type":"response.output_text.delta","delta":"hi"}`,
		}, SSEViewModel},
		{"anthropic", []string{
			`{"type":"message_start","message":{"id":"m"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`,
		}, SSEViewModel},
		{"generic delta", []string{`{"delta":"hi"}`}, SSEViewModel},
		{"plain json", []string{`{"ok":true}`, `[DONE]`}, SSEViewRaw},
		{"empty", nil, SSEViewRaw},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events := make([]SSEEvent, len(tc.data))
			for i, data := range tc.data {
				events[i].Data = data
			}
			if got := SniffSSEView(events, 5); got != tc.want {
				t.Fatalf("SniffSSEView = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSniffSSEViewLimit(t *testing.T) {
	events := []SSEEvent{
		{Data: `{"ok":true}`}, {Data: `{"ok":true}`}, {Data: `{"ok":true}`},
		{Data: `{"ok":true}`}, {Data: `{"ok":true}`},
		{Data: `{"type":"RUN_STARTED","runId":"r"}`},
	}
	if got := SniffSSEView(events, 5); got != SSEViewRaw {
		t.Fatalf("first five plain events = %v, want Raw", got)
	}
	if got := SniffSSEView(events, 0); got != SSEViewAgui {
		t.Fatalf("whole stream = %v, want AGUI", got)
	}
}
