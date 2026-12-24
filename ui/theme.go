package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func resolveTheme(base *ui.Theme, p app.ThemePrefs) *ui.Theme {
	if base == nil {
		base = ui.LightTheme()
	}
	switch p.Mode {
	case 1:
		base = ui.LightTheme()
	case 2:
		base = ui.DarkTheme()
	}
	cp := *base
	applySchemePalette(&cp, schemePaletteFor(p, cp.Dark))
	cp.Font = strings.TrimSpace(p.Font)
	cp.Radius = themeRadius(p)
	accent := strings.TrimSpace(p.Accent)
	if accent == "" || !app.ValidHex(accent) {
		accent = schemeAccentFor(p, cp.Dark)
	}
	if accent == "" || !app.ValidHex(accent) {
		return &cp
	}
	col := ui.Hex(accent)
	cp.Accent = col
	cp.AccentHover = col.Mix(ui.RGB(255, 255, 255), 0.14)
	cp.AccentPressed = col.Mix(ui.RGB(0, 0, 0), 0.16)
	cp.InactiveAccent = col
	cp.AccentText = ui.RGB(255, 255, 255)
	return &cp
}

func (r *Root) applyTheme(c *ui.Context) {
	// MyGo resets the context theme to the desktop's at the start of every
	// frame, so the app theme must be set each frame; only zoom and the
	// native window background need to change with the preference key.
	c.SetTheme(resolveTheme(c.Theme(), r.themePrefs))
	key := fmt.Sprintf("%d|%s|%s|%d|%s|%d", r.themePrefs.Mode, r.themePrefs.Accent,
		r.themePrefs.Font, r.themePrefs.Scale, r.themePrefs.Scheme, r.themePrefs.Radius)
	if key == r.themeKey {
		return
	}
	r.themeKey = key
	c.SetZoom(themeScaleFactor(r.themePrefs.Scale))
	if r.win != nil {
		_ = r.win.SetBackgroundColor(WindowBackgroundColor(r.themePrefs))
	}
}

func (r *Root) saveThemePrefs() {
	accent := strings.TrimSpace(r.accentHex)
	if accent != "" && !app.ValidHex(accent) {
		r.settingsErr = "强调色必须是 #rrggbb"
		return
	}
	r.themePrefs.Accent = accent
	r.themePrefs = app.NormalizeThemePrefs(r.themePrefs)
	if err := app.SaveThemePrefs(r.themePath, r.themePrefs); err != nil {
		r.settingsErr = "保存主题失败: " + err.Error()
		return
	}
	r.settingsErr = ""
	r.themeKey = ""
}

func (r *Root) resetTheme() {
	r.themePrefs.Mode = 0
	r.themePrefs.Accent = ""
	r.themePrefs.Scheme = ""
	r.themePrefs.Radius = 0
	r.themePrefs.CustomLight = app.ThemePalette{}
	r.themePrefs.CustomDark = app.ThemePalette{}
	r.accentHex = ""
	r.paletteLight, r.paletteDark = app.ThemePalette{}, app.ThemePalette{}
	r.paletteLoaded = false
	r.paletteErr = ""
	r.saveThemePrefs()
}

var themeScaleSteps = []int{90, 100, 110, 125}

func (r *Root) treeFontFamily() string { return strings.TrimSpace(r.themePrefs.TreeFont) }

func (r *Root) treeTextSize(base float32) float32 {
	if n := r.themePrefs.TreeFontSize; n > 0 {
		return float32(n)
	}
	return base
}

func (r *Root) treeMethodSize() float32 {
	if n := r.themePrefs.TreeFontSize; n > 0 {
		size := float32(n) - 3
		if size < 8.5 {
			size = 8.5
		}
		return size
	}
	return 9.5
}

func (r *Root) treeMethodWidth() float32 {
	w := r.treeMethodSize() * 3.2
	if w < 32 {
		return 32
	}
	return w
}

func (r *Root) bodyFontFamily(fallback string) string {
	if f := strings.TrimSpace(r.themePrefs.BodyFont); f != "" {
		return f
	}
	return fallback
}

func (r *Root) bodyTextSize(base float32) float32 {
	if n := r.themePrefs.BodyFontSize; n > 0 {
		return float32(n)
	}
	return base
}

func (r *Root) bodyEditorFont() ui.Font {
	return ui.Font{
		Family: strings.TrimSpace(r.themePrefs.BodyFont),
		Size:   r.bodyTextSize(13),
	}
}

func (r *Root) urlFontFamily(fallback string) string {
	if f := strings.TrimSpace(r.themePrefs.URLFont); f != "" {
		return f
	}
	return fallback
}

func (r *Root) urlTextSize(base float32) float32 {
	if n := r.themePrefs.URLFontSize; n > 0 {
		return float32(n)
	}
	return base
}

func (r *Root) wsFontFamily() string {
	if f := strings.TrimSpace(r.themePrefs.WSFont); f != "" {
		return f
	}
	return "monospace"
}

func (r *Root) wsTextSize(base float32) float32 {
	if n := r.themePrefs.WSFontSize; n > 0 {
		return float32(n)
	}
	return base
}

func themeScaleFactor(scale int) float32 {
	if scale <= 0 {
		scale = app.DefaultThemeScale
	}
	return float32(scale) / 100
}

// themeScaleIndex returns the step nearest to scale, so a hand-edited
// theme.json still shows a sensible choice.
func themeScaleIndex(scale int) int {
	if scale <= 0 {
		scale = app.DefaultThemeScale
	}
	best, bestDist := 0, 1<<30
	for i, step := range themeScaleSteps {
		dist := step - scale
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			best, bestDist = i, dist
		}
	}
	return best
}
