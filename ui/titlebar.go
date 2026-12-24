package ui

import "github.com/egoist/mygo/ui"

// titleWindow is the window control surface the title bar's traffic lights
// need; *mygo.Window implements it.
type titleWindow interface {
	Minimize()
	IsMaximized() bool
	ToggleMaximize()
	Close()
}

// 窗口控制画成三颗圆点（黄=最小化、青绿=最大化/还原、红=关闭），悬停时中央浮出
// 同色系深色图标；颜色取柔和的红绿灯配色，亮暗主题都清楚。
var (
	windowDotMinimize = ui.Hex("#e9b836")
	windowDotMaximize = ui.Hex("#2fa88f")
	windowDotClose    = ui.Hex("#e45b62")
	windowInkMinimize = ui.Hex("#6b4c00")
	windowInkMaximize = ui.Hex("#0b4a3f")
	windowInkClose    = ui.Hex("#5a1620")
)

// windowDotSize 是圆点直径；按钮比它大一圈，留出点按的命中区域。
const windowDotSize float32 = 12

type windowGlyph int

const (
	windowGlyphMinimize windowGlyph = iota
	windowGlyphMaximize
	windowGlyphRestore
	windowGlyphClose
)

// titleBar is the frameless window's top strip over the main column: drag
// anywhere on it, double-click to maximize. The sidebar starts at the window
// top, so this row doubles as the first row of the request side.
//
// 左侧是应用图标与环境切换，中间是命令面板入口，右侧是应用操作与三颗红绿灯。
func (r *Root) titleBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(titleBarHeight).FillWidth().Padding(0, 8, 0, 12).Gap(8).
		AlignItems(ui.Center).DragWindow().Background(t.Surface).Children(func() {
		if r.sidebarHidden {
			if iconButtonPlain(c, iconSidebar, "显示侧栏").Clicked() {
				r.sidebarHidden = false
			}
		}
		r.envMenu(c)
		ui.Row(c).Grow(1).Justify(ui.Center).Children(func() {
			r.paletteEntry(c)
		})
		if iconButtonPlain(c, iconTerminal, "从剪贴板导入 cURL").Clicked() {
			r.importCurlFromClipboard(c)
		}
		if iconButtonPlain(c, iconSettings, "设置").Clicked() {
			r.settingsOpen = true
		}
		// 应用操作与窗口控制之间留一点空白，避免误点关闭。
		ui.Box(c).Width(6)
		if r.win != nil {
			r.windowButtons(c)
		}
	})
}

// paletteEntry is the command-palette entry in the title bar: a narrow
// trigger (not a text field) that opens the global search overlay.
func (r *Root) paletteEntry(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label("搜索请求").Height(titleBarHeight-4).Width(t.Space(75)).
		Padding(0, t.Space(2.5)).Radius(t.Space(1.5)).
		Border(1, t.Border).Background(t.Background)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted)
		ui.Text(c, "搜索请求").FontSize(12).TextColor(t.TextMuted).SingleLine().Grow(1)
		ui.Text(c, r.keymap["search"]).FontSize(11).TextColor(t.TextMuted)
	})
	if b.Clicked() {
		r.searchOpen = true
		r.globalQuery = ""
		r.globalCollection = ""
		r.globalSel = 0
		r.globalSelKey = ""
	}
}

// windowButtons draws the minimize/maximize/close traffic lights; the
// caller leaves the gap in front of them.
func (r *Root) windowButtons(c *ui.Context) {
	maximized := r.win.IsMaximized()
	actions := []struct {
		dot, ink ui.Color
		glyph    windowGlyph
		label    string
		run      func()
	}{
		{windowDotMinimize, windowInkMinimize, windowGlyphMinimize, "最小化", r.win.Minimize},
		{windowDotMaximize, windowInkMaximize, windowGlyphMaximize, "最大化", r.win.ToggleMaximize},
		{windowDotClose, windowInkClose, windowGlyphClose, "关闭窗口", r.win.Close},
	}
	if maximized {
		actions[1].glyph, actions[1].label = windowGlyphRestore, "还原"
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		for _, act := range actions {
			act := act
			trafficLightButton(c, act.dot, act.ink, act.glyph, act.label, act.run)
		}
	})
}

// trafficLightButton draws one of the window's traffic lights: a colored
// dot, its glyph shown while the pointer rests on it, that runs run as it
// is clicked. Settings reuses the red one as its in-modal close button.
func trafficLightButton(c *ui.Context, dot, ink ui.Color, glyph windowGlyph, label string, run func()) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(label).
		Width(20).Height(20).Justify(ui.Center).AlignItems(ui.Center)
	if run != nil && b.Clicked() {
		run()
	}
	return b.DrawOver(func(p *ui.Painter, rect ui.Rect) {
		cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
		size := windowDotSize
		if b.Hovered() {
			size *= 1.25
		}
		p.Fill(ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, dot, size/2)
		if b.Hovered() {
			paintWindowGlyph(p, glyph, cx, cy, ink)
		}
	})
}

// paintWindowGlyph draws the symbol inside a dot at 6 DIP, small enough to
// stay readable on the 12 DIP circle.
func paintWindowGlyph(p *ui.Painter, glyph windowGlyph, cx, cy float32, ink ui.Color) {
	const size, stroke = 6.0, 1.2
	switch glyph {
	case windowGlyphMinimize:
		p.Line(cx-size/2, cy, cx+size/2, cy, stroke, ink)
	case windowGlyphMaximize:
		p.Stroke(ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, ink, 1, stroke)
	case windowGlyphRestore:
		p.Stroke(ui.Rect{X: cx - size/2, Y: cy - size/2 + 1.5, W: size - 1.5, H: size - 1.5}, ink, 0.5, stroke)
		p.Line(cx-size/2+1.5, cy-size/2, cx+size/2, cy-size/2, stroke, ink)
		p.Line(cx+size/2, cy-size/2, cx+size/2, cy+size/2-1.5, stroke, ink)
	case windowGlyphClose:
		var cross ui.Path
		cross.MoveTo(cx-size/2, cy-size/2).LineTo(cx+size/2, cy+size/2).
			MoveTo(cx+size/2, cy-size/2).LineTo(cx-size/2, cy+size/2)
		p.StrokePath(&cross, stroke, ink)
	}
}
