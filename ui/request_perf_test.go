package ui

import (
	"fmt"
	"testing"
	"time"

	"api-z/app"
)

func TestRequestRefreshRowPerf(t *testing.T) {
	perfGate(t)
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	for i := 0; i < 2000; i++ {
		if _, err := store.CreateRequest(cid, "", fmt.Sprintf("Req %04d", i)); err != nil {
			t.Fatal(err)
		}
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	// Use the last request: refresh scans from the front, so the first one
	// would only time the best case.
	ed := NewEditor(root, tree.Requests[len(tree.Requests)-1])
	ed.Name = "Req 1999 updated"

	res := perfCasesBatched(t, "tree", "refresh-row", "op", len(tree.Requests), 100, 1000, func() {
		ed.UpdatedAt++
		root.refreshRequestRow(ed)
	})
	perfNotes(t, "tree", "refresh-row", "in-place row refresh over 2000 requests")
	checkBudget(t, "tree refresh-row p50", res.P50, 5*time.Millisecond)
}

func TestRequestSavePerf(t *testing.T) {
	perfGate(t)
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	rid, _ := store.CreateRequest(cid, "", "Save")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	i := 0

	res := perfCasesBatched(t, "editor", "save-request", "op", 1, 100, 10, func() {
		i++
		ed.Name = fmt.Sprintf("Save %d", i)
		ed.Dirty = true
		if err := ed.saveNow(); err != nil {
			t.Fatal(err)
		}
	})
	perfNotes(t, "editor", "save-request", "SQLite write + in-place tree refresh")
	checkBudget(t, "editor save-request p50", res.P50, 20*time.Millisecond)
}

func TestTabSwitchPerf(t *testing.T) {
	perfGate(t)
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	var ids []string
	for i := 0; i < 120; i++ {
		id, _ := store.CreateRequest(cid, "", fmt.Sprintf("Tab %03d", i))
		ids = append(ids, id)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	// Every switch rewrites recent.json / session.json; those writes are
	// OS-bound and swamp the in-memory switch cost with writeback jitter.
	// Measure the tab model, not the filesystem.
	root.recentPath, root.sessionPath = "", ""
	for _, id := range ids {
		root.openRequest(id)
	}
	i := 0

	res := perfCasesBatched(t, "tabs", "switch", "op", len(ids), 50, 100, func() {
		i = (i + 1) % len(ids)
		root.openRequest(ids[i])
	})
	perfNotes(t, "tabs", "switch", "120 open tabs, switching to an existing one")
	checkBudget(t, "tabs switch p50", res.P50, 5*time.Millisecond)
}
