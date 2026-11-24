package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestWSConnectSendAndSnippetsUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("WS")
	rid, _ := store.CreateRequest(cid, "", "Socket")
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Socket", Method: "WS", URL: wsURL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	waitUIWS(t, ed, app.WSStateOpen)
	tt.Frame()
	if !tt.HasText("WebSocket 已连接") {
		t.Fatalf("connected WS icon missing: %v", tt.Texts())
	}
	ed.wsInput = "hello"
	ed.sendWSText()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range ed.wsSess.Frames() {
			if f.Dir == "in" && f.Preview == "hello" {
				goto echoed
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("echo not received")
echoed:
	ed.wsInput = "shortcut"
	tt.Key(ui.Ctrl, ui.KeyEnter)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range ed.wsSess.Frames() {
			if f.Dir == "in" && f.Preview == "shortcut" {
				goto shortcut
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("shortcut echo not received")
shortcut:
	tt.Frame()
	if !tt.HasText("hello") {
		t.Fatalf("ws view missing message: %v", tt.Texts())
	}
	if err := tt.Click("hello"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Payload") {
		t.Fatalf("payload preview not shown: %v", tt.Texts())
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed.wsSelected != -1 || tt.HasText("Payload") {
		t.Fatalf("preview not closed: selected=%d texts=%v", ed.wsSelected, tt.Texts())
	}
	if err := tt.Click("Snippets"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("全部") || !tt.HasText("保存当前为片段") {
		t.Fatalf("snippet picker not shown: %v", tt.Texts())
	}
	ed.wsSnippetOpen = false
	root.beginSnippetDraft("ping", "ws")
	root.snippetDraft.Name = "Ping"
	root.saveSnippetDraft()
	if len(root.snippets) != 1 {
		t.Fatalf("snippets = %#v", root.snippets)
	}
	ed.closeWS()
	ed.wsSess.Wait()
	tt.Frame()
	if tt.HasText("WebSocket 已连接") {
		t.Fatalf("connected WS icon survived close: %v", tt.Texts())
	}
}

func TestWSShiftWheelHorizontal(t *testing.T) {
	ed := &Editor{}
	ed.wsHScroll.MaxX = 100
	if ed.shiftWheelHorizontal(ui.InputEvent{Kind: ui.InputScroll, DY: 30}) {
		t.Fatal("plain wheel consumed")
	}
	if !ed.shiftWheelHorizontal(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: 30}) {
		t.Fatal("shift wheel not consumed")
	}
	if ed.wsHScroll.X != 30 {
		t.Fatalf("X = %v", ed.wsHScroll.X)
	}
	ed.shiftWheelHorizontal(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: 500})
	if ed.wsHScroll.X != 100 {
		t.Fatalf("X not clamped: %v", ed.wsHScroll.X)
	}
	ed.shiftWheelHorizontal(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: -500})
	if ed.wsHScroll.X != 0 {
		t.Fatalf("X not clamped at 0: %v", ed.wsHScroll.X)
	}
}

func TestWSCloseStatus(t *testing.T) {
	label, detail := wsCloseStatus(app.WSSnapshot{CloseCode: 1006, Error: "unexpected EOF"})
	if label != "关闭码 1006" || !strings.Contains(detail, "close 1006") || !strings.Contains(detail, "unexpected EOF") {
		t.Fatalf("abnormal close = %q / %q", label, detail)
	}
	label, detail = wsCloseStatus(app.WSSnapshot{State: app.WSStateFailed, Error: "dial failed"})
	if label != "连接错误" || detail != "dial failed" {
		t.Fatalf("dial error = %q / %q", label, detail)
	}
	label, detail = wsCloseStatus(app.WSSnapshot{CloseCode: 1011, CloseReason: "server down", Error: "read failed"})
	if label != "关闭码 1011" || !strings.Contains(detail, "server down") || !strings.Contains(detail, "read failed") {
		t.Fatalf("reason + error = %q / %q", label, detail)
	}
	if label, _ = wsCloseStatus(app.WSSnapshot{CloseCode: 1000}); label != "" {
		t.Fatalf("normal close label = %q", label)
	}
	if label, _ = wsCloseStatus(app.WSSnapshot{State: app.WSStateOpen}); label != "" {
		t.Fatalf("open label = %q", label)
	}
}

func TestWSPayloadJSONEditor(t *testing.T) {
	ed := &Editor{root: &Root{}}
	ed.setWSPayload(`{"a":1,"b":[true]}`, false)
	if ed.wsPayloadEd == nil {
		t.Fatal("JSON payload did not create editor")
	}
	got := ed.wsPayloadEd.Buffer.String()
	if !strings.Contains(got, "\n  \"a\": 1") || !strings.Contains(got, "\n  \"b\": [") {
		t.Fatalf("formatted payload = %q", got)
	}
	ed.setWSPayload("plain text", false)
	if ed.wsPayloadEd != nil {
		t.Fatal("plain text created JSON editor")
	}
	ed.setWSPayload(`{"a":1}`, true)
	if ed.wsPayloadEd != nil {
		t.Fatal("binary payload created JSON editor")
	}
}

func TestWSKindLetter(t *testing.T) {
	cases := []struct {
		f    app.WSFrameSummary
		want string
	}{
		{app.WSFrameSummary{Type: "text"}, "T"},
		{app.WSFrameSummary{Type: "binary"}, "B"},
		{app.WSFrameSummary{Type: "text", Heartbeat: true}, "H"},
		{app.WSFrameSummary{Type: "ping"}, "H"},
		{app.WSFrameSummary{Type: "pong"}, "H"},
	}
	for _, tc := range cases {
		if got, _ := wsKindLetter(tc.f); got != tc.want {
			t.Fatalf("kind(%#v) = %q, want %q", tc.f, got, tc.want)
		}
	}
}

func TestWSHideHeartbeatToggleUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("WS")
	rid, _ := store.CreateRequest(cid, "", "Socket")
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Socket", Method: "WS", URL: wsURL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.wsSettings.Heartbeat = app.WSHeartbeat{Enabled: true, IntervalMS: 30, Payload: `{"hb":1}`}
	ed.wsSettings.PingIntervalMS = 0
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	waitUIWS(t, ed, app.WSStateOpen)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ed.wsSess.FrameLen() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if err := tt.Click("隐藏心跳与 Ping/Pong"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	total := ed.wsSess.FrameLen()
	visible := ed.wsVisibleCount(total)
	if total == 0 || visible >= total {
		t.Fatalf("total=%d visible=%d frames=%#v", total, visible, ed.wsSess.Frames())
	}
	for i := range visible {
		f, _ := ed.wsSess.FrameAt(ed.wsFrameIndex(i))
		if wsHeartbeatFrame(f) {
			t.Fatalf("heartbeat frame not filtered: %#v", f)
		}
	}
	if err := tt.Click("显示心跳与 Ping/Pong"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := ed.wsVisibleCount(ed.wsSess.FrameLen()); got != ed.wsSess.FrameLen() {
		t.Fatalf("visible after show = %d, total = %d", got, ed.wsSess.FrameLen())
	}
	ed.closeWS()
	ed.wsSess.Wait()
	tt.Frame()
	if tt.HasText("WebSocket 已连接") {
		t.Fatalf("connected WS icon survived close: %v", tt.Texts())
	}
}

func TestWSFailedNoConnectedPlaceholder(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("WS")
	rid, _ := store.CreateRequest(cid, "", "Socket")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Socket", Method: "WS", URL: "ws://127.0.0.1:1"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	ed.wsSettings.HandshakeMS = 500
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	waitUIWS(t, ed, app.WSStateFailed)
	tt.Frame()
	if tt.HasText("已连接，暂无消息") {
		t.Fatalf("failed connection shows connected placeholder: %v", tt.Texts())
	}
}

func TestWSHistoryPickerInsertsOnDoubleClick(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("WS")
	rid, _ := store.CreateRequest(cid, "", "Socket")
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Socket", Method: "WS", URL: wsURL})
	if err := store.AddWSHistory(rid, "older"); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	ed.send()
	waitUIWS(t, ed, app.WSStateOpen)
	tt.Frame()
	if !tt.HasText("WebSocket 已连接") {
		t.Fatalf("connected WS icon missing: %v", tt.Texts())
	}
	ed.wsInput = "hello"
	ed.sendWSText()
	tt.Frame()
	if err := tt.Click("发送历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("hello") || !tt.HasText("older") {
		t.Fatalf("history picker = %v", tt.Texts())
	}
	r, ok := tt.Find("older")
	if !ok {
		t.Fatalf("history item not found: %v", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if ed.wsInput != "older" {
		t.Fatalf("input after double click = %q", ed.wsInput)
	}
	got, err := store.LoadWSHistory(rid)
	if err != nil || len(got) != 2 || got[0].Text != "hello" {
		t.Fatalf("history = %#v, %v", got, err)
	}
	if err := tt.Click("发送历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除该条历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got, err = store.LoadWSHistory(rid)
	if err != nil || len(got) != 1 || got[0].Text != "older" {
		t.Fatalf("after delete = %#v, %v", got, err)
	}
	if err := tt.Click("清空"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("确认清空") {
		t.Fatalf("clear confirmation missing: %v", tt.Texts())
	}
	if err := tt.Click("确认清空"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got, err = store.LoadWSHistory(rid)
	if err != nil || len(got) != 0 {
		t.Fatalf("after clear = %#v, %v", got, err)
	}
	if !tt.HasText("暂无发送记录；发送消息后会记录在这里。") {
		t.Fatalf("empty history hint missing: %v", tt.Texts())
	}
	ed.closeWS()
	ed.wsSess.Wait()
	tt.Frame()
	if tt.HasText("WebSocket 已连接") {
		t.Fatalf("connected WS icon survived close: %v", tt.Texts())
	}
}

func waitUIWS(t *testing.T, ed *Editor, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ed.wsSess != nil && ed.wsSess.Snapshot().State == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ed.wsSess == nil {
		t.Fatal("ws session not created")
	}
	t.Fatalf("state = %s, want %s", ed.wsSess.Snapshot().State, want)
}

func TestSnippetManagerUI(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.snippetManagerOpen = true
	root.beginSnippetDraft(`{"ping":1}`, "ws")
	root.snippetDraft.Name = "Ping"
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("保存片段") || !tt.HasText("Payload") {
		t.Fatalf("snippet manager not shown: %v", tt.Texts())
	}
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
