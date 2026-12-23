package ui

import (
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

func TestRequestCookieAuthSendsSavedCookies(t *testing.T) {
	seen := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.client.ReplaceCookies([]httpclient.CookieRecord{{URL: srv.URL + "/", Name: "sid", Value: "abc", Path: "/"}})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.Auth = app.Auth{Type: "cookie"}
	ed.send()
	root.session(rid).Wait()
	if got := <-seen; !strings.Contains(got, "sid=abc") {
		t.Fatalf("cookie auth Cookie header = %q", got)
	}

	ed.Auth = app.Auth{Type: "noauth"}
	ed.send()
	root.session(rid).Wait()
	if got := <-seen; got != "" {
		t.Fatalf("noAuth sent cookies: %q", got)
	}
}

func TestRootRequestLoop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()

	paths := app.PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, err := store.CreateCollection("Demo")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := store.CreateRequest(cid, "", "Echo")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRequest(app.Request{
		ID: rid, Name: "Echo", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: application/json",
	}); err != nil {
		t.Fatal(err)
	}
	tree, err := store.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("搜索请求") || !tt.HasText("Demo") || !tt.HasText("GET Echo") {
		t.Fatalf("initial texts = %v", tt.Texts())
	}
	if err := tt.Click("GET Echo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("发送") {
		t.Fatalf("request pane not shown: %v", tt.Texts())
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	sess := root.session(rid)
	sess.Wait()
	tt.Frame()
	if !tt.HasText("200 OK") {
		t.Fatalf("status not shown: %v", tt.Texts())
	}
	if len(root.tabs) == 0 || !root.tabs[0].jsonOpen || root.tabs[0].jsonEd == nil {
		t.Fatal("JSON response did not auto-open the formatted view")
	}
	if got := root.tabs[0].jsonEd.Buffer.String(); !strings.Contains(got, `"ok": true`) {
		t.Fatalf("pretty JSON = %q", got)
	}
	if err := tt.Click("历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("history menu is empty")
	}
	if err := tt.ChooseMenuItem(menu[len(menu)-1]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("返回实时") {
		t.Fatalf("history view not shown: %v", tt.Texts())
	}
	if err := tt.Click("返回实时"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("200 OK") {
		t.Fatalf("live view not restored: %v", tt.Texts())
	}
}

func TestRootAguiLargeFramePerf(t *testing.T) {
	perfGate(t)
	const chunk = "012345678901234567890123456789012345678901234567890123456789" // 60 bytes
	const want = 600_000
	big := strings.Repeat(chunk, want/len(chunk))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		fl.Flush()
		fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":%q}\n\n", big)
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	paths := app.PathsAt(t.TempDir(), t.TempDir())
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Large")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Large", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: text/event-stream"})
	tree, err := store.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1400, 900)
	tt.Frame()
	if err := tt.Click("GET Large"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	sess := root.session(rid)
	sess.Wait()
	tt.Frame()
	if err := tt.Click("Raw"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("AGUI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	agui := sess.AguiSnapshot()
	if len(agui.Messages) != 1 {
		t.Fatalf("messages = %d", len(agui.Messages))
	}
	if got := len(agui.Messages[0].Text); got != want {
		t.Fatalf("text bytes = %d, want %d", got, want)
	}

	res := perfCase(t, "agui", "large-frame", want, 200, func() { tt.Frame() })
	perfNotes(t, "agui", "large-frame", "600KB single TEXT_MESSAGE_CONTENT, AGUI view")
	checkBudget(t, "agui large-frame p50", res.P50, 16*time.Millisecond)
	checkBudget(t, "agui large-frame p90", res.P90, 32*time.Millisecond)
}

// The sidebar starts at the window top: its collection tabs share the top
// row with the main column's title bar, and the request tabs sit one title
// bar below. The first control rows must still line up across the split.
func TestSidebarRowsAlignWithRequestPane(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("默认集合")
	rid, _ := store.CreateRequest(cid, "", "新请求")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "新请求", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	// The dirty marker makes the tab's accessible name distinct from the
	// tree row, which carries the same method and name.
	root.tabs[0].Dirty = true
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	leftTab, ok := tt.AccessByRole(ui.RoleButton, "默认集合")
	if !ok {
		t.Fatal("collection tab not found")
	}
	rightTab, ok := tt.AccessByRole(ui.RoleButton, "● GET 新请求")
	if !ok {
		t.Fatal("request tab not found")
	}
	if !near(leftTab.Bounds.H, rightTab.Bounds.H) {
		t.Fatalf("tab heights differ: collection=%+v request=%+v", leftTab.Bounds, rightTab.Bounds)
	}
	if !near(rightTab.Bounds.Y, leftTab.Bounds.Y+titleBarHeight) {
		t.Fatalf("request tabs not below the title row: collection=%+v request=%+v",
			leftTab.Bounds, rightTab.Bounds)
	}

	search, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("search input not found")
	}
	if !near(search.Bounds.Y, rightTab.Bounds.Y) || !near(search.Bounds.H, rightTab.Bounds.H) {
		t.Fatalf("sidebar search not on the request tab row: search=%+v tab=%+v",
			search.Bounds, rightTab.Bounds)
	}
}

func near(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 0.6
}

func TestWindowRimDrawsBorder(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 640, 400)
	tt.Frame()
	img := tt.Image()
	b := img.Bounds()
	midX, midY := b.Dx()/2, b.Dy()/2
	left := img.RGBAAt(0, midY)
	for _, c := range []color.RGBA{
		img.RGBAAt(b.Dx()-1, midY),
		img.RGBAAt(midX, 0),
		img.RGBAAt(midX, b.Dy()-1),
	} {
		if c != left {
			t.Fatalf("window rim not uniform: left=%v other=%v", left, c)
		}
	}
	if inner := img.RGBAAt(1, midY); inner == left {
		t.Fatalf("window rim missing: edge and inner pixel both %v", left)
	}
}
