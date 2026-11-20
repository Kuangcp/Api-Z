package ui

import (
	"encoding/json"
	"testing"

	"api-z/app"
)

func TestMCPFormTypes(t *testing.T) {
	info := app.MCPRequestConfig{
		Kind: "tool",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"text":{"type":"string","description":"Text"},
				"count":{"type":"integer"},
				"ratio":{"type":"number"},
				"enabled":{"type":"boolean"},
				"mode":{"type":"string","enum":["fast","slow"]},
				"nested":{"type":"object"}
			},
			"required":["text"]
		}`),
	}
	fields, err := mcpFields(info, map[string]any{"text": "a", "enabled": true, "nested": map[string]any{"x": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 6 {
		t.Fatalf("fields = %#v", fields)
	}
	byName := map[string]mcpFormField{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	if !byName["text"].Required || byName["count"].Kind != "integer" || byName["enabled"].Kind != "boolean" ||
		byName["mode"].Kind != "enum" || byName["nested"].Kind != "json" {
		t.Fatalf("fields = %#v", fields)
	}

	ed := &Editor{Body: `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"x","arguments":{}}}`}
	ed.mcpForm.Fields = fields
	ed.mcpForm.Source = ed.Body
	for i := range ed.mcpForm.Fields {
		f := &ed.mcpForm.Fields[i]
		switch f.Name {
		case "count":
			f.Value = "3"
		case "ratio":
			f.Value = "1.5"
		case "nested":
			f.Value = `{"x":2}`
		}
	}
	ed.applyMCPForm()
	var doc map[string]any
	if err := json.Unmarshal([]byte(ed.Body), &doc); err != nil {
		t.Fatal(err)
	}
	args := doc["params"].(map[string]any)["arguments"].(map[string]any)
	if args["text"] != "a" || args["count"] != float64(3) || args["enabled"] != true ||
		args["mode"] != "fast" || args["nested"].(map[string]any)["x"] != float64(2) {
		t.Fatalf("arguments = %#v body=%s", args, ed.Body)
	}
}
