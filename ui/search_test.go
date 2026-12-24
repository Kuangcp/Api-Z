package ui

import (
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestRecentSwitchAndGlobalSearch(t *testing.T) {
	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	fid, _ := store.CreateFolder(cid, "", "Folder")
	a, _ := store.CreateRequest(cid, fid, "Alpha")
	b, _ := store.CreateRequest(cid, "", "Beta")
	_ = store.SaveRequest(app.Request{ID: a, Name: "Alpha", Method: "GET", URL: "https://example.com/a"})
	_ = store.SaveRequest(app.Request{ID: b, Name: "Beta", Method: "GET", URL: "https://example.com/b"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.expanded["f:"+fid] = true
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	if err := tt.Click("GET Alpha"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("GET Beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.tabs[root.active].ID != b {
		t.Fatalf("active = %s, want Beta", root.tabs[root.active].ID)
	}

	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if !root.recentOpen || !tt.HasText("最近请求") {
		t.Fatalf("recent overlay not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.tabs[root.active].ID != a {
		t.Fatalf("Ctrl+Tab active = %s, want Alpha", root.tabs[root.active].ID)
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.tabs[root.active].ID != b {
		t.Fatalf("Ctrl+Tab again active = %s, want Beta", root.tabs[root.active].ID)
	}

	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	if !root.searchOpen {
		t.Fatalf("global search not open: %v", tt.Texts())
	}
	root.globalQuery = "Alpha"
	tt.Frame()
	if !tt.HasText("1 个结果") {
		t.Fatalf("search results = %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.searchOpen {
		t.Fatal("search did not close on Enter")
	}
	if root.tabs[root.active].ID != a {
		t.Fatalf("search open active = %s, want Alpha", root.tabs[root.active].ID)
	}
	if root.selected != a || !root.expanded["f:"+fid] {
		t.Fatalf("tree not revealed: selected=%q expanded=%v", root.selected, root.expanded)
	}
}

func TestGlobalSearchDefaultsToRecent(t *testing.T) {
	store, paths := collectionTestStore(t)
	a, _ := store.CreateCollection("Alpha")
	ra, _ := store.CreateRequest(a, "", "AlphaReq")
	_ = store.SaveRequest(app.Request{ID: ra, Name: "AlphaReq", Method: "GET", URL: "https://example.com/a"})
	b, _ := store.CreateCollection("Beta")
	rb, _ := store.CreateRequest(b, "", "BetaReq")
	_ = store.SaveRequest(app.Request{ID: rb, Name: "BetaReq", Method: "POST", URL: "https://example.com/b"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(ra)
	root.openRequest(rb)
	if root.mru[0] != rb {
		t.Fatalf("mru = %v", root.mru)
	}
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	if !tt.HasText("最近请求") || !tt.HasText("BetaReq") || !tt.HasText("AlphaReq") {
		t.Fatalf("recent search = %v", tt.Texts())
	}

	tree, _ = store.LoadTree()
	again := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	if again.mru[0] != rb {
		t.Fatalf("persisted mru = %v", again.mru)
	}
}

func TestRecentOverlayCapsAtTwenty(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	var ids []string
	for i := 0; i < 25; i++ {
		id, _ := store.CreateRequest(cid, "", fmt.Sprintf("R%02d", i))
		_ = store.SaveRequest(app.Request{ID: id, Name: fmt.Sprintf("R%02d", i), Method: "GET", URL: "https://example.com"})
		ids = append(ids, id)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.mru = ids
	items := root.recentRequests()
	if len(items) != 20 || items[0].ID != ids[0] || items[19].ID != ids[19] {
		t.Fatalf("recent items = %d", len(items))
	}
}

func TestRecentOverlayCyclesWithKeyboard(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	r0, _ := store.CreateRequest(cid, "", "R0")
	r1, _ := store.CreateRequest(cid, "", "R1")
	r2, _ := store.CreateRequest(cid, "", "R2")
	for _, id := range []string{r0, r1, r2} {
		_ = store.SaveRequest(app.Request{ID: id, Name: id, Method: "GET", URL: "https://example.com/" + id})
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(r0)
	root.openRequest(r1)
	root.openRequest(r2)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if !root.recentOpen || root.recentSel != 1 {
		t.Fatalf("overlay = open %v sel %d", root.recentOpen, root.recentSel)
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if root.recentSel != 2 {
		t.Fatalf("Ctrl+Tab sel = %d, want 2", root.recentSel)
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	tt.Frame()
	if root.recentSel != 1 {
		t.Fatalf("Shift+Ctrl+Tab sel = %d, want 1", root.recentSel)
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	tt.Frame()
	if root.recentSel != 0 {
		t.Fatalf("Shift+Ctrl+Tab wrap sel = %d, want 0", root.recentSel)
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if root.recentSel != 1 || !root.recentOpen {
		t.Fatalf("Ctrl+Tab after wrap = open %v sel %d", root.recentOpen, root.recentSel)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.recentOpen || root.active < 0 || root.tabs[root.active].ID != r1 {
		t.Fatalf("Enter active = %d open=%v", root.active, root.recentOpen)
	}
}

func TestRecentOverlayOpensOnModifierRelease(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	r0, _ := store.CreateRequest(cid, "", "R0")
	r1, _ := store.CreateRequest(cid, "", "R1")
	r2, _ := store.CreateRequest(cid, "", "R2")
	for _, id := range []string{r0, r1, r2} {
		_ = store.SaveRequest(app.Request{ID: id, Name: id, Method: "GET", URL: "https://example.com/" + id})
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(r0)
	root.openRequest(r1)
	root.openRequest(r2)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	tt.HoldModifiers(ui.Ctrl)
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if !root.recentOpen || root.recentSel != 1 {
		t.Fatalf("overlay = open %v sel %d", root.recentOpen, root.recentSel)
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if root.recentSel != 2 {
		t.Fatalf("Ctrl+Tab sel = %d, want 2", root.recentSel)
	}

	// Releasing only Shift must not commit; the opening modifier is Ctrl.
	tt.HoldModifiers(ui.Ctrl | ui.Shift)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	tt.Frame()
	tt.HoldModifiers(ui.Ctrl)
	tt.Frame()
	if !root.recentOpen {
		t.Fatal("Shift release closed the switcher")
	}
	if root.recentSel != 1 {
		t.Fatalf("Shift+Ctrl+Tab sel = %d, want 1", root.recentSel)
	}

	tt.HoldModifiers(0)
	tt.Frame()
	if root.recentOpen {
		t.Fatal("Ctrl release did not close the switcher")
	}
	if root.active < 0 || root.tabs[root.active].ID != r1 {
		t.Fatalf("Ctrl release active = %d, want R1", root.active)
	}
}

func TestGlobalSearchParamsAndBody(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	paramID, _ := store.CreateRequest(cid, "", "ParamHit")
	bodyID, _ := store.CreateRequest(cid, "", "BodyHit")
	_ = store.SaveRequest(app.Request{
		ID: paramID, Name: "ParamHit", Method: "GET", URL: "https://example.com/params",
		ParamsText: "tenant: Acme-Search",
	})
	_ = store.SaveRequest(app.Request{
		ID: bodyID, Name: "BodyHit", Method: "POST", URL: "https://example.com/body",
		BodyText: `{"customer":"Acme-Search","note":"hello"}`,
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	root.globalQuery = "acme-search"
	tt.Frame()
	if !tt.HasText("2 个结果") || !tt.HasText("ParamHit") || !tt.HasText("BodyHit") {
		t.Fatalf("search results = %v", tt.Texts())
	}
	root.globalQuery = `"customer"`
	tt.Frame()
	if !tt.HasText("1 个结果") || !tt.HasText("BodyHit") {
		t.Fatalf("body-only search = %v", tt.Texts())
	}
}

func TestGlobalSearchCollectionFilter(t *testing.T) {
	store, paths := collectionTestStore(t)
	a, _ := store.CreateCollection("Alpha")
	b, _ := store.CreateCollection("Beta")
	ra, _ := store.CreateRequest(a, "", "AlphaReq")
	rb, _ := store.CreateRequest(b, "", "BetaReq")
	_ = store.SaveRequest(app.Request{ID: ra, Name: "AlphaReq", Method: "GET", URL: "https://example.com/shared"})
	_ = store.SaveRequest(app.Request{ID: rb, Name: "BetaReq", Method: "GET", URL: "https://example.com/shared"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(ra)
	root.openRequest(rb)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	root.globalQuery = "shared"
	tt.Frame()
	if !tt.HasText("2 个结果") {
		t.Fatalf("unscoped results = %v", tt.Texts())
	}
	if root.globalCollection != "" {
		t.Fatalf("default scope = %q, want all", root.globalCollection)
	}

	if err := tt.Click("搜索范围 Beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.globalCollection != b {
		t.Fatalf("scope = %q, want %q", root.globalCollection, b)
	}
	if !tt.HasText("Beta · 1 个结果") {
		t.Fatalf("scoped results = %v", tt.Texts())
	}

	// Clicking the active chip clears the scope.
	if err := tt.Click("搜索范围 Beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.globalCollection != "" || !tt.HasText("2 个结果") {
		t.Fatalf("scope after toggle = %q, results = %v", root.globalCollection, tt.Texts())
	}

	// An empty query lists only recent requests inside the scope.
	root.globalQuery = ""
	root.globalCollection = a
	tt.Frame()
	if !tt.HasText("Alpha · 最近请求（1 / 50）") {
		t.Fatalf("scoped recent = %v", tt.Texts())
	}
}

// rowPixel samples the row background next to text, for highlight assertions.
func rowPixel(t *testing.T, tt *ui.Tester, text string) color.RGBA {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("row %q not found", text)
	}
	img := tt.Image()
	x := int(r.X + r.W + 16)
	if x >= img.Bounds().Dx()-2 {
		x = int(r.X) - 8
	}
	return img.RGBAAt(x, int(r.Y+r.H/2))
}

func TestResponseSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "line one\nneedle here\nline three\nanother needle line")
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Response")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Response", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	root.session(rid).Wait()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	if !root.respFindOpen || !tt.HasText("搜索响应") {
		t.Fatalf("response search not open: %v", tt.Texts())
	}
	root.respFindQuery = "needle"
	tt.Frame()
	tt.Frame()
	if len(root.respFindHits) != 2 || root.respFindHits[0] != 1 || root.respFindHits[1] != 3 {
		t.Fatalf("hits = %v", root.respFindHits)
	}
	if !tt.HasText("1/2") {
		t.Fatalf("find counter = %v", tt.Texts())
	}
	hitPx, missPx := rowPixel(t, tt, "needle here"), rowPixel(t, tt, "line one")
	if hitPx == missPx {
		t.Fatalf("matched row not highlighted: %v", hitPx)
	}
	firstHit := hitPx
	// The first hit shows itself in the Raw view without closing the bar.
	if ed.RespTab != 0 || ed.StreamMode != 0 || !root.respFindOpen {
		t.Fatalf("jump = open:%v tab:%d mode:%d", root.respFindOpen, ed.RespTab, ed.StreamMode)
	}
	if err := tt.Click("下一个匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if root.respFindSel != 1 || !tt.HasText("2/2") {
		t.Fatalf("next = sel:%d texts:%v", root.respFindSel, tt.Texts())
	}
	prevHit := rowPixel(t, tt, "needle here")
	if prevHit == firstHit {
		t.Fatalf("previous match still looks current: %v", prevHit)
	}
	curPx := rowPixel(t, tt, "another needle line")
	if curPx == prevHit {
		t.Fatalf("current match not stronger: %v", curPx)
	}
	if err := tt.Click("下一个匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.respFindSel != 0 || !tt.HasText("1/2") {
		t.Fatalf("wrap = sel:%d", root.respFindSel)
	}
	if err := tt.Click("上一个匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.respFindSel != 1 || !tt.HasText("2/2") {
		t.Fatalf("prev wrap = sel:%d", root.respFindSel)
	}
	// Enter steps to the next match and Shift+Enter to the previous one.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !root.respFindOpen || root.respFindSel != 0 {
		t.Fatalf("enter = open:%v sel:%d", root.respFindOpen, root.respFindSel)
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if root.respFindSel != 1 || !tt.HasText("2/2") {
		t.Fatalf("shift+enter = sel:%d", root.respFindSel)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if root.respFindOpen {
		t.Fatal("escape did not close the find bar")
	}

	// The same floating bar searches the HAR history.
	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	ed.openHistory(list[0].HARPath)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	if !root.respFindOpen || !root.respFindHistory {
		t.Fatalf("history find = open:%v history:%v", root.respFindOpen, root.respFindHistory)
	}
	root.respFindQuery = "needle"
	tt.Frame()
	tt.Frame()
	if len(root.respFindHits) != 2 || ed.histStreamMode != 0 {
		t.Fatalf("history hits = %v mode=%d", root.respFindHits, ed.histStreamMode)
	}
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.respFindOpen || root.respFindEntries != nil {
		t.Fatalf("history find not closed: open=%v entries=%d", root.respFindOpen, len(root.respFindEntries))
	}
}

// The arrows choose a result and Enter opens it without the mouse; a new
// query starts again from the first match.
func TestGlobalSearchArrowKeys(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	var ids []string
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		id, _ := store.CreateRequest(cid, "", name)
		_ = store.SaveRequest(app.Request{ID: id, Name: name, Method: "GET", URL: "https://example.com/shared/" + name})
		ids = append(ids, id)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	root.globalQuery = "shared"
	tt.Frame()
	if !tt.HasText("3 个结果") || root.globalSel != 0 {
		t.Fatalf("results = %v sel = %d", tt.Texts(), root.globalSel)
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if root.globalSel != 2 {
		t.Fatalf("Down sel = %d, want 2", root.globalSel)
	}
	// The last match is where further Down stops.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if root.globalSel != 2 {
		t.Fatalf("Down past the end sel = %d, want 2", root.globalSel)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.searchOpen {
		t.Fatal("search did not close on Enter")
	}
	if root.tabs[root.active].ID != ids[2] {
		t.Fatalf("Enter opened %s, want Gamma", root.tabs[root.active].ID)
	}

	// Up stops at the first match, which Enter opens.
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	root.globalQuery = "shared"
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if root.globalSel != 0 {
		t.Fatalf("Up sel = %d, want 0", root.globalSel)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if root.tabs[root.active].ID != ids[0] {
		t.Fatalf("Enter opened %s, want Alpha", root.tabs[root.active].ID)
	}
}
