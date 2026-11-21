package app

import "testing"

func TestEvaluateExtractions(t *testing.T) {
	results := EvaluateExtractions([]Extraction{
		{Enabled: true, Source: "jsonpath", Path: "$.token", Name: "token"},
		{Enabled: true, Source: "header", Path: "X-Trace", Name: "trace"},
		{Enabled: true, Source: "jsonpath", Path: "$.missing", Name: "missing"},
	}, 200, []string{"X-Trace: abc"}, `{"token":"t-1"}`, 12)
	if len(results) != 3 || !results[0].Found || results[0].Value != "t-1" ||
		!results[1].Found || results[1].Value != "abc" || results[2].Found {
		t.Fatalf("results = %#v", results)
	}
}
