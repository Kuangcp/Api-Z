package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestSSERawTimestampsAndEventPanel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"ok\":true}\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	line := root.session(rid).Line(0)
	if !strings.Contains(line, " data: {\"ok\":true}") {
		t.Fatalf("timestamped line = %q", line)
	}
	if ed.SelectedEvent != -1 {
		t.Fatalf("event selected before click: %d", ed.SelectedEvent)
	}
	if err := tt.Click(`{"ok":true}`); err != nil {
		t.Fatalf("click event: %v", err)
	}
	tt.Frame()
	if ed.SelectedEvent != 0 || ed.eventEd == nil {
		t.Fatalf("selected=%d editor=%v", ed.SelectedEvent, ed.eventEd)
	}
	if got := ed.eventEd.Buffer.String(); !strings.Contains(got, "\"ok\": true") {
		t.Fatalf("event JSON = %q", got)
	}
	if !tt.HasText("Event #1") || !tt.HasText("JSON payload") ||
		!tt.HasText("复制 payload") || !tt.HasText("关闭预览") {
		t.Fatalf("event panel = %v", tt.Texts())
	}
	if err := tt.Click("复制 payload"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != `{"ok":true}` {
		t.Fatalf("clipboard = %q", got)
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed.SelectedEvent != -1 || ed.eventEd != nil {
		t.Fatalf("panel not closed: sel=%d ed=%v", ed.SelectedEvent, ed.eventEd != nil)
	}
	if tt.HasText("JSON payload") {
		t.Fatalf("panel still visible: %v", tt.Texts())
	}
}

func TestSSEEventSwitchWhilePanelOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"one\":1}\n\n")
		fmt.Fprint(w, "data: {\"two\":2}\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	ed.SelectedEvent = 0
	tt.Frame()
	if ed.eventEd == nil {
		t.Fatal("first event panel not built")
	}
	// Switching events while the JSON panel is open must not render a nil
	// editor panel mid-frame (it used to panic).
	if err := tt.Click(`{"two":2}`); err != nil {
		t.Fatalf("click second event: %v", err)
	}
	tt.Frame()
	if ed.SelectedEvent != 1 || ed.eventEd == nil {
		t.Fatalf("selected=%d editor=%v", ed.SelectedEvent, ed.eventEd)
	}
	if got := ed.eventEd.Buffer.String(); !strings.Contains(got, "\"two\": 2") {
		t.Fatalf("event JSON = %q", got)
	}
}

func TestHistorySSEViewsAndEventPanel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":\"hello\"}\n\n")
		fmt.Fprint(w, "data: {\"ok\":true}\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	ed.openHistory(list[0].HARPath)
	tt.Frame()
	if len(ed.histEvents) != 2 || len(ed.histAguiRows) == 0 {
		t.Fatalf("history parse events=%d agui=%d", len(ed.histEvents), len(ed.histAguiRows))
	}
	if !tt.HasText("历史响应视图") {
		t.Fatalf("history view selector missing: %v", tt.Texts())
	}
	ed.histSelectedEvent = 0
	tt.Frame()
	if ed.histEventEd == nil {
		t.Fatal("history event panel not built")
	}
	if !tt.HasText("Event #1") || !tt.HasText("JSON payload") ||
		!tt.HasText("复制 payload") || !tt.HasText("关闭预览") {
		t.Fatalf("history event panel = %v", tt.Texts())
	}
	ed.histSelectedEvent = 1
	tt.Frame()
	if ed.histEventEd == nil || !strings.Contains(ed.histEventEd.Buffer.String(), `"ok": true`) {
		t.Fatalf("second history event = %v", ed.histEventEd)
	}
	ed.histStreamMode = 1
	tt.Frame()
	if len(ed.histModelLines) == 0 || !tt.HasText("hello") {
		t.Fatalf("history model view = %v", tt.Texts())
	}
	ed.histStreamMode = 2
	tt.Frame()
	if len(ed.histAguiRows) == 0 || !tt.HasText("hello") {
		t.Fatalf("history AGUI view = %v", tt.Texts())
	}
}

func TestSSEEventPanelShowsRawPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: hello 世界\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	if err := tt.Click("hello 世界"); err != nil {
		t.Fatalf("click raw event: %v", err)
	}
	tt.Frame()
	if ed.SelectedEvent != 0 || ed.eventEd != nil {
		t.Fatalf("selected=%d editor=%v", ed.SelectedEvent, ed.eventEd)
	}
	if !tt.HasText("SSE payload") || !tt.HasText("复制 payload") || !tt.HasText("关闭预览") {
		t.Fatalf("raw payload panel = %v", tt.Texts())
	}
	if err := tt.Click("复制 payload"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "hello 世界" {
		t.Fatalf("clipboard = %q", got)
	}
}

func TestModelCustomExtractPathLiveAndHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"payload\":{\"msg\":\"A\",\"tag\":\"1\"}}\n\n")
		fmt.Fprint(w, "data: {\"payload\":{\"msg\":\"B\",\"tag\":\"2\"}}\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "SSE")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "SSE", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	ed.StreamMode = 1
	tt.Frame()
	if strings.Contains(strings.Join(ed.modelLines, ""), "A") {
		t.Fatalf("heuristic extracted custom payload: %v", ed.modelLines)
	}

	// The extraction path is a global response setting, applied from
	// 设置 → 响应 → SSE to the Model view.
	root.settingsOpen = true
	root.settingsTab = settingsSectionIndex("响应")
	tt.Frame()
	if err := tt.Click("Model 提取路径备注 1"); err != nil {
		t.Fatalf("settings remark input missing: %v", tt.Texts())
	}
	tt.Frame()
	tt.Type("消息")
	if err := tt.Click("Model 提取路径 1"); err != nil {
		t.Fatalf("settings extraction input missing: %v", tt.Texts())
	}
	tt.Frame()
	tt.Type("$.payload.msg")
	// The eye hides just the remark input, keeping the row compact.
	if err := tt.Click("隐藏备注 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Model 提取路径备注 1"); ok {
		t.Fatal("remark input still shown after hiding")
	}
	if err := tt.Click("显示备注 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Model 提取路径备注 1"); !ok {
		t.Fatal("remark input not restored")
	}
	if err := tt.Click("添加路径"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model 提取路径 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("$.payload.tag")
	if got := len(root.modelPathDraft); got != 2 {
		t.Fatalf("draft paths = %v", root.modelPathDraft)
	}
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	root.settingsOpen = false
	tt.Frame()
	if got := root.session(rid).ModelText(); got != "A1B2" {
		t.Fatalf("live model text = %q", got)
	}
	if !tt.HasText("A1B2") {
		t.Fatalf("model view = %v", ed.modelLines)
	}
	persisted := app.LoadResponsePrefs(root.responsePrefsPath).ModelPaths
	if len(persisted) != 2 || persisted[0].Path != "$.payload.msg" || persisted[1].Path != "$.payload.tag" {
		t.Fatalf("persisted paths = %#v", persisted)
	}
	if persisted[0].Name != "消息" {
		t.Fatalf("persisted remark = %#v", persisted[0])
	}

	exchanges, _ := store.ListExchanges(rid, 1)
	if len(exchanges) != 1 {
		t.Fatalf("exchanges = %d", len(exchanges))
	}
	ed.openHistory(exchanges[0].HARPath)
	ed.histStreamMode = 1
	tt.Frame()
	if got := strings.Join(ed.histModelLines, ""); got != "A1B2" {
		t.Fatalf("history model text = %q", got)
	}
	if !tt.HasText("A1B2") {
		t.Fatalf("history model view = %v", ed.histModelLines)
	}

	// Dropping the second path falls back to the first alone, live and in
	// the open history view.
	root.settingsOpen = true
	tt.Frame()
	if err := tt.Click("删除路径 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	root.settingsOpen = false
	tt.Frame()
	if got := root.session(rid).ModelText(); got != "AB" {
		t.Fatalf("live model text after delete = %q", got)
	}
	if got := strings.Join(ed.histModelLines, ""); got != "AB" {
		t.Fatalf("history model text after delete = %q", got)
	}
}
