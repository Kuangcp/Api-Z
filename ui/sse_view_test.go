package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

// sseSniffStream sends body events to an SSE test server.
func sseSniffStream(t *testing.T, body func(w http.ResponseWriter, fl http.Flusher)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		body(w, w.(http.Flusher))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sniffedEditor(t *testing.T, url string) (*Root, *Editor, *ui.Tester) {
	t.Helper()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: url})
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

func TestSSEAutoSelectsAGUIView(t *testing.T) {
	srv := sseSniffStream(t, func(w http.ResponseWriter, fl http.Flusher) {
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":\"你好\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	})
	_, ed, tt := sniffedEditor(t, srv.URL)
	if ed.StreamMode != 2 {
		t.Fatalf("AG-UI stream selected view %d, want 2", ed.StreamMode)
	}
	if !tt.HasText("你好") || !tt.HasText("AGUI") {
		t.Fatalf("AGUI view not rendered: %v", tt.Texts())
	}
}

func TestSSEAutoSelectsModelView(t *testing.T) {
	srv := sseSniffStream(t, func(w http.ResponseWriter, fl http.Flusher) {
		for _, delta := range []string{"你", "好"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":null}]}\n\n", delta)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	})
	_, ed, tt := sniffedEditor(t, srv.URL)
	if ed.StreamMode != 1 {
		t.Fatalf("model stream selected view %d, want 1", ed.StreamMode)
	}
	if !tt.HasText("你好") || !tt.HasText("Model") {
		t.Fatalf("Model view not rendered: %v", tt.Texts())
	}
}

func TestSSEAutoKeepRawForPlainEvents(t *testing.T) {
	srv := sseSniffStream(t, func(w http.ResponseWriter, fl http.Flusher) {
		for i := range 6 {
			fmt.Fprintf(w, "data: {\"n\":%d}\n\n", i)
		}
		fl.Flush()
	})
	_, ed, _ := sniffedEditor(t, srv.URL)
	if ed.StreamMode != 0 {
		t.Fatalf("plain stream selected view %d, want Raw", ed.StreamMode)
	}
	if !ed.viewSniffed {
		t.Fatal("plain stream was not sniffed")
	}
}

func TestSSESniffKeepsUserChoice(t *testing.T) {
	release := make(chan struct{})
	first := make(chan struct{})
	srv := sseSniffStream(t, func(w http.ResponseWriter, fl http.Flusher) {
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fl.Flush()
		close(first)
		<-release
		for i := range 5 {
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":\"%d\"}\n\n", i)
		}
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	})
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
	<-first
	tt.Frame()
	if ed.viewSniffed {
		t.Fatal("sniffed after a single event")
	}
	// The user switches to Model before the fifth event arrives.
	if err := tt.Click("Raw"); err != nil {
		t.Fatalf("open view select: %v", err)
	}
	if err := tt.Click("Model"); err != nil {
		t.Fatalf("pick Model: %v", err)
	}
	tt.Frame()
	if !ed.viewPicked || ed.StreamMode != 1 {
		t.Fatalf("user pick not applied: picked=%v mode=%d", ed.viewPicked, ed.StreamMode)
	}
	close(release)
	root.session(rid).Wait()
	tt.Frame()
	if ed.StreamMode != 1 {
		t.Fatalf("sniff overrode the user's view: mode=%d", ed.StreamMode)
	}
}
