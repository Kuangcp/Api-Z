package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunCollectionAssertions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"id":7}`)
	}))
	defer srv.Close()
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	passID, _ := store.CreateRequest(cid, "", "Pass")
	failID, _ := store.CreateRequest(cid, "", "Fail")
	passMeta := MergeAssertions(`{}`, []Assertion{
		{Enabled: true, Source: "status", Op: "eq", Value: "200"},
		{Enabled: true, Source: "jsonpath", Path: "$.id", Op: "eq", Value: "7"},
	})
	failMeta := MergeAssertions(`{}`, []Assertion{
		{Enabled: true, Source: "jsonpath", Path: "$.id", Op: "eq", Value: "8"},
	})
	_ = store.SaveRequest(Request{ID: passID, Name: "Pass", Method: "GET", URL: srv.URL, MetaJSON: passMeta})
	_ = store.SaveRequest(Request{ID: failID, Name: "Fail", Method: "GET", URL: srv.URL, MetaJSON: failMeta})
	tree, _ := store.LoadTree()
	report, err := RunCollection(context.Background(), store, tree, EnvState{Version: 1}, RunOptions{Collection: "Demo"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed != 1 || report.Failed != 1 || len(report.Requests) != 2 {
		t.Fatalf("report = %#v", report)
	}
}
