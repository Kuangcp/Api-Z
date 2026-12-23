package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func buildLongTable() string {
	var b strings.Builder
	b.WriteString("## Provider\n\n| Provider | 文本 | usage |\n| --- | --- | --- |\n")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "| row-%02d | 支持 delta.content 与 tool_calls（并行/分片） | usage %02d |\n", i, i)
	}
	b.WriteString("\n结束。\n")
	return b.String()
}

func rawTableRow(texts []string) string {
	for _, text := range texts {
		line := strings.TrimSpace(text)
		if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") && strings.Contains(line, "row-") {
			return line
		}
	}
	return ""
}

func TestSplitMarkdownKeepsTableWhole(t *testing.T) {
	table := buildLongTable()
	if len(table) <= aguiChunkSize {
		t.Fatalf("table too short for the test: %d", len(table))
	}
	chunks := splitMarkdown(table, aguiChunkSize)
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d", len(chunks))
	}
	joined := strings.Join(chunks, "")
	for i := 0; i < 40; i++ {
		if !strings.Contains(joined, fmt.Sprintf("| row-%02d |", i)) {
			t.Fatalf("row %02d lost", i)
		}
	}
	for _, chunk := range chunks {
		trimmed := strings.TrimSpace(chunk)
		if strings.HasPrefix(trimmed, "| row-") {
			t.Fatalf("chunk starts with a naked table row: %q", trimmed[:40])
		}
		if strings.Contains(chunk, "| row-") && !strings.Contains(chunk, "| Provider |") {
			t.Fatalf("table chunk lost its header: %q", trimmed[:40])
		}
	}
}

func TestModelMarkdownTableRendering(t *testing.T) {
	table := buildLongTable()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, line := range strings.SplitAfter(table, "\n") {
			if line == "" {
				continue
			}
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":null}]}\n\n", line)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "MD")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "MD", Method: "GET", URL: srv.URL})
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
	ed.modelMarkdown = true
	tt.Frame()
	if raw := rawTableRow(tt.Texts()); raw != "" {
		t.Fatalf("raw table row rendered: %q", raw)
	}
	if !tt.HasText("row-05") || !tt.HasText("row-39") {
		t.Fatalf("table cells missing: %v", tt.Texts())
	}
}

func TestAGUIMarkdownTableRendering(t *testing.T) {
	table := buildLongTable()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		for _, line := range strings.SplitAfter(table, "\n") {
			if line == "" {
				continue
			}
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":%q}\n\n", line)
			fl.Flush()
		}
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "AGUI")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "AGUI", Method: "GET", URL: srv.URL})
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
	if ed.StreamMode != 2 {
		t.Fatalf("stream view = %d, want AGUI", ed.StreamMode)
	}
	if raw := rawTableRow(tt.Texts()); raw != "" {
		t.Fatalf("raw table row rendered: %q", raw)
	}
	if !tt.HasText("row-05") || !tt.HasText("row-39") {
		t.Fatalf("table cells missing: %v", tt.Texts())
	}
}
