package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
	"api-z/httpclient"
	"api-z/mcpserver"
)

const (
	rowCollection = iota
	rowFolder
	rowRequest
	rowMCPItem
)

type treeRow struct {
	kind    int
	depth   int
	id      string
	name    string
	method  string
	url     string
	open    bool
	mcpItem app.MCPItem
	folder  string
}

type dialogKind int

const (
	dialogNone dialogKind = iota
	dialogRename
	dialogDelete
	dialogClearHistory
)

type Root struct {
	win    *mygo.Window
	paths  app.Paths
	store  *app.Store
	client *httpclient.Client

	tree        app.Tree
	expanded    map[string]bool
	rowsCache   []treeRow
	rowsKey     string
	rowsReady   bool
	treeList    ui.ListState
	search      string
	selected    string
	reveal      string
	treeFocusID string

	activeCollection string
	colMRU           []string

	tabs   []*Editor
	active int
	// tabScroll is where the request tab row is scrolled sideways;
	// tabScrollUntil keeps its bar visible for a while after the last
	// scroll, tabScrollSeen notices thumb drags (which bypass HandleInput),
	// and tabShownID is the last active tab brought into view, so a manual
	// scroll is not undone every frame.
	tabScroll      ui.ScrollState
	tabScrollUntil time.Time
	tabScrollSeen  float32
	tabShownID     string

	sessions     map[string]*app.Session
	agentRuns    *app.AgentRuns
	notifyActive string

	env      app.EnvState
	envName  string
	envNames []string

	envMenuOpen bool
	envGroup    int

	sidebarWidth   float32
	sidebarHidden  bool
	requestPercent float32
	status         string
	err            string
	toastMsg       string

	appIcon    ui.ImageSource
	dialog     dialogKind
	dialogOpen bool
	dlgKind    string
	dlgID      string
	dlgName    string
	dlgErr     string

	mru          []string
	recentOpen   bool
	recentSel    int
	recentMods   ui.Modifiers
	recentList   ui.ListState
	recentScroll bool
	searchOpen   bool
	globalQuery  string
	// globalCollection limits Ctrl+K results to one collection; empty means
	// every collection is searched. globalSel is the chosen result and
	// globalSelKey the query and scope it was chosen in, so typing or
	// rescoping starts again from the first match.
	globalCollection string
	globalList       ui.ListState
	globalSel        int
	globalSelKey     string

	envOpen  bool
	envDraft app.EnvState
	envSel   int
	envErr   string

	moveOpen       bool
	moveKind       string
	moveID         string
	moveName       string
	moveCollection string
	moveFolder     string
	moveErr        string

	settingsOpen bool
	settingsTab  int

	pricingPath     string
	pricing         app.PricingConfig
	pricingDraft    []pricingRowDraft
	pricingCurrency string
	pricingErr      string

	nodeSettingsOpen        bool
	nodeSettingsKind        string
	nodeSettingsID          string
	nodeSettingsSection     int
	nodeSettingsAuth        app.Auth
	nodeSettingsSource      string
	nodeSettingsRootMode    int
	nodeSettingsEnvKey      string
	nodeSettingsErr         string
	nodeSettingsMCP         bool
	nodeSettingsMCPEndpoint string
	nodeSettingsMCPProtocol string
	nodeSettingsDesc        string
	nodeSettingsShown       map[string]bool

	themePrefs   app.ThemePrefs
	themePath    string
	themeKey     string
	sessionPath  string
	recentPath   string
	cookiePath   string
	proxyPath    string
	proxy        httpclient.ProxyConfig
	proxyMode    int
	proxyURL     string
	proxyNoProxy string
	syncPath     string
	syncPrefs    app.SyncPrefs
	cookieDraft  []httpclient.CookieRecord
	cookieDirty  bool

	snippetDir         string
	mcpServerPath      string
	mcpCfg             mcpserver.Config
	mcpServer          *mcpserver.Server
	mcpServerMsg       string
	mcpServerErr       string
	snippets           []app.Snippet
	snippetErr         string
	snippetManagerOpen bool
	snippetDraft       app.Snippet
	snippetDraftTags   string
	snippetQuery       string
	snippetEdit        bool
	snippetMsg         string
	requestPrefsPath   string
	requestPrefs       app.RequestPrefs
	responsePrefsPath  string
	responsePrefs      app.ResponsePrefs
	modelPathDraft     []app.ResponseModelPath
	modelNameShown     []bool
	readTimeoutInput   string
	totalTimeoutInput  string
	syncKeyInput       string
	syncBusy           bool
	syncMsg            string
	syncErr            string
	accentHex          string
	paletteLight       app.ThemePalette
	paletteDark        app.ThemePalette
	paletteLoaded      bool
	paletteErr         string
	fontInput          string
	treeFontInput      string
	bodyFontInput      string
	urlFontInput       string
	wsFontInput        string

	keymap      map[string]string
	keymapPath  string
	recording   string
	recordMsg   string
	settingsErr string
	// pendingBinding and pendingMouseAction carry input observers' events to
	// the next View: a recorded mouse binding, and a bound mouse action.
	pendingBinding     string
	pendingMouseAction string

	openAPIOpen   bool
	openAPIName   string
	openAPIURL    string
	openAPIMode   int
	openAPIEnvKey string
	openAPIBusy   bool
	openAPIErr    string

	mcpService       *app.MCPService
	mcpCatalogs      map[string]app.MCPCatalog
	mcpRev           int
	mcpOpen          bool
	mcpName          string
	mcpURL           string
	mcpToken         string
	mcpTokenShown    bool
	mcpProtocol      string
	mcpBusy          bool
	mcpErr           string
	mcpLogOpen       bool
	mcpLogCollection string
	mcpLogList       ui.ListState
	mcpLogSel        int
	mcpLogEd         *editor.State
	mcpRetryOpen     bool
	mcpRetryEditorID string
	mcpRetryText     string
	mcpRetryState    string
	mcpRetryErr      string

	respFindOpen      bool
	respFindQuery     string
	respFindEntries   []findEntry
	respFindHits      []int
	respFindSel       int
	respFindEditor    string
	respFindHistory   bool
	respFindLastQuery string
	respFindView      int
	respFindVersion   uint64
	respFindRowHits   map[int]bool
	respFindRowSel    int

	curlOpen bool
	curlText string
	curlErr  string
}

