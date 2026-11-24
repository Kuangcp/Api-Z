package app

import (
	"strings"
	"testing"

	"api-z/httpclient"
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

func TestAgentAssertions(t *testing.T) {
	agent := AgentMetrics{
		Tools:  []string{"get_weather", "search"},
		Usage:  httpclient.TokenUsage{PromptTokens: 20, CompletionTokens: 8, TotalTokens: 28},
		Status: "finished",
	}
	assertions := []Assertion{
		{Enabled: true, Source: "tool_sequence", Op: "eq", Value: "get_weather -> search"},
		{Enabled: true, Source: "tool_sequence", Op: "contains", Value: "search"},
		{Enabled: true, Source: "tool_count", Op: "eq", Value: "2"},
		{Enabled: true, Source: "tokens", Path: "total", Op: "lt", Value: "100"},
		{Enabled: true, Source: "tokens", Path: "prompt", Op: "gt", Value: "10"},
		{Enabled: true, Source: "run_status", Op: "eq", Value: "finished"},
		{Enabled: true, Source: "tool_sequence", Op: "matches", Value: "get_weather.*search"},
	}
	results := EvaluateAssertionsWithAgent(assertions, 200, nil, "", 10, agent)
	if len(results) != len(assertions) {
		t.Fatalf("results = %d", len(results))
	}
	for _, r := range results {
		if !r.Pass || r.Error != "" {
			t.Fatalf("assertion failed: %#v", r)
		}
	}

	// Missing usage must fail a token budget instead of comparing against 0.
	results = EvaluateAssertionsWithAgent([]Assertion{
		{Enabled: true, Source: "tokens", Path: "total", Op: "lt", Value: "100"},
	}, 200, nil, "", 10, AgentMetrics{})
	if len(results) != 1 || results[0].Pass || results[0].Error == "" {
		t.Fatalf("missing usage = %#v", results)
	}
}

func TestAgentAssertionFailure(t *testing.T) {
	results := EvaluateAssertionsWithAgent([]Assertion{
		{Enabled: true, Source: "tool_sequence", Op: "eq", Value: "expected -> order"},
		{Enabled: true, Source: "tool_count", Op: "eq", Value: "3"},
	}, 200, nil, "", 10, AgentMetrics{Tools: []string{"actual"}, Usage: httpclient.TokenUsage{TotalTokens: 5}, Status: "finished"})
	if len(results) != 2 || results[0].Pass || results[1].Pass {
		t.Fatalf("results = %#v", results)
	}
	if results[0].Actual != "actual" || results[0].Snippet != "" {
		t.Fatalf("tool sequence failure = %#v", results[0])
	}
}
