package app

import (
	"os"
	"strings"
	"testing"
)

func TestSnippetsStoreAndFilter(t *testing.T) {
	path := SnippetPath(t.TempDir())
	snippets := []Snippet{
		{ID: "1", Name: "WS auth", Payload: `{"type":"auth"}`, Tags: []string{"WS", "auth", "ws"}},
		{ID: "2", Name: "SQL explain", Payload: "EXPLAIN", Tags: []string{"sql"}},
	}
	if err := SaveSnippets(path, snippets); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSnippets(path)
	if err != nil || len(got) != 2 || len(got[0].Tags) != 2 {
		t.Fatalf("loaded = %#v, %v", got, err)
	}
	if got := FilterSnippets(got, "", []string{"ws"}); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("ws filter = %#v", got)
	}
	if got := FilterSnippets(got, "explain", []string{"sql"}); len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("search = %#v", got)
	}
	if got := FilterSnippets(got, "", []string{"ws", "sql"}); len(got) != 0 {
		t.Fatalf("intersection = %#v", got)
	}
	counts := SnippetTagCounts(snippets)
	if counts["ws"] != 1 || counts["sql"] != 1 {
		t.Fatalf("counts = %#v", counts)
	}
}

func TestSnippetsCorruptFile(t *testing.T) {
	path := SnippetPath(t.TempDir())
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSnippets(path); err == nil {
		t.Fatal("corrupt file accepted")
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "{bad") {
		t.Fatal("corrupt file was modified")
	}
}
