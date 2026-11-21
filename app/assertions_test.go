package app

import (
	"strings"
	"testing"
)

func TestEvaluateAssertions(t *testing.T) {
	body := `{"data":{"items":[{"id":7}],"ok":true}}`
	assertions := []Assertion{
		{Enabled: true, Source: "status", Op: "eq", Value: "200"},
		{Enabled: true, Source: "header", Path: "Content-Type", Op: "contains", Value: "json"},
		{Enabled: true, Source: "jsonpath", Path: "$.data.items[0].id", Op: "eq", Value: "7"},
		{Enabled: true, Source: "jsonpath", Path: "$.data.ok", Op: "eq", Value: "true"},
		{Enabled: true, Source: "body", Op: "contains", Value: "items"},
		{Enabled: true, Source: "duration", Op: "lt", Value: "1000"},
		{Enabled: false, Source: "status", Op: "eq", Value: "500"},
	}
	results := EvaluateAssertions(assertions, 200, []string{"Content-Type: application/json"}, body, 42)
	if len(results) != 6 {
		t.Fatalf("results = %d", len(results))
	}
	for _, r := range results {
		if !r.Pass {
			t.Fatalf("failed = %#v", r)
		}
	}
}

func TestAssertionFailureSnippets(t *testing.T) {
	body := `{"padding":"` + strings.Repeat("x", 120) + `","data":{"id":7},"tail":"done"}`
	results := EvaluateAssertions([]Assertion{
		{Enabled: true, Source: "jsonpath", Path: "$.data.id", Op: "eq", Value: "8"},
		{Enabled: true, Source: "header", Path: "Content-Type", Op: "eq", Value: "text/plain"},
		{Enabled: true, Source: "jsonpath", Path: "$.missing", Op: "eq", Value: "x"},
	}, 200, []string{"Content-Type: application/json"}, body, 1)
	if len(results) != 3 {
		t.Fatalf("results = %#v", results)
	}
	if !strings.Contains(results[0].Snippet, `"id":7`) || !strings.HasPrefix(results[0].Snippet, "…") {
		t.Fatalf("jsonpath snippet = %q", results[0].Snippet)
	}
	if results[1].Snippet != "Content-Type: application/json" {
		t.Fatalf("header snippet = %q", results[1].Snippet)
	}
	if results[2].Snippet == "" || !strings.Contains(results[2].Snippet, `"padding"`) {
		t.Fatalf("missing snippet = %q", results[2].Snippet)
	}
}
