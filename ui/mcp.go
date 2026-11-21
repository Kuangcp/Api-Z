package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
	"api-z/httpclient"
)

var mcpProtocolLabels = []string{"自动", "2026-07-28", "2025-11-25"}

func mcpProtocolLabel(protocol string) string {
	switch strings.TrimSpace(protocol) {
	case "2026-07-28", "2025-11-25":
		return protocol
	default:
		return "自动"
	}
}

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

func mcpRequestIsMCP(ed *Editor) bool {
	if _, ok := app.MCPRequestInfo(ed.MetaJSON); ok {
		return true
	}
	return strings.EqualFold(ed.Method, "MCP")
}

func mcpInfoForBody(metaJSON, body, method string) (app.MCPRequestConfig, bool) {
	if info, ok := app.MCPRequestInfo(metaJSON); ok {
		return info, true
	}
	if !strings.EqualFold(method, "MCP") {
		return app.MCPRequestConfig{}, false
	}
	info := app.MCPRequestConfig{Kind: "raw"}
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(body)), &doc) == nil {
		info.Method = stringValue(doc["method"])
		params, _ := doc["params"].(map[string]any)
		if params != nil {
			info.Name = stringValue(params["name"])
			info.URI = stringValue(params["uri"])
		}
	}
	return info, true
}

func (ed *Editor) mcpInfo() (app.MCPRequestConfig, bool) {
	ed.syncBody()
	return mcpInfoForBody(ed.MetaJSON, ed.Body, ed.Method)
}

func (r *Root) mcpTargetForRequest(req app.Request) (string, app.MCPServerConfig, map[string]string, bool) {
	if cfg, headers, ok := r.mcpServerFor(req.CollectionID); ok {
		return req.CollectionID, cfg, headers, true
	}
	endpoint := app.NormalizeOpenAPIURL(req.URL)
	if endpoint == "" {
		return "", app.MCPServerConfig{}, nil, false
	}
	auth := r.tree.EffectiveAuth(req.ID)
	spec := app.BuildSpec("POST", endpoint, req.HeadersText, "", "", auth, r.env.Map())
	headers := make(map[string]string, len(spec.Headers))
	for _, h := range spec.Headers {
		headers[h.Name] = h.Value
	}
	return "request:" + req.ID, app.MCPServerConfig{Endpoint: spec.URL, Transport: "http"}, headers, true
}

func (ed *Editor) mcpTarget() (string, app.MCPServerConfig, map[string]string, bool) {
	req, ok := ed.root.tree.Request(ed.ID)
	if !ok {
		return "", app.MCPServerConfig{}, nil, false
	}
	// The editor may have unsaved URL/header edits; use its current values
	// for a manually created MCP request.
	if _, _, ok := ed.root.mcpServerFor(req.CollectionID); ok {
		return ed.root.mcpTargetForRequest(req)
	}
	endpoint := app.NormalizeOpenAPIURL(ed.URL)
	if endpoint == "" {
		return "", app.MCPServerConfig{}, nil, false
	}
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	spec := app.BuildSpec("POST", endpoint, ed.Headers, "", "", auth, ed.root.env.Map())
	headers := make(map[string]string, len(spec.Headers))
	for _, h := range spec.Headers {
		headers[h.Name] = h.Value
	}
	return "request:" + ed.ID, app.MCPServerConfig{Endpoint: spec.URL, Transport: "http"}, headers, true
}

