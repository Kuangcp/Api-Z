package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnippetsStoreAndFilter(t *testing.T) {
	dir := SnippetsDir(t.TempDir())
	snippets := []Snippet{
		{ID: "1", Name: "WS auth", Payload: `{"type":"auth"}`, Tags: []string{"WS", "auth", "ws"}},
		{ID: "2", Name: "SQL explain", Payload: "EXPLAIN", Tags: []string{"sql"}},
	}
	if err := SaveSnippets(dir, snippets); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSnippets(dir)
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
	if _, err := os.Stat(filepath.Join(dir, "1.json")); err != nil {
		t.Fatalf("snippet file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); err != nil {
		t.Fatalf("snippet index: %v", err)
	}
	counts := SnippetTagCounts(snippets)
	if counts["ws"] != 1 || counts["sql"] != 1 {
		t.Fatalf("counts = %#v", counts)
	}
}

func TestSnippetsCorruptFile(t *testing.T) {
	dir := SnippetsDir(t.TempDir())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "index.json")
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSnippets(dir); err == nil {
		t.Fatal("corrupt file accepted")
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "{bad") {
		t.Fatal("corrupt file was modified")
	}
}

func TestSnippetsLegacyMigration(t *testing.T) {
	config := t.TempDir()
	legacy := filepath.Join(config, "snippets.json")
	data := `{"version":1,"snippets":[{"id":"old","name":"Legacy","payload":"x","tags":["ws"]}]}`
	if err := os.WriteFile(legacy, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSnippets(SnippetsDir(config))
	if err != nil || len(got) != 1 || got[0].Name != "Legacy" {
		t.Fatalf("migrated = %#v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(SnippetsDir(config), "old.json")); err != nil {
		t.Fatalf("migrated file: %v", err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy file was removed: %v", err)
	}
}
