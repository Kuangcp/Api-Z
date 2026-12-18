package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestRestoreLastRequest(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	a, _ := store.CreateRequest(cid, "", "First")
	b, _ := store.CreateRequest(cid, "", "Second")
	_ = store.SaveRequest(app.Request{ID: a, Name: "First", Method: "GET", URL: "https://example.com/a"})
	_ = store.SaveRequest(app.Request{ID: b, Name: "Second", Method: "GET", URL: "https://example.com/b"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if len(root.tabs) != 0 {
		t.Fatalf("fresh root opened tabs: %#v", root.tabs)
	}
	root.openRequest(a)
	root.openRequest(b)
	root.active = 1
	root.rememberActiveRequest()
	if got := app.LoadSessionPrefs(app.SessionPath(paths.ConfigDir)).LastRequest; got != b {
		t.Fatalf("saved last request = %q", got)
	}

	tree, _ = store.LoadTree()
	again := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if len(again.tabs) != 1 || again.tabs[0].ID != b || again.selected != b {
		t.Fatalf("restored tabs = %#v selected=%q", again.tabs, again.selected)
	}
	if again.activeCollection != cid {
		t.Fatalf("active collection = %q", again.activeCollection)
	}

	// Closing the last tab clears the memory, so the next start is blank.
	again.closeTabAt(0)
	tree, _ = store.LoadTree()
	blank := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if len(blank.tabs) != 0 {
		t.Fatalf("tabs after close = %#v", blank.tabs)
	}

	// A remembered request that was deleted also falls back to the blank state.
	root2 := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root2.openRequest(a)
	if err := store.DeleteRequest(a); err != nil {
		t.Fatal(err)
	}
	tree, _ = store.LoadTree()
	missing := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if len(missing.tabs) != 0 {
		t.Fatalf("missing request restored: %#v", missing.tabs)
	}
}

func TestThemeSchemeAndRadius(t *testing.T) {
	light := resolveTheme(uiLight(), app.ThemePrefs{Scheme: "ocean"})
	if light.Background != hexColor("#edf4fb") || light.Surface != hexColor("#ffffff") {
		t.Fatalf("ocean light = %#v", light)
	}
	dark := resolveTheme(uiLight(), app.ThemePrefs{Mode: 2, Scheme: "ocean"})
	if dark.Background != hexColor("#0f1822") {
		t.Fatalf("ocean dark = %#v", dark)
	}
	if got := WindowBackgroundColor(app.ThemePrefs{Scheme: "ocean"}); got != "light-dark(#edf4fb, #0f1822)" {
		t.Fatalf("window bg = %q", got)
	}
	if got := WindowCornerRadius(app.ThemePrefs{Radius: 8}); got != 8 {
		t.Fatalf("corner radius = %d", got)
	}
	if got := themeRadius(app.ThemePrefs{}); got != 6 {
		t.Fatalf("default radius = %v", got)
	}
	// A scheme suggests an accent until the user picks one.
	if got := light.Accent; got != hexColor("#0369a1") {
		t.Fatalf("ocean light accent = %#v", got)
	}
	if got := dark.Accent; got != hexColor("#38bdf8") {
		t.Fatalf("ocean dark accent = %#v", got)
	}
	explicit := resolveTheme(uiLight(), app.ThemePrefs{Scheme: "ocean", Accent: "#22c55e"})
	if explicit.Accent != hexColor("#22c55e") {
		t.Fatalf("explicit accent = %#v", explicit.Accent)
	}
	for _, opt := range schemeOptions {
		if opt.key == "custom" {
			continue
		}
		pal := schemePaletteFor(app.ThemePrefs{Scheme: opt.key}, false)
		if pal.Background == "" || pal.Text == "" {
			t.Fatalf("scheme %q has no palette", opt.key)
		}
	}
	custom := app.ThemePrefs{Scheme: "custom",
		CustomLight: app.ThemePalette{Background: "#123456", Text: "#abcdef"},
		CustomDark:  app.ThemePalette{Background: "#0a0b0c", TextMuted: "#8899aa"}}
	cl := resolveTheme(uiLight(), custom)
	if cl.Background != hexColor("#123456") || cl.Text != hexColor("#abcdef") {
		t.Fatalf("custom light = %#v", cl)
	}
	cd := resolveTheme(uiLight(), app.ThemePrefs{Mode: 2, Scheme: "custom", CustomDark: custom.CustomDark})
	if cd.Background != hexColor("#0a0b0c") || cd.TextMuted != hexColor("#8899aa") {
		t.Fatalf("custom dark = %#v", cd)
	}
	if got := WindowBackgroundColor(custom); !strings.Contains(got, "#123456") || !strings.Contains(got, "#0a0b0c") {
		t.Fatalf("custom window bg = %q", got)
	}
}

func TestWindowContentRadius(t *testing.T) {
	def := WindowContentRadius(app.ThemePrefs{}, false, false)
	if WindowRoundsInView() {
		if def != 6 {
			t.Fatalf("default content radius = %v, want 6", def)
		}
		if got := WindowContentRadius(app.ThemePrefs{Radius: 8}, false, false); got != 8 {
			t.Fatalf("radius 8 content radius = %v", got)
		}
	} else if def != 0 {
		t.Fatalf("content radius = %v, want the platform's own rounding", def)
	}
	if got := WindowContentRadius(app.ThemePrefs{}, true, false); got != 0 {
		t.Fatalf("maximized content radius = %v", got)
	}
	if got := WindowContentRadius(app.ThemePrefs{}, false, true); got != 0 {
		t.Fatalf("full screen content radius = %v", got)
	}
}

// The view itself rounds a Linux window's corners: the pixels outside the
// clip stay transparent for the desktop to show.
func TestWindowCornersRoundedInView(t *testing.T) {
	store, paths := collectionTestStore(t)
	root := NewRoot(paths, store, app.Tree{}, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	img := tt.Image()
	if !WindowRoundsInView() {
		if a := img.RGBAAt(0, 0).A; a != 255 {
			t.Fatalf("corner alpha = %d, want the platform-rounded window opaque", a)
		}
		return
	}
	if a := img.RGBAAt(0, 0).A; a != 0 {
		t.Fatalf("corner alpha = %d, want it clipped", a)
	}
	if a := img.RGBAAt(600, 400).A; a != 255 {
		t.Fatalf("center alpha = %d, want the content opaque", a)
	}
}

func TestRestoreExpandsTreePathAndScrolls(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	parent, _ := store.CreateFolder(cid, "", "Parent")
	child, _ := store.CreateFolder(cid, parent, "Child")
	for i := 0; i < 40; i++ {
		id, _ := store.CreateRequest(cid, child, fmt.Sprintf("R%02d", i))
		_ = store.SaveRequest(app.Request{ID: id, Name: fmt.Sprintf("R%02d", i), Method: "GET", URL: "https://example.com"})
		if i == 39 {
			_ = app.SaveSessionPrefs(app.SessionPath(paths.ConfigDir), app.SessionPrefs{LastRequest: id})
		}
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if !root.expanded["c:"+cid] || !root.expanded["f:"+parent] || !root.expanded["f:"+child] {
		t.Fatalf("expanded = %#v", root.expanded)
	}
	rows := root.visibleRows()
	idx := -1
	for i, row := range rows {
		if row.id == root.selected {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("selected %q not visible in rows", root.selected)
	}
	tt := ui.NewTester(root.View, 1200, 500)
	tt.Frame()
	tt.Frame()
	first, last := root.treeList.Visible()
	if idx < first || idx > last {
		t.Fatalf("selected row %d not scrolled into view (%d..%d)", idx, first, last)
	}
}

func TestCloseLastTabFromContextMenuRendersEmptyState(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	a, _ := store.CreateRequest(cid, "", "First")
	_ = store.SaveRequest(app.Request{ID: a, Name: "First", Method: "GET", URL: "https://example.com/a"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(a)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	// The tab context menu runs its build while the tab strip is being built,
	// so closing the last tab mutates r.tabs mid-frame.
	counter, ok := tt.Find("1 个标签")
	if !ok {
		t.Fatalf("tab counter not found: %v", tt.Texts())
	}
	tt.RightClickAt(root.sidebarWidth+40, counter.Y+counter.H/2)
	tt.Frame()
	if menu := tt.Menu(); len(menu) == 0 {
		t.Fatalf("tab context menu not shown")
	}
	if err := tt.ChooseMenuItem("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(root.tabs) != 0 {
		t.Fatalf("tabs after close = %d", len(root.tabs))
	}
	if !tt.HasText("从左侧选择一个请求开始调试") {
		t.Fatalf("empty state not rendered: %v", tt.Texts())
	}
	tt.Frame()
}
