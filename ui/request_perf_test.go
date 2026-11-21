package ui

import (
	"fmt"
	"testing"
	"time"

	"api-z/app"
)

func TestRequestRefreshPerformance(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	var last string
	for i := 0; i < 2000; i++ {
		id, err := store.CreateRequest(cid, "", fmt.Sprintf("Req %04d", i))
		if err != nil {
			t.Fatal(err)
		}
		last = id
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	ed := NewEditor(root, tree.Requests[0])
	ed.Name = "Req 0000 updated"
	ed.UpdatedAt = tree.Requests[0].UpdatedAt + 1

	// Measure the incremental path used by save/send.
	b := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ed.UpdatedAt++
			root.refreshRequestRow(ed)
		}
	})
	if b.N > 0 && b.T/time.Duration(b.N) > 5*time.Millisecond {
		t.Fatalf("refresh too slow: %s/op over %d requests", b.T/time.Duration(b.N), len(tree.Requests))
	}
	t.Logf("refresh row over %d requests: %s/op", len(tree.Requests), b.T/time.Duration(b.N))
	_ = last
}

func TestRequestSavePerformance(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	rid, _ := store.CreateRequest(cid, "", "Save")
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	ed := root.tabs[0]
	b := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ed.Name = fmt.Sprintf("Save %d", i)
			ed.Dirty = true
			if err := ed.saveNow(); err != nil {
				b.Fatal(err)
			}
		}
	})
	avg := b.T / time.Duration(b.N)
	if avg > 20*time.Millisecond {
		t.Fatalf("save too slow: %s/op", avg)
	}
	t.Logf("save request: %s/op over %d runs", avg, b.N)
}

func TestExistingTabSwitchPerformance(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Perf")
	var ids []string
	for i := 0; i < 120; i++ {
		id, _ := store.CreateRequest(cid, "", fmt.Sprintf("Tab %03d", i))
		ids = append(ids, id)
	}
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	for _, id := range ids {
		root.openRequest(id)
	}
	b := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			root.openRequest(ids[i%len(ids)])
		}
	})
	avg := b.T / time.Duration(b.N)
	if avg > 5*time.Millisecond {
		t.Fatalf("tab switch too slow: %s/op", avg)
	}
	t.Logf("existing tab switch: %s/op over %d tabs", avg, len(ids))
}
