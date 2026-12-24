package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
	"api-z/mcpserver"
)

func TestSettingsThemeAndKeymap(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !root.settingsOpen || !tt.HasText("主题") || !tt.HasText("快捷键") || !tt.HasText("启用 GPU 渲染") {
		t.Fatalf("settings not shown: %v", tt.Texts())
	}
	if !tt.HasText(app.VersionLabel()) {
		t.Fatalf("settings version missing: %v", tt.Texts())
	}
	if rect, ok := tt.Find("关闭设置"); !ok {
		t.Fatal("settings close button missing")
	} else if rect.X < 600 || rect.Y > 200 || rect.X+rect.W < 1035 {
		t.Fatalf("close button at %+v, want the modal's top right", rect)
	}
	if err := tt.Click("启用 GPU 渲染"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !root.themePrefs.SoftwareRender {
		t.Fatalf("GPU switch did not turn off rendering: %+v", root.themePrefs)
	}
	if got := app.LoadThemePrefs(root.themePath); !got.SoftwareRender {
		t.Fatalf("persisted software render: %+v", got)
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.themePrefs.Mode != 2 {
		t.Fatalf("mode = %d", root.themePrefs.Mode)
	}
	if got := app.LoadThemePrefs(root.themePath); got.Mode != 2 {
		t.Fatalf("persisted theme = %#v", got)
	}

	if err := tt.Click("快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	root.recording = "search"
	tt.KeyRepeat(ui.Ctrl|ui.Shift, ui.KeyK)
	tt.Frame()
	if got := root.keymap["search"]; got != "Ctrl+Shift+K" {
		t.Fatalf("search chord = %q", got)
	}
	if root.recording != "" {
		t.Fatal("recording did not finish")
	}
	if got := app.LoadKeymap(root.keymapPath); got["search"] != "Ctrl+Shift+K" {
		t.Fatalf("persisted keymap = %#v", got)
	}

	if err := tt.Click("关闭设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.settingsOpen {
		t.Fatal("settings still open")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyK)
	tt.Frame()
	if !root.searchOpen {
		t.Fatalf("custom shortcut did not open search: %v", tt.Texts())
	}
}

func TestFontSettings(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	// The test switches to 125% zoom; keep the footer visible at that scale.
	tt := ui.NewTester(root.View, 1500, 1100)
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("字体"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("界面字体") || !tt.HasText("界面缩放") ||
		!tt.HasText("左侧请求树") || !tt.HasText("请求 / 响应 Body") ||
		!tt.HasText("URL 输入框") || !tt.HasText("WebSocket 消息") {
		t.Fatalf("font settings not shown: %v", tt.Texts())
	}

	root.fontInput = "Noto Sans CJK SC"
	root.themePrefs.Font = root.fontInput
	root.saveThemePrefs()
	tt.Frame()
	if got := app.LoadThemePrefs(root.themePath); got.Font != "Noto Sans CJK SC" {
		t.Fatalf("persisted font = %q", got.Font)
	}

	if err := tt.Click("125%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.themePrefs.Scale != 125 {
		t.Fatalf("scale = %d", root.themePrefs.Scale)
	}
	if got := app.LoadThemePrefs(root.themePath); got.Scale != 125 {
		t.Fatalf("persisted scale = %d", got.Scale)
	}
	root.urlFontInput = "JetBrains Mono"
	root.themePrefs.URLFont = root.urlFontInput
	root.themePrefs.URLFontSize = 15
	root.saveThemePrefs()
	if got := app.LoadThemePrefs(root.themePath); got.URLFont != "JetBrains Mono" || got.URLFontSize != 15 {
		t.Fatalf("persisted url font = %#v", got)
	}
	root.wsFontInput = "Fira Code"
	root.themePrefs.WSFont = root.wsFontInput
	root.themePrefs.WSFontSize = 16
	root.saveThemePrefs()
	if got := app.LoadThemePrefs(root.themePath); got.WSFont != "Fira Code" || got.WSFontSize != 16 {
		t.Fatalf("persisted ws font = %#v", got)
	}
}

func TestResolveThemeFont(t *testing.T) {
	base := ui.DarkTheme()
	th := resolveTheme(base, app.ThemePrefs{Font: "Noto Sans", Scale: 100})
	if th.Font != "Noto Sans" {
		t.Fatalf("font = %q", th.Font)
	}
	th = resolveTheme(base, app.ThemePrefs{Mode: 2, Accent: "#22c55e", Font: "Serif", Scale: 100})
	if th.Font != "Serif" || th.Accent != ui.Hex("#22c55e") {
		t.Fatalf("theme = %#v", th)
	}
	for scale, want := range map[int]int{0: 1, 80: 0, 90: 0, 104: 1, 106: 2, 125: 3, 200: 3} {
		if got := themeScaleIndex(scale); got != want {
			t.Fatalf("scaleIndex(%d) = %d, want %d", scale, got, want)
		}
	}
}

func TestThemeResetsToSystem(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	_ = paths.Ensure()
	store, _ := app.OpenStore(paths.DBPath)
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	root.themePrefs = app.NormalizeThemePrefs(app.ThemePrefs{Mode: 2, Accent: "#22c55e", Font: "Serif", Scale: 125})
	root.accentHex = root.themePrefs.Accent
	root.saveThemePrefs()
	root.resetTheme()
	if root.themePrefs.Mode != 0 || root.themePrefs.Accent != "" {
		t.Fatalf("reset = %#v", root.themePrefs)
	}
	if root.themePrefs.Font != "Serif" || root.themePrefs.Scale != 125 {
		t.Fatalf("reset touched font = %#v", root.themePrefs)
	}
	if got := app.LoadThemePrefs(root.themePath); got.Mode != 0 || got.Accent != "" {
		t.Fatalf("persisted reset = %#v", got)
	}
}

func TestThemeSchemeAndRadiusSettings(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 900)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, label := range []string{"海洋", "石板", "午夜", "薰衣草", "樱花", "薄荷", "高对比", "自定义"} {
		if !tt.HasText(label) {
			t.Fatalf("scheme gallery misses %q: %v", label, tt.Texts())
		}
	}
	if err := tt.Click("海洋"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.themePrefs.Scheme != "ocean" {
		t.Fatalf("scheme = %q", root.themePrefs.Scheme)
	}
	if err := tt.Click("8"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.themePrefs.Radius != 8 {
		t.Fatalf("radius = %d", root.themePrefs.Radius)
	}
	got := app.LoadThemePrefs(root.themePath)
	if got.Scheme != "ocean" || got.Radius != 8 {
		t.Fatalf("persisted = %#v", got)
	}
	if bg := WindowBackgroundColor(root.themePrefs); !strings.Contains(bg, "#edf4fb") {
		t.Fatalf("window bg = %q", bg)
	}

	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.themePrefs.Scheme != "custom" || !tt.HasText("自定义配色") || !tt.HasText("清空自定义") {
		t.Fatalf("custom scheme = %q, texts %v", root.themePrefs.Scheme, tt.Texts())
	}
	root.paletteLight.Background = "#101820"
	root.paletteDark.Surface = "#1b2430"
	root.applyPaletteDrafts()
	if root.paletteErr != "" || root.themePrefs.CustomLight.Background != "#101820" {
		t.Fatalf("palette = %#v, err %q", root.themePrefs.CustomLight, root.paletteErr)
	}
	persisted := app.LoadThemePrefs(root.themePath)
	if persisted.Scheme != "custom" || persisted.CustomLight.Background != "#101820" ||
		persisted.CustomDark.Surface != "#1b2430" {
		t.Fatalf("persisted palette = %#v", persisted)
	}
	root.paletteLight.Border = "nope"
	root.applyPaletteDrafts()
	if root.paletteErr == "" || root.themePrefs.CustomLight.Border != "" {
		t.Fatalf("invalid color accepted: %q %#v", root.paletteErr, root.themePrefs.CustomLight)
	}
}

func TestFontSettingsPreviewAndManualEntry(t *testing.T) {
	store, paths := collectionTestStore(t)
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	root.settingsOpen = true
	root.settingsTab = 1
	tt := ui.NewTester(root.View, 1200, 900)
	tt.Frame()
	preview, ok := tt.Find("预览")
	if !ok {
		t.Fatal("font preview missing")
	}
	input, ok := tt.Find("界面字体")
	if !ok {
		t.Fatal("interface font input missing")
	}
	if preview.Y > input.Y {
		t.Fatalf("preview at y=%v, below the font input at %v", preview.Y, input.Y)
	}
	if err := tt.Click("界面字体"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(input.X+input.W+60, input.Y+input.H/2)
	tt.Frame()
	tt.Type("Custom Sans")
	tt.Frame()
	if root.themePrefs.Font != "Custom Sans" {
		t.Fatalf("typed font = %q", root.themePrefs.Font)
	}
	if got := app.LoadThemePrefs(root.themePath); got.Font != "Custom Sans" {
		t.Fatalf("persisted font = %q", got.Font)
	}
}

func TestTreeAndBodyFontPreferences(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com", BodyText: `{"a":1}`})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.themePrefs.TreeFont = "Inter"
	root.themePrefs.TreeFontSize = 16
	root.themePrefs.BodyFont = "JetBrains Mono"
	root.themePrefs.BodyFontSize = 15
	root.themePrefs.URLFont = "IBM Plex Mono"
	root.themePrefs.URLFontSize = 15
	root.saveThemePrefs()
	got := app.LoadThemePrefs(root.themePath)
	if got.TreeFont != "Inter" || got.TreeFontSize != 16 ||
		got.BodyFont != "JetBrains Mono" || got.BodyFontSize != 15 ||
		got.URLFont != "IBM Plex Mono" || got.URLFontSize != 15 {
		t.Fatalf("persisted = %#v", got)
	}
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if root.treeTextSize(12.5) != 16 {
		t.Fatalf("tree size = %v", root.treeTextSize(12.5))
	}
	if root.urlFontFamily("sans") != "IBM Plex Mono" || root.urlTextSize(14) != 15 {
		t.Fatalf("url font = %q %v", root.urlFontFamily("sans"), root.urlTextSize(14))
	}
	ed := root.tabs[0]
	if ed.bodyEd == nil || ed.bodyEd.Font.Family != "JetBrains Mono" || ed.bodyEd.Font.Size != 15 {
		t.Fatalf("body font = %#v", ed.bodyEd)
	}
}

func TestThemeAppliesEveryFrame(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	dark := true
	view := func(c *ui.Context) {
		root.View(c)
		dark = c.Theme().Dark
	}
	tt := ui.NewTester(view, 1000, 700)
	tt.Frame()
	root.settingsOpen = true
	root.settingsTab = 0
	tt.Frame()
	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if dark {
		t.Fatal("light theme did not persist across frames")
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !dark {
		t.Fatal("dark theme did not persist across frames")
	}
}

func TestSyncSettingsUI(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 900)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("同步"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Git 同步") || !tt.HasText("仓库地址") || !tt.HasText("同步密钥") {
		t.Fatalf("sync settings = %v", tt.Texts())
	}
	root.syncPrefs.RepoURL = "git@example.com:me/sync.git"
	root.syncPrefs.Branch = "dev"
	root.syncPrefs.SSHKeyPath = "~/.ssh/id_test"
	root.saveSyncPrefs()
	got, warn := app.LoadSyncPrefs(root.syncPath)
	if warn != "" || got.RepoURL != root.syncPrefs.RepoURL || got.Branch != "dev" {
		t.Fatalf("saved sync prefs = %#v warn=%q", got, warn)
	}
}

func TestSyncBranchCanBeClearedInInput(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.syncPrefs.Branch = ""
	root.saveSyncPrefs()
	if root.syncPrefs.Branch != "" {
		t.Fatalf("input branch was forced to %q", root.syncPrefs.Branch)
	}
	got, _ := app.LoadSyncPrefs(root.syncPath)
	if got.Branch != "main" {
		t.Fatalf("persisted branch = %q", got.Branch)
	}
}

func TestSnippetsSettingsSection(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 900)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("片段"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("保存片段") || !tt.HasText("Payload") || !tt.HasText("新建") {
		t.Fatalf("snippets settings not shown: %v", tt.Texts())
	}
	root.snippetDraft.Name = "Ping"
	root.snippetDraft.Payload = `{"ping":1}`
	root.snippetDraftTags = "ws"
	if err := tt.Click("保存片段"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.snippets) != 1 || root.snippets[0].Name != "Ping" {
		t.Fatalf("snippets = %#v", root.snippets)
	}
	if got, err := app.LoadSnippets(root.snippetDir); err != nil || len(got) != 1 {
		t.Fatalf("persisted = %#v, %v", got, err)
	}
}

func TestRequestTimeoutSettings(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 900)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("首字节读超时") || !tt.HasText("完整请求超时") {
		t.Fatalf("request settings = %v", tt.Texts())
	}
	root.readTimeoutInput = "300"
	root.totalTimeoutInput = "900"
	if err := tt.Click("保存请求设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.requestPrefs.ReadTimeoutMS != 300000 || root.requestPrefs.TotalTimeoutMS != 900000 {
		t.Fatalf("prefs = %#v", root.requestPrefs)
	}
	got := app.LoadRequestPrefs(root.requestPrefsPath)
	if got.ReadTimeoutMS != 300000 || got.TotalTimeoutMS != 900000 {
		t.Fatalf("persisted = %#v", got)
	}
	root.openRequest(rid)
	ed := root.tabs[0]
	spec := ed.buildSpec()
	if spec.ReadTimeout.Seconds() != 300 || spec.RequestTimeout.Seconds() != 900 {
		t.Fatalf("spec timeouts = %v / %v", spec.ReadTimeout, spec.RequestTimeout)
	}
}

func TestCookieManagerUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.client.ReplaceCookies([]httpclient.CookieRecord{{URL: "https://example.com/", Name: "sid", Value: "abc", Path: "/"}})
	root.settingsOpen = true
	root.settingsTab = 2
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("Cookie 管理") || !tt.HasText("Cookie 名称") || !tt.HasText("保存 Cookie") {
		t.Fatalf("cookie manager not shown: %v", tt.Texts())
	}
	if len(root.cookieDraft) != 1 || root.cookieDraft[0].Name != "sid" {
		t.Fatalf("cookie draft = %#v", root.cookieDraft)
	}
	root.cookieDraft[0].Value = "new-value"
	root.cookieDirty = true
	tt.Frame()
	if err := tt.Click("保存 Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := root.client.SnapshotCookies(); len(got) != 1 || got[0].Value != "new-value" {
		t.Fatalf("edited cookie = %#v", got)
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("保存 Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := root.client.SnapshotCookies(); len(got) != 0 {
		t.Fatalf("cookies after delete = %#v", got)
	}
	if got := app.LoadCookies(root.cookiePath); len(got) != 0 {
		t.Fatalf("persisted cookies = %#v", got)
	}
}

func TestProxySettingsUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.settingsOpen = true
	root.settingsTab = 2
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("网络代理") || !tt.HasText("保存代理") {
		t.Fatalf("proxy settings not shown: %v", tt.Texts())
	}
	root.proxyMode = 2
	root.proxyURL = "127.0.0.1:7890"
	root.proxyNoProxy = "localhost"
	root.saveProxySettings()
	if root.settingsErr != "" {
		t.Fatal(root.settingsErr)
	}
	got := app.LoadProxyPrefs(root.proxyPath)
	if got.Mode != "manual" || got.URL != "127.0.0.1:7890" || got.NoProxy != "localhost" {
		t.Fatalf("saved proxy = %#v", got)
	}
}

func TestMCPServerSettingsUI(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.settingsOpen = true
	root.settingsTab = settingsSectionIndex("MCP Server")
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("MCP Server（对外）") || !tt.HasText("保存并应用") {
		t.Fatalf("mcp settings not shown: %v", tt.Texts())
	}
	root.mcpCfg.Enabled = true
	root.mcpCfg.Listen = "127.0.0.1:0"
	root.mcpCfg.Token = "test-token"
	root.mcpCfg.Permissions.Execute = true
	root.saveMCPServerSettings()
	if root.mcpServerErr != "" || root.mcpServer == nil || !root.mcpServer.Running() {
		t.Fatalf("server = %#v, err = %q", root.mcpServer, root.mcpServerErr)
	}
	got, err := mcpserver.LoadConfig(root.mcpServerPath)
	if err != nil || got.Token != "test-token" {
		t.Fatalf("persisted = %#v, %v", got, err)
	}
	if err := root.stopMCPServer(); err != nil {
		t.Fatal(err)
	}
}
