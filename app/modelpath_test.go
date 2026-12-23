package app

import "testing"

func TestModelTextExtractor(t *testing.T) {
	fn := ModelTextExtractor("$.payload.msg")
	if fn == nil {
		t.Fatal("extractor missing")
	}
	if got := fn([]byte(`{"payload":{"msg":"A"}}`)); got != "A" {
		t.Fatalf("extract = %q", got)
	}
	if got := fn([]byte(`{"payload":{}}`)); got != "" {
		t.Fatalf("missing path = %q", got)
	}
	if ModelTextExtractor("") != nil {
		t.Fatal("empty path must keep automatic extraction")
	}
}
