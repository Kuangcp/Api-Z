package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"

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

type MCPMergeStats struct {
	Folders int
	Added   int
	Updated int
}

func CollectionMCPInfo(metaJSON string) (MCPServerConfig, bool) {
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

func SetCollectionMCP(metaJSON string, cfg MCPServerConfig) string {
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

func DefaultMCPBody(item mcp.Item) string {
	var doc map[string]any
	switch item.Kind {
	case mcp.KindTool:
		doc = map[string]any{"jsonrpc": "2.0", "method": "tools/call",
			"params": map[string]any{"name": item.Identity, "arguments": map[string]any{}}}
	case mcp.KindResource, mcp.KindResourceTemplate:
		doc = map[string]any{"jsonrpc": "2.0", "method": "resources/read",
			"params": map[string]any{"uri": item.URI}}
	case mcp.KindPrompt:
		doc = map[string]any{"jsonrpc": "2.0", "method": "prompts/get",
			"params": map[string]any{"name": item.Identity, "arguments": map[string]any{}}}
	default:
		return "{}"
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

func mcpRequestConfig(item mcp.Item) MCPRequestConfig {
	cfg := MCPRequestConfig{
		Kind: string(item.Kind), SyncKey: string(item.Kind) + ":" + item.Identity,
		Method: mcpMethodForKind(item.Kind), Name: item.Name, URI: item.URI,
		Schema: item.Schema, Arguments: item.Arguments, Mode: "json",
	}
	if cfg.Name == "" {
		cfg.Name = item.Identity
	}
	return cfg
}

func mcpMethodForKind(kind mcp.Kind) string {
	switch kind {
	case mcp.KindResource, mcp.KindResourceTemplate:
		return "resources/read"
	case mcp.KindPrompt:
		return "prompts/get"
	default:
		return "tools/call"
	}
}

func mcpFolderKind(kind mcp.Kind) mcp.Kind {
	if kind == mcp.KindResourceTemplate {
		return mcp.KindResource
	}
	return kind
}

func mcpFolderName(kind mcp.Kind) string {
	switch kind {
	case mcp.KindResource, mcp.KindResourceTemplate:
		return "Resources"
	case mcp.KindPrompt:
		return "Prompts"
	default:
		return "Tools"
	}
}

func mcpRequestKindOrder(kind mcp.Kind) int {
	switch kind {
	case mcp.KindTool:
		return 0
	case mcp.KindResource, mcp.KindResourceTemplate:
		return 1
	case mcp.KindPrompt:
		return 2
	default:
		return 3
	}
}

// MergeMCPCatalog upserts Tools/Resources/Prompts folders and catalog requests.
// Existing requests keep their local body, headers and auth; names, schema and
// placement are refreshed. Removed catalog entries are left in place.
func (s *Store) MergeMCPCatalog(collectionID string, server MCPServerConfig, cat mcp.Catalog) (MCPMergeStats, error) {
	var stats MCPMergeStats
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return stats, err
	}
	defer func() { _ = tx.Rollback() }()

	var oldMeta string
	if err := tx.QueryRow(`SELECT meta_json FROM collections WHERE id = ?`, collectionID).Scan(&oldMeta); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return stats, errors.New("集合不存在")
		}
		return stats, err
	}
	server.RefreshedAt = time.Now().UnixMilli()
	server.ResolvedVersion = cat.ProtocolVersion
	server.ServerInfo = cat.ServerInfo
	server.Capabilities = cat.Capabilities
	if server.Transport == "" {
		server.Transport = "http"
	}
	if _, err := tx.Exec(`UPDATE collections SET meta_json = ?, updated_at = ? WHERE id = ?`,
		SetCollectionMCP(oldMeta, server), time.Now().UnixMilli(), collectionID); err != nil {
		return stats, err
	}

	folderIDs := map[mcp.Kind]string{}
	for _, kind := range []mcp.Kind{mcp.KindTool, mcp.KindResource, mcp.KindPrompt} {
		folderID := openAPIDeterministicID("mcp:" + collectionID + ":folder:" + string(kind))
		folderName := mcpFolderName(kind)
		meta := marshalMeta(map[string]any{"mcp": map[string]any{"kind": "folder", "name": folderName}})
		var owner string
		err := tx.QueryRow(`SELECT collection_id FROM folders WHERE id = ?`, folderID).Scan(&owner)
		switch {
		case err == nil && owner == collectionID:
			if _, err := tx.Exec(`UPDATE folders SET name = ?, updated_at = ?, meta_json = ? WHERE id = ?`,
				folderName, time.Now().UnixMilli(), meta, folderID); err != nil {
				return stats, err
			}
		case err == nil:
			folderID = newID()
			if _, err := tx.Exec(`INSERT INTO folders(id, collection_id, parent_folder_id, name, sort_order,
				created_at, updated_at, meta_json) VALUES(?, ?, NULL, ?, ?, ?, ?, ?)`,
				folderID, collectionID, folderName, mcpRequestKindOrder(kind), time.Now().UnixMilli(), time.Now().UnixMilli(), meta); err != nil {
				return stats, err
			}
		case errors.Is(err, sql.ErrNoRows):
			if _, err := tx.Exec(`INSERT INTO folders(id, collection_id, parent_folder_id, name, sort_order,
				created_at, updated_at, meta_json) VALUES(?, ?, NULL, ?, ?, ?, ?, ?)`,
				folderID, collectionID, folderName, mcpRequestKindOrder(kind), time.Now().UnixMilli(), time.Now().UnixMilli(), meta); err != nil {
				return stats, err
			}
		default:
			return stats, err
		}
		folderIDs[kind] = folderID
		stats.Folders++
	}

	sortByKind := map[mcp.Kind]int{}
	for _, item := range cat.Items {
		cfg := mcpRequestConfig(item)
		reqID := openAPIDeterministicID("mcp:" + collectionID + ":request:" + cfg.SyncKey)
		var owner, oldMetaJSON, oldBody, oldHeaders string
		err := tx.QueryRow(`SELECT collection_id, meta_json, body_text, headers_text FROM requests WHERE id = ?`, reqID).
			Scan(&owner, &oldMetaJSON, &oldBody, &oldHeaders)
		if err == nil && owner == collectionID {
			meta := mcpRequestMeta(oldMetaJSON, cfg)
			if _, err := tx.Exec(`UPDATE requests SET folder_id = ?, name = ?, method = 'MCP', url = ?,
				sort_order = ?, updated_at = ?, meta_json = ? WHERE id = ?`,
				folderIDs[mcpFolderKind(item.Kind)], cfg.Name, server.Endpoint, sortByKind[item.Kind], time.Now().UnixMilli(), meta, reqID); err != nil {
				return stats, err
			}
			stats.Updated++
		} else {
			if err == nil && owner != collectionID {
				reqID = newID()
			} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return stats, err
			}
			body, headers := "", ""
			if owner == collectionID {
				body, headers = oldBody, oldHeaders
			}
			if strings.TrimSpace(body) == "" {
				body = DefaultMCPBody(item)
			}
			if strings.TrimSpace(headers) == "" {
				headers = "Accept: application/json, text/event-stream\nContent-Type: application/json"
			}
			meta := mcpRequestMeta("", cfg)
			now := time.Now().UnixMilli()
			if _, err := tx.Exec(`INSERT INTO requests(id, collection_id, folder_id, name, method, url,
				headers_text, params_text, body_text, sort_order, created_at, updated_at, meta_json)
				VALUES(?, ?, ?, ?, 'MCP', ?, ?, '', ?, ?, ?, ?, ?)`,
				reqID, collectionID, folderIDs[mcpFolderKind(item.Kind)], cfg.Name, server.Endpoint,
				headers, body, sortByKind[item.Kind], now, now, meta); err != nil {
				return stats, err
			}
			stats.Added++
		}
		sortByKind[item.Kind]++
	}
	if err := tx.Commit(); err != nil {
		return stats, err
	}
	return stats, nil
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
	var doc map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &doc); err != nil {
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
			meta[mcpsdk.MetaKeyClientInfo] = map[string]any{"name": "Api-Z", "version": "0.1.0"}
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
