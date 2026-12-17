package ui

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

// The collection bar leads with the app icon, so the first tab starts after
// it instead of at the window edge.
func TestCollectionBarAppIcon(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Alpha")
	rid, _ := store.CreateRequest(cid, "", "Req")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Req", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()

	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	plain, ok := tt.AccessByRole(ui.RoleButton, "Alpha")
	if !ok {
		t.Fatal("collection tab not found")
	}

	icon, err := os.ReadFile("../assets/icon-128.png")
	if err != nil {
		t.Skipf("app icon not available: %v", err)
	}
	withIcon := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	withIcon.SetAppIconPNG(icon)
	tt2 := ui.NewTester(withIcon.View, 1200, 800)
	tt2.Frame()
	shifted, ok := tt2.AccessByRole(ui.RoleButton, "Alpha")
	if !ok {
		t.Fatal("collection tab not found with icon")
	}
	if shifted.Bounds.X <= plain.Bounds.X+15 {
		t.Fatalf("collection tab did not shift for the icon: without=%+v with=%+v", plain.Bounds, shifted.Bounds)
	}
	if shifted.Bounds.Y != plain.Bounds.Y || shifted.Bounds.H != plain.Bounds.H {
		t.Fatalf("icon changed the tab row height: without=%+v with=%+v", plain.Bounds, shifted.Bounds)
	}
}

// The compact tab rows stay under 28 DIP so a pane keeps its content space.
func TestRequestTabsStayCompact(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Echo")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Echo", Method: "GET", URL: "https://example.com"})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()

	for _, label := range []string{"Body", "Params", "Headers", "Auth"} {
		tab, ok := tt.AccessByRole(ui.RoleTab, label)
		if !ok {
			t.Fatalf("tab %q not found: %v", label, tt.Texts())
		}
		if tab.Bounds.H > 28 {
			t.Fatalf("tab %q height %v exceeds the compact row budget", label, tab.Bounds.H)
		}
	}
	if err := tt.Click("Headers"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if root.tabs[0].ReqTab != 2 {
		t.Fatalf("ReqTab = %d, want 2", root.tabs[0].ReqTab)
	}
}
