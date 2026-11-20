package ui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDefaultMCPInputResponses(t *testing.T) {
	msg := mcpMessage{Kind: "input", Raw: []byte(`{"jsonrpc":"2.0","id":1,"result":{"resultType":"input_required","inputRequests":{"login":{"method":"elicitation/create","params":{"message":"name"}},"roots":{"method":"roots/list"}},"requestState":"opaque"}}`)}
	out := defaultMCPInputResponses(msg)
	login, _ := out["login"].(map[string]any)
	if login["action"] != "accept" {
		t.Fatalf("login response = %#v", login)
	}
	if _, ok := out["roots"].(map[string]any)["roots"]; !ok {
		t.Fatalf("roots response = %#v", out)
	}
}

func TestBuildMCPRetryBody(t *testing.T) {
	original := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"a":1}}}`
	body, err := buildMCPRetryBody(original, map[string]any{"login": map[string]any{"action": "accept"}}, "opaque-state")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["id"]; ok {
		t.Fatalf("retry kept old id: %s", body)
	}
	params := doc["params"].(map[string]any)
	if params["requestState"] != "opaque-state" || params["inputResponses"] == nil || params["name"] != "x" {
		t.Fatalf("retry params = %#v", params)
	}
	if !strings.Contains(body, `"a": 1`) {
		t.Fatalf("original params lost: %s", body)
	}
}