func NewRoot(paths app.Paths, store *app.Store, tree app.Tree, env app.EnvState) *Root {
	r := &Root{
		paths:             paths,
		store:             store,
		client:            httpclient.NewClient(),
		tree:              tree,
		expanded:          map[string]bool{},
		sessions:          map[string]*app.Session{},
		agentRuns:         app.NewAgentRuns(store),
		env:               env.Normalize(),
		sidebarWidth:      300,
		requestPercent:    50,
		themePath:         app.ThemePath(paths.ConfigDir),
		keymapPath:        app.KeymapPath(paths.ConfigDir),
		sessionPath:       app.SessionPath(paths.ConfigDir),
		recentPath:        app.RecentPath(paths.ConfigDir),
		cookiePath:        app.CookiePath(paths.ConfigDir),
		snippetDir:        app.SnippetsDir(paths.ConfigDir),
		mcpServerPath:     mcpserver.ConfigPath(paths.ConfigDir),
		proxyPath:         app.ProxyPrefsPath(paths.ConfigDir),
		syncPath:          app.SyncPrefsPath(paths.ConfigDir),
		requestPrefsPath:  app.RequestPrefsPath(paths.ConfigDir),
		responsePrefsPath: app.ResponsePrefsPath(paths.ConfigDir),
		pricingPath:       app.PricingPath(paths.ConfigDir),
		mcpService:        app.NewMCPService(),
		mcpCatalogs:       map[string]app.MCPCatalog{},
	}
	r.client.RestoreCookies(app.LoadCookies(r.cookiePath))
	r.reloadSnippets()
	if cfg, err := mcpserver.LoadConfig(r.mcpServerPath); err != nil {
		r.mcpServerErr = "读取 MCP Server 配置失败: " + err.Error()
	} else {
		r.mcpCfg = cfg
	}
	r.proxy = app.LoadProxyPrefs(r.proxyPath)
	if err := r.client.SetProxyConfig(r.proxy); err != nil {
		r.proxy = httpclient.ProxyConfig{Mode: httpclient.ProxyModeSystem}
		_ = r.client.SetProxyConfig(r.proxy)
	}
	r.applyProxyFields()
	for _, c := range tree.Collections {
		r.expanded["c:"+c.ID] = true
	}
	if a := env.Active(); a != nil {
		r.envName = a.Name
	}
	r.envNames = envNames(env)
	r.themePrefs = app.LoadThemePrefs(r.themePath)
	r.accentHex = r.themePrefs.Accent
	r.fontInput = r.themePrefs.Font
	r.treeFontInput = r.themePrefs.TreeFont
	r.bodyFontInput = r.themePrefs.BodyFont
	r.urlFontInput = r.themePrefs.URLFont
	r.wsFontInput = r.themePrefs.WSFont
	r.keymap = mergedKeymap(app.LoadKeymap(r.keymapPath))
	r.loadRecentRequests()
	r.syncPrefs, _ = app.LoadSyncPrefs(r.syncPath)
	r.requestPrefs = app.LoadRequestPrefs(r.requestPrefsPath)
	r.responsePrefs = app.LoadResponsePrefs(r.responsePrefsPath)
	r.loadModelPathDraft()
	r.pricing = app.LoadPricing(r.pricingPath)
	r.reloadPricingDraft()
	r.readTimeoutInput = fmtTimeoutSeconds(r.requestPrefs.ReadTimeoutMS)
	r.totalTimeoutInput = fmtTimeoutSeconds(r.requestPrefs.TotalTimeoutMS)
	r.ensureActiveCollection()
	r.restoreLastRequest()
	r.status = fmt.Sprintf("%d 个集合 · %d 个请求", len(tree.Collections), len(tree.Requests))
	return r
}

func (r *Root) Attach(win *mygo.Window) {
	r.win = win
	if r.mcpCfg.Enabled {
		if err := r.startMCPServer(); err != nil {
			r.mcpServerErr = "启动 MCP Server 失败: " + err.Error()
		}
	}
	win.OnClose(func(*mygo.CloseEvent) {
		for _, ed := range r.tabs {
			if ed.Dirty {
				_ = ed.Save()
			}
			ed.closeWS()
		}
		r.mcpService.Close()
		if r.mcpServer != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = r.mcpServer.Stop(ctx)
			cancel()
		}
		_ = app.SaveCookies(r.cookiePath, r.client.SnapshotCookies())
	})
}

// wrapToggle is the status bar's response wrap switch: the icon is accent
// colored while the active editor wraps Raw/Model lines, muted while off.
func (r *Root) wrapToggle(c *ui.Context) {
	t := c.Theme()
	ed := r.activeEditor()
	on := ed != nil && ed.ResponseWrap
	label := "响应自动折行：关"
	if on {
		label = "响应自动折行：开"
	}
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Padding(t.Space(0.5)).Radius(t.Space(1))
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		color := t.TextMuted
		if on {
			color = t.Accent
		}
		ui.Icon(c, iconWrapText).FontSize(15).TextColor(color)
	})
	if b.Clicked() && ed != nil {
		ed.ResponseWrap = !ed.ResponseWrap
	}
}

