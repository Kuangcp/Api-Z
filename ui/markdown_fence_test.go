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

func buildFenceDoc() string {
	prose := strings.Repeat("前置说明文字，用来把代码块推到分块边界附近。", 30)
	code := strings.Join([]string{
		"AgentRun",
		"  ID          稳定运行键（threadId / previous_response_id / 用户指定）",
		"  ThreadID",
		"  Provider    agui | openai-chat | openai-responses | anthropic | mcp",
		"  Status      running | finished | error | interrupted",
		"  StartedAt / UpdatedAt",
		"",
		"AgentStep",
		"  Kind        user | llm | reasoning | tool_call | tool_result | interrupt | error",
		"  PayloadRef  指向 requestID + 事件区间/spool 偏移，不复制全文",
	}, "\n")
	return prose + "\n\n```text\n" + code + "\n```\n\n## 4. 标题\n\n正文内容。\n"
}

// rawFenceLine finds code lines rendered as one-line paragraphs, which is
// what a chunk starting inside a fence produces. A rendered code block is a
// single text node with newlines in it.
func rawFenceLine(texts []string) string {
	for _, text := range texts {
		line := strings.TrimSpace(text)
		if strings.Contains(line, "\n") {
			continue
		}
		if strings.HasPrefix(line, "AgentRun") || strings.HasPrefix(line, "ThreadID") ||
			strings.HasPrefix(line, "PayloadRef") || strings.HasPrefix(line, "Status") {
			return line
		}
	}
	return ""
}

func TestSplitMarkdownKeepsFenceWhole(t *testing.T) {
	doc := buildFenceDoc()
	if len(doc) <= aguiChunkSize {
		t.Fatalf("doc too short: %d", len(doc))
	}
	chunks := splitMarkdown(doc, aguiChunkSize)
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d", len(chunks))
	}
	found := false
	for _, chunk := range chunks {
		trimmed := strings.TrimSpace(chunk)
		if strings.Contains(chunk, "AgentRun") {
			found = true
			if !strings.HasPrefix(trimmed, "```") || !strings.HasSuffix(trimmed, "```") {
				t.Fatalf("code block split: %q", trimmed)
			}
		}
		if strings.HasPrefix(trimmed, "```") {
			continue
		}
		for _, line := range strings.Split(chunk, "\n") {
			line = strings.TrimSpace(line)
			if line == "ThreadID" || strings.HasPrefix(line, "PayloadRef") {
				t.Fatalf("naked code line in chunk: %q", trimmed)
			}
		}
	}
	if !found {
		t.Fatal("code block lost")
	}
}

func TestSplitMarkdownSplitsLongFenceWithMarkers(t *testing.T) {
	var b strings.Builder
	b.WriteString("```go\n")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "// 第 %02d 行：这是被 fence 包裹的代码行，用来让代码块超过一千字节。\n", i)
	}
	b.WriteString("```\n")
	chunks := splitMarkdown(b.String(), aguiChunkSize)
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d", len(chunks))
	}
	joined := strings.Join(chunks, "")
	for i := 0; i < 40; i++ {
		if !strings.Contains(joined, fmt.Sprintf("第 %02d 行", i)) {
			t.Fatalf("code line %02d lost", i)
		}
	}
	for _, chunk := range chunks {
		trimmed := strings.TrimSpace(chunk)
		if !strings.HasPrefix(trimmed, "```") || !strings.HasSuffix(trimmed, "```") {
			t.Fatalf("chunk without fences: %q", trimmed[:40])
		}
	}
}

func checkFenceRendered(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if raw := rawFenceLine(tt.Texts()); raw != "" {
		t.Fatalf("code block rendered as prose: %q", raw)
	}
	if !tt.HasText("4. 标题") || tt.HasText("## 4. 标题") {
		t.Fatalf("heading after code block mis-rendered: %v", tt.Texts())
	}
	if !tt.HasText("正文内容。") {
		t.Fatalf("prose after code block missing: %v", tt.Texts())
	}
}

func TestModelMarkdownFenceRendering(t *testing.T) {
	doc := buildFenceDoc()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, line := range strings.SplitAfter(doc, "\n") {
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
	checkFenceRendered(t, tt)
}

func TestAGUIMarkdownFenceRendering(t *testing.T) {
	doc := buildFenceDoc()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		for _, line := range strings.SplitAfter(doc, "\n") {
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
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	checkFenceRendered(t, tt)
}
