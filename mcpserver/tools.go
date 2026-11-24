package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	mcpsdk "github.com/mark3labs/mcp-go/mcp"

	"api-z/app"
)

func jsonMarshal(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }

func (s *Server) registerTools() {
	s.addTool(mcpsdk.NewTool("apiz_get_context",
		mcpsdk.WithDescription("Read api-z server status, counts, active environment and permissions."),
	), s.getContext)
	s.addTool(mcpsdk.NewTool("apiz_list_collections",
		mcpsdk.WithDescription("List collections with folder/request counts."),
	), s.listCollections)
	s.addTool(mcpsdk.NewTool("apiz_list_requests",
		mcpsdk.WithDescription("List requests, optionally filtered by collection, folder or text."),
		mcpsdk.WithString("collection_id", mcpsdk.Description("Collection ID or name")),
		mcpsdk.WithString("folder_id", mcpsdk.Description("Folder ID")),
		mcpsdk.WithString("query", mcpsdk.Description("Search name, method or URL")),
		mcpsdk.WithInteger("limit", mcpsdk.Description("Max 200, default 50")),
		mcpsdk.WithInteger("offset", mcpsdk.Description("Offset, default 0")),
	), s.listRequests)
	s.addTool(mcpsdk.NewTool("apiz_get_request",
		mcpsdk.WithDescription("Read one request. Body and secrets are opt-in."),
		mcpsdk.WithString("request_id", mcpsdk.Required(), mcpsdk.Description("Request ID")),
		mcpsdk.WithBoolean("include_body", mcpsdk.Description("Include body; requires secrets permission")),
		mcpsdk.WithBoolean("include_secrets", mcpsdk.Description("Include Authorization/Cookie/params values")),
	), s.getRequest)
	s.addTool(mcpsdk.NewTool("apiz_list_exchanges",
		mcpsdk.WithDescription("List recent saved responses for a request."),
		mcpsdk.WithString("request_id", mcpsdk.Required(), mcpsdk.Description("Request ID")),
		mcpsdk.WithInteger("limit", mcpsdk.Description("Max 100, default 20")),
	), s.listExchanges)
	s.addTool(mcpsdk.NewTool("apiz_get_exchange",
		mcpsdk.WithDescription("Read one saved response; body requires secrets permission."),
		mcpsdk.WithString("exchange_id", mcpsdk.Required(), mcpsdk.Description("Exchange ID")),
		mcpsdk.WithBoolean("include_body", mcpsdk.Description("Include response body")),
		mcpsdk.WithInteger("max_bytes", mcpsdk.Description("Max body bytes")),
	), s.getExchange)
	s.addTool(mcpsdk.NewTool("apiz_list_environments",
		mcpsdk.WithDescription("List environments and variable keys. Values require secrets permission."),
		mcpsdk.WithBoolean("include_values", mcpsdk.Description("Include variable values")),
	), s.listEnvironments)
	s.addTool(mcpsdk.NewTool("apiz_get_openapi",
		mcpsdk.WithDescription("Export a collection as OpenAPI 3.1 JSON."),
		mcpsdk.WithString("collection_id", mcpsdk.Required(), mcpsdk.Description("Collection ID or name")),
	), s.getOpenAPI)
	s.addTool(mcpsdk.NewTool("apiz_list_snippets",
		mcpsdk.WithDescription("List global snippets; payload omitted unless secrets permission is enabled."),
		mcpsdk.WithString("query", mcpsdk.Description("Search name/payload")),
		mcpsdk.WithArray("tags", mcpsdk.WithStringItems(), mcpsdk.Description("Tags; all must match")),
	), s.listSnippets)
	s.addTool(mcpsdk.NewTool("apiz_open_request",
		mcpsdk.WithDescription("Open and select a request in the running api-z UI."),
		mcpsdk.WithString("request_id", mcpsdk.Required(), mcpsdk.Description("Request ID")),
	), s.openRequestTool)
	s.addTool(mcpsdk.NewTool("apiz_send_request",
		mcpsdk.WithDescription("Execute a stored HTTP/SSE request and return a summary."),
		mcpsdk.WithString("request_id", mcpsdk.Required(), mcpsdk.Description("Request ID")),
		mcpsdk.WithString("environment", mcpsdk.Description("Environment name; default active")),
		mcpsdk.WithInteger("timeout_ms", mcpsdk.Description("Request timeout, max 600000")),
		mcpsdk.WithString("response_mode", mcpsdk.Description("none, summary or body")),
		mcpsdk.WithInteger("max_bytes", mcpsdk.Description("Max body bytes")),
	), s.sendRequest)
	s.addTool(mcpsdk.NewTool("apiz_run_collection",
		mcpsdk.WithDescription("Run all or filtered requests in a collection and return the RunReport."),
		mcpsdk.WithString("collection", mcpsdk.Required(), mcpsdk.Description("Collection ID or name")),
		mcpsdk.WithString("request", mcpsdk.Description("Request ID or name filter")),
		mcpsdk.WithString("environment", mcpsdk.Description("Environment name")),
		mcpsdk.WithInteger("timeout_ms", mcpsdk.Description("Total tool timeout")),
	), s.runCollection)
}