// modelExtractPaths are the JSONPaths the Model view uses for SSE payloads,
// configured once in 设置 → 响应 → SSE and applied to every request.
func (r *Root) modelExtractPaths() []string {
	if r == nil {
		return nil
	}
	return r.responsePrefs.Paths()
}

// SetAppIconPNG provides the icon drawn at the start of the collection bar.
func (r *Root) SetAppIconPNG(png []byte) {
	if src, err := ui.DecodeImage(png); err == nil {
		r.appIcon = src
	}
}

func (r *Root) View(c *ui.Context) {
	r.applyTheme(c)
	r.syncSessionNotify()
	if r.toastMsg != "" {
		c.Toast(r.toastMsg)
		r.toastMsg = ""
	}
	r.handleRecording(c)
	r.handleShortcuts(c)
	if id := r.pendingMouseAction; id != "" {
		r.pendingMouseAction = ""
		r.runAction(id, c.Modifiers(), c)
	}
	t := c.Theme()
	ui.Column(c).Fill().ObserveInput(r.handlePointerInput).Children(func() {
		if r.sidebarHidden {
			ui.Column(c).Grow(1).Children(func() {
				r.titleBar(c)
				r.main(c)
			})
		} else {
			ui.Split(c, &r.sidebarWidth, func() {
				r.sidebar(c)
			}, func() {
				ui.Column(c).Fill().Children(func() {
					r.titleBar(c)
					r.main(c)
				})
			}).Grow(1)
		}
		ui.Row(c).Padding(4, 12).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, r.status).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			if r.err != "" {
				ui.Text(c, r.err).FontSize(11.5).TextColor(t.Danger).SingleLine().MaxWidth(500).Tooltip(r.err)
				ui.Spacer(c)
			}
			ui.Text(c, r.paths.DataDir).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			ui.Box(c).Width(8)
			r.wrapToggle(c)
		})
	})
	r.dialogs(c)
	r.globalSearch(c)
	r.recentOverlay(c)
	r.envManager(c)
	r.moveModal(c)
	r.settingsModal(c)
	r.nodeSettingsModal(c)
	r.openAPIDialog(c)
	r.mcpDialog(c)
	r.mcpLogModal(c)
	r.mcpRetryModal(c)
	r.curlDialog(c)
	r.snippetManager(c)
	r.windowRim(c)
}

// windowRim draws a 1px border around the whole window in the theme's border
// color, so the frameless window stands out from the desktop behind it. The
// radius follows the window's native corners (square when maximized or in
// full screen); the rim is painted last, over dialogs, and takes no input.
func (r *Root) windowRim(c *ui.Context) {
	t := c.Theme()
	radius := themeRadius(r.themePrefs)
	if r.win != nil && (r.win.IsMaximized() || r.win.IsFullScreen()) {
		radius = 0
	}
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true).
		Draw(func(p *ui.Painter, rect ui.Rect) {
			p.Stroke(rect, t.Border, radius, 1)
		})
}

const (
	// tabStripHeight is shared by the collection tabs and the request tabs so
	// both strips line up across the split; the title bar matches it too, so
	// the sidebar starts at the window top.
	tabStripHeight = 30
	titleBarHeight = tabStripHeight
	// tabHeight keeps a tab as tall when its label turns bold (dirty/active).
	tabHeight = 24
	// tabScrollTrack is the height of the request tab row's horizontal
	// scroll bar: a 2 DIP thumb in a 3 DIP track, which fits the 3 DIPs the
	// 24-high tabs leave under them inside the 30-high strip.
	tabScrollTrack float32 = 3
	// tabScrollbarLinger is how long the tab row's bar stays visible after
	// the last scroll.
	tabScrollbarLinger = 2 * time.Second
	// paneHeaderHeight matches the sidebar search row with the request URL
	// row: a controlHeight control centered on both sides of the split.
	paneHeaderHeight = 40
	controlHeight    = 30
	// sendButtonHeight keeps the accent send button a step below the
	// controls sharing its row, as a compact primary action.
	sendButtonHeight = 24
)

func (r *Root) sidebar(c *ui.Context) {
	t := c.Theme()
	r.treeFocusID = ""
	ui.Column(c).Fill().Padding(0, 6, 6, 6).Children(func() {
		r.collectionTabBar(c)
		ui.Row(c).Gap(6).Height(tabStripHeight).AlignItems(ui.Center).Children(func() {
			// A 24-high input would let its line box overflow the default 6px
			// vertical padding and sit on the bottom border: keep it above.
			ui.TextInput(c, &r.search).Placeholder("搜索当前集合 / URL").Grow(1).Height(tabHeight).
				PaddingTop(0).PaddingBottom(0)
			iconButtonPlain(c, iconX, "清空搜索").Disabled(r.search == "").OnClick(func() { r.search = "" }).
				Height(tabHeight)
		})
		ui.Row(c).Gap(2).Height(30).AlignItems(ui.Center).Children(func() {
			if iconButtonPlainSized(c, iconFolderPlus, "新建集合", 17, 1).Clicked() {
				r.createCollection()
			}
			iconMenuButtonPlainSized(c, iconImport, "导入", 17, 1, func(m *ui.Menu) {
				if m.Item("Postman Collection…").Chosen() {
					r.importPostmanDialog()
				}
				if m.Item("OpenAPI…").Chosen() {
					r.openOpenAPIDialog()
				}
				if m.Item("HAR 文件…").Chosen() {
					r.importHARDialog()
				}
				if m.Item("MCP 文件夹…").Chosen() {
					r.openMCPDialog()
				}
				if m.Item("cURL…").Chosen() {
					r.openCurlDialog(c)
				}
			})
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d 个请求", len(r.tree.Requests))).FontSize(11).TextColor(t.TextMuted)
		})
		rows := r.visibleRows()
		revealIdx := -1
		if r.reveal != "" {
			for i, row := range rows {
				if row.id == r.reveal {
					revealIdx = i
					break
				}
			}
			r.reveal = ""
		}
		treeList := ui.List(c, &r.treeList, len(rows), func(i int) {
			if i < 0 || i >= len(rows) {
				return
			}
			r.treeRow(c, rows[i])
		}).Grow(1).Children(func() {
			if len(rows) == 0 {
				msg := "没有匹配的请求"
				if r.search == "" {
					if len(r.tree.Collections) == 0 {
						msg = "还没有集合"
					} else {
						msg = "该集合还没有请求"
					}
				}
				ui.Text(c, msg).Padding(12).TextColor(t.TextMuted)
			}
		})
		treeList.HandleInput(func(ev ui.InputEvent) bool {
			return r.treeWheelScroll(ev, len(rows))
		})
		if revealIdx >= 0 {
			r.treeList.ScrollTo(revealIdx, ui.Start)
		}
	})
}

