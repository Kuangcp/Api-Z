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

func TestModelMarkdownToggle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, delta := range []string{"# 标题\n\n", "**加粗** ", "内容\n\n", "- 项 1\n", "- 项 2\n"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":null}]}\n\n", delta)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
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
	tt.Frame()
	if ed.StreamMode != 1 {
		t.Fatalf("stream view = %d, want Model", ed.StreamMode)
	}
	if !tt.HasText("# 标题") || ed.modelMarkdown {
		t.Fatalf("plain model view = %v markdown=%v", tt.Texts(), ed.modelMarkdown)
	}
	rect, ok := tt.Find("Markdown")
	if !ok {
		t.Fatalf("markdown toggle missing: %v", tt.Texts())
	}
	offPixel := tt.Image().RGBAAt(int(rect.X)+2, int(rect.Y)+2)
	if err := tt.Click("Markdown"); err != nil {
		t.Fatalf("markdown toggle missing: %v", err)
	}
	tt.Frame()
	if onPixel := tt.Image().RGBAAt(int(rect.X)+2, int(rect.Y)+2); onPixel == offPixel {
		t.Fatalf("markdown toggle not highlighted: pixel %v", onPixel)
	}
	if !ed.modelMarkdown {
		t.Fatal("markdown not enabled")
	}
	if tt.HasText("# 标题") || !tt.HasText("标题") || !tt.HasText("加粗") || !tt.HasText("项 1") {
		t.Fatalf("markdown view = %v", tt.Texts())
	}
	// The button highlights while on; sampling the glyph area must change.
	if err := tt.Click("Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed.modelMarkdown || !tt.HasText("# 标题") {
		t.Fatalf("markdown not disabled: markdown=%v texts=%v", ed.modelMarkdown, tt.Texts())
	}

	// History Model view gets the same Markdown toggle.
	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	ed.openHistory(list[0].HARPath)
	ed.histStreamMode = 1
	tt.Frame()
	if !tt.HasText("# 标题") {
		t.Fatalf("history plain view = %v", tt.Texts())
	}
	if err := tt.Click("Markdown"); err != nil {
		t.Fatalf("history markdown toggle missing: %v", err)
	}
	tt.Frame()
	if !ed.histModelMarkdown || tt.HasText("# 标题") || !tt.HasText("标题") {
		t.Fatalf("history markdown view = %v", tt.Texts())
	}
}

func TestCopyModelTextInModelView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, delta := range []string{"# 标题\n\n", "提取后的正文\n"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":null}]}\n\n", delta)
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
	tt.Frame()
	if ed.StreamMode != 1 {
		t.Fatalf("stream view = %d, want Model", ed.StreamMode)
	}

	// Model view copies the extracted text, not the raw events.
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "# 标题\n\n提取后的正文\n" {
		t.Fatalf("model clipboard = %q", got)
	}
	ed.StreamMode = 0
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "data: {") {
		t.Fatalf("raw clipboard = %q", got)
	}

	// History Model view copies its extracted text the same way.
	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	ed.openHistory(list[0].HARPath)
	ed.histStreamMode = 1
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "# 标题\n\n提取后的正文\n" {
		t.Fatalf("history model clipboard = %q", got)
	}
	ed.histStreamMode = 0
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "data: {") {
		t.Fatalf("history raw clipboard = %q", got)
	}
}
