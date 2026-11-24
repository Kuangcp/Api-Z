package app

import "testing"

func TestAgentToolCallStore(t *testing.T) {
	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, err := store.CreateCollection("Demo")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := store.CreateRequest(cid, "", "Agent A")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.SaveAgentToolCalls(rid, []string{"call_1"}); err != nil {
		t.Fatal(err)
	}
	origin, ok, err := store.FindUnresolvedAgentToolCall("call_1")
	if err != nil || !ok || origin != rid {
		t.Fatalf("origin = %q ok = %v err = %v", origin, ok, err)
	}

	if err := store.SaveAgentToolResult(rid, "call_1", "req-b", "22C"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.FindUnresolvedAgentToolCall("call_1"); err != nil || ok {
		t.Fatalf("resolved call still found: ok=%v err=%v", ok, err)
	}
	results, err := store.ListAgentToolResults(rid)
	if err != nil || len(results) != 1 {
		t.Fatalf("results = %#v err = %v", results, err)
	}
	if results[0].Result != "22C" || results[0].SourceRequestID != "req-b" {
		t.Fatalf("result = %#v", results[0])
	}

	// Re-indexing the finished response must not clear the result.
	if err := store.SaveAgentToolCalls(rid, []string{"call_1"}); err != nil {
		t.Fatal(err)
	}
	if results, _ := store.ListAgentToolResults(rid); len(results) != 1 || results[0].Result != "22C" {
		t.Fatalf("result cleared: %#v", results)
	}

	// Virtual/MCP IDs have no requests row and must be ignored quietly.
	if err := store.SaveAgentToolCalls("virtual-id", []string{"call_v"}); err != nil {
		t.Fatalf("virtual id: %v", err)
	}

	if err := store.DeleteRequest(rid); err != nil {
		t.Fatal(err)
	}
	if results, _ := store.ListAgentToolResults(rid); len(results) != 0 {
		t.Fatalf("cascade left results: %#v", results)
	}
}
