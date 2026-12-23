package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func findTestEditor(t *testing.T, srv *httptest.Server) (*Root, *Editor, *ui.Tester) {
	t.Helper()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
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
	return root, ed, tt
}

func TestResponseFindInModelView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, delta := range []string{"第一行 needle A\n", "第二行 needle B\n", "普通行\n"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":null}]}\n\n", delta)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	root, ed, tt := findTestEditor(t, srv)
	if ed.StreamMode != 1 {
		t.Fatalf("stream view = %d", ed.StreamMode)
	}
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	root.respFindQuery = "needle"
	tt.Frame()
	tt.Frame()
	if root.respFindView != findViewModel || len(root.respFindHits) != 2 {
		t.Fatalf("model find = view:%d hits:%v", root.respFindView, root.respFindHits)
	}
	modelHit, modelMiss := rowPixel(t, tt, "第一行 needle A"), rowPixel(t, tt, "普通行")
	if modelHit == modelMiss {
		t.Fatalf("model row not highlighted: %v", modelHit)
	}
	if ed.StreamMode != 1 || !tt.HasText("1/2") {
		t.Fatalf("model search left the view: mode=%d texts=%v", ed.StreamMode, tt.Texts())
	}
	// Raw-only tokens do not match while the Model view is on screen.
	root.respFindQuery = "choices"
	tt.Frame()
	if len(root.respFindHits) != 0 || !tt.HasText("0/0") {
		t.Fatalf("raw token matched in model view: %v", root.respFindHits)
	}
	root.respFindQuery = "needle"
	tt.Frame()
	if err := tt.Click("下一个匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.respFindSel != 1 || !tt.HasText("2/2") {
		t.Fatalf("next = sel:%d", root.respFindSel)
	}
}

func TestResponseFindInAGUIView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		for i := 0; i < 3; i++ {
			id := fmt.Sprintf("m%d", i)
			text := fmt.Sprintf("第 %d 段 needle", i)
			if i == 2 {
				text = "普通行"
			}
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":%q,\"role\":\"assistant\"}\n\n", id)
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":%q,\"delta\":%q}\n\n", id, text)
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":%q}\n\n", id)
		}
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	root, ed, tt := findTestEditor(t, srv)
	if ed.StreamMode != 2 {
		t.Fatalf("stream view = %d", ed.StreamMode)
	}
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Type("needle")
	tt.Frame()
	if root.respFindView != findViewAgui || len(root.respFindHits) != 2 {
		t.Fatalf("agui find = view:%d hits:%v", root.respFindView, root.respFindHits)
	}
	if ed.StreamMode != 2 || !tt.HasText("1/2") {
		t.Fatalf("agui search left the view: mode=%d texts=%v", ed.StreamMode, tt.Texts())
	}
	// Event names in the raw stream are not on screen in the AGUI view.
	root.respFindQuery = "RUN_STARTED"
	tt.Frame()
	if len(root.respFindHits) != 0 {
		t.Fatalf("raw event matched in agui view: %v", root.respFindHits)
	}
	root.respFindQuery = "needle"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.respFindSel != 1 || ed.StreamMode != 2 {
		t.Fatalf("agui next = sel:%d mode:%d", root.respFindSel, ed.StreamMode)
	}
}