func (ed *Editor) sendMCP(info app.MCPRequestConfig) {
	key, cfg, headers, ok := ed.mcpTarget()
	if !ok {
		ed.root.err = "MCP endpoint 为空"
		return
	}
	if cached, ok := ed.root.mcpService.CachedFor(key, cfg, headers); ok {
		ed.startMCPWithInfo(info, cached, key)
		return
	}
	win := ed.root.win
	if win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := ed.root.mcpService.Info(ctx, key, cfg, headers)
		if err != nil {
			ed.root.err = "MCP 初始化失败: " + err.Error()
			return
		}
		ed.startMCPWithInfo(info, sess, key)
		return
	}
	ed.root.status = "正在初始化 MCP 会话…"
	app.SafeGo("ui", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := ed.root.mcpService.Info(ctx, key, cfg, headers)
		win.Update(func() {
			if ed.root.editorByID(ed.ID) == nil {
				return
			}
			if err != nil {
				ed.root.err = "MCP 初始化失败: " + err.Error()
				return
			}
			ed.startMCPWithInfo(info, sess, key)
		})
	})
}

func (ed *Editor) startMCPWithInfo(info app.MCPRequestConfig, sess app.MCPSessionInfo, key string) {
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	ed.syncBody()
	spec, err := app.BuildMCPRequestSpec(sess.Endpoint, sess.ProtocolVersion, sess.SessionID,
		ed.Body, ed.Headers, info, auth, ed.root.env.Map())
	if err != nil {
		ed.root.err = err.Error()
		return
	}
	readMS, totalMS := ed.root.requestTimeoutsMS()
	spec.ReadTimeout = time.Duration(readMS) * time.Millisecond
	spec.RequestTimeout = time.Duration(totalMS) * time.Millisecond
	ed.resetMCPResponse()
	ed.AssertionResults = nil
	ed.ExtractionResults = nil
	ed.SchemaResult = app.SchemaValidation{}
	ed.assertionSource = ""
	ed.RawList.FollowEnd = true
	ed.ModelList.FollowEnd = true
	ed.AguiList.FollowEnd = true
	ed.root.mcpService.LogRaw(key, spec.Body)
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
	info, ok := ed.mcpInfo()
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("不是 MCP 请求")
	}
	key, cfg, headers, ok := ed.mcpTarget()
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("MCP endpoint 为空")
	}
	sess, ok := ed.root.mcpService.CachedFor(key, cfg, headers)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("请先发送一次请求或刷新 MCP 目录以建立会话")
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
	info, ok := mcpInfoForBody(req.MetaJSON, req.BodyText, req.Method)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("不是 MCP 请求")
	}
	key, cfg, headers, ok := r.mcpTargetForRequest(req)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("MCP endpoint 为空")
	}
	sess, ok := r.mcpService.CachedFor(key, cfg, headers)
	if !ok {
		return httpclient.Spec{}, fmt.Errorf("请先发送一次请求或刷新 MCP 目录以建立会话")
	}
	auth := r.tree.EffectiveAuth(req.ID)
	return app.BuildMCPRequestSpec(sess.Endpoint, sess.ProtocolVersion, sess.SessionID,
		req.BodyText, req.HeadersText, info, auth, r.env.Map())
}

func (r *Root) openMCPLog(collectionID string) {
	r.mcpLogOpen = true
	r.mcpLogCollection = collectionID
	r.mcpLogSel = -1
	r.mcpLogEd = nil
	r.mcpLogList.FollowEnd = true
}

