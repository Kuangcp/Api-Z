package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

// The send button flips into a same-sized stop button in place while the
// request runs, and the response toolbar no longer duplicates the cancel
// action.
func TestSendButtonFlipsToStop(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-block
	}))
	defer srv.Close()
	defer close(block)

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{
		ID: rid, Name: "Echo", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: text/event-stream",
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	send, ok := tt.AccessByRole(ui.RoleButton, "发送")
	if !ok {
		t.Fatalf("send button not found: %v", tt.Texts())
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	stop, ok := tt.AccessByRole(ui.RoleButton, "停止请求")
	if !ok {
		t.Fatalf("stop button not found: %v", tt.Texts())
	}
	if stop.Bounds != send.Bounds {
		t.Fatalf("send/stop bounds differ: send=%+v stop=%+v", send.Bounds, stop.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "取消请求"); ok {
		t.Fatal("response toolbar still shows a cancel control")
	}

	if err := tt.Click("停止请求"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "停止请求"); ok {
		t.Fatal("stop button still shown after cancelling")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "发送"); !ok {
		t.Fatalf("send button did not come back: %v", tt.Texts())
	}
	if !root.session(rid).Snapshot().Cancelled {
		t.Fatal("session not marked cancelled")
	}
}
