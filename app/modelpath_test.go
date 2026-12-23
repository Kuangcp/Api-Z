package app

import "testing"

func TestModelTextExtractor(t *testing.T) {
	fn := ModelTextExtractor([]string{" $.payload.msg "})
	if fn == nil {
		t.Fatal("extractor missing")
	}
	if got := fn([]byte(`{"payload":{"msg":"A"}}`)); got != "A" {
		t.Fatalf("extract = %q", got)
	}
	if got := fn([]byte(`{"payload":{}}`)); got != "" {
		t.Fatalf("missing path = %q", got)
	}
	if ModelTextExtractor(nil) != nil {
		t.Fatal("no paths must keep automatic extraction")
	}
	if ModelTextExtractor([]string{"  ", ""}) != nil {
		t.Fatal("blank paths must keep automatic extraction")
	}
}

func TestModelTextExtractorMultiplePaths(t *testing.T) {
	fn := ModelTextExtractor([]string{"$.payload.msg", "$.payload.tag"})
	if got := fn([]byte(`{"payload":{"msg":"A","tag":"1"}}`)); got != "A1" {
		t.Fatalf("concatenated = %q", got)
	}
	fn = ModelTextExtractor([]string{"$.payload.msg", "$.payload.other"})
	if got := fn([]byte(`{"payload":{"msg":"A"}}`)); got != "A" {
		t.Fatalf("fallback = %q", got)
	}
}
