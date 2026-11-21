package ui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-z/app"
)

func TestMCPSendRequestUsesUITab(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	before := len(root.tabs)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := root.mcpSendRequest(ctx, rid, app.MCPSendOptions{Timeout: 5 * time.Second, MaxBody: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || res.Body != `{"ok":true}` || res.ExchangeID == "" {
		t.Fatalf("result = %#v", res)
	}
	if len(root.tabs) != before || root.tabs[0].ID != rid {
		t.Fatalf("UI tab not reused: %#v", root.tabs)
	}
	if len(root.tabs[0].AssertionResults) != 0 {
		t.Fatal("unexpected assertion state")
	}
}
