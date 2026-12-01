package ui

import (
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

func TestResponseTabsAndBinaryCard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Test", "yes")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "POST", URL: srv.URL + "/echo",
		HeadersText: "X-Input: 1\nContent-Type: application/json", BodyText: `{"a":1}`})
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

	ed.RespTab = 1
	tt.Frame()
	if !tt.HasText("X-Test") || !tt.HasText("yes") ||
		!tt.HasText("请求头") || !tt.HasText("X-Input") || !tt.HasText("响应头") {
		t.Fatalf("headers tab = %v", tt.Texts())
	}

	// Copy buttons put exact `Name: value` lines on the clipboard.
	if err := tt.Click("复制 请求头"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "X-Input: 1") || !strings.Contains(got, "Content-Type: application/json") {
		t.Fatalf("request headers clipboard = %q", got)
	}
	if err := tt.Click("复制 响应头"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "X-Test: yes") || strings.Contains(got, "X-Input") {
		t.Fatalf("response headers clipboard = %q", got)
	}

	// The table is selectable and each section is an independent scope:
	// Select All on a response header name never pulls in request headers.
	if err := tt.RightClick("X-Test"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.TypeKey(ui.Ctrl, ui.KeyC, "c")
	tt.Frame()
	clip := tt.Clipboard()
	if !strings.Contains(clip, "X-Test") || !strings.Contains(clip, "yes") ||
		!strings.Contains(clip, "Content-Type") || strings.Contains(clip, "X-Input") {
		t.Fatalf("header selection clipboard = %q", clip)
	}

	ed.RespTab = 2
	tt.Frame()
	if !tt.HasText("实际发送") || !tt.HasText(srv.URL+"/echo") {
		t.Fatalf("request tab = %v", tt.Texts())
	}
	wantRequest := app.FormatHTTP(mustSpec(t, root, rid))
	if !strings.Contains(wantRequest, "X-Input: 1") || !strings.Contains(wantRequest, `{"a":1}`) {
		t.Fatalf("snapshot = %q", wantRequest)
	}

	// Request text is selectable: Select All then Ctrl+C copies it.
	if err := tt.RightClick("X-Input: 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.TypeKey(ui.Ctrl, ui.KeyC, "c")
	tt.Frame()
	got := strings.ReplaceAll(tt.Clipboard(), "\n \n", "\n\n")
	if got != wantRequest {
		t.Fatalf("copied request = %q, want %q", got, wantRequest)
	}

	// Binary card offers save/open and a derived filename.
	view := func(c *ui.Context) {
		ed.binaryView(c, app.SessionSnapshot{Binary: true, Bytes: 2048, ContentType: "image/png",
			FileName: "chart.png", SpoolPath: "/tmp/chart.raw"})
	}
	bt := ui.NewTester(view, 700, 400)
	bt.Frame()
	if !bt.HasText("二进制响应") || !bt.HasText("chart.png") || !bt.HasText("保存到文件") || !bt.HasText("打开") {
		t.Fatalf("binary card = %v", bt.Texts())
	}

	// An image download renders inline below the buttons.
	imgPath := filepath.Join(t.TempDir(), "pixel.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	imageSnap := app.SessionSnapshot{Binary: true, Done: true, Bytes: 128, ContentType: "image/png",
		FileName: "pixel.png", SpoolPath: imgPath}
	it := ui.NewTester(func(c *ui.Context) { ed.binaryView(c, imageSnap) }, 700, 400)
	it.Frame()
	if ed.binImage == nil || ed.binImageErr != "" {
		t.Fatalf("image preview = %v, err = %q", ed.binImage, ed.binImageErr)
	}
	if w, h := ui.ImageSize(ed.binImage); w != 4 || h != 3 {
		t.Fatalf("image size = %vx%v, want 4x3", w, h)
	}

	// A download with a non-image type keeps the card text-only.
	ed.ensureBinaryImage(app.SessionSnapshot{ContentType: "application/zip"})
	if ed.binImage != nil {
		t.Fatal("non-image response kept a preview")
	}
}

func mustSpec(t *testing.T, root *Root, id string) httpclient.Spec {
	t.Helper()
	s, ok := root.session(id).Spec()
	if !ok {
		t.Fatal("spec not recorded")
	}
	return s
}

func TestRawResponseBottomNotClipped(t *testing.T) {
	var body strings.Builder
	body.WriteString("{\n")
	for i := range 80 {
		if i > 0 {
			body.WriteString(",\n")
		}
		fmt.Fprintf(&body, `  "key%02d": "value %02d"`, i, i)
	}
	body.WriteString(",\n  \"tail\": true\n}")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body.String())
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()

	ed := root.tabs[0]
	ed.jsonOpen = false
	ed.jsonEd = nil
	ed.RawList.FollowEnd = true
	for range 3 {
		tt.Frame()
	}
	last, ok := tt.Find(`  "tail": true`)
	if !ok {
		t.Fatalf("tail row missing: %v", tt.Texts())
	}
	if last.H < 14 || last.Y+last.H > 780 {
		t.Fatalf("tail row clipped by bottom bar: %+v", last)
	}
}

func TestNonJSONResponseStaysRaw(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "plain text")
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Text")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Text", Method: "GET", URL: srv.URL})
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
	if ed.jsonOpen || ed.jsonEd != nil {
		t.Fatal("non-JSON response opened the JSON view")
	}
	if !tt.HasText("plain text") {
		t.Fatalf("raw body = %v", tt.Texts())
	}
	if tt.HasText("AGUI") {
		t.Fatalf("non-SSE response showed the SSE view switch: %v", tt.Texts())
	}
}

// Non-JSON responses render as raw text rows, which must stay selectable so
// the user can copy part of a plain-text body by hand.
func TestPlainTextResponseSelectable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, "plain line one\nplain line two\n")
	}))
	defer srv.Close()

	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Text")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Text", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)

	tt := ui.NewTester(root.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	if !tt.HasText("plain line one") {
		t.Fatalf("plain text response missing: %v", tt.Texts())
	}

	if err := tt.RightClick("plain line one"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.TypeKey(ui.Ctrl, ui.KeyC, "c")
	tt.Frame()
	got := tt.Clipboard()
	if !strings.Contains(got, "plain line one") || !strings.Contains(got, "plain line two") {
		t.Fatalf("copied plain text = %q", got)
	}
}
