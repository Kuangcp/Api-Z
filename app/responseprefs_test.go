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
	prefs := ResponsePrefs{ModelPaths: []string{" $.payload.msg ", "", "$.payload.msg", "$.delta"}}
	if err := SaveResponsePrefs(path, prefs); err != nil {
		t.Fatal(err)
	}
	got := LoadResponsePrefs(path)
	want := []string{"$.payload.msg", "$.delta"}
	if len(got.ModelPaths) != len(want) {
		t.Fatalf("prefs = %#v", got)
	}
	for i := range want {
		if got.ModelPaths[i] != want[i] {
			t.Fatalf("prefs = %#v", got)
		}
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadResponsePrefs(path); len(got.ModelPaths) != 0 {
		t.Fatalf("corrupt = %#v", got)
	}
}

func TestResponsePrefsLegacyModelPath(t *testing.T) {
	path := ResponsePrefsPath(t.TempDir())
	if err := os.WriteFile(path, []byte(`{"modelPath":"$.payload.msg"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := LoadResponsePrefs(path)
	if len(got.ModelPaths) != 1 || got.ModelPaths[0] != "$.payload.msg" {
		t.Fatalf("legacy prefs = %#v", got)
	}
}
