package app

import (
	"fmt"
	"testing"
)

func TestWSHistoryStore(t *testing.T) {
	paths := PathsAt(t.TempDir(), t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, err := store.CreateCollection("WS")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := store.CreateRequest(cid, "", "Socket")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.AddWSHistory(rid, "one"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddWSHistory(rid, "two"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddWSHistory(rid, "one"); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadWSHistory(rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != "one" || got[1].Text != "two" {
		t.Fatalf("history = %#v", got)
	}

	for i := 0; i < WSHistoryLimit+5; i++ {
		if err := store.AddWSHistory(rid, fmt.Sprintf("msg-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	got, err = store.LoadWSHistory(rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != WSHistoryLimit {
		t.Fatalf("len = %d, want %d", len(got), WSHistoryLimit)
	}
	if got[0].Text != fmt.Sprintf("msg-%03d", WSHistoryLimit+4) {
		t.Fatalf("newest = %q", got[0].Text)
	}
	for _, e := range got {
		if e.Text == "msg-000" || e.Text == "two" {
			t.Fatalf("old entry kept: %#v", e)
		}
	}

	if err := store.DeleteWSHistory(rid, fmt.Sprintf("msg-%03d", WSHistoryLimit+4)); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadWSHistory(rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != WSHistoryLimit-1 || got[0].Text != fmt.Sprintf("msg-%03d", WSHistoryLimit+3) {
		t.Fatalf("after delete = %#v", got)
	}
	if err := store.AddWSHistory(rid, "again"); err != nil {
		t.Fatal(err)
	}
	if err := store.ClearWSHistory(rid); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadWSHistory(rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("after clear = %#v", got)
	}
	if err := store.AddWSHistory(rid, "cascade"); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteRequest(rid); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadWSHistory(rid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("history after delete = %#v", got)
	}
}
