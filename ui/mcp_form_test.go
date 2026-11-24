package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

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

func TestMCPFormInvalidJSONKeepsFocus(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Drug")
	schema := json.RawMessage(`{
		"type":"object",
		"properties":{"drug":{"type":"array","items":{"type":"string"}}},
		"required":["drug"]
	}`)
	cfg := app.MCPRequestConfig{
		Kind: "tool", SyncKey: "tool:search_drugs", Method: "tools/call",
		Name: "search_drugs", Schema: schema,
	}
	body := `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"search_drugs","arguments":{}}}`
	_ = store.SaveRequest(app.Request{
		ID: rid, Name: "Drug", Method: "MCP", URL: "http://127.0.0.1:1/mcp",
		BodyText: body, MetaJSON: app.MCPRequestMetaJSON(cfg),
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	field, ok := tt.AccessByRole(ui.RoleTextField, "drug")
	if !ok {
		t.Fatalf("drug field not found: %#v", tt.AccessAll())
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Frame()
	if !tt.Focused("drug") {
		t.Fatal("drug field did not take focus")
	}
	tt.Type("[")
	tt.Frame()
	ed := root.tabs[0]
	if !strings.Contains(ed.mcpForm.Err, "drug 不是合法 JSON") {
		t.Fatalf("form error = %q", ed.mcpForm.Err)
	}
	if !tt.Focused("drug") {
		t.Fatal("focus left the field when JSON became invalid")
	}
	tt.Type(`"a"]`)
	tt.Frame()
	if ed.mcpForm.Err != "" {
		t.Fatalf("form error after fixing JSON = %q", ed.mcpForm.Err)
	}
	if !tt.Focused("drug") {
		t.Fatal("focus left the field after JSON became valid")
	}
	if !strings.Contains(ed.Body, `"drug": [`) || !strings.Contains(ed.Body, `"a"`) {
		t.Fatalf("body = %s", ed.Body)
	}
}
