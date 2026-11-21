package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpenAPIExportBasic(t *testing.T) {
	p := PortableCollection{
		Name: "Demo",
		Auth: &Auth{Type: "bearer"},
		Folders: []PortableFolder{{
			Name: "Users",
			Requests: []PortableRequest{{
				Name:        "Get user",
				Method:      "GET",
				URL:         "https://api.example.com/users/{id}?existing=1",
				HeadersText: "Content-Type: application/json\nX-Trace: trace-1\nAuthorization: secret",
				ParamsText:  "page: 2",
				BodyText:    `{"name":"demo","active":true}`,
			}},
		}},
		Requests: []PortableRequest{{
			Name: "Create", Method: "POST", URL: "https://api.example.com/users",
			HeadersText: "Content-Type: multipart/form-data",
			BodyText:    "name: demo\nfile: @/tmp/demo.txt",
		}},
	}
	data, err := OpenAPIJSON(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %v", doc["openapi"])
	}
	servers := doc["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["url"] != "https://api.example.com" {
		t.Fatalf("servers = %#v", servers)
	}
	paths := doc["paths"].(map[string]any)
	getOp := paths["/users/{id}"].(map[string]any)["get"].(map[string]any)
	params := getOp["parameters"].([]any)
	got := map[string]string{}
	for _, raw := range params {
		param := raw.(map[string]any)
		example, _ := param["example"].(string)
		got[param["in"].(string)+":"+param["name"].(string)] = example
	}
	for _, key := range []string{"path:id", "query:page", "query:existing", "header:X-Trace"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("missing %s in %#v", key, got)
		}
	}
	if _, ok := got["header:Authorization"]; ok {
		t.Fatalf("authorization leaked into parameters: %#v", got)
	}
	if getOp["tags"].([]any)[0] != "Users" {
		t.Fatalf("tags = %#v", getOp["tags"])
	}
	body := getOp["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	if body["example"].(map[string]any)["name"] != "demo" {
		t.Fatalf("body = %#v", body)
	}
	post := paths["/users"].(map[string]any)["post"].(map[string]any)
	media := post["requestBody"].(map[string]any)["content"].(map[string]any)["multipart/form-data"].(map[string]any)
	props := media["schema"].(map[string]any)["properties"].(map[string]any)
	if props["file"].(map[string]any)["format"] != "binary" {
		t.Fatalf("multipart props = %#v", props)
	}
	sec := doc["components"].(map[string]any)["securitySchemes"].(map[string]any)["bearerAuth"]
	if sec.(map[string]any)["scheme"] != "bearer" {
		t.Fatalf("security = %#v", sec)
	}

	parsed, err := ParseOpenAPI(string(data), "", "Demo", "c1", &OpenAPIRoot{Mode: OpenAPIRootBaseURL})
	if err != nil || parsed.Requests != 2 {
		t.Fatalf("roundtrip = %#v, %v", parsed, err)
	}
	if !strings.Contains(string(data), `"operationId": "Create"`) {
		t.Fatalf("operation id missing: %s", data)
	}
}

func TestOpenAPIRequestBodySchemaStored(t *testing.T) {
	doc := `{"openapi":"3.1.0","info":{"title":"x","version":"1"},"paths":{"/users":{"post":{
	  "requestBody":{"content":{"application/json":{"schema":{
	    "type":"object","properties":{"name":{"type":"string"},"age":{"type":"integer"}}
	  }}}},
	  "responses":{"200":{"description":"ok","content":{"application/json":{"schema":{
	    "type":"object","required":["id"],"properties":{"id":{"type":"integer"}}
	  }}}}}
	}}}}`
	p, err := ParseOpenAPI(doc, "https://api.example.com/openapi.json", "Users", "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req := p.Portable.Folders[0].Requests[0]
	if !strings.Contains(req.MetaJSON, `"bodySchema"`) || !strings.Contains(req.MetaJSON, `"bodyContentType":"application/json"`) {
		t.Fatalf("meta = %s", req.MetaJSON)
	}
	if !strings.Contains(req.MetaJSON, `"name":{"type":"string"}`) {
		t.Fatalf("schema missing = %s", req.MetaJSON)
	}
	if !strings.Contains(req.MetaJSON, `"responseSchema"`) || !strings.Contains(req.MetaJSON, `"required":["id"]`) {
		t.Fatalf("response schema missing = %s", req.MetaJSON)
	}
}