func (r *Root) treeRow(c *ui.Context, row treeRow) {
	t := c.Theme()
	selected := r.selected == row.id
	text := func(s string, size float32) ui.Element {
		e := ui.Text(c, s).FontSize(size)
		if f := r.treeFontFamily(); f != "" {
			e = e.Font(f)
		}
		return e
	}
	indent := 4 + float32(row.depth)*14
	if row.kind == rowRequest || row.kind == rowMCPItem {
		indent += 6
	}
	btn := ui.ButtonBase(c).Label(rowLabel(row)).Justify(ui.Start).
		Padding(2, 6).PaddingStart(indent).Radius(5)
	if btn.Focused() {
		r.treeFocusID = row.id
	}
	if selected {
		btn.Background(t.Accent.Alpha(0.14))
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		switch row.kind {
		case rowCollection:
			chevron := iconChevronRight
			folder := iconFolder
			if row.open {
				chevron = iconChevronDown
				folder = iconFolderOpen
			}
			ui.Icon(c, chevron).FontSize(13).TextColor(t.TextMuted)
			ui.Icon(c, folder).FontSize(14).TextColor(t.TextMuted)
			ui.Box(c).Width(5)
			text(row.name, r.treeTextSize(12.5)).Bold().SingleLine().Grow(1)
		case rowFolder:
			chevron := iconChevronRight
			folder := iconFolder
			if row.open {
				chevron = iconChevronDown
				folder = iconFolderOpen
			}
			ui.Icon(c, chevron).FontSize(13).TextColor(t.TextMuted)
			ui.Icon(c, folder).FontSize(14).TextColor(t.TextMuted)
			ui.Box(c).Width(5)
			text(row.name, r.treeTextSize(12.5)).SingleLine().Grow(1)
			if f, ok := r.folderByID(strings.TrimPrefix(row.id, "f:")); ok {
				if cat, bound := r.mcpCatalogs[f.ID]; bound {
					text(fmt.Sprintf("MCP %d", len(cat.Items)), 9.5).TextColor(methodColor(c, "MCP"))
				} else if _, bound := app.FolderMCPInfo(f.MetaJSON); bound {
					text("MCP", 9.5).TextColor(methodColor(c, "MCP"))
				}
			}
		case rowRequest:
			if r.requestRunning(row.id) {
				ui.Spinner(c).FontSize(11).Label("请求中")
			} else {
				ui.Text(c, " ").FontSize(10)
			}
			text(methodLabel(row.method), r.treeMethodSize()).Bold().
				TextColor(methodColor(c, row.method)).Width(r.treeMethodWidth()).SingleLine()
			if strings.EqualFold(row.method, "WS") && r.wsConnected(row.id) {
				ui.Icon(c, iconPlug).FontSize(11).TextColor(t.Success).
					Label("WebSocket 已连接").Tooltip("WebSocket 已连接")
				ui.Box(c).Width(2)
			}
			ui.Box(c).Width(3)
			text(row.name, r.treeTextSize(12.5)).SingleLine().Grow(1)
		case rowMCPItem:
			if r.requestRunning(row.id) {
				ui.Spinner(c).FontSize(11).Label("请求中")
			} else {
				ui.Text(c, " ").FontSize(10)
			}
			text("MCP", r.treeMethodSize()).Bold().
				TextColor(methodColor(c, "MCP")).Width(r.treeMethodWidth()).SingleLine()
			ui.Box(c).Width(3)
			text(row.name, r.treeTextSize(12.5)).SingleLine().Grow(1)
			text(mcpItemKindLabel(row.mcpItem.Kind), 10).TextColor(t.TextMuted)
		}
	})
	if row.kind == rowFolder {
		if f, ok := r.folderByID(strings.TrimPrefix(row.id, "f:")); ok {
			if desc := app.FolderDescription(f.MetaJSON); desc != "" {
				btn.Tooltip(desc)
			}
		}
	}
	if btn.Clicked() {
		r.selected = row.id
		switch row.kind {
		case rowCollection:
			r.expanded[row.id] = !r.expanded[row.id]
		case rowFolder:
			r.expanded[row.id] = !r.expanded[row.id]
		case rowRequest:
			r.openRequest(row.id)
		case rowMCPItem:
			r.openMCPItem(row.folder, row.mcpItem)
		}
	}
	if row.kind == rowRequest && btn.DoubleClicked() {
		r.beginRename(app.NodeRequest, row.id, row.name)
	}
	btn.ContextMenu(func(m *ui.Menu) {
		r.treeContextMenu(c, m, row)
	})
	if row.kind != rowMCPItem {
		kind, id := r.nodeIdentity(row)
		attachTreeDrag(btn, kind, id)
		r.attachTreeDrop(c, btn, row)
	}
}