func (s *Server) addTool(tool mcpsdk.Tool, handler func(context.Context, mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error)) {
	name := tool.Name
	s.mcp.AddTool(tool, func(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		if err := s.toolAllowed(name); err != nil {
			return toolErr(err)
		}
		start := time.Now()
		out, err := handler(ctx, req)
		status := "ok"
		if err != nil {
			status = "error"
		}
		app.LogInfo("mcp-server", "tool", "name", name, "status", status, "duration_ms", time.Since(start).Milliseconds())
		return out, err
	})
}

func (s *Server) getContext(ctx context.Context, _ mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	env, _ := s.store.LoadEnvironments()
	cfg := s.Config()
	var envs []string
	for _, e := range env.Environments {
		envs = append(envs, e.Name)
	}
	return toolResult(map[string]any{
		"server":      map[string]any{"endpoint": s.Endpoint(), "running": s.Running(), "permissions": cfg.Permissions},
		"counts":      map[string]int{"collections": len(tree.Collections), "folders": len(tree.Folders), "requests": len(tree.Requests)},
		"environment": map[string]any{"active": envName(env), "names": envs},
		"ui":          "headless (MCP actions do not open tabs)",
	})
}

func envName(env app.EnvState) string {
	if e := env.Active(); e != nil {
		return e.Name
	}
	return ""
}

func (s *Server) listCollections(ctx context.Context, _ mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	type item struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Folders  int    `json:"folders"`
		Requests int    `json:"requests"`
	}
	out := make([]item, 0, len(tree.Collections))
	for _, c := range tree.Collections {
		it := item{ID: c.ID, Name: c.Name}
		for _, f := range tree.Folders {
			if f.CollectionID == c.ID {
				it.Folders++
			}
		}
		for _, r := range tree.Requests {
			if r.CollectionID == c.ID {
				it.Requests++
			}
		}
		out = append(out, it)
	}
	return toolResult(map[string]any{"collections": out})
}

func (s *Server) listRequests(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	colKey := strings.TrimSpace(req.GetString("collection_id", ""))
	folderID := strings.TrimSpace(req.GetString("folder_id", ""))
	query := strings.ToLower(strings.TrimSpace(req.GetString("query", "")))
	limit := req.GetInt("limit", 50)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := req.GetInt("offset", 0)
	if offset < 0 {
		offset = 0
	}
	colID := ""
	if colKey != "" {
		for _, c := range tree.Collections {
			if c.ID == colKey || c.Name == colKey {
				colID = c.ID
				break
			}
		}
		if colID == "" {
			return toolErr(errors.New("集合不存在"))
		}
	}
	type item struct {
		ID           string `json:"id"`
		CollectionID string `json:"collectionID"`
		FolderID     string `json:"folderID,omitempty"`
		Name         string `json:"name"`
		Method       string `json:"method"`
		URL          string `json:"url"`
	}
	var all []item
	for _, r := range tree.Requests {
		if colID != "" && r.CollectionID != colID {
			continue
		}
		if folderID != "" && r.FolderID != folderID {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(r.Name+" "+r.Method+" "+r.URL), query) {
			continue
		}
		url := r.URL
		if !s.secretsAllowed() {
			url = app.RedactURL(url)
		}
		all = append(all, item{ID: r.ID, CollectionID: r.CollectionID, FolderID: r.FolderID,
			Name: r.Name, Method: r.Method, URL: url})
	}
	total := len(all)
	if offset >= len(all) {
		all = nil
	} else {
		all = all[offset:]
		if len(all) > limit {
			all = all[:limit]
		}
	}
	return toolResult(map[string]any{"total": total, "offset": offset, "items": all})
}

