package app

import "testing"

func TestExchangeRunColumns(t *testing.T) {
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	e := Exchange{ID: "ex1", RequestID: "r1", SavedAt: 1, Status: 200, HARPath: "a.har",
		RunID: "thread:T1", ThreadID: "T1"}
	if err := store.AddExchange(e); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetExchange("ex1")
	if err != nil || !ok || got.RunID != "thread:T1" || got.ThreadID != "T1" {
		t.Fatalf("exchange = %#v ok=%v err=%v", got, ok, err)
	}
	list, err := store.ListExchangesByRun("thread:T1")
	if err != nil || len(list) != 1 || list[0].ID != "ex1" {
		t.Fatalf("by run = %#v err = %v", list, err)
	}
	_ = store.Close()

	// Reopening must not try to add the columns twice.
	store, err = OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	list, err = store.ListExchangesByRun("thread:T1")
	if err != nil || len(list) != 1 {
		t.Fatalf("reopen by run = %#v err = %v", list, err)
	}
}
