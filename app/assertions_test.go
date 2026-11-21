package app

import "testing"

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
