package ui

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestOpenAPIBodySchemaFormUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	doc := `{"openapi":"3.1.0","info":{"title":"x","version":"1"},"paths":{"/users":{"post":{
	  "requestBody":{"content":{"application/json":{"schema":{
	    "type":"object","required":["name"],"properties":{
	      "name":{"type":"string"},"age":{"type":"integer"},"admin":{"type":"boolean"}
	    }
	  }}}},
	  "responses":{"200":{"description":"ok"}}
	}}}}`
	cid, _, err := root.importOpenAPIText(doc, "https://api.example.com/openapi.json", "Body Form", &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL})
	if err != nil {
		t.Fatal(err)
	}
	tree, _ = store.LoadTree()
	var rid string
	for _, req := range tree.Requests {
		if req.CollectionID == cid {
			rid = req.ID
		}
	}
	if rid == "" {
		t.Fatal("imported request missing")
	}
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("Schema 表单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !ed.bodySchemaMode || len(ed.bodySchemaFields) != 3 {
		t.Fatalf("schema mode=%v fields=%#v", ed.bodySchemaMode, ed.bodySchemaFields)
	}
	for i := range ed.bodySchemaFields {
		if ed.bodySchemaFields[i].Key == "name" {
			ed.bodySchemaFields[i].Value = "changed"
		}
	}
	ed.writeSchemaBody()
	var body map[string]any
	if err := json.Unmarshal([]byte(ed.Body), &body); err != nil || body["name"] != "changed" {
		t.Fatalf("body = %q, %v", ed.Body, err)
	}
	if !tt.HasText("name *") || !tt.HasText("integer") {
		t.Fatalf("schema labels missing: %v", tt.Texts())
	}
}
