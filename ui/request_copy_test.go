package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestCopyRequestRawHTTPMenu(t *testing.T) {
	store, paths := collectionTestStore(t)
	collID, _ := store.CreateCollection("Demo")
	reqID, _ := store.CreateRequest(collID, "", "Echo")
	_ = store.SaveRequest(app.Request{
		ID: reqID, Name: "Echo", Method: "POST", URL: "https://example.com/echo",
		HeadersText: "Content-Type: application/json", BodyText: `{"a":1}`,
	})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1000, 700)
	tt.Frame()

	if err := tt.RightClick("POST Echo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("复制为 Raw HTTP"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := tt.Clipboard()
	if !strings.HasPrefix(got, "POST /echo HTTP/1.1\nHost: example.com\n") ||
		!strings.HasSuffix(got, "\n\n{\"a\":1}") {
		t.Fatalf("raw http clipboard = %q", got)
	}
}
