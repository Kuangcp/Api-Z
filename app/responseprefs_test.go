package app

import (
	"os"
	"testing"
)

func TestResponsePrefsRoundTrip(t *testing.T) {
	path := ResponsePrefsPath(t.TempDir())
	if got := LoadResponsePrefs(path); got.ModelPath != "" {
		t.Fatalf("missing file = %#v", got)
	}
	if err := SaveResponsePrefs(path, ResponsePrefs{ModelPath: " $.payload.msg "}); err != nil {
		t.Fatal(err)
	}
	if got := LoadResponsePrefs(path); got.ModelPath != "$.payload.msg" {
		t.Fatalf("prefs = %#v", got)
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadResponsePrefs(path); got.ModelPath != "" {
		t.Fatalf("corrupt = %#v", got)
	}
}