func (s *Server) getRequest(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	id := strings.TrimSpace(req.GetString("request_id", ""))
	if id == "" {
		return toolErr(errors.New("request_id 必填"))
	}
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	r, ok := tree.Request(id)
	if !ok {
		return toolErr(errors.New("请求不存在"))
	}
	includeSecrets := req.GetBool("include_secrets", false) && s.secretsAllowed()
	includeBody := req.GetBool("include_body", false) && includeSecrets
	return toolResult(s.requestView(r, includeBody, includeSecrets))
}

func (s *Server) requestView(r app.Request, includeBody, includeSecrets bool) map[string]any {
	url := r.URL
	params := r.ParamsText
	headers := r.HeadersText
	if !includeSecrets {
		url = app.RedactURL(url)
		params = redactLines(params)
		headers = redactLines(headers)
	}
	out := map[string]any{
		"id": r.ID, "collectionID": r.CollectionID, "folderID": r.FolderID,
		"name": r.Name, "method": r.Method, "url": url,
		"params": params, "headers": headers, "authType": app.ParseAuth(r.MetaJSON).Type,
		"bodyBytes": len(r.BodyText),
	}
	if includeBody {
		out["body"] = r.BodyText
	}
	if includeSecrets {
		out["auth"] = app.ParseAuth(r.MetaJSON)
	}
	return out
}

func redactLines(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		disabled := strings.HasPrefix(trim, "! ")
		if disabled {
			trim = strings.TrimSpace(strings.TrimPrefix(trim, "! "))
		}
		name, _, ok := strings.Cut(trim, ":")
		if ok && isSensitiveName(name) {
			trim = strings.TrimSpace(name) + ": ***"
		}
		if disabled {
			trim = "! " + trim
		}
		out = append(out, trim)
	}
	return strings.Join(out, "\n")
}

