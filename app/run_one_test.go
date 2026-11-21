package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunOneAndExchange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Test", "1")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(Request{ID: rid, Name: "Echo", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	env, _ := store.LoadEnvironments()
	res, err := RunOne(context.Background(), store, tree, env, paths, rid, RunOneOptions{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || res.Body != `{"ok":true}` || res.ExchangeID == "" {
		t.Fatalf("result = %#v", res)
	}
	ex, ok, err := store.GetExchange(res.ExchangeID)
	if err != nil || !ok || ex.HARPath == "" {
		t.Fatalf("exchange = %#v, %v, %v", ex, ok, err)
	}
	resp, err := ReadHARResponse(ex.HARPath)
	if err != nil || resp.Status != 200 || resp.Body != `{"ok":true}` {
		t.Fatalf("har = %#v, %v", resp, err)
	}
}
