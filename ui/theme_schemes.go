package ui

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

type schemePalette struct {
	Background string
	Surface    string
	Border     string
	Text       string
	TextMuted  string
}

// schemePair is a scheme's light and dark palettes, and the accent it
// suggests when the user has not chosen one.
type schemePair struct {
	Light, Dark             schemePalette
	AccentLight, AccentDark string
}

var defaultPalette = schemePair{
	Light: schemePalette{Background: "#f8f8f8", Surface: "#ffffff", Border: "#e3e3e3", Text: "#1f1f1f", TextMuted: "#666666"},
	Dark:  schemePalette{Background: "#1a1a1a", Surface: "#242424", Border: "#343434", Text: "#e6e6e6", TextMuted: "#b4b4b4"},
}

var schemePalettes = map[string]schemePair{
	"": defaultPalette,
	"ocean": {
		Light:       schemePalette{Background: "#edf4fb", Surface: "#ffffff", Border: "#cfe0f0", Text: "#16232e", TextMuted: "#55677a"},
		Dark:        schemePalette{Background: "#0f1822", Surface: "#172433", Border: "#2a3d52", Text: "#e6f0fa", TextMuted: "#9fb2c6"},
		AccentLight: "#0369a1", AccentDark: "#38bdf8",
	},
	"forest": {
		Light:       schemePalette{Background: "#eef5ef", Surface: "#ffffff", Border: "#cfe0d3", Text: "#14251a", TextMuted: "#52685a"},
		Dark:        schemePalette{Background: "#0e1712", Surface: "#16241c", Border: "#2a3e32", Text: "#e2efe6", TextMuted: "#9db2a3"},
		AccentLight: "#15803d", AccentDark: "#4ade80",
	},
	"warm": {
		Light:       schemePalette{Background: "#faf4ec", Surface: "#fffdf9", Border: "#e5d5c2", Text: "#241b12", TextMuted: "#6b5b4a"},
		Dark:        schemePalette{Background: "#1a1410", Surface: "#251d16", Border: "#3b3026", Text: "#f1e7dc", TextMuted: "#b6a695"},
		AccentLight: "#b45309", AccentDark: "#fbbf24",
	},
	"slate": {
		Light:       schemePalette{Background: "#f1f5f9", Surface: "#ffffff", Border: "#dbe3ec", Text: "#0f172a", TextMuted: "#526173"},
		Dark:        schemePalette{Background: "#0f172a", Surface: "#1e293b", Border: "#334155", Text: "#e2e8f0", TextMuted: "#94a3b8"},
		AccentLight: "#4f46e5", AccentDark: "#818cf8",
	},
	"midnight": {
		Light:       schemePalette{Background: "#eef2f7", Surface: "#ffffff", Border: "#d6dfea", Text: "#0b1220", TextMuted: "#52627a"},
		Dark:        schemePalette{Background: "#0b1220", Surface: "#121b2e", Border: "#243049", Text: "#e3ecf8", TextMuted: "#93a4bd"},
		AccentLight: "#0891b2", AccentDark: "#22d3ee",
	},
	"lavender": {
		Light:       schemePalette{Background: "#f5f2fb", Surface: "#ffffff", Border: "#e2d9f3", Text: "#211a2e", TextMuted: "#61556f"},
		Dark:        schemePalette{Background: "#171320", Surface: "#211a2e", Border: "#362c4a", Text: "#ede9f6", TextMuted: "#b0a6c0"},
		AccentLight: "#7c3aed", AccentDark: "#a78bfa",
	},
	"sakura": {
		Light:       schemePalette{Background: "#fdf2f4", Surface: "#ffffff", Border: "#f2d8de", Text: "#2b151c", TextMuted: "#7a5460"},
		Dark:        schemePalette{Background: "#1c1114", Surface: "#291a1f", Border: "#452a31", Text: "#f8e8ec", TextMuted: "#c4a3ac"},
		AccentLight: "#e11d48", AccentDark: "#fb7185",
	},
	"mint": {
		Light:       schemePalette{Background: "#effaf6", Surface: "#ffffff", Border: "#d2eae2", Text: "#10241e", TextMuted: "#527066"},
		Dark:        schemePalette{Background: "#0b1a16", Surface: "#12261f", Border: "#244036", Text: "#dff5ec", TextMuted: "#93b5a8"},
		AccentLight: "#0d9488", AccentDark: "#2dd4bf",
	},
	"contrast": {
		Light:       schemePalette{Background: "#ffffff", Surface: "#ffffff", Border: "#767676", Text: "#000000", TextMuted: "#333333"},
		Dark:        schemePalette{Background: "#000000", Surface: "#0a0a0a", Border: "#949494", Text: "#ffffff", TextMuted: "#cccccc"},
		AccentLight: "#005fcc", AccentDark: "#66b2ff",
	},
}