func (r *Root) mcpLogModal(c *ui.Context) {
	if !r.mcpLogOpen {
		return
	}
	t := c.Theme()
	logs := r.mcpService.Logs(r.mcpLogCollection)
	if r.mcpLogSel >= len(logs) {
		r.mcpLogSel = len(logs) - 1
	}
	ui.Modal(c, &r.mcpLogOpen, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "MCP 协议日志").FontSize(15).Bold()
			ui.Text(c, fmt.Sprintf("%d 条", len(logs))).FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			if ui.Button(c, "复制全部").Disabled(len(logs) == 0).Clicked() {
				c.WriteClipboard(formatMCPLogs(logs))
				c.Toast("已复制 MCP 协议日志")
			}
			if ui.Button(c, "清空").Disabled(len(logs) == 0).Clicked() {
				r.mcpService.ClearLogs(r.mcpLogCollection)
				r.mcpLogSel = -1
				r.mcpLogEd = nil
			}
		})
		ui.Text(c, "握手、catalog 与原始调用的 JSON-RPC。原始调用响应请查看 Response/HAR。").
			FontSize(11).TextColor(t.TextMuted)
		if len(logs) == 0 {
			ui.Text(c, "暂无协议日志；先刷新 MCP 目录或发送请求。").
				FontSize(12).TextColor(t.TextMuted).Padding(12)
		} else {
			ui.List(c, &r.mcpLogList, len(logs), func(i int) {
				entry := logs[i]
				dir := "→"
				color := t.Accent
				switch entry.Direction {
				case "receive":
					dir = "←"
					color = t.Success
				case "error":
					dir = "!"
					color = t.Danger
				}
				selected := i == r.mcpLogSel
				btn := ui.ButtonBase(c).Label("MCP 日志行").Justify(ui.Start).Padding(2, 6).Radius(4)
				if selected {
					btn.Background(t.Accent.Alpha(0.14))
				} else if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
				btn.Children(func() {
					ui.Text(c, entry.At.Format("15:04:05.000")).Font("monospace").FontSize(10.5).TextColor(t.TextMuted)
					ui.Text(c, dir).Font("monospace").FontSize(11).Bold().TextColor(color)
					method := entry.Method
					if method == "" {
						method = "-"
					}
					ui.Text(c, method).Font("monospace").FontSize(11.5).Bold().Width(150)
					if entry.Error != "" {
						ui.Text(c, entry.Error).FontSize(10.5).TextColor(t.Danger).SingleLine().Grow(1)
					} else {
						ui.Text(c, clipLine(string(entry.Payload), 512)).Font("monospace").FontSize(10.5).
							TextColor(t.TextMuted).SingleLine().Grow(1)
					}
					if entry.DurationMS > 0 {
						ui.Text(c, fmt.Sprintf("%dms", entry.DurationMS)).FontSize(10).TextColor(t.TextMuted)
					}
				})
				if btn.Clicked() {
					r.mcpLogSel = i
					r.mcpLogEd = mcpLogEditor(entry, r.bodyEditorFont())
				}
			}).Height(250)
		}
		if r.mcpLogEd != nil {
			r.mcpLogEd.Font = r.bodyEditorFont()
			editor.View(c, r.mcpLogEd).Grow(1).FillWidth()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Clicked() {
				r.mcpLogOpen = false
			}
		})
	}).Width(980).Height(720)
}

func mcpLogEditor(entry app.MCPLogEntry, font ui.Font) *editor.State {
	raw := strings.TrimSpace(string(entry.Payload))
	if entry.Error != "" {
		raw = entry.Error
	}
	if json.Valid([]byte(raw)) {
		var buf bytes.Buffer
		if json.Indent(&buf, []byte(raw), "", "  ") == nil {
			raw = buf.String()
		}
	}
	b := editor.NewBuffer(raw)
	b.SetLanguage(editor.LanguageFor("response.json"))
	return &editor.State{Buffer: b, ReadOnly: true, Font: font}
}

func formatMCPLogs(logs []app.MCPLogEntry) string {
	var b strings.Builder
	for _, entry := range logs {
		b.WriteString(entry.At.Format("15:04:05.000"))
		b.WriteByte(' ')
		b.WriteString(entry.Direction)
		if entry.Method != "" {
			b.WriteByte(' ')
			b.WriteString(entry.Method)
		}
		if entry.RequestID != "" {
			b.WriteString(" id=")
			b.WriteString(entry.RequestID)
		}
		if entry.DurationMS > 0 {
			fmt.Fprintf(&b, " %dms", entry.DurationMS)
		}
		b.WriteByte('\n')
		if entry.Error != "" {
			b.WriteString(entry.Error)
		} else {
			b.Write(entry.Payload)
		}
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}
