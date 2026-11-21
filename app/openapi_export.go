package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// OpenAPIJSON exports a local collection as a conservative OpenAPI 3.1
// document. It preserves methods, URL paths, query/header parameters, common
// body encodings, tags and effective auth; unsupported Rich metadata is
// intentionally omitted rather than guessed.
func OpenAPIJSON(p PortableCollection) ([]byte, error) {
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   strings.TrimSpace(p.Name),
			"version": "1.0.0",
		},
		"paths": map[string]any{},
	}
	if strings.TrimSpace(p.Name) == "" {
		doc["info"].(map[string]any)["title"] = "Collection"
	}
	paths := doc["paths"].(map[string]any)
	servers := map[string]string{} // server URL -> sort key
	securitySchemes := map[string]any{}

	var walk func(folders []PortableFolder, requests []PortableRequest, parentAuth *Auth, tag string)
	walk = func(folders []PortableFolder, requests []PortableRequest, parentAuth *Auth, tag string) {
		for _, req := range requests {
			auth := effectivePortableAuth(parentAuth, req.Auth)
			op, server := openAPIExportOperation(req, auth)
			path, _ := op["_path"].(string)
			delete(op, "_path")
			if server != "" {
				servers[server] = ""
				op["servers"] = []any{map[string]any{"url": server}}
			}
			if tag != "" {
				op["tags"] = []string{tag}
			}
			if auth != nil {
				if name, scheme := openAPISecurityScheme(auth); scheme != nil {
					if _, ok := securitySchemes[name]; !ok {
						securitySchemes[name] = scheme
					}
					op["security"] = []any{map[string]any{name: []any{}}}
				}
			}
			pathItem, _ := paths[path].(map[string]any)
			if pathItem == nil {
				pathItem = map[string]any{}
				paths[path] = pathItem
			}
			method := strings.ToLower(strings.TrimSpace(req.Method))
			if method == "" {
				method = "get"
			}
			if _, exists := pathItem[method]; exists {
				// Keep both requests rather than silently dropping one.
				for i := 2; ; i++ {
					alt := fmt.Sprintf("%s-%d", path, i)
					if _, ok := paths[alt]; !ok {
						paths[alt] = map[string]any{method: op}
						break
					}
				}
				continue
			}
			pathItem[method] = op
		}
		for _, f := range folders {
			nextTag := tag
			if strings.TrimSpace(f.Name) != "" {
				nextTag = f.Name
			}
			walk(f.Folders, f.Requests, effectivePortableAuth(parentAuth, f.Auth), nextTag)
		}
	}
	walk(p.Folders, p.Requests, p.Auth, "")

	if len(servers) > 0 {
		keys := make([]string, 0, len(servers))
		for k := range servers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var list []any
		for _, k := range keys {
			list = append(list, map[string]any{"url": k})
		}
		doc["servers"] = list
	}
	if len(securitySchemes) > 0 {
		doc["components"] = map[string]any{"securitySchemes": securitySchemes}
	}
	return json.MarshalIndent(doc, "", "  ")
}

func effectivePortableAuth(parent, own *Auth) *Auth {
	if own != nil && own.Type != "" && own.Type != "inherit" {
		return own
	}
	return parent
}

func openAPIExportOperation(req PortableRequest, auth *Auth) (map[string]any, string) {
	server, path := splitExportURL(req.URL)
	op := map[string]any{
		"summary":     req.Name,
		"operationId": openAPIExportOperationID(req),
		"_path":       path,
	}
	var params []any
	for _, name := range pathParameterNames(path) {
		params = append(params, map[string]any{
			"name": name, "in": "path", "required": true,
			"schema": map[string]any{"type": "string"},
		})
	}
	for _, q := range exportQueryParams(req.URL, req.ParamsText) {
		params = append(params, map[string]any{
			"name": q.Name, "in": "query", "required": false,
			"schema":  map[string]any{"type": "string"},
			"example": q.Value,
		})
	}
	contentType := ""
	for _, h := range ParseHeaders(req.HeadersText) {
		lower := strings.ToLower(h.Name)
		switch lower {
		case "content-type":
			contentType = strings.ToLower(strings.TrimSpace(h.Value))
		case "content-length", "transfer-encoding", "connection", "upgrade", "expect",
			"host", "authorization", "cookie", "accept":
			continue
		default:
			params = append(params, map[string]any{
				"name": h.Name, "in": "header", "required": false,
				"schema":  map[string]any{"type": "string"},
				"example": h.Value,
			})
		}
	}
	if len(params) > 0 {
		op["parameters"] = params
	}
	if body := openAPIExportRequestBody(req.BodyText, contentType); body != nil {
		op["requestBody"] = body
	}
	return op, server
}

