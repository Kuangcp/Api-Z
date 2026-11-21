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

func TestRunCollectionExtractionVariables(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/one" {
			fmt.Fprint(w, `{"token":"abc"}`)
			return
		}
		fmt.Fprintf(w, `{"token":%q}`, r.URL.Query().Get("token"))
	}))
	defer srv.Close()
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Flow")
	one, _ := store.CreateRequest(cid, "", "One")
	two, _ := store.CreateRequest(cid, "", "Two")
	metaOne := MergeExtractions(`{}`, []Extraction{{Enabled: true, Source: "jsonpath", Path: "$.token", Name: "token"}})
	metaTwo := MergeAssertions(`{}`, []Assertion{{Enabled: true, Source: "jsonpath", Path: "$.token", Op: "eq", Value: "abc"}})
	_ = store.SaveRequest(Request{ID: one, Name: "One", Method: "GET", URL: srv.URL + "/one", MetaJSON: metaOne})
	_ = store.SaveRequest(Request{ID: two, Name: "Two", Method: "GET", URL: srv.URL + "/two?token={{token}}", MetaJSON: metaTwo})
	tree, _ := store.LoadTree()
	report, err := RunCollection(context.Background(), store, tree, EnvState{Version: 1}, RunOptions{Collection: "Flow"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed != 2 || report.Failed != 0 {
		t.Fatalf("report = %#v", report)
	}
	if len(report.Requests[0].Extractions) != 1 || report.Requests[0].Extractions[0].Value != "abc" {
		t.Fatalf("extractions = %#v", report.Requests[0].Extractions)
	}
}

func TestRunCollectionResponseSchema(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"bad"}`))
	}))
	defer srv.Close()
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, err := store.ImportPortableCollection(PortableCollection{Name: "Schema", Requests: []PortableRequest{{
		Name: "Bad", Method: "GET", URL: srv.URL,
		MetaJSON: `{"openapi":{"responseContentType":"application/json","responseSchema":{"type":"object","required":["id"],"properties":{"id":{"type":"integer"}}}}}`,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	env, _ := store.LoadEnvironments()
	report, err := RunCollection(context.Background(), store, tree, env, RunOptions{Collection: cid})
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 1 || len(report.Requests) != 1 || report.Requests[0].Schema == nil ||
		report.Requests[0].Schema.Pass || len(report.Requests[0].Schema.Issues) == 0 {
		t.Fatalf("report = %#v", report)
	}
}
