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
	r.mcpToken = ""
	r.mcpTokenShown = false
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
		ui.Text(c, "新建 MCP 文件夹").FontSize(15).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "文件夹名称").Width(72).TextColor(t.TextMuted)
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
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "访问令牌").Width(72).TextColor(t.TextMuted)
			input := ui.TextInput(c, &r.mcpToken).Label("访问令牌").
				Placeholder("可选；Bearer Token，写入文件夹认证").Grow(1)
			if !r.mcpTokenShown {
				input = input.Password()
			}
			eyeLabel, eyeIcon := "隐藏 访问令牌", iconEyeOff
			if !r.mcpTokenShown {
				eyeLabel, eyeIcon = "显示 访问令牌", iconEye
			}
			if iconButtonPlain(c, eyeIcon, eyeLabel).Clicked() {
				r.mcpTokenShown = !r.mcpTokenShown
			}
			copyBtn := iconButtonPlain(c, iconCopy, "复制 访问令牌").Disabled(r.mcpToken == "")
			if copyBtn.Clicked() {
				c.WriteClipboard(r.mcpToken)
				c.Toast("已复制 访问令牌")
			}
		})
		ui.Text(c, "在左侧当前集合内新建文件夹并绑定 MCP；叶子资源只存在于内存，不写入请求表。").
			FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, "多数远端 MCP 网关需要 Authorization: Bearer；留空则不附加认证，创建后也可在文件夹设置 → 认证 (Auth) 修改。").
			FontSize(11).TextColor(t.TextMuted)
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
	}).Width(720).Height(470)
}

// mcpFolderFor resolves a folder's MCP binding plus the headers derived from
// the folder auth chain and the active environment.
func (r *Root) mcpFolderFor(folderID string) (app.MCPServerConfig, map[string]string, bool) {
	folder, ok := r.folderByID(folderID)
	if !ok {
		return app.MCPServerConfig{}, nil, false
	}
	cfg, ok := app.FolderMCPInfo(folder.MetaJSON)
	if !ok {
		return app.MCPServerConfig{}, nil, false
	}
	auth := r.tree.EffectiveFolderAuth(folderID)
	spec := app.BuildSpec("POST", cfg.Endpoint, "", "", "", auth, r.env.Map())
	cfg.Endpoint = spec.URL
	headers := make(map[string]string, len(spec.Headers))
	for _, h := range spec.Headers {
		headers[h.Name] = h.Value
	}
	return cfg, headers, true
}

func mcpFolderKey(folderID string) string { return "folder:" + folderID }

func (r *Root) startMCPImport() {
	name := strings.TrimSpace(r.mcpName)
	if name == "" {
		name = "MCP"
	}
	endpoint := app.NormalizeOpenAPIURL(r.mcpURL)
	if endpoint == "" {
		r.mcpErr = "请填写 MCP 地址"
		return
	}
	cid := r.activeCollection
	if cid == "" && len(r.tree.Collections) > 0 {
		cid = r.tree.Collections[0].ID
	}
	if cid == "" {
		r.mcpErr = "请先创建或选择一个集合，MCP 绑定放在集合内的文件夹上"
		return
	}
	folderID, err := r.store.CreateFolder(cid, "", name)
	if err != nil {
		r.mcpErr = "创建文件夹失败: " + err.Error()
		return
	}
	cfg := app.MCPServerConfig{Endpoint: endpoint, Transport: "http", Protocol: mcpProtocolValue(r.mcpProtocol)}
	meta := app.SetFolderMCP("{}", cfg)
	if token := strings.TrimSpace(r.mcpToken); token != "" {
		meta = app.MergeAuth(meta, app.Auth{
			Type: "bearer",
			Bearer: []app.AuthProperty{
				{Key: "token", Value: token, Type: "string"},
			},
		})
	}
	if err := r.store.UpdateNodeMeta(app.NodeFolder, folderID, meta); err != nil {
		_ = r.store.DeleteFolder(folderID)
		r.mcpErr = "保存 MCP 配置失败: " + err.Error()
		return
	}
	r.mcpOpen = false
	r.expanded["c:"+cid] = true
	r.expanded["f:"+folderID] = true
	r.reloadTree()
	r.activateCollection(cid)
	r.selected = "f:" + folderID
	r.status = "MCP 文件夹已创建，正在读取目录…"
	r.refreshMCPFolderAsync(folderID)
}

