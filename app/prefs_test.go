package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestThemePrefsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := ThemePath(dir)
	p := ThemePrefs{Mode: 2, Accent: "#22c55e", Font: "Noto Sans CJK SC", Scale: 110,
		TreeFont: "Inter", TreeFontSize: 12, BodyFont: "JetBrains Mono", BodyFontSize: 14,
		URLFont: "IBM Plex Mono", URLFontSize: 15,
		WSFont: "Fira Code", WSFontSize: 15, SoftwareRender: true}
	if err := SaveThemePrefs(path, p); err != nil {
		t.Fatal(err)
	}
	got := LoadThemePrefs(path)
	if got != p {
		t.Fatalf("got %#v", got)
	}
	if n := NormalizeThemePrefs(ThemePrefs{Scale: 10}); n.Scale != MinThemeScale {
		t.Fatalf("low scale = %d", n.Scale)
	}
	if n := NormalizeThemePrefs(ThemePrefs{Scale: 500, Font: "  "}); n.Scale != MaxThemeScale || n.Font != "" {
		t.Fatalf("high scale = %#v", n)
	}
	if n := NormalizeThemePrefs(ThemePrefs{TreeFontSize: 99, BodyFontSize: -1, URLFontSize: 99, WSFontSize: 99,
		TreeFont: "  ", URLFont: "  ", WSFont: "  "}); n.TreeFontSize != 0 || n.BodyFontSize != 0 ||
		n.URLFontSize != 0 || n.WSFontSize != 0 || n.TreeFont != "" || n.URLFont != "" || n.WSFont != "" {
		t.Fatalf("font normalize = %#v", n)
	}
	if err := SaveThemePrefs(path, ThemePrefs{Scale: 500}); err != nil {
		t.Fatal(err)
	}
	if got := LoadThemePrefs(path); got.Scale != MaxThemeScale {
		t.Fatalf("clamped scale = %d", got.Scale)
	}
	if err := SaveThemePrefs(path, ThemePrefs{Mode: 1, Accent: "red"}); err == nil {
		t.Fatal("invalid accent accepted")
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadThemePrefs(path); got.Mode != 0 || got.Accent != "" || got.Scale != DefaultThemeScale {
		t.Fatalf("corrupt prefs = %#v", got)
	}
	if !ValidHex("#a1B2c3") || ValidHex("#xyzxyz") || ValidHex("a1b2c3") {
		t.Fatal("ValidHex")
	}
}

func TestThemeCustomPalettePrefs(t *testing.T) {
	path := ThemePath(t.TempDir())
	p := ThemePrefs{Scheme: "custom",
		CustomLight: ThemePalette{Background: " #AABBCC ", Surface: "#ffffff", Border: "nope"},
		CustomDark:  ThemePalette{Text: "#112233"}}
	if err := SaveThemePrefs(path, p); err != nil {
		t.Fatal(err)
	}
	got := LoadThemePrefs(path)
	want := ThemePalette{Background: "#aabbcc", Surface: "#ffffff"}
	if got.Scheme != "custom" || got.CustomLight != want || got.CustomDark.Text != "#112233" {
		t.Fatalf("custom prefs = %#v", got)
	}
	if n := NormalizeThemePrefs(ThemePrefs{Scheme: "bogus"}); n.Scheme != "" {
		t.Fatalf("unknown scheme = %q", n.Scheme)
	}
	for _, scheme := range []string{"slate", "midnight", "lavender", "sakura", "mint", "contrast"} {
		if n := NormalizeThemePrefs(ThemePrefs{Scheme: scheme}); n.Scheme != scheme {
			t.Fatalf("scheme %q normalized to %q", scheme, n.Scheme)
		}
	}
}

func TestKeymapPrefsRoundTrip(t *testing.T) {
	path := KeymapPath(t.TempDir())
	in := KeymapPrefs{"search": "Ctrl+Shift+K"}
	if err := SaveKeymap(path, in); err != nil {
		t.Fatal(err)
	}
	got := LoadKeymap(path)
	if got["search"] != "Ctrl+Shift+K" {
		t.Fatalf("got %#v", got)
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

func TestRecentRequestsRoundTrip(t *testing.T) {
	path := RecentPath(t.TempDir())
	var ids []string
	for i := 0; i < 60; i++ {
		ids = append(ids, fmt.Sprintf("r%02d", i))
	}
	ids = append(ids, "r00", "")
	if err := SaveRecentRequests(path, ids); err != nil {
		t.Fatal(err)
	}
	got := LoadRecentRequests(path)
	if len(got) != MaxRecentRequests || got[0] != "r00" || got[len(got)-1] != "r49" {
		t.Fatalf("recent = %#v", got)
	}
}