func openAPIExportOperationID(req PortableRequest) string {
	if strings.TrimSpace(req.Name) != "" {
		return sanitizeOperationID(req.Name)
	}
	method := strings.ToLower(req.Method)
	if method == "" {
		method = "get"
	}
	_, path := splitExportURL(req.URL)
	return sanitizeOperationID(method + "-" + path)
}

func sanitizeOperationID(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.TrimSpace(s) {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.'
		if ok {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "operation"
	}
	return out
}

func splitExportURL(raw string) (server, path string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "/"
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if strings.HasPrefix(raw, "{{") {
		if end := strings.Index(raw, "}}"); end >= 0 {
			server = raw[:end+2]
			path = raw[end+2:]
		}
	} else if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		server = u.Scheme + "://" + u.Host
		path = u.EscapedPath()
		path = strings.ReplaceAll(path, "%7B", "{")
		path = strings.ReplaceAll(path, "%7D", "}")
		path = strings.ReplaceAll(path, "%7b", "{")
		path = strings.ReplaceAll(path, "%7d", "}")
		if path == "" {
			path = "/"
		}
	} else {
		path = raw
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return server, path
}

func pathParameterNames(path string) []string {
	var out []string
	for i := 0; i < len(path); i++ {
		if path[i] != '{' {
			continue
		}
		j := strings.IndexByte(path[i+1:], '}')
		if j <= 0 {
			break
		}
		name := path[i+1 : i+1+j]
		if name != "" {
			out = append(out, name)
		}
		i += j + 1
	}
	return out
}

func exportQueryParams(rawURL, paramsText string) []Header {
	seen := map[string]bool{}
	var out []Header
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
		for key, values := range u.Query() {
			for _, v := range values {
				if !seen[key] {
					seen[key] = true
					out = append(out, Header{Name: key, Value: v})
				}
			}
		}
	}
	for _, h := range ParseParams(paramsText) {
		if seen[h.Name] {
			continue
		}
		seen[h.Name] = true
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func openAPIExportRequestBody(body, contentType string) map[string]any {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil
	}
	makeBody := func(mediaType string, schema, example any) map[string]any {
		media := map[string]any{"schema": schema}
		if example != nil {
			media["example"] = example
		}
		return map[string]any{"content": map[string]any{mediaType: media}}
	}
	switch {
	case strings.Contains(contentType, "multipart/form-data"):
		props := map[string]any{}
		for _, part := range parseMultipartParts(body) {
			if part.filePath != "" {
				props[part.key] = map[string]any{"type": "string", "format": "binary"}
			} else {
				props[part.key] = map[string]any{"type": "string", "example": part.value}
			}
		}
		return makeBody("multipart/form-data", map[string]any{"type": "object", "properties": props}, nil)
	case strings.Contains(contentType, "application/x-www-form-urlencoded"):
		props := map[string]any{}
		for _, h := range ParseHeaders(body) {
			props[h.Name] = map[string]any{"type": "string", "example": h.Value}
		}
		return makeBody("application/x-www-form-urlencoded", map[string]any{"type": "object", "properties": props}, nil)
	case strings.Contains(contentType, "json") || (contentType == "" && json.Valid([]byte(body))):
		var example any
		if err := json.Unmarshal([]byte(body), &example); err == nil {
			return makeBody("application/json", openAPIExportSchema(example), example)
		}
		return makeBody("application/json", map[string]any{"type": "object"}, body)
	default:
		return makeBody("text/plain", map[string]any{"type": "string"}, body)
	}
}

func openAPIExportSchema(v any) any {
	switch x := v.(type) {
	case map[string]any:
		props := map[string]any{}
		for k, child := range x {
			props[k] = openAPIExportSchema(child)
		}
		return map[string]any{"type": "object", "properties": props}
	case []any:
		var items any = map[string]any{}
		if len(x) > 0 {
			items = openAPIExportSchema(x[0])
		}
		return map[string]any{"type": "array", "items": items}
	case string:
		return map[string]any{"type": "string", "example": x}
	case bool:
		return map[string]any{"type": "boolean", "example": x}
	case float64:
		return map[string]any{"type": "number", "example": x}
	case nil:
		return map[string]any{"nullable": true}
	default:
		return map[string]any{"type": "string"}
	}
}

func openAPISecurityScheme(auth *Auth) (string, map[string]any) {
	switch strings.ToLower(strings.TrimSpace(auth.Type)) {
	case "bearer", "jwt":
		return "bearerAuth", map[string]any{"type": "http", "scheme": "bearer"}
	case "basic":
		return "basicAuth", map[string]any{"type": "http", "scheme": "basic"}
	case "apikey":
		name := strings.TrimSpace(auth.Property(auth.APIKey, "key"))
		if name == "" {
			name = "apiKey"
		}
		in := strings.ToLower(strings.TrimSpace(auth.Property(auth.APIKey, "in")))
		if in != "query" {
			in = "header"
		}
		return "apiKeyAuth", map[string]any{"type": "apiKey", "name": name, "in": in}
	default:
		return "", nil
	}
}
