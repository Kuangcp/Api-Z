package app

import (
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"

	mcpsdk "github.com/mark3labs/mcp-go/mcp"

	"api-z/httpclient"
	"api-z/mcp"
)

type MCPServerConfig struct {
	Endpoint        string          `json:"endpoint,omitempty"`
	Transport       string          `json:"transport,omitempty"`
	Protocol        string          `json:"protocol,omitempty"`
	ResolvedVersion string          `json:"resolvedVersion,omitempty"`
	ServerInfo      mcp.ServerInfo  `json:"serverInfo,omitempty"`
	Capabilities    json.RawMessage `json:"capabilities,omitempty"`
	RefreshedAt     int64           `json:"refreshedAt,omitempty"`
}

type MCPRequestConfig struct {
	Kind      string          `json:"kind"`
	SyncKey   string          `json:"syncKey"`
	Method    string          `json:"method"`
	Name      string          `json:"name,omitempty"`
	URI       string          `json:"uri,omitempty"`
	Schema    json.RawMessage `json:"schema,omitempty"`
	Arguments []mcp.PromptArg `json:"arguments,omitempty"`
	Mode      string          `json:"mode,omitempty"`
}

func FolderMCPInfo(metaJSON string) (MCPServerConfig, bool) {
	var meta struct {
		MCP MCPServerConfig `json:"mcp"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta) != nil || strings.TrimSpace(meta.MCP.Endpoint) == "" {
		return MCPServerConfig{}, false
	}
	if meta.MCP.Transport == "" {
		meta.MCP.Transport = "http"
	}
	return meta.MCP, true
}

func SetFolderMCP(metaJSON string, cfg MCPServerConfig) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		delete(meta, "mcp")
	} else {
		raw, _ := json.Marshal(cfg)
		meta["mcp"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

func MCPRequestInfo(metaJSON string) (MCPRequestConfig, bool) {
	var meta struct {
		MCP MCPRequestConfig `json:"mcp"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta) != nil || meta.MCP.Method == "" {
		return MCPRequestConfig{}, false
	}
	return meta.MCP, true
}

func mcpRequestMeta(metaJSON string, cfg MCPRequestConfig) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	raw, _ := json.Marshal(cfg)
	meta["mcp"] = raw
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

// MCPItem kinds mirror mcp-go's catalog kinds, re-exported so the UI layer
// does not import the protocol package.
const (
	MCPKindTool             = "tool"
	MCPKindResource         = "resource"
	MCPKindResourceTemplate = "resource_template"
	MCPKindPrompt           = "prompt"
)

// MCPItem is one catalog entry. Catalog entries are never persisted as
// requests: they live in memory and render as virtual leaves under the folder
// that owns the MCP binding.
type MCPItem struct {
	Kind        string
	Identity    string
	Name        string
	Title       string
	Description string
	URI         string
	MIMEType    string
	Schema      json.RawMessage
	Arguments   []mcp.PromptArg
}

// MCPCatalog is the in-memory view of one server's catalog.
type MCPCatalog struct {
	Items           []MCPItem
	ProtocolVersion string
	ServerInfo      mcp.ServerInfo
	Capabilities    json.RawMessage
}

func newMCPItem(item mcp.Item) MCPItem {
	return MCPItem{
		Kind: string(item.Kind), Identity: item.Identity, Name: item.Name, Title: item.Title,
		Description: item.Description, URI: item.URI, MIMEType: item.MIMEType,
		Schema: item.Schema, Arguments: item.Arguments,
	}
}

func (it MCPItem) DisplayName() string {
	if strings.TrimSpace(it.Name) != "" {
		return it.Name
	}
	if it.URI != "" {
		return it.URI
	}
	return it.Identity
}

func (it MCPItem) SyncKey() string { return it.Kind + ":" + it.Identity }

func (it MCPItem) Method() string { return mcpMethodForKind(it.Kind) }

func (it MCPItem) RequestConfig() MCPRequestConfig {
	cfg := MCPRequestConfig{
		Kind: it.Kind, SyncKey: it.SyncKey(), Method: it.Method(),
		Name: it.DisplayName(), URI: it.URI, Schema: it.Schema,
		Arguments: it.Arguments, Mode: "json",
	}
	return cfg
}