// methodLabel keeps the method column compact: at most four characters.
func methodLabel(method string) string {
	runes := []rune(method)
	if len(runes) > 4 {
		return string(runes[:4])
	}
	return method
}

func rowLabel(row treeRow) string {
	switch row.kind {
	case rowRequest, rowMCPItem:
		return row.method + " " + row.name
	default:
		return row.name
	}
}

// methodColor keeps protocol identities stable across themes: MCP is purple
// and WS cyan, everywhere a method is rendered (editor, tree, tabs, search,
// response Request view).
func methodColor(c *ui.Context, method string) ui.Color {
	t := c.Theme()
	switch strings.ToUpper(method) {
	case "GET":
		return t.Success
	case "WS":
		if t.Dark {
			return ui.Hex("#22d3ee")
		}
		return ui.Hex("#0891b2")
	case "MCP":
		if t.Dark {
			return ui.Hex("#a78bfa")
		}
		return ui.Hex("#7c3aed")
	case "POST":
		return t.Accent
	case "PUT", "PATCH":
		return t.Warning
	case "DELETE":
		return t.Danger
	default:
		return t.TextMuted
	}
}

func (r *Root) visibleRows() []treeRow {
	search := strings.ToLower(strings.TrimSpace(r.search))
	key := r.rowsSignature(search)
	if r.rowsReady && key == r.rowsKey {
		return r.rowsCache
	}
	col, ok := r.tree.Collection(r.activeCollection)
	if !ok {
		r.rowsCache, r.rowsKey, r.rowsReady = nil, key, true
		return nil
	}
	rows, matched := r.collectionRows(col, 0, search)
	if search != "" && !matched {
		rows = nil
	}
	r.rowsCache, r.rowsKey, r.rowsReady = rows, key, true
	return rows
}

// rowsSignature covers everything that changes the visible tree rows. The
// signature costs only an iteration over the (small) expanded id set, while
// avoiding a full N-request rebuild on every scroll frame.
func (r *Root) rowsSignature(search string) string {
	var b strings.Builder
	b.WriteString(r.activeCollection)
	b.WriteByte('|')
	b.WriteString(search)
	b.WriteByte('|')
	b.WriteString(fmt.Sprint(r.mcpRev))
	b.WriteByte('|')
	for _, c := range r.tree.Collections {
		if r.expanded["c:"+c.ID] {
			b.WriteString(c.ID)
			b.WriteByte(',')
		}
	}
	b.WriteByte('|')
	for _, f := range r.tree.Folders {
		if r.expanded["f:"+f.ID] {
			b.WriteString(f.ID)
			b.WriteByte(',')
		}
	}
	return b.String()
}

func (r *Root) invalidateTreeRows() {
	r.rowsReady = false
	r.rowsKey = ""
}

func (r *Root) updateTreeRequestMethod(id, method string) {
	for i := range r.tree.Requests {
		if r.tree.Requests[i].ID == id {
			if r.tree.Requests[i].Method != method {
				r.tree.Requests[i].Method = method
				r.invalidateTreeRows()
			}
			return
		}
	}
}

func (r *Root) collectionRows(col app.Collection, depth int, search string) ([]treeRow, bool) {
	key := "c:" + col.ID
	row := treeRow{kind: rowCollection, depth: depth, id: key, name: "根目录", open: r.expanded[key]}
	rows := []treeRow{row}
	// The collection name lives in the tab strip; the root row stands for the
	// collection in search results only through its children.
	matched := false
	if r.expanded[key] || search != "" {
		for _, child := range r.folderChildren(col.ID, "") {
			childRows, ok := r.folderRows(col.ID, child, depth+1, search)
			if ok {
				rows = append(rows, childRows...)
				matched = true
			}
		}
		for _, req := range r.requestsIn(col.ID, "") {
			if !matches(search, req.Name, req.URL+" "+req.Method) {
				continue
			}
			matched = true
			rows = append(rows, treeRow{kind: rowRequest, depth: depth + 1, id: req.ID, name: req.Name, method: req.Method, url: req.URL})
		}
	}
	return rows, matched
}

func (r *Root) folderRows(collectionID string, f app.Folder, depth int, search string) ([]treeRow, bool) {
	key := "f:" + f.ID
	row := treeRow{kind: rowFolder, depth: depth, id: key, name: f.Name, open: r.expanded[key]}
	rows := []treeRow{row}
	matched := matches(search, f.Name, "")
	if r.expanded[key] || search != "" {
		for _, child := range r.folderChildren(collectionID, f.ID) {
			childRows, ok := r.folderRows(collectionID, child, depth+1, search)
			if ok {
				rows = append(rows, childRows...)
				matched = true
			}
		}
		if cat, ok := r.mcpCatalogs[f.ID]; ok {
			for _, item := range cat.Items {
				if !matches(search, item.DisplayName(), item.Description+" "+item.Identity) {
					continue
				}
				matched = true
				rows = append(rows, treeRow{
					kind: rowMCPItem, depth: depth + 1, id: mcpVirtualRequestID(f.ID, item),
					name: item.DisplayName(), method: "MCP", folder: f.ID, mcpItem: item,
				})
			}
		}
		for _, req := range r.requestsIn(collectionID, f.ID) {
			if !matches(search, req.Name, req.URL+" "+req.Method) {
				continue
			}
			matched = true
			rows = append(rows, treeRow{kind: rowRequest, depth: depth + 1, id: req.ID, name: req.Name, method: req.Method, url: req.URL})
		}
	}
	return rows, matched
}