var schemeOptions = []struct{ key, label string }{
	{"", "默认"}, {"ocean", "海洋"}, {"forest", "森林"}, {"warm", "暖阳"},
	{"slate", "石板"}, {"midnight", "午夜"}, {"lavender", "薰衣草"},
	{"sakura", "樱花"}, {"mint", "薄荷"}, {"contrast", "高对比"},
	{"custom", "自定义"},
}

// schemePaletteFor returns the scheme's palette for the light or dark mode;
// the custom scheme overlays the user's colors on the default palette.
func schemePaletteFor(p app.ThemePrefs, dark bool) schemePalette {
	if p.Scheme == "custom" {
		base, custom := defaultPalette.Light, p.CustomLight
		if dark {
			base, custom = defaultPalette.Dark, p.CustomDark
		}
		return overlayPalette(base, custom)
	}
	pair, ok := schemePalettes[p.Scheme]
	if !ok {
		pair = defaultPalette
	}
	if dark {
		return pair.Dark
	}
	return pair.Light
}

// schemeAccentFor returns the accent a scheme suggests when the user has
// not chosen one.
func schemeAccentFor(p app.ThemePrefs, dark bool) string {
	if p.Scheme == "custom" {
		return ""
	}
	pair, ok := schemePalettes[p.Scheme]
	if !ok {
		return ""
	}
	if dark {
		return pair.AccentDark
	}
	return pair.AccentLight
}

func overlayPalette(base schemePalette, o app.ThemePalette) schemePalette {
	set := func(dst *string, v string) {
		if v = strings.TrimSpace(v); v != "" {
			*dst = v
		}
	}
	set(&base.Background, o.Background)
	set(&base.Surface, o.Surface)
	set(&base.Border, o.Border)
	set(&base.Text, o.Text)
	set(&base.TextMuted, o.TextMuted)
	return base
}

func applySchemePalette(t *ui.Theme, p schemePalette) {
	set := func(dst *ui.Color, hex string) {
		if hex = strings.TrimSpace(hex); hex != "" {
			*dst = ui.Hex(hex)
		}
	}
	set(&t.Background, p.Background)
	set(&t.Surface, p.Surface)
	set(&t.Border, p.Border)
	set(&t.Text, p.Text)
	set(&t.TextMuted, p.TextMuted)
	if p.Surface != "" {
		base := ui.Hex(p.Surface)
		t.SurfaceHover = base.Mix(t.Text, 0.06)
		t.SurfacePressed = base.Mix(t.Text, 0.10)
	}
}

// WindowBackgroundColor is the frameless window's backing color, matching
// the theme scheme and following the system mode when Mode is 0.
func WindowBackgroundColor(p app.ThemePrefs) string {
	light := schemePaletteFor(p, false).Background
	dark := schemePaletteFor(p, true).Background
	switch p.Mode {
	case 1:
		return light
	case 2:
		return dark
	}
	return "light-dark(" + light + ", " + dark + ")"
}

// WindowCornerRadius returns the frameless window's corner radius: the
// theme's radius itself, so the setting's value is the window's.
func WindowCornerRadius(p app.ThemePrefs) int {
	return int(themeRadius(p))
}

// WindowRoundsInView reports whether the platform leaves a frameless
// window's corners square, so that the view clips its root to
// WindowContentRadius and the window is created Transparent for the
// corners to show the desktop. macOS rounds the window natively, and
// Windows 11 rounds it with its own windows.
func WindowRoundsInView() bool { return runtime.GOOS == "linux" }

// WindowContentRadius returns the radius, in DIPs, the view clips the
// window's content to: none where the platform rounds the window itself,
// where the window is maximized or full screen (the desktop fills its
// corners), or with no radius.
func WindowContentRadius(p app.ThemePrefs, maximized, fullScreen bool) float32 {
	if !WindowRoundsInView() || maximized || fullScreen {
		return 0
	}
	return float32(WindowCornerRadius(p))
}

func themeRadius(p app.ThemePrefs) float32 {
	r := p.Radius
	if r < 0 || r > 12 {
		r = 6
	}
	if r == 0 {
		r = 6
	}
	return float32(r)
}
