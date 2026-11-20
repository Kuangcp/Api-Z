package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

var mcpProtocolLabels = []string{"自动", "2026-07-28", "2025-11-25"}

func mcpProtocolValue(label string) string {
	switch strings.TrimSpace(label) {
	case "2026-07-28", "2025-11-25":
		return label
	default:
		return ""
	}
}

func (r *Root) openMCPDialog() {
	r.mcpOpen = true
	r.mcpName = "MCP Server"
	r.mcpURL = ""
	r.mcpProtocol = "自动"
	r.mcpBusy = false
	r.mcpErr = ""
}

func (r *Root) mcpDialog(c *ui.Context) {
	if !r.mcpOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.mcpOpen, func() {
		ui.Text(c, "新建 MCP Server").FontSize(15).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "集合名称").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.mcpName).Grow(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "MCP 地址").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.mcpURL).Placeholder("http://localhost:8080/mcp").Grow(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "协议版本").Width(72).TextColor(t.TextMuted)
			ui.Select(c, &r.mcpProtocol, mcpProtocolLabels).Label("MCP 协议版本").Width(180)
			ui.Text(c, "自动 = 优先现代 2026-07-28，失败后回退旧版握手").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Text(c, "Transport：Streamable HTTP。stdio 作为后续扩展，当前不启动子进程。").
			FontSize(11).TextColor(t.TextMuted)
		if r.mcpErr != "" {
			ui.Text(c, r.mcpErr).FontSize(12).TextColor(t.Danger)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Disabled(r.mcpBusy).Clicked() {
				r.mcpOpen = false
			}
			if ui.PrimaryButton(c, "创建").Disabled(r.mcpBusy || strings.TrimSpace(r.mcpURL) == "" || strings.TrimSpace(r.mcpName) == "").Clicked() {
				r.startMCPImport()
			}
		})
	}).Width(720).Height(430)
}

func (r *Root) startMCPImport() {
	name := strings.TrimSpace(r.mcpName)
	if name == "" {
		name = "MCP Server"
	}
	endpoint := app.NormalizeOpenAPIURL(r.mcpURL)
	if endpoint == "" {
		r.mcpErr = "请填写 MCP 地址"
		return
	}
	cfg := app.MCPServerConfig{Endpoint: endpoint, Transport: "http", Protocol: mcpProtocolValue(r.mcpProtocol)}
	cid, err := r.store.CreateCollection(name)
	if err != nil {
		r.mcpErr = "创建集合失败: " + err.Error()
		return
	}
	if err := r.store.UpdateNodeMeta(app.NodeCollection, cid, app.SetCollectionMCP("{}", cfg)); err != nil {
		_ = r.store.DeleteCollection(cid)
		r.mcpErr = "保存 MCP 配置失败: " + err.Error()
		return
	}
	r.mcpOpen = false
	r.expanded["c:"+cid] = true
	r.reloadTree()
	r.activateCollection(cid)
	r.status = "MCP 集合已创建，正在读取目录…"
	r.refreshMCPAsync(cid)
}

func (r *Root) mcpServerFor(collectionID string) (app.MCPServerConfig, map[string]string, bool) {
	col, ok := r.tree.Collection(collectionID)
	if !ok {
		return app.MCPServerConfig{}, nil, false
	}
	cfg, ok := app.CollectionMCPInfo(col.MetaJSON)
	if !ok {
		return app.MCPServerConfig{}, nil, false
	}
	auth := app.ParseAuth(col.MetaJSON)
	spec := app.BuildSpec("POST", cfg.Endpoint, "", "", "", auth, r.env.Map())
	cfg.Endpoint = spec.URL
	headers := make(map[string]string, len(spec.Headers))
	for _, h := range spec.Headers {
		headers[h.Name] = h.Value
	}
	return cfg, headers, true
}

func (r *Root) refreshMCPAsync(collectionID string) {
	if r.mcpBusy {
		r.status = "已有 MCP 目录刷新正在进行"
		return
	}
	cfg, headers, ok := r.mcpServerFor(collectionID)
	if !ok {
		r.err = "当前集合没有绑定 MCP 地址"
		return
	}
	r.mcpBusy = true
	r.err = ""
	win := r.win
	if win == nil {
		r.finishMCPRefreshSync(collectionID, cfg, headers)
		return
	}
	app.SafeGo("ui", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cat, err := r.mcpService.Refresh(ctx, collectionID, cfg, headers)
		var stats app.MCPMergeStats
		if err == nil {
			stats, err = r.store.MergeMCPCatalog(collectionID, cfg, cat)
		}
		win.Update(func() { r.finishMCPRefresh(collectionID, stats, err) })
	})
}

func (r *Root) finishMCPRefreshSync(collectionID string, cfg app.MCPServerConfig, headers map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cat, err := r.mcpService.Refresh(ctx, collectionID, cfg, headers)
	var stats app.MCPMergeStats
	if err == nil {
		stats, err = r.store.MergeMCPCatalog(collectionID, cfg, cat)
	}
	r.finishMCPRefresh(collectionID, stats, err)
}