func (r *Root) refreshMCPFolderAsync(folderID string) {
	if r.mcpBusy {
		r.status = "已有 MCP 目录刷新正在进行"
		return
	}
	cfg, headers, ok := r.mcpFolderFor(folderID)
	if !ok {
		r.err = "当前文件夹没有绑定 MCP 地址"
		return
	}
	key := mcpFolderKey(folderID)
	r.mcpBusy = true
	r.err = ""
	win := r.win
	if win == nil {
		r.finishMCPRefreshSync(folderID, key, cfg, headers)
		return
	}
	app.SafeGo("ui", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cat, err := r.mcpService.Refresh(ctx, key, cfg, headers)
		win.Update(func() { r.finishMCPFolderRefresh(folderID, cfg, cat, err) })
	})
}

func (r *Root) finishMCPRefreshSync(folderID, key string, cfg app.MCPServerConfig, headers map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cat, err := r.mcpService.Refresh(ctx, key, cfg, headers)
	r.finishMCPFolderRefresh(folderID, cfg, cat, err)
}

// mcpRefreshError turns the transport-level auth failure into an instruction;
// mcp-go only reports "authorization required" without saying where to fix it.
func mcpRefreshError(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "authorization required") || strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "401") || strings.Contains(lower, "403") {
		return "MCP 目录刷新失败：服务端要求认证。请在文件夹设置 → 认证 (Auth) 填 Bearer Token，" +
			"或删除文件夹后带访问令牌重建。原始错误: " + msg
	}
	return "MCP 目录刷新失败: " + msg
}

func (r *Root) finishMCPFolderRefresh(folderID string, cfg app.MCPServerConfig, cat app.MCPCatalog, err error) {
	r.mcpBusy = false
	r.err = ""
	if err != nil {
		r.err = mcpRefreshError(err)
		return
	}
	r.mcpCatalogs[folderID] = cat
	r.mcpRev++
	if folder, ok := r.folderByID(folderID); ok {
		cfg.ResolvedVersion = cat.ProtocolVersion
		cfg.ServerInfo = cat.ServerInfo
		cfg.Capabilities = cat.Capabilities
		cfg.RefreshedAt = time.Now().UnixMilli()
		if err := r.store.UpdateNodeMeta(app.NodeFolder, folderID, app.SetFolderMCP(folder.MetaJSON, cfg)); err != nil {
			r.err = "保存 MCP 协议信息失败: " + err.Error()
		}
	}
	r.expanded["f:"+folderID] = true
	r.reloadTree()
	if folder, ok := r.folderByID(folderID); ok {
		r.activateCollection(folder.CollectionID)
	}
	r.selected = "f:" + folderID
	r.status = fmt.Sprintf("MCP 目录已刷新：%d 个条目", len(cat.Items))
}

// pruneMCPState drops cached catalogs/sessions for folders that no longer
// exist. Catalog leaves are memory-only, so a deleted folder takes them away.
func (r *Root) pruneMCPState() {
	if len(r.mcpCatalogs) == 0 {
		return
	}
	alive := make(map[string]bool, len(r.tree.Folders))
	for _, f := range r.tree.Folders {
		alive[f.ID] = true
	}
	for id := range r.mcpCatalogs {
		if !alive[id] {
			delete(r.mcpCatalogs, id)
			r.mcpService.Drop(mcpFolderKey(id))
			r.mcpRev++
		}
	}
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
	if ed.Virtual {
		cfg, headers, ok := ed.root.mcpFolderFor(ed.FolderID)
		if !ok {
			return "", app.MCPServerConfig{}, nil, false
		}
		return mcpFolderKey(ed.FolderID), cfg, headers, true
	}
	if _, ok := ed.root.tree.Request(ed.ID); !ok {
		return "", app.MCPServerConfig{}, nil, false
	}
	// The editor may have unsaved URL/header edits; use its current values
	// for a manually created MCP request.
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
	auth := ed.mcpAuth()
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

// mcpAuth resolves the auth used for one MCP call: a virtual leaf inherits
// the folder binding's chain, a manual request uses its own or inherited auth.
func (ed *Editor) mcpAuth() app.Auth {
	if ed.Virtual {
		return ed.root.tree.EffectiveFolderAuth(ed.FolderID)
	}
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	return auth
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
	auth := ed.mcpAuth()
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

func (r *Root) openMCPLog(key string) {
	r.mcpLogOpen = true
	r.mcpLogCollection = key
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
			ui.Text(c, "暂无协议日志；先刷新文件夹的 MCP 目录或发送请求。").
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
	return &editor.State{Buffer: b, ReadOnly: true, Font: font, GutterDigits: gutterDigits}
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
