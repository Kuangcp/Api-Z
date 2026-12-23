package app

import (
	"os"
	"testing"
)

func TestResponsePrefsRoundTrip(t *testing.T) {
	path := ResponsePrefsPath(t.TempDir())
	if got := LoadResponsePrefs(path); len(got.ModelPaths) != 0 {
		t.Fatalf("missing file = %#v", got)
	}
	prefs := ResponsePrefs{ModelPaths: []ResponseModelPath{
		{Name: " 内容 ", Path: " $.payload.msg "},
		{Name: "空", Path: "  "},
		{Name: "dup", Path: "$.payload.msg"},
		{Name: "增量", Path: "$.delta"},
	}}
	if err := SaveResponsePrefs(path, prefs); err != nil {
		t.Fatal(err)
	}
	got := LoadResponsePrefs(path)
	if len(got.ModelPaths) != 2 {
		t.Fatalf("prefs = %#v", got)
	}
	if got.ModelPaths[0].Name != "内容" || got.ModelPaths[0].Path != "$.payload.msg" {
		t.Fatalf("first entry = %#v", got.ModelPaths[0])
	}
	if got.ModelPaths[1].Name != "增量" || got.ModelPaths[1].Path != "$.delta" {
		t.Fatalf("second entry = %#v", got.ModelPaths[1])
	}
	if paths := got.Paths(); len(paths) != 2 || paths[0] != "$.payload.msg" || paths[1] != "$.delta" {
		t.Fatalf("paths = %v", paths)
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadResponsePrefs(path); len(got.ModelPaths) != 0 {
		t.Fatalf("corrupt = %#v", got)
	}
}

func TestResponsePrefsLegacyForms(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(ResponsePrefsPath(dir), []byte(`{"modelPath":"$.payload.msg"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := LoadResponsePrefs(ResponsePrefsPath(dir))
	if len(got.ModelPaths) != 1 || got.ModelPaths[0].Path != "$.payload.msg" || got.ModelPaths[0].Name != "" {
		t.Fatalf("legacy single = %#v", got)
	}
	// The multiple-path form before names used plain strings.
	dir = t.TempDir()
	if err := os.WriteFile(ResponsePrefsPath(dir), []byte(`{"modelPaths":["$.a","$.b"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got = LoadResponsePrefs(ResponsePrefsPath(dir))
	if len(got.ModelPaths) != 2 || got.ModelPaths[1].Path != "$.b" {
		t.Fatalf("legacy list = %#v", got)
	}
}
