package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (r *Root) touchMRU(id string) {
	if id == "" {
		return
	}
	out := make([]string, 0, len(r.mru)+1)
	out = append(out, id)
	for _, v := range r.mru {
		if v != id {
			out = append(out, v)
		}
	}
	if len(out) > app.MaxRecentRequests {
		out = out[:app.MaxRecentRequests]
	}
	r.mru = out
	r.saveRecentRequests()
}

func (r *Root) loadRecentRequests() {
	ids := app.LoadRecentRequests(r.recentPath)
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := r.tree.Request(id); ok {
			kept = append(kept, id)
		}
	}
	r.mru = kept
	if len(kept) != len(ids) {
		r.saveRecentRequests()
	}
}

func (r *Root) saveRecentRequests() {
	if r.recentPath == "" {
		return
	}
	exists := make(map[string]bool, len(r.tree.Requests))
	for _, req := range r.tree.Requests {
		exists[req.ID] = true
	}
	kept := make([]string, 0, len(r.mru))
	for _, id := range r.mru {
		if exists[id] {
			kept = append(kept, id)
		}
	}
	r.mru = kept
	_ = app.SaveRecentRequests(r.recentPath, r.mru)
}

func (r *Root) removeMRU(id string) {
	out := r.mru[:0]
	for _, v := range r.mru {
		if v != id {
			out = append(out, v)
		}
	}
	r.mru = out
	r.saveRecentRequests()
}

// recentRequests returns the up-to-20 most recently used requests that
// still exist, in MRU order.
func (r *Root) recentRequests() []app.Request {
	out := make([]app.Request, 0, 20)
	for _, id := range r.mru {
		if req, ok := r.tree.Request(id); ok {
			out = append(out, req)
			if len(out) == 20 {
				break
			}
		}
	}
	return out
}

func (r *Root) openRecentOverlay(reverse bool, mods ui.Modifiers) {
	items := r.recentRequests()
	if len(items) == 0 {
		r.status = "暂无最近请求"
		return
	}
	r.recentMods = mods & (ui.Ctrl | ui.Alt | ui.Super)
	r.recentSel = 1
	if reverse || len(items) == 1 {
		r.recentSel = len(items) - 1
	}
	r.recentList.ScrollIntoView(r.recentSel)
	r.recentScroll = true
	r.recentOpen = true
}

func (r *Root) cycleRecent(delta int) {
	items := r.recentRequests()
	if len(items) == 0 {
		r.recentOpen = false
		return
	}
	r.recentSel = (r.recentSel + delta + len(items)) % len(items)
	r.recentList.ScrollIntoView(r.recentSel)
	r.recentScroll = true
}

func (r *Root) openRecentSelection() {
	items := r.recentRequests()
	if r.recentSel < 0 || r.recentSel >= len(items) {
		r.recentOpen = false
		return
	}
	id := items[r.recentSel].ID
	r.recentOpen = false
	r.recentMods = 0
	r.openRequest(id)
	r.focusRequest(id)
}

func (r *Root) recentOverlay(c *ui.Context) {
	if !r.recentOpen {
		return
	}
	t := c.Theme()
	items := r.recentRequests()
	ui.Modal(c, &r.recentOpen, func() {
		// Context.Shortcut ignores chords from outside the modal, so the
		// overlay registers its own window shortcuts while it is visible.
		c.OnWindowShortcut(ui.Ctrl, ui.KeyTab, func() { r.cycleRecent(1) })
		c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { r.cycleRecent(-1) })
		ui.Text(c, "最近请求").FontSize(15).Bold()
		ui.Text(c, "按住 Ctrl+Tab 循环 · Shift+Ctrl+Tab 反向 · 松开 Ctrl 或 Enter 打开 · Esc 关闭").
			FontSize(11).TextColor(t.TextMuted)
		if len(items) == 0 {
			ui.Text(c, "暂无最近请求").FontSize(12).TextColor(t.TextMuted).Padding(8)
			return
		}
		if r.recentSel >= len(items) {
			r.recentSel = len(items) - 1
		}
		if r.recentScroll {
			r.recentList.ScrollIntoView(r.recentSel)
			r.recentScroll = false
		}
		ui.List(c, &r.recentList, len(items), func(i int) {
			req := items[i]
			r.requestResultRow(c, req, i == r.recentSel, func() {
				r.recentSel = i
				r.openRecentSelection()
			})
		}).Height(360)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Clicked() {
				r.recentOpen = false
				r.recentMods = 0
			}
		})
	}).Width(700).Height(500)
}

func (r *Root) requestResultRow(c *ui.Context, req app.Request, selected bool, onClick func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label(req.Method+" "+req.Name).Justify(ui.Start).
		Padding(4, 8).Radius(5)
	if selected {
		btn.Background(t.Accent.Alpha(0.16))
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, req.Method).FontSize(10).Bold().TextColor(methodColor(c, req.Method)).Width(44)
		ui.Column(c).Grow(1).Children(func() {
			ui.Text(c, req.Name).FontSize(12.5).SingleLine()
			ui.Text(c, req.URL).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		})
	})
	if btn.Clicked() {
		onClick()
	}
}

func requestMatchesGlobalSearch(req app.Request, q string) bool {
	if q == "" {
		return false
	}
	if strings.Contains(strings.ToLower(req.Name), q) ||
		strings.Contains(strings.ToLower(req.URL), q) ||
		strings.Contains(strings.ToLower(req.Method), q) {
		return true
	}
	// Params and Body are intentionally searched too, so debugging can find
	// a request by a payload field or query value.
	return strings.Contains(strings.ToLower(req.ParamsText), q) ||
		strings.Contains(strings.ToLower(req.BodyText), q)
}

