package ui

import "github.com/egoist/mygo/ui"

// compactTabs is ui.Tabs with a tighter vertical rhythm: the default tabs
// spend 8 DIP above and below each label, which costs a content row in a
// paned editor. Labels keep their own width, so long strips like the
// request tabs still fit.
func compactTabs(c *ui.Context, selected *int, labels ...string) ui.Element {
	t := c.Theme()
	tabs := ui.TabsBase(c, selected, len(labels))
	list := tabs.List.Gap(t.Space(0.5))
	list.Children(func() {
		for i, label := range labels {
			i, label := i, label
			on := i == *selected
			tab := tabs.Tab(i).Padding(t.Space(1), t.Space(2.5)).Radius(t.Space(1))
			tab.TextColor(t.TextMuted)
			if on {
				tab.TextColor(t.Text).FontWeight(600)
			} else if tab.Hovered() {
				tab.TextColor(t.Text)
			}
			tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if !on {
					return
				}
				in, h := t.Space(1), float32(2)
				p.Fill(ui.Rect{X: r.X + in, Y: r.Y + r.H - h, W: r.W - 2*in, H: h}, t.Accent, h/2)
			})
			tab.Children(func() { ui.Text(c, label).FontSize(12.5).SingleLine() })
		}
	})
	return list
}