func (r *Root) finishMCPRefresh(collectionID string, stats app.MCPMergeStats, err error) {
	r.mcpBusy = false
	if err != nil {
		r.err = "MCP 目录刷新失败: " + err.Error()
		return
	}
	r.expanded["c:"+collectionID] = true
	r.reloadTree()
	for _, f := range r.tree.Folders {
		if f.CollectionID == collectionID {
			r.expanded["f:"+f.ID] = true
		}
	}
	r.activateCollection(collectionID)
	r.status = fmt.Sprintf("MCP 目录已刷新：新增 %d / 更新 %d 个条目", stats.Added, stats.Updated)
	r.err = ""
}

func (ed *Editor) sendMCP(info app.MCPRequestConfig) {
	if cached, ok := ed.root.mcpService.Cached(ed.requestMetaCollectionID()); ok {
		ed.startMCPWithInfo(info, cached)
		return
	}
	req, ok := ed.root.tree.Request(ed.ID)
	if !ok {
		ed.root.err = "MCP 请求不存在"
		return
	}
	cfg, headers, ok := ed.root.mcpServerFor(req.CollectionID)
	if !ok {
		ed.root.err = "当前集合没有绑定 MCP 地址"
		return
	}
	win := ed.root.win
	if win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := ed.root.mcpService.Info(ctx, req.CollectionID, cfg, headers)
		if err != nil {
			ed.root.err = "MCP 初始化失败: " + err.Error()
			return
		}
		ed.startMCPWithInfo(info, sess)
		return
	}
	ed.root.status = "正在初始化 MCP 会话…"
	app.SafeGo("ui", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := ed.root.mcpService.Info(ctx, req.CollectionID, cfg, headers)
		win.Update(func() {
			if ed.root.editorByID(ed.ID) == nil {
				return
			}
			if err != nil {
				ed.root.err = "MCP 初始化失败: " + err.Error()
				return
			}
			ed.startMCPWithInfo(info, sess)
		})
	})
}

func (ed *Editor) requestMetaCollectionID() string {
	if req, ok := ed.root.tree.Request(ed.ID); ok {
		return req.CollectionID
	}
	return ""
}

func (ed *Editor) startMCPWithInfo(info app.MCPRequestConfig, sess app.MCPSessionInfo) {
	req, ok := ed.root.tree.Request(ed.ID)
	if !ok {
		ed.root.err = "MCP 请求不存在"
		return
	}
	cfg, _, ok := ed.root.mcpServerFor(req.CollectionID)
	if !ok {
		ed.root.err = "当前集合没有绑定 MCP 地址"
		return
	}
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	ed.syncBody()
	spec, err := app.BuildMCPRequestSpec(cfg.Endpoint, sess.ProtocolVersion, sess.SessionID,
		ed.Body, ed.Headers, info, auth, ed.root.env.Map())
	if err != nil {
		ed.root.err = err.Error()
		return
	}
	readMS, totalMS := ed.root.requestTimeoutsMS()
	spec.ReadTimeout = time.Duration(readMS) * time.Millisecond
	spec.RequestTimeout = time.Duration(totalMS) * time.Millisecond
	ed.root.err = ""
	ed.SelectedEvent = -1
	ed.eventIdx = -1
	ed.eventEd = nil
	ed.jsonAutoSource = ""
	ed.root.touchMRU(ed.ID)
	sessApp := ed.root.session(ed.ID)
	sessApp.Start(spec)
	ed.root.status = "请求中: MCP " + app.RedactURL(spec.URL)
}

func (ed *Editor) mcpSpec() (httpclient.Spec, error) {
	info, ok := app.MCPRequestInfo(ed.MetaJSON)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("不是 MCP 请求")
	}
	req, ok := ed.root.tree.Request(ed.ID)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("MCP 请求不存在")
	}
	sess, ok := ed.root.mcpService.Cached(req.CollectionID)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("请先刷新 MCP 目录以建立会话")
	}
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	ed.syncBody()
	return app.BuildMCPRequestSpec(sess.Endpoint, sess.ProtocolVersion, sess.SessionID,
		ed.Body, ed.Headers, info, auth, ed.root.env.Map())
}

func (r *Root) mcpSpecForRequest(req app.Request) (httpclient.Spec, error) {
	info, ok := app.MCPRequestInfo(req.MetaJSON)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("不是 MCP 请求")
	}
	sess, ok := r.mcpService.Cached(req.CollectionID)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("请先刷新 MCP 目录以建立会话")
	}
	auth := r.tree.EffectiveAuth(req.ID)
	return app.BuildMCPRequestSpec(sess.Endpoint, sess.ProtocolVersion, sess.SessionID,
		req.BodyText, req.HeadersText, info, auth, r.env.Map())
}