func isSensitiveName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, part := range []string{"authorization", "cookie", "token", "secret", "password", "api-key", "apikey"} {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

func (s *Server) listExchanges(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	id := strings.TrimSpace(req.GetString("request_id", ""))
	if id == "" {
		return toolErr(errors.New("request_id 必填"))
	}
	limit := req.GetInt("limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	list, err := s.store.ListExchanges(id, limit)
	if err != nil {
		return toolErr(err)
	}
	return toolResult(map[string]any{"exchanges": list})
}

func (s *Server) getExchange(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	id := strings.TrimSpace(req.GetString("exchange_id", ""))
	if id == "" {
		return toolErr(errors.New("exchange_id 必填"))
	}
	ex, ok, err := s.store.GetExchange(id)
	if err != nil {
		return toolErr(err)
	}
	if !ok {
		return toolErr(errors.New("exchange 不存在"))
	}
	resp, err := app.ReadHARResponse(ex.HARPath)
	if err != nil {
		return toolErr(err)
	}
	includeBody := req.GetBool("include_body", false) && s.secretsAllowed()
	maxBytes := req.GetInt("max_bytes", int(s.limits().MaxBodyBytes))
	if maxBytes <= 0 || int64(maxBytes) > s.limits().MaxBodyBytes {
		maxBytes = int(s.limits().MaxBodyBytes)
	}
	headers := resp.Headers
	if !s.secretsAllowed() {
		for i, h := range headers {
			if name, _, ok := strings.Cut(h, ":"); ok && isSensitiveName(name) {
				headers[i] = strings.TrimSpace(name) + ": ***"
			}
		}
	}
	body := ""
	truncated := false
	if includeBody {
		body = resp.Body
		if len(body) > maxBytes {
			body = body[:maxBytes]
			truncated = true
		}
	}
	return toolResult(map[string]any{
		"id": ex.ID, "requestID": ex.RequestID, "status": resp.Status, "statusText": resp.StatusText,
		"durationMs": ex.DurationMS, "bytes": ex.SizeBytes, "isSSE": resp.IsSSE,
		"headers": headers, "body": body, "bodyTruncated": truncated,
		"bodyOmitted": !includeBody,
	})
}

func (s *Server) listEnvironments(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	env, err := s.store.LoadEnvironments()
	if err != nil {
		return toolErr(err)
	}
	includeValues := req.GetBool("include_values", false) && s.secretsAllowed()
	type variable struct {
		Key   string `json:"key"`
		Value string `json:"value,omitempty"`
	}
	type item struct {
		ID        string     `json:"id"`
		Name      string     `json:"name"`
		Tag       string     `json:"tag,omitempty"`
		Active    bool       `json:"active"`
		Variables []variable `json:"variables"`
	}
	out := make([]item, 0, len(env.Environments))
	for _, e := range env.Environments {
		it := item{ID: e.ID, Name: e.Name, Tag: e.Tag, Active: e.ID == env.ActiveEnvironmentID}
		for _, v := range e.Variables {
			variable := variable{Key: v.Key}
			if includeValues {
				variable.Value = v.Value
			}
			it.Variables = append(it.Variables, variable)
		}
		out = append(out, it)
	}
	return toolResult(map[string]any{"active": envName(env), "environments": out})
}

func (s *Server) getOpenAPI(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	if !s.secretsAllowed() {
		return toolErr(errors.New("读取 OpenAPI 需要 secrets 权限（正文示例可能含敏感信息）"))
	}
	key := strings.TrimSpace(req.GetString("collection_id", ""))
	if key == "" {
		return toolErr(errors.New("collection_id 必填"))
	}
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	id := ""
	for _, c := range tree.Collections {
		if c.ID == key || c.Name == key {
			id = c.ID
			break
		}
	}
	if id == "" {
		return toolErr(errors.New("集合不存在"))
	}
	portable, err := s.store.ExportPortableCollection(id)
	if err != nil {
		return toolErr(err)
	}
	data, err := app.OpenAPIJSON(portable)
	if err != nil {
		return toolErr(err)
	}
	return toolResult(map[string]any{"collectionID": id, "openapi": json.RawMessage(data)})
}

func (s *Server) listSnippets(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	snippets, err := app.LoadSnippets(app.SnippetsDir(s.paths.ConfigDir))
	if err != nil {
		return toolErr(err)
	}
	query := req.GetString("query", "")
	tags := req.GetStringSlice("tags", nil)
	filtered := app.FilterSnippets(snippets, query, tags)
	type item struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Tags    []string `json:"tags"`
		Payload string   `json:"payload,omitempty"`
	}
	out := make([]item, 0, len(filtered))
	for _, sp := range filtered {
		it := item{ID: sp.ID, Name: sp.Name, Tags: sp.Tags}
		if s.secretsAllowed() {
			it.Payload = sp.Payload
		}
		out = append(out, it)
	}
	return toolResult(map[string]any{"snippets": out})
}

func (s *Server) openRequestTool(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	id := strings.TrimSpace(req.GetString("request_id", ""))
	if id == "" {
		return toolErr(errors.New("request_id 必填"))
	}
	if s.openRequest == nil {
		return toolErr(errors.New("当前 MCP Server 未连接 ui"))
	}
	if err := s.openRequest(ctx, id); err != nil {
		return toolErr(err)
	}
	return toolResult(map[string]any{"ok": true, "requestID": id})
}

func (s *Server) sendRequest(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	release, err := s.acquireSend(ctx)
	if err != nil {
		return toolErr(err)
	}
	defer release()
	id := strings.TrimSpace(req.GetString("request_id", ""))
	if id == "" {
		return toolErr(errors.New("request_id 必填"))
	}
	timeout := req.GetInt("timeout_ms", 0)
	if timeout <= 0 {
		timeout = int(s.limits().RequestTimeoutMS)
	}
	maxBody := req.GetInt("max_bytes", int(s.limits().MaxBodyBytes))
	if maxBody <= 0 {
		maxBody = int(s.limits().MaxBodyBytes)
	}
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	env, _ := s.store.LoadEnvironments()
	proxy := app.LoadProxyPrefs(app.ProxyPrefsPath(s.paths.ConfigDir))
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond+5*time.Second)
	defer cancel()
	var out app.RunOneResult
	var runErr error
	if s.sendViaUI != nil {
		out, runErr = s.sendViaUI(ctx, id, app.MCPSendOptions{
			Environment: req.GetString("environment", ""),
			Timeout:     time.Duration(timeout) * time.Millisecond,
			MaxBody:     int64(maxBody),
		})
	} else {
		out, runErr = app.RunOne(ctx, s.store, tree, env, s.paths, id, app.RunOneOptions{
			Environment: req.GetString("environment", ""),
			Timeout:     time.Duration(timeout) * time.Millisecond,
			MaxBody:     int64(maxBody),
			Proxy:       proxy,
		})
	}
	mode := strings.ToLower(strings.TrimSpace(req.GetString("response_mode", "summary")))
	if !s.secretsAllowed() {
		mode = "none"
	}
	switch mode {
	case "none":
		out.Body = ""
	case "body":
	case "summary":
		if len(out.Body) > 4096 {
			out.Body = out.Body[:4096]
			out.BodyTruncated = true
		}
	default:
		return toolErr(errors.New("response_mode 必须是 none/summary/body"))
	}
	if !s.secretsAllowed() {
		out.URL = app.RedactURL(out.URL)
		out.Headers = nil
	}
	if runErr != nil {
		return toolResult(map[string]any{"ok": false, "error": runErr.Error(), "result": out})
	}
	return toolResult(map[string]any{"ok": true, "result": out})
}

