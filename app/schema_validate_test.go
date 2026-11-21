package app

import "testing"

func TestValidateJSONSchema(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"id", "name"},
		"properties": map[string]any{
			"id":   map[string]any{"type": "integer"},
			"name": map[string]any{"type": "string"},
			"tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"meta": map[string]any{"type": "object", "additionalProperties": false,
				"properties": map[string]any{"ok": map[string]any{"type": "boolean"}}},
		},
	}
	ok := ValidateJSONSchema(schema, `{"id":1,"name":"a","tags":["x"],"meta":{"ok":true}}`)
	if !ok.Checked || !ok.Pass {
		t.Fatalf("valid = %#v", ok)
	}
	bad := ValidateJSONSchema(schema, `{"id":"x","tags":[1],"meta":{"extra":1}}`)
	if bad.Pass || len(bad.Issues) < 3 {
		t.Fatalf("bad = %#v", bad)
	}
	invalid := ValidateJSONSchema(schema, `not-json`)
	if invalid.Pass || len(invalid.Issues) != 1 {
		t.Fatalf("invalid = %#v", invalid)
	}
}
