package app

import (
	"strings"
	"testing"
)

func TestModelExtractPathAndExtractor(t *testing.T) {
	meta := MergeModelExtractPath(`{"auth":{"type":"bearer"}}`, " $.payload.msg ")
	if got := ModelExtractPath(meta); got != "$.payload.msg" {
		t.Fatalf("path = %q", got)
	}
	if !strings.Contains(meta, `"auth"`) {
		t.Fatalf("other meta lost: %s", meta)
	}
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
	if got := ModelExtractPath(MergeModelExtractPath(meta, "  ")); got != "" {
		t.Fatalf("path not cleared: %q", got)
	}
	if ModelTextExtractor("") != nil {
		t.Fatal("empty path must keep automatic extraction")
	}
}
