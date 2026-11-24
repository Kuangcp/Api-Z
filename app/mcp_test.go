package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFolderMCPMetaRoundTrip(t *testing.T) {
	paths := PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("MCP")
	fid, _ := store.CreateFolder(cid, "", "drug-stat")
	cfg := MCPServerConfig{Endpoint: "http://127.0.0.1:1/mcp", Transport: "http"}
	meta := SetFolderMCP("{}", cfg)
	meta = MergeAuth(meta, Auth{Type: "bearer", Bearer: []AuthProperty{{Key: "token", Value: "secret"}}})
	meta = SetFolderDescription(meta, "  药物统计 MCP：先用 resolve_entity 确认实体  ")
	if err := store.UpdateNodeMeta(NodeFolder, fid, meta); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	folder, ok := tree.Folder(fid)
	if !ok {
		t.Fatal("folder missing")
	}
	got, ok := FolderMCPInfo(folder.MetaJSON)
	if !ok || got.Endpoint != cfg.Endpoint || got.Transport != "http" {
		t.Fatalf("mcp = %#v / %#v", got, ok)
	}
	auth := tree.EffectiveFolderAuth(fid)
	if auth.Type != "bearer" || auth.Property(auth.Bearer, "token") != "secret" {
		t.Fatalf("folder auth = %#v", auth)
	}
	if desc := FolderDescription(folder.MetaJSON); desc != "药物统计 MCP：先用 resolve_entity 确认实体" {
		t.Fatalf("folder description = %q", desc)
	}
	if desc := FolderDescription(SetFolderDescription(folder.MetaJSON, "  ")); desc != "" {
		t.Fatalf("description not cleared: %q", desc)
	}

	item := MCPItem{Kind: MCPKindTool, Identity: "echo", Name: "echo",
		Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)}
	reqCfg := item.RequestConfig()
	if reqCfg.Method != "tools/call" || reqCfg.SyncKey != "tool:echo" {
		t.Fatalf("request config = %#v", reqCfg)
	}
	metaJSON := MCPRequestMetaJSON(reqCfg)
	back, ok := MCPRequestInfo(metaJSON)
	if !ok || back.Method != "tools/call" || back.Name != "echo" || len(back.Schema) == 0 {
		t.Fatalf("request meta = %#v / %q", back, metaJSON)
	}
	body := item.DefaultBody()
	if !strings.Contains(body, "tools/call") || !strings.Contains(body, `"echo"`) {
		t.Fatalf("default body = %q", body)
	}
	// Removing the endpoint unbinds the folder.
	if unbound, ok := FolderMCPInfo(SetFolderMCP(meta, MCPServerConfig{})); ok || unbound.Endpoint != "" {
		t.Fatalf("unbind = %#v / %v", unbound, ok)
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

func TestBuildMCPRequestSpecEmptyBody(t *testing.T) {
	_, err := BuildMCPRequestSpec("http://example.com/mcp", "2025-11-25", "",
		"  ", "", MCPRequestConfig{Kind: "raw", Method: "tools/list"}, Auth{Type: "noauth"}, nil)
	if err == nil || !strings.Contains(err.Error(), "MCP 请求体为空") {
		t.Fatalf("empty body error = %v", err)
	}
	if !strings.Contains(err.Error(), "tools/list") {
		t.Fatalf("empty body error lacks example: %v", err)
	}
}
