package app

import (
	"testing"

	"api-z/httpclient"
)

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

func TestAgentRunStepsStore(t *testing.T) {
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Agent")
	if err := store.AddExchange(Exchange{ID: "ex-steps", RequestID: rid, SavedAt: 1,
		Status: 200, HARPath: "a.har", RunID: "thread:T1", ThreadID: "T1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgentRunSteps("ex-steps", rid, []httpclient.ToolCallRef{
		{ID: "call_1", Name: "get_weather"},
		{ID: "call_2", Name: "search"},
	}); err != nil {
		t.Fatal(err)
	}
	steps, err := store.ListRunSteps("thread:T1")
	if err != nil || len(steps["ex-steps"]) != 2 {
		t.Fatalf("steps = %#v err = %v", steps, err)
	}
	if steps["ex-steps"][1].Name != "search" || steps["ex-steps"][1].ToolCallID != "call_2" {
		t.Fatalf("step = %#v", steps["ex-steps"][1])
	}
	if err := store.DeleteRequest(rid); err != nil {
		t.Fatal(err)
	}
	steps, err = store.ListRunSteps("thread:T1")
	if err != nil || len(steps) != 0 {
		t.Fatalf("cascade steps = %#v err = %v", steps, err)
	}
}