// globalSearchCollectionRow renders one chip per collection under the search
// input. No active chip means "all collections"; clicking the active chip
// again clears the scope.
func (r *Root) globalSearchCollectionRow(c *ui.Context) {
	cols := r.sortedCollections()
	if len(cols) == 0 {
		return
	}
	t := c.Theme()
	valid := false
	for _, col := range cols {
		if col.ID == r.globalCollection {
			valid = true
			break
		}
	}
	if !valid {
		r.globalCollection = ""
	}
	ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
		for _, col := range cols {
			col := col
			active := col.ID == r.globalCollection
			btn := ui.ButtonBase(c).Label("搜索范围 "+col.Name).Padding(3, 10).Radius(6)
			if active {
				btn.Background(t.Accent.Alpha(0.16))
			} else if btn.Hovered() {
				btn.Background(t.SurfaceHover)
			}
			btn.Children(func() {
				txt := ui.Text(c, col.Name).FontSize(11.5).SingleLine().
					MaxWidth(140).Tooltip(col.Name)
				if active {
					txt.TextColor(t.Accent).Bold()
				} else {
					txt.TextColor(t.TextMuted)
				}
			})
			if btn.Clicked() {
				if active {
					r.globalCollection = ""
				} else {
					r.globalCollection = col.ID
				}
			}
		}
		ui.Text(c, "点击集合名限定范围 · 再次点击取消").
			FontSize(10.5).TextColor(t.TextMuted).Padding(0, 6)
	})
}

// globalSearchRequests collects results for q, honouring the collection
// scope. An empty query lists the recent requests inside the scope.
func (r *Root) globalSearchRequests(q string) []app.Request {
	inScope := func(req app.Request) bool {
		return r.globalCollection == "" || req.CollectionID == r.globalCollection
	}
	matches := make([]app.Request, 0, 64)
	if q == "" {
		for _, id := range r.mru {
			req, ok := r.tree.Request(id)
			if !ok || !inScope(req) {
				continue
			}
			matches = append(matches, req)
			if len(matches) >= app.MaxRecentRequests {
				break
			}
		}
		return matches
	}
	for _, req := range r.tree.Requests {
		if inScope(req) && requestMatchesGlobalSearch(req, q) {
			matches = append(matches, req)
		}
		if len(matches) >= 100 {
			break
		}
	}
	return matches
}

// globalSearchMatches returns the results for the input's text as it
// stands, which OnTextKey sees ahead of the bound query.
func (r *Root) globalSearchMatches(text string) []app.Request {
	return r.globalSearchRequests(strings.ToLower(strings.TrimSpace(text)))
}

// moveGlobalSelection moves the chosen result by delta, clamped to what
// text matches, and keeps it in view.
func (r *Root) moveGlobalSelection(text string, delta int) {
	matches := r.globalSearchMatches(text)
	if len(matches) == 0 {
		r.globalSel = 0
		return
	}
	sel := r.globalSel + delta
	if sel < 0 {
		sel = 0
	}
	if sel >= len(matches) {
		sel = len(matches) - 1
	}
	r.globalSel = sel
	r.globalList.ScrollIntoView(sel)
}

// openGlobalSelection opens the chosen result of the global search.
func (r *Root) openGlobalSelection(text string) {
	matches := r.globalSearchMatches(text)
	if r.globalSel < 0 || r.globalSel >= len(matches) {
		return
	}
	r.openGlobalMatch(matches[r.globalSel])
}

func (r *Root) openGlobalMatch(req app.Request) {
	r.searchOpen = false
	r.openRequest(req.ID)
	r.revealRequestInTree(req.ID)
}

func (r *Root) globalSearch(c *ui.Context) {
	if !r.searchOpen {
		return
	}
	ui.Modal(c, &r.searchOpen, func() {
		t := c.Theme()
		input := ui.TextInput(c, &r.globalQuery).Placeholder("请求名 / URL / 方法 / Params / Body").AutoFocus()
		// The arrows choose a result and Enter opens it without leaving the
		// input; the pointer still clicks a row, as before.
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyUp:
				r.moveGlobalSelection(k.Text(), -1)
				return true
			case ui.KeyDown:
				r.moveGlobalSelection(k.Text(), 1)
				return true
			case ui.KeyEnter:
				r.openGlobalSelection(k.Text())
				return true
			}
			return false
		})
		r.globalSearchCollectionRow(c)
		q := strings.ToLower(strings.TrimSpace(r.globalQuery))
		matches := r.globalSearchRequests(q)
		// A changed query or scope starts again from the first match.
		key := q + "\x00" + r.globalCollection
		if key != r.globalSelKey {
			r.globalSelKey = key
			r.globalSel = 0
			r.globalList.ScrollIntoView(0)
		}
		if len(matches) == 0 {
			r.globalSel = 0
		} else if r.globalSel >= len(matches) {
			r.globalSel = len(matches) - 1
		}
		label := fmt.Sprintf("%d 个结果", len(matches))
		if q == "" {
			label = fmt.Sprintf("最近请求（%d / %d）", len(matches), app.MaxRecentRequests)
		}
		if r.globalCollection != "" {
			if col, ok := r.tree.Collection(r.globalCollection); ok {
				label = fmt.Sprintf("%s · %s", col.Name, label)
			}
		}
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		if len(matches) == 0 {
			msg := "没有匹配的请求"
			if q == "" {
				msg = "暂无最近请求"
			}
			ui.Text(c, msg).FontSize(12).TextColor(t.TextMuted).Padding(8)
		} else {
			ui.List(c, &r.globalList, len(matches), func(i int) {
				req := matches[i]
				r.requestResultRow(c, req, i == r.globalSel, func() {
					r.globalSel = i
					r.openGlobalMatch(req)
				})
			}).Height(380)
		}
	}).Width(760)
}
