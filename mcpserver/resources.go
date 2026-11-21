package mcpserver

import (
	"context"
	"errors"
	"strings"

	mcpsdk "github.com/mark3labs/mcp-go/mcp"

	"api-z/app"
)

func (s *Server) registerResources() {
	s.mcp.AddResource(mcpsdk.NewResource("apiz://tree", "tree", mcpsdk.WithMIMEType("application/json")),
		func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
			if err := s.toolAllowed("apiz_get_context"); err != nil {
				return nil, err
			}
			tree, err := s.store.LoadTree()
			if err != nil {
				return nil, err
			}
			type reqItem struct {
				ID, CollectionID, FolderID, Name, Method, URL string
			}
			var requests []reqItem
			for _, r := range tree.Requests {
				requests = append(requests, reqItem{ID: r.ID, CollectionID: r.CollectionID, FolderID: r.FolderID,
					Name: r.Name, Method: r.Method, URL: safeURL(r.URL)})
			}
			type colItem struct {
				ID, Name  string
				SortOrder int
			}
			type folderItem struct {
				ID, CollectionID, ParentID, Name string
				SortOrder                        int
			}
			var cols []colItem
			for _, c := range tree.Collections {
				cols = append(cols, colItem{ID: c.ID, Name: c.Name, SortOrder: c.SortOrder})
			}
			var folders []folderItem
			for _, f := range tree.Folders {
				folders = append(folders, folderItem{ID: f.ID, CollectionID: f.CollectionID,
					ParentID: f.ParentID, Name: f.Name, SortOrder: f.SortOrder})
			}
			return textResource(req.Params.URI, map[string]any{
				"collections": cols, "folders": folders, "requests": requests,
			})
		})
	s.mcp.AddResource(mcpsdk.NewResource("apiz://environments", "environments", mcpsdk.WithMIMEType("application/json")),
		func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
			if err := s.toolAllowed("apiz_get_context"); err != nil {
				return nil, err
			}
			env, err := s.store.LoadEnvironments()
			if err != nil {
				return nil, err
			}
			type item struct {
				ID, Name, Tag string
				Active        bool
				Keys          []string
			}
			var out []item
			for _, e := range env.Environments {
				it := item{ID: e.ID, Name: e.Name, Tag: e.Tag, Active: e.ID == env.ActiveEnvironmentID}
				for _, v := range e.Variables {
					it.Keys = append(it.Keys, v.Key)
				}
				out = append(out, it)
			}
			return textResource(req.Params.URI, map[string]any{"active": envName(env), "environments": out})
		})
	s.mcp.AddResource(mcpsdk.NewResource("apiz://snippets", "snippets", mcpsdk.WithMIMEType("application/json")),
		func(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
			if err := s.toolAllowed("apiz_get_context"); err != nil {
				return nil, err
			}
			snippets, err := app.LoadSnippets(app.SnippetsDir(s.paths.ConfigDir))
			if err != nil {
				return nil, err
			}
			for i := range snippets {
				snippets[i].Payload = ""
			}
			return textResource(req.Params.URI, map[string]any{"snippets": snippets})
		})
	s.mcp.AddResourceTemplate(mcpsdk.NewResourceTemplate("apiz://requests/{id}", "request", mcpsdk.WithTemplateMIMEType("application/json")),
		s.requestResource)
	s.mcp.AddResourceTemplate(mcpsdk.NewResourceTemplate("apiz://responses/{id}", "response", mcpsdk.WithTemplateMIMEType("application/json")),
		s.responseResource)
	s.mcp.AddResourceTemplate(mcpsdk.NewResourceTemplate("apiz://openapi/{id}", "openapi", mcpsdk.WithTemplateMIMEType("application/json")),
		s.openAPIResource)
}

func (s *Server) requestResource(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
	if err := s.toolAllowed("apiz_get_context"); err != nil {
		return nil, err
	}
	id := strings.TrimPrefix(req.Params.URI, "apiz://requests/")
	if id == "" || strings.Contains(id, "/") {
		return nil, errors.New("无效的 request URI")
	}
	tree, err := s.store.LoadTree()
	if err != nil {
		return nil, err
	}
	r, ok := tree.Request(id)
	if !ok {
		return nil, errors.New("请求不存在")
	}
	return textResource(req.Params.URI, s.requestView(r, false, false))
}

func (s *Server) responseResource(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
	if err := s.toolAllowed("apiz_get_context"); err != nil {
		return nil, err
	}
	id := strings.TrimPrefix(req.Params.URI, "apiz://responses/")
	ex, ok, err := s.store.GetExchange(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("exchange 不存在")
	}
	resp, err := app.ReadHARResponse(ex.HARPath)
	if err != nil {
		return nil, err
	}
	headers := resp.Headers
	for i, h := range headers {
		if name, _, ok := strings.Cut(h, ":"); ok && isSensitiveName(name) {
			headers[i] = strings.TrimSpace(name) + ": ***"
		}
	}
	return textResource(req.Params.URI, map[string]any{
		"id": ex.ID, "requestID": ex.RequestID, "status": resp.Status, "statusText": resp.StatusText,
		"durationMs": ex.DurationMS, "headers": headers, "bodyOmitted": true,
	})
}

func (s *Server) openAPIResource(ctx context.Context, req mcpsdk.ReadResourceRequest) ([]mcpsdk.ResourceContents, error) {
	if err := s.toolAllowed("apiz_get_context"); err != nil {
		return nil, err
	}
	if !s.secretsAllowed() {
		return nil, errors.New("读取 OpenAPI 需要 secrets 权限（正文示例可能含敏感信息）")
	}
	id := strings.TrimPrefix(req.Params.URI, "apiz://openapi/")
	tree, err := s.store.LoadTree()
	if err != nil {
		return nil, err
	}
	for _, c := range tree.Collections {
		if c.ID != id && c.Name != id {
			continue
		}
		portable, err := s.store.ExportPortableCollection(c.ID)
		if err != nil {
			return nil, err
		}
		data, err := app.OpenAPIJSON(portable)
		if err != nil {
			return nil, err
		}
		return []mcpsdk.ResourceContents{mcpsdk.TextResourceContents{
			URI: req.Params.URI, MIMEType: "application/json", Text: string(data),
		}}, nil
	}
	return nil, errors.New("集合不存在")
}

func textResource(uri string, v any) ([]mcpsdk.ResourceContents, error) {
	b, err := jsonMarshal(v)
	if err != nil {
		return nil, err
	}
	return []mcpsdk.ResourceContents{mcpsdk.TextResourceContents{
		URI: uri, MIMEType: "application/json", Text: string(b),
	}}, nil
}

func safeURL(raw string) string { return app.RedactURL(raw) }
