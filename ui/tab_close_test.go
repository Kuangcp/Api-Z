package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

func tabCloseFixture(t *testing.T) (*Root, *ui.Tester, []string) {
	t.Helper()
	store, paths := collectionTestStore(t)
	cid, err := store.CreateCollection("Demo")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, name := range []string{"Alpha", "Beta", "Gamma", "Delta"} {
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
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	return root, tt, ids
}

func TestTabCloseIconClosesSingleTab(t *testing.T) {
	root, tt, ids := tabCloseFixture(t)
	if err := tt.Click("关闭标签 Beta"); err != nil {
		t.Fatalf("click close icon: %v", err)
	}
	tt.Frame()
	if got := tabIDs(root); len(got) != 3 || got[0] != ids[0] || got[1] != ids[2] || got[2] != ids[3] {
		t.Fatalf("tabs after close icon = %v", got)
	}
	// The active tab stays the same request when a tab before it closes.
	if root.tabs[root.active].ID != ids[3] {
		t.Fatalf("active tab = %q, want %q", root.tabs[root.active].ID, ids[3])
	}
}

func TestTabContextMenuClosesOthers(t *testing.T) {
	root, tt, ids := tabCloseFixture(t)
	// Alpha is the active tab; its own menu closes the others.
	alpha, ok := tt.Find("关闭标签 Alpha")
	if !ok {
		t.Fatalf("tab close button not found: %v", tt.Texts())
	}
	tt.RightClickAt(alpha.X+alpha.W/2, alpha.Y+alpha.H/2)
	tt.Frame()
	if err := tt.ChooseMenuItem("关闭其他"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tabIDs(root); len(got) != 1 || got[0] != ids[0] {
		t.Fatalf("tabs after close others = %v", got)
	}
	if root.tabs[root.active].ID != ids[0] {
		t.Fatalf("active tab = %q", root.tabs[root.active].ID)
	}

	// The strip's own menu keeps the active tab too.
	root.openRequest(ids[1])
	root.openRequest(ids[2])
	tt.Frame()
	tt.RightClickAt(1100, alpha.Y+alpha.H/2)
	tt.Frame()
	if err := tt.ChooseMenuItem("关闭其他"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tabIDs(root); len(got) != 1 || got[0] != ids[2] {
		t.Fatalf("tabs after strip close others = %v", got)
	}
}

func TestCloseTabRefusesRunningRequest(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	root, _, ids := tabCloseFixture(t)
	root.active = 1
	sess := app.NewSession(ids[1], root.paths, root.store, root.client)
	root.sessions[ids[1]] = sess
	sess.Start(httpclient.Spec{Method: "GET", URL: srv.URL, RequestTimeout: 5 * time.Second})
	if !sess.Running() {
		t.Fatalf("session did not start")
	}
	t.Cleanup(func() {
		sess.Cancel()
		sess.Wait()
	})

	if root.closeTabAt(1) {
		t.Fatalf("running tab closed")
	}
	if len(root.tabs) != 4 {
		t.Fatalf("tabs after refused close = %d", len(root.tabs))
	}
	closed, blocked := root.closeOtherTabs(ids[0])
	if closed != 2 || blocked != 1 {
		t.Fatalf("close others = closed %d blocked %d", closed, blocked)
	}
	if got := tabIDs(root); len(got) != 2 || got[0] != ids[0] || got[1] != ids[1] {
		t.Fatalf("tabs after guarded close others = %v", got)
	}
}

func tabIDs(root *Root) []string {
	out := make([]string, len(root.tabs))
	for i, ed := range root.tabs {
		out[i] = ed.ID
	}
	return out
}

// A tab's tooltip names the collection its request lives in.
func TestRequestTabTooltipShowsCollection(t *testing.T) {
	_, tt, _ := tabCloseFixture(t)
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleButton || a.Name != "GET Alpha" || a.Bounds.Y > 60 {
			continue
		}
		if a.Description != "Demo" {
			t.Fatalf("tab tooltip = %q, want Demo", a.Description)
		}
		return
	}
	t.Fatalf("tab button not found: %v", tt.Texts())
}