func (r *Root) folderChildren(collectionID, parentID string) []app.Folder {
	var out []app.Folder
	for _, f := range r.tree.Folders {
		if f.CollectionID == collectionID && f.ParentID == parentID {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out
}

func (r *Root) requestsIn(collectionID, folderID string) []app.Request {
	var out []app.Request
	for _, req := range r.tree.Requests {
		if req.CollectionID == collectionID && req.FolderID == folderID {
			out = append(out, req)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out
}

func matches(search, name, extra string) bool {
	if search == "" {
		return true
	}
	return strings.Contains(strings.ToLower(name), search) || strings.Contains(strings.ToLower(extra), search)
}

func (r *Root) reloadTree() {
	tree, err := r.store.LoadTree()
	if err != nil {
		r.err = err.Error()
		return
	}
	r.tree = tree
	r.invalidateTreeRows()
	r.ensureActiveCollection()
	r.pruneMCPState()
	r.pruneVirtualTabs()
	r.reconcileEditors()
}

// refreshRequestRow updates the tree index after an editor save without
// re-reading the whole tree. Structural changes still call reloadTree.
func (r *Root) refreshRequestRow(ed *Editor) {
	for i := range r.tree.Requests {
		req := &r.tree.Requests[i]
		if req.ID != ed.ID {
			continue
		}
		req.Name = ed.Name
		req.Method = ed.Method
		req.URL = ed.URL
		req.CollectionID = ed.CollectionID
		req.FolderID = ed.FolderID
		req.UpdatedAt = ed.UpdatedAt
		r.invalidateTreeRows()
		return
	}
}

// reconcileEditors refreshes clean tabs after an external change (sync,
// OpenAPI refresh, move). Dirty tabs and active streams keep their in-memory
// state; the next explicit save wins for local edits.
func (r *Root) reconcileEditors() {
	for _, ed := range r.tabs {
		if ed.Virtual || ed.Dirty || editorHasActiveStream(ed) {
			continue
		}
		req, ok := r.tree.Request(ed.ID)
		if !ok {
			continue
		}
		if req.UpdatedAt < ed.UpdatedAt &&
			req.CollectionID == ed.CollectionID && req.FolderID == ed.FolderID {
			continue
		}
		ed.reloadRequest(req)
	}
}

func editorHasActiveStream(ed *Editor) bool {
	if sess := ed.root.sessions[ed.ID]; sess != nil && sess.Running() {
		return true
	}
	if ed.wsSess != nil {
		state := ed.wsSess.Snapshot().State
		if state == app.WSStateConnecting || state == app.WSStateOpen || state == app.WSStateClosing {
			return true
		}
	}
	return false
}

func (r *Root) openRunStep(requestID, toolCallID string) {
	r.openRequest(requestID)
	if ed := r.editorByID(requestID); ed != nil {
		ed.focusRunStep(toolCallID)
	}
}

func (r *Root) openHistoryStep(requestID, harPath, toolCallID string) {
	r.openHistoryFor(requestID, harPath)
	if ed := r.editorByID(requestID); ed != nil && toolCallID != "" {
		ed.histStreamMode = 2
		ed.aguiFocus = toolCallID
		ed.histAguiFocusPending = true
	}
}

func (r *Root) openHistoryFor(requestID, harPath string) {
	r.openRequest(requestID)
	for _, ed := range r.tabs {
		if ed.ID == requestID {
			ed.openHistory(harPath)
			return
		}
	}
}

func (r *Root) openRequest(id string) {
	if folderID, item, ok := r.mcpItemForID(id); ok {
		r.openMCPItem(folderID, item)
		return
	}
	if cur := r.activeEditor(); cur != nil && cur.ID != id {
		r.saveEditor(cur)
	}
	for i, ed := range r.tabs {
		if ed.ID == id {
			// Selecting a request in the tree must not scroll the tree; only
			// tab switches and search results explicitly reveal the row.
			if meta, found := r.tree.Request(id); found {
				r.activateCollection(meta.CollectionID)
			}
			r.active = i
			r.selected = id
			r.touchMRU(id)
			r.rememberActiveRequest()
			return
		}
	}
	req, ok, err := r.store.GetRequest(id)
	if err != nil || !ok {
		r.err = fmt.Sprintf("读取请求失败: %v", err)
		return
	}
	if meta, found := r.tree.Request(id); found {
		r.activateCollection(meta.CollectionID)
	}
	ed := NewEditor(r, req)
	r.tabs = append(r.tabs, ed)
	r.active = len(r.tabs) - 1
	r.selected = id
	r.touchMRU(id)
	r.rememberActiveRequest()
}

// focusRequest switches the sidebar to the request's collection, selects it
// and scrolls the tree to its row. Tab switches call this so the tree follows
// the active editor.
// treeWheelScroll makes one mouse-wheel notch move four rows, closer to
// browser scrolling than a single row. Trackpad (Precise) input keeps its
// native pixel scrolling.
func (r *Root) treeWheelScroll(ev ui.InputEvent, count int) bool {
	if ev.Kind != ui.InputScroll || ev.Precise || ev.Momentum || ev.DY == 0 || count == 0 {
		return false
	}
	first, last := r.treeList.Visible()
	if last < first {
		return false
	}
	step := 4
	if ev.DY < 0 {
		step = -4
	}
	target := first + step
	if target < 0 {
		target = 0
	}
	if target >= count {
		target = count - 1
	}
	if target == first {
		return false
	}
	r.treeList.ScrollTo(target, ui.Start)
	return true
}

func (r *Root) focusRequest(id string) {
	for _, ed := range r.tabs {
		if ed.Virtual && ed.ID == id {
			r.revealMCPItem(ed.FolderID, ed.ID)
			return
		}
	}
	req, ok := r.tree.Request(id)
	if !ok {
		return
	}
	r.activateCollection(req.CollectionID)
	r.selected = id
	r.revealRequestInTree(id)
}

// revealRequestInTree expands the request's folder path and scrolls the
// sidebar list so the restored/selected request is visible.
func (r *Root) revealRequestInTree(id string) {
	req, ok := r.tree.Request(id)
	if !ok {
		return
	}
	r.expanded["c:"+req.CollectionID] = true
	for parent := req.FolderID; parent != ""; {
		r.expanded["f:"+parent] = true
		folder, found := r.folderByID(parent)
		if !found {
			break
		}
		parent = folder.ParentID
	}
	r.reveal = id
}

// restoreLastRequest reopens the request the previous session left active.
// A request that no longer exists leaves the app on the blank state.
func (r *Root) restoreLastRequest() {
	if r.sessionPath == "" {
		return
	}
	prefs := app.LoadSessionPrefs(r.sessionPath)
	if prefs.LastRequest == "" {
		return
	}
	if _, ok := r.tree.Request(prefs.LastRequest); !ok {
		_ = app.SaveSessionPrefs(r.sessionPath, app.SessionPrefs{})
		return
	}
	r.openRequest(prefs.LastRequest)
	r.revealRequestInTree(prefs.LastRequest)
}

func (r *Root) rememberActiveRequest() {
	if r.sessionPath == "" {
		return
	}
	id := ""
	if r.active >= 0 && r.active < len(r.tabs) && !r.tabs[r.active].Virtual {
		id = r.tabs[r.active].ID
	}
	_ = app.SaveSessionPrefs(r.sessionPath, app.SessionPrefs{LastRequest: id})
}

func (r *Root) requestRunning(id string) bool {
	s := r.sessions[id]
	return s != nil && s.Running()
}

func (r *Root) wsConnected(id string) bool {
	ed := r.editorByID(id)
	return ed != nil && ed.wsSess != nil && ed.wsSess.Snapshot().State == app.WSStateOpen
}

func (r *Root) activeRequestID() string {
	if r.active >= 0 && r.active < len(r.tabs) {
		if ed := r.tabs[r.active]; ed != nil {
			return ed.ID
		}
	}
	return ""
}

func (r *Root) notifyIntervalFor(id string) time.Duration {
	if id != "" && id == r.activeRequestID() {
		return app.NotifyIntervalActive
	}
	return app.NotifyIntervalBackground
}

// syncSessionNotify lowers the rebuild rate of streams the user is not
// looking at: every notify rebuilds the whole immediate-mode window, so
// parallel background streams would otherwise keep the window at 30 fps.
func (r *Root) syncSessionNotify() {
	active := r.activeRequestID()
	if active == r.notifyActive {
		return
	}
	r.notifyActive = active
	for id, sess := range r.sessions {
		sess.SetNotifyInterval(r.notifyIntervalFor(id))
	}
	for _, ed := range r.tabs {
		if ed != nil && ed.wsSess != nil {
			ed.wsSess.SetNotifyInterval(r.notifyIntervalFor(ed.ID))
		}
	}
}

func (r *Root) session(id string) *app.Session {
	if s := r.sessions[id]; s != nil {
		return s
	}
	s := app.NewSession(id, r.paths, r.store, r.client)
	if r.agentRuns == nil {
		r.agentRuns = app.NewAgentRuns(r.store)
	}
	s.SetAgentRuns(r.agentRuns)
	if r.win != nil {
		win := r.win
		s.SetNotify(func() { win.Update(func() {}) })
	}
	s.SetNotifyInterval(r.notifyIntervalFor(id))
	r.sessions[id] = s
	return s
}

func (r *Root) main(c *ui.Context) {
	t := c.Theme()
	emptyNotice := func() {
		ui.Text(c, "从左侧选择一个请求开始调试").FontSize(14).TextColor(t.TextMuted).Margin(ui.Auto)
	}
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		if len(r.tabs) == 0 {
			emptyNotice()
			return
		}
		r.tabBar(c)
		// Closing the last tab from its tab context menu runs while the strip
		// is being built, so re-check before indexing.
		if len(r.tabs) == 0 {
			emptyNotice()
			return
		}
		if r.active < 0 || r.active >= len(r.tabs) {
			r.active = 0
		}
		ed := r.tabs[r.active]
		ui.SplitPercent(c, &r.requestPercent, func() {
			ed.requestPane(c)
		}, func() {
			ui.Column(c).Fill().Children(func() {
				ed.responsePane(c)
				if r.respFindOpen && r.respFindEditor == ed.ID {
					if r.respFindHistory != (ed.hist != nil) {
						r.closeResponseFind()
					} else {
						r.responseFindBar(c)
					}
				}
			})
		}).Grow(1)
	})
}

// tabBar draws the request tabs and scrolls them sideways when they do not
// fit: a horizontal scroll container with a thin bar that lingers for a
// moment, the vertical wheel moving the row sideways, and the active tab
// scrolled into view when it changes.
func (r *Root) tabBar(c *ui.Context) {
	t := c.Theme()
	now := c.Now()
	// Dragging the thumb bypasses HandleInput, so a changing offset is what
	// keeps the bar alive while the pointer holds it.
	if r.tabScroll.X != r.tabScrollSeen {
		r.tabScrollSeen = r.tabScroll.X
		r.tabScrollUntil = now.Add(tabScrollbarLinger)
	}
	shown := now.Before(r.tabScrollUntil)
	if shown {
		// Schedule a frame to hide the bar once the linger runs out.
		c.After(r.tabScrollUntil.Sub(now))
	}
	// Hide only by color: turning ScrollbarAxes off mid-drag would cancel
	// the drag. The color must be non-zero, as a zero Color follows the
	// theme.
	barStyle := ui.ScrollbarStyle{ThumbWidth: 2, TrackWidth: tabScrollTrack}
	if !shown {
		invisible := ui.RGBA(255, 255, 255, 0)
		barStyle.Thumb, barStyle.Hover, barStyle.Active, barStyle.Track = invisible, invisible, invisible, invisible
	}
	// Bring the active tab into view only when the active tab changed, so
	// scrolling away from it by hand sticks.
	activeID := ""
	if r.active >= 0 && r.active < len(r.tabs) {
		activeID = r.tabs[r.active].ID
	}
	reveal := activeID != "" && activeID != r.tabShownID
	r.tabShownID = activeID

	// Closing mutates r.tabs, which the strip is iterating, so a click or a
	// menu choice records the action and the strip applies it once built.
	closingTab := -1
	closeOthersOf := ""
	strip := ui.Row(c).Height(tabStripHeight).Padding(0, 6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	strip.Children(func() {
		sc := ui.ScrollHorizontal(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).
			AlignItems(ui.Center).
			TrackScroll(&r.tabScroll).
			KeepScrollbars(shown).
			ScrollbarAxes(true, false).
			ScrollbarStyle(barStyle).
			// The vertical padding leaves the 3-high bar its own room under
			// the 24-high tabs inside the 30-high strip.
			Padding(tabScrollTrack, 0)
		// The row scrolls only sideways: turn the vertical wheel into
		// horizontal scrolling so Shift is not needed. Horizontal wheel and
		// trackpad input go to the container itself. At either end the
		// event is left for the outer view.
		sc.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll {
				return false
			}
			r.tabScrollUntil = now.Add(tabScrollbarLinger)
			if ev.DX != 0 || ev.DY == 0 {
				return false
			}
			x := r.tabScroll.X + ev.DY
			if x < 0 {
				x = 0
			}
			if x > r.tabScroll.MaxX {
				x = r.tabScroll.MaxX
			}
			if x == r.tabScroll.X {
				return false
			}
			r.tabScroll.X = x
			return true
		})
		sc.Children(func() {
			for i, ed := range r.tabs {
				i, ed := i, ed
				label := ed.Method + " " + ed.Name
				if ed.Dirty && !ed.Virtual {
					label = "● " + label
				}
				btn := ui.ButtonBase(c).Label(label).Height(tabHeight).Padding(0, 4, 0, 4).Radius(5)
				// Hovering a tab names the collection the request lives in;
				// the close button keeps its own tooltip.
				if meta, ok := r.tree.Request(ed.ID); ok {
					if col, ok := r.tree.Collection(meta.CollectionID); ok {
						btn.Tooltip(col.Name)
					}
				}
				if i == r.active {
					btn.Background(t.Accent.Alpha(0.14))
				} else if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
				if reveal && i == r.active {
					btn.ScrollIntoView()
				}
				btn.Children(func() {
					ui.Text(c, ed.Method).FontSize(10).Bold().TextColor(methodColor(c, ed.Method))
					ui.Box(c).Width(1)
					ui.Text(c, ed.Name).FontSize(12).SingleLine().MaxWidth(180)
					ui.Box(c).Width(1)
					closeBtn := ui.ButtonBase(c).Label("关闭标签 " + ed.Name).Tooltip("关闭标签").
						Width(14).Height(14).Radius(3)
					if closeBtn.Hovered() {
						closeBtn.Background(t.SurfaceHover)
					}
					closeBtn.Children(func() {
						ui.Icon(c, iconX).FontSize(12).TextColor(t.TextMuted)
					})
					if closeBtn.Clicked() {
						closingTab = i
					}
				})
				if btn.Clicked() {
					if i != r.active {
						r.saveEditor(r.tabs[r.active])
					}
					r.active = i
					r.focusRequest(ed.ID)
					if !ed.Virtual {
						r.touchMRU(ed.ID)
					}
					r.rememberActiveRequest()
				}
				btn.ContextMenu(func(m *ui.Menu) {
					if m.Item("关闭").Chosen() {
						closingTab = i
					}
					if m.Item("关闭其他").Chosen() {
						closeOthersOf = ed.ID
					}
					if !ed.Virtual && m.Item("保存").Chosen() {
						r.saveEditor(ed)
					}
				})
			}
		})
	})
	strip.ContextMenu(func(m *ui.Menu) {
		if m.Item("关闭其他").Chosen() {
			closeOthersOf = ""
			if r.active >= 0 && r.active < len(r.tabs) {
				closeOthersOf = r.tabs[r.active].ID
			}
		}
	})
	if closingTab >= 0 && !r.closeTabAt(closingTab) {
		c.Toast("请求运行中，无法关闭")
	}
	if closeOthersOf != "" {
		_, blocked := r.closeOtherTabs(closeOthersOf)
		if blocked > 0 {
			c.Toast(fmt.Sprintf("有 %d 个请求正在运行，已保留", blocked))
		}
	}
}

func (r *Root) saveEditor(ed *Editor) {
	if ed == nil || ed.Virtual || !ed.Dirty {
		return
	}
	if err := ed.Save(); err != nil {
		r.err = err.Error()
		if r.win != nil {
			r.win.Update(func() {})
		}
		return
	}
	ed.Dirty = false
	r.refreshRequestRow(ed)
}

func envNames(st app.EnvState) []string {
	out := make([]string, 0, len(st.Environments))
	for _, e := range st.Environments {
		out = append(out, e.Name)
	}
	return out
}