func (s *Server) runCollection(ctx context.Context, req mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	release, err := s.acquireSend(ctx)
	if err != nil {
		return toolErr(err)
	}
	defer release()
	collection := strings.TrimSpace(req.GetString("collection", ""))
	if collection == "" {
		return toolErr(errors.New("collection 必填"))
	}
	timeout := req.GetInt("timeout_ms", 0)
	if timeout <= 0 {
		timeout = int(s.limits().CollectionTimeoutMS)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	tree, err := s.store.LoadTree()
	if err != nil {
		return toolErr(err)
	}
	env, _ := s.store.LoadEnvironments()
	proxy := app.LoadProxyPrefs(app.ProxyPrefsPath(s.paths.ConfigDir))
	report, err := app.RunCollection(ctx, s.store, tree, env, app.RunOptions{
		Collection: collection, Request: req.GetString("request", ""), EnvName: req.GetString("environment", ""),
		Timeout: 120 * time.Second, Proxy: proxy,
		Pricing: app.LoadPricing(app.PricingPath(s.paths.ConfigDir)),
	})
	if err != nil {
		return toolErr(err)
	}
	type result struct {
		Collection string           `json:"collection"`
		Passed     int              `json:"passed"`
		Failed     int              `json:"failed"`
		Skipped    int              `json:"skipped"`
		DurationMS int64            `json:"durationMs"`
		Cost       float64          `json:"cost,omitempty"`
		Currency   string           `json:"currency,omitempty"`
		Requests   []map[string]any `json:"requests"`
	}
	res := result{Collection: report.Collection, Passed: report.Passed, Failed: report.Failed,
		Skipped: report.Skipped, DurationMS: report.DurationMS, Cost: report.Cost, Currency: report.Currency}
	for _, r := range report.Requests {
		res.Requests = append(res.Requests, map[string]any{
			"id": r.ID, "name": r.Name, "method": r.Method, "status": r.Status,
			"durationMs": r.DurationMS, "error": r.Error, "assertions": len(r.Assertions),
			"model": r.Model, "totalTokens": r.TotalTokens, "cost": r.Cost, "currency": r.Currency,
		})
	}
	return toolResult(res)
}
