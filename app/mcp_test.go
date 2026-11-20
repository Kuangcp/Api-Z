package app

import (
	"encoding/json"
	"strings"
	"testing"

	"api-z/mcp"
)

func TestMergeMCPCatalog(t *testing.T) {
	paths := PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("MCP")
	cfg := MCPServerConfig{Endpoint: "http://127.0.0.1:1/mcp", Transport: "http"}
	_ = store.UpdateNodeMeta(NodeCollection, cid, SetCollectionMCP("{}", cfg))
	cat := mcp.Catalog{
		ProtocolVersion: "2025-11-25",
		ServerInfo:      mcp.ServerInfo{Name: "Demo", Version: "1"},
		Items: []mcp.Item{
			{Kind: mcp.KindTool, Identity: "echo", Name: "echo", Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)},
			{Kind: mcp.KindResource, Identity: "file:///a", Name: "a", URI: "file:///a"},
			{Kind: mcp.KindResourceTemplate, Identity: "file:///{path}", Name: "file", URI: "file:///{path}"},
			{Kind: mcp.KindPrompt, Identity: "sum", Name: "sum"},
		},
	}
	stats, err := store.MergeMCPCatalog(cid, cfg, cat)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Folders != 3 || stats.Added != 4 {
		t.Fatalf("stats = %#v", stats)
	}
	tree, _ := store.LoadTree()
	if len(tree.Folders) != 3 || len(tree.Requests) != 4 {
		t.Fatalf("tree = %#v", tree)
	}
	var tool Request
	for _, r := range tree.Requests {
		if r.Name == "echo" {
			tool = r
		}
	}
	if tool.Method != "MCP" || !strings.Contains(tool.URL, "/mcp") ||
		!strings.Contains(tool.MetaJSON, `"syncKey":"tool:echo"`) ||
		!strings.Contains(tool.BodyText, "tools/call") {
		t.Fatalf("tool = %#v", tool)
	}
	// Local edits survive a refresh.
	tool.BodyText = `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"echo","arguments":{"text":"local"}}}`
	_ = store.SaveRequest(tool)
	cat.Items[0].Description = "changed"
	stats, err = store.MergeMCPCatalog(cid, cfg, cat)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Updated != 4 {
		t.Fatalf("refresh stats = %#v", stats)
	}
	got, _, _ := store.GetRequest(tool.ID)
	if !strings.Contains(got.BodyText, `"local"`) {
		t.Fatalf("local body lost: %q", got.BodyText)
	}
	col, _ := tree.Collection(cid)
	if info, ok := CollectionMCPInfo(col.MetaJSON); !ok || info.ResolvedVersion != "2025-11-25" || info.ServerInfo.Name != "Demo" {
		t.Fatalf("collection mcp meta = %#v / %#v", info, col.MetaJSON)
	}
}

func TestBuildMCPRequestSpec(t *testing.T) {
	info := MCPRequestConfig{Kind: "tool", Method: "tools/call", Name: "echo"}
	spec, err := BuildMCPRequestSpec("http://example.com/mcp", "2026-07-28", "",
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`,
		"", info, Auth{Type: "noauth"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.URL != "http://example.com/mcp" {
		t.Fatalf("spec = %#v", spec)
	}
	var hs []Header
	for _, h := range spec.Headers {
		hs = append(hs, Header{Name: h.Name, Value: h.Value})
	}
	if HeaderValue(hs, "Mcp-Method") != "tools/call" || HeaderValue(hs, "Mcp-Name") != "echo" ||
		HeaderValue(hs, "Mcp-Protocol-Version") != "2026-07-28" {
		t.Fatalf("headers = %#v", hs)
	}
	var body map[string]any
	if err := json.Unmarshal(spec.Body, &body); err != nil {
		t.Fatal(err)
	}
	params := body["params"].(map[string]any)
	meta := params["_meta"].(map[string]any)
	if meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" {
		t.Fatalf("body = %#v", body)
	}
	if _, ok := body["id"]; !ok {
		t.Fatalf("id missing: %#v", body)
	}

	legacy, err := BuildMCPRequestSpec("http://example.com/mcp", "2025-11-25", "sess-1",
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"echo"}}`,
		"", info, Auth{Type: "noauth"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hs = nil
	for _, h := range legacy.Headers {
		hs = append(hs, Header{Name: h.Name, Value: h.Value})
	}
	if HeaderValue(hs, "Mcp-Session-Id") != "sess-1" || HeaderValue(hs, "Mcp-Method") != "" {
		t.Fatalf("legacy headers = %#v", hs)
	}
}
