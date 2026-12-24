package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

// Tabs that do not fit scroll sideways instead of overlapping: the active
// tab is brought into view, and the wheel scrolls the row horizontally.
func TestRequestTabsScroll(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, err := store.CreateCollection("Demo")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range 8 {
		name := fmt.Sprintf("Request %d", i)
		id, err := store.CreateRequest(cid, "", name)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRequest(app.Request{ID: id, Name: name, Method: "GET", URL: "https://example.com/" + name}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	tree, err := store.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	for _, id := range ids {
		root.openRequest(id)
	}
	tt := ui.NewTester(root.View, 700, 800)
	tt.Frame()
	if root.tabScroll.MaxX <= 0 {
		t.Fatalf("tab row does not overflow: MaxX=%v", root.tabScroll.MaxX)
	}
	// The active tab (the last opened) was revealed at the end of the row.
	if root.tabScroll.X <= 0 {
		t.Fatalf("active tab revealed without scrolling: %v", root.tabScroll.X)
	}
	if root.tabScroll.MaxX-root.tabScroll.X > 1 {
		t.Fatalf("active tab not at the row's end: X=%v MaxX=%v", root.tabScroll.X, root.tabScroll.MaxX)
	}

	// Switching to the first tab scrolls back to the start.
	root.active = 0
	tt.Frame()
	if root.tabScroll.X != 0 {
		t.Fatalf("first tab not revealed: %v", root.tabScroll.X)
	}

	// The vertical wheel scrolls the row sideways.
	close, ok := tt.Find("关闭标签 Request 0")
	if !ok {
		t.Fatalf("tab close button not found: %v", tt.Texts())
	}
	tt.Wheel(close.X+close.W/2, close.Y+close.H/2, 0, 120)
	tt.Frame()
	if root.tabScroll.X <= 0 {
		t.Fatalf("wheel did not scroll the tabs: %v", root.tabScroll.X)
	}
}