func (it MCPItem) DefaultBody() string {
	var doc map[string]any
	switch it.Kind {
	case MCPKindTool:
		doc = map[string]any{"jsonrpc": "2.0", "method": "tools/call",
			"params": map[string]any{"name": it.Identity, "arguments": map[string]any{}}}
	case MCPKindResource, MCPKindResourceTemplate:
		doc = map[string]any{"jsonrpc": "2.0", "method": "resources/read",
			"params": map[string]any{"uri": it.URI}}
	case MCPKindPrompt:
		doc = map[string]any{"jsonrpc": "2.0", "method": "prompts/get",
			"params": map[string]any{"name": it.Identity, "arguments": map[string]any{}}}
	default:
		return "{}"
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

func mcpMethodForKind(kind string) string {
	switch kind {
	case MCPKindResource, MCPKindResourceTemplate:
		return "resources/read"
	case MCPKindPrompt:
		return "prompts/get"
	default:
		return "tools/call"
	}
}

// MCPRequestMetaJSON stamps the MCP request metadata the editor uses for the
// parameter form and kind labels.
func MCPRequestMetaJSON(cfg MCPRequestConfig) string {
	return mcpRequestMeta("", cfg)
}

var mcpCallID atomic.Int64

func nextMCPCallID() int64 {
	return mcpCallID.Add(1)
}

// BuildMCPRequestSpec prepares one raw JSON-RPC call for the existing Session
// engine. mcp-go negotiated the version/session; this function only mirrors
// the headers and modern _meta required by the wire protocol.
func BuildMCPRequestSpec(endpoint, protocolVersion, sessionID, bodyText, headersText string,
	info MCPRequestConfig, auth Auth, vars map[string]string) (httpclient.Spec, error) {
	body := ApplyVariables(bodyText, vars)
	prepared, method, params, err := prepareMCPBody(body, info.Method, protocolVersion)
	if err != nil {
		return httpclient.Spec{}, err
	}
	headers := headersText
	headers = setMCPHeader(headers, "Accept", "application/json, text/event-stream")
	headers = setMCPHeader(headers, "Content-Type", "application/json")
	if protocolVersion != "" {
		headers = setMCPHeader(headers, mcpsdk.HeaderProtocolVersion, protocolVersion)
	}
	if sessionID != "" && !mcpsdk.IsModernProtocol(protocolVersion) {
		headers = setMCPHeader(headers, mcpsdk.HeaderSessionID, sessionID)
	}
	for name, value := range mcpsdk.StandardHeaders(protocolVersion, mcpsdk.MCPMethod(method), params) {
		headers = setMCPHeader(headers, name, value)
	}
	spec := BuildSpec("POST", endpoint, headers, "", prepared, auth, vars)
	return spec, nil
}

func prepareMCPBody(body, fallbackMethod, protocolVersion string) (string, string, json.RawMessage, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return "", "", nil, errors.New("MCP 请求体为空：请在 Body 填写 JSON-RPC（如 {\"jsonrpc\":\"2.0\",\"method\":\"tools/list\"}），" +
			"或右键集合 → 刷新 MCP 目录自动生成请求")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return "", "", nil, errors.New("MCP 请求体不是合法 JSON: " + err.Error())
	}
	if doc == nil {
		return "", "", nil, errors.New("MCP 请求体为空")
	}
	if _, ok := doc["jsonrpc"]; !ok {
		doc["jsonrpc"] = "2.0"
	}
	method, _ := doc["method"].(string)
	if strings.TrimSpace(method) == "" {
		method = fallbackMethod
		if method == "" {
			return "", "", nil, errors.New("MCP 请求缺少 method")
		}
		doc["method"] = method
	}
	if id, ok := doc["id"]; !ok || id == nil || id == "" {
		doc["id"] = nextMCPCallID()
	}
	params, _ := doc["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
		doc["params"] = params
	}
	if mcpsdk.IsModernProtocol(protocolVersion) {
		meta, _ := params["_meta"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
			params["_meta"] = meta
		}
		meta[mcpsdk.MetaKeyProtocolVersion] = protocolVersion
		if _, ok := meta[mcpsdk.MetaKeyClientInfo]; !ok {
			meta[mcpsdk.MetaKeyClientInfo] = map[string]any{"name": "Api-Z", "version": Version()}
		}
		if _, ok := meta[mcpsdk.MetaKeyClientCapabilities]; !ok {
			meta[mcpsdk.MetaKeyClientCapabilities] = map[string]any{}
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", "", nil, err
	}
	paramsRaw, _ := json.Marshal(params)
	return string(raw), method, paramsRaw, nil
}

func setMCPHeader(headers, name, value string) string {
	var lines []string
	kept := false
	for _, line := range strings.Split(headers, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" {
			continue
		}
		plain := strings.TrimSpace(strings.TrimPrefix(trimmed, "! "))
		key, _, ok := strings.Cut(plain, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), name) {
			if strings.HasPrefix(trimmed, "! ") {
				lines = append(lines, line)
				continue
			}
			if !kept {
				lines = append(lines, name+": "+value)
				kept = true
			}
			continue
		}
		lines = append(lines, line)
	}
	if !kept {
		lines = append(lines, name+": "+value)
	}
	return strings.Join(lines, "\n")
}

// FolderDescription is the free-form note shown when hovering the folder in
// the request tree. It is independent of any MCP binding.
func FolderDescription(metaJSON string) string {
	var meta struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return meta.Description
}

func SetFolderDescription(metaJSON, description string) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	description = strings.TrimSpace(description)
	if description == "" {
		delete(meta, "description")
	} else {
		raw, _ := json.Marshal(description)
		meta["description"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}
