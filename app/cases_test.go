package app

import (
	"strings"
	"testing"
)

func TestRequestCasesRoundTrip(t *testing.T) {
	meta := `{"auth":{"type":"bearer"},"color":"red"}`
	cases := []RequestCase{{
		Name: "success", Method: "POST", URL: "https://example.com/x",
		HeadersText: "X-Test: 1", ParamsText: "a: 1", BodyText: `{"ok":true}`,
		Auth: &Auth{Type: "noauth"},
	}}
	got := MergeCases(meta, cases)
	parsed := ParseCases(got)
	if len(parsed) != 1 || parsed[0].Name != "success" || parsed[0].BodyText != `{"ok":true}` {
		t.Fatalf("parsed = %#v", parsed)
	}
	if parsed[0].Auth == nil || parsed[0].Auth.Type != "noauth" {
		t.Fatalf("auth = %#v", parsed[0].Auth)
	}
	for _, want := range []string{`"color":"red"`, `"auth"`, `"cases"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("meta lost %s: %s", want, got)
		}
	}
	if got := MergeCases(got, nil); strings.Contains(got, `"cases"`) {
		t.Fatalf("cases not removed: %s", got)
	}
}
