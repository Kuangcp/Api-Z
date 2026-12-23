package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/httpclient"
)

// responseFindLimit caps the stored hits; the response lists stay virtualized
// and searching a 600KB response stays interactive.
const responseFindLimit = 500

const (
	findViewRaw = iota
	findViewModel
	findViewAgui
)

// findEntry is one searchable line of the response view that is on screen:
// row is the index in that view's list to scroll to.
type findEntry struct {
	row  int
	text string
}

// closeResponseFind drops the find state and the lines it searched.
func (r *Root) closeResponseFind() {
	r.respFindOpen = false
	r.respFindQuery = ""
	r.respFindLastQuery = ""
	r.respFindEntries = nil
	r.respFindHits = nil
	r.respFindSel = 0
	r.respFindVersion = 0
	r.respFindRowHits = nil
	r.respFindRowSel = -1
}

// updateFindRows maps the hits to the list rows each view draws, for the
// match highlight.
func (r *Root) updateFindRows() {
	if len(r.respFindHits) == 0 {
		r.respFindRowHits = nil
		r.respFindRowSel = -1
		return
	}
	rows := make(map[int]bool, len(r.respFindHits))
	for _, idx := range r.respFindHits {
		if idx >= 0 && idx < len(r.respFindEntries) {
			rows[r.respFindEntries[idx].row] = true
		}
	}
	r.respFindRowHits = rows
	r.respFindRowSel = -1
	if r.respFindSel >= 0 && r.respFindSel < len(r.respFindHits) {
		if idx := r.respFindHits[r.respFindSel]; idx >= 0 && idx < len(r.respFindEntries) {
			r.respFindRowSel = r.respFindEntries[idx].row
		}
	}
}

// findRowStyle is a row's match state for the highlight.
type findRowStyle struct {
	hit     bool
	current bool
}

// findRowState returns the match state of row for renderers that cannot be
// wrapped, such as the AGUI tool card border.
func (r *Root) findRowState(ed *Editor, view, row int) findRowStyle {
	hit, current := r.findRowMatch(ed, view, row)
	return findRowStyle{hit: hit, current: current}
}

// findRowMatch reports whether row of view is a find match, and whether it is
// the current one, for the highlight.
func (r *Root) findRowMatch(ed *Editor, view, row int) (hit, current bool) {
	if r == nil || ed == nil || !r.respFindOpen || r.respFindEditor != ed.ID ||
		r.respFindView != view || strings.TrimSpace(r.respFindQuery) == "" {
		return false, false
	}
	if !r.respFindRowHits[row] {
		return false, false
	}
	return true, row == r.respFindRowSel
}

// findRow draws body over a match highlight: a light accent wash for every
// hit and a stronger one for the current match.
func (r *Root) findRow(c *ui.Context, ed *Editor, view, row int, body func()) {
	hit, current := r.findRowMatch(ed, view, row)
	if !hit {
		body()
		return
	}
	t := c.Theme()
	bg := t.Accent.Alpha(0.10)
	if current {
		bg = t.Accent.Alpha(0.26)
	}
	ui.Row(c).FillWidth().Background(bg).Children(body)
}

func (r *Root) openResponseFind() {
	ed := r.activeEditor()
	if ed == nil {
		r.status = "没有打开的请求"
		return
	}
	if r.respFindOpen && r.respFindEditor == ed.ID && r.respFindHistory == (ed.hist != nil) {
		return
	}
	view, version, ok := r.responseFindSource(ed)
	if !ok {
		r.status = "响应为空，暂无可搜索内容"
		return
	}
	entries := r.buildFindEntries(ed, view)
	if len(entries) == 0 && view == findViewRaw {
		r.status = "响应为空，暂无可搜索内容"
		return
	}
	r.respFindOpen = true
	r.respFindHistory = ed.hist != nil
	r.respFindEditor = ed.ID
	r.respFindView = view
	r.respFindVersion = version
	r.respFindEntries = entries
	r.respFindQuery = ""
	r.respFindLastQuery = "\x00"
	r.respFindHits = nil
	r.respFindSel = 0
}

// responseFindSource reports which view is on screen, a version that changes
// when its content does, and whether there is anything to search.
func (r *Root) responseFindSource(ed *Editor) (int, uint64, bool) {
	if ed.hist != nil {
		switch ed.histStreamMode {
		case 1:
			return findViewModel, uint64(len(ed.histModelLines)), true
		case 2:
			return findViewAgui, uint64(len(ed.histAguiRows)), true
		default:
			return findViewRaw, uint64(len(ed.histLines)), true
		}
	}
	snap := r.session(ed.ID).Snapshot()
	switch ed.StreamMode {
	case 1:
		return findViewModel, snap.ModelVer, true
	case 2:
		return findViewAgui, snap.AguiVer, true
	default:
		if snap.LineCount == 0 {
			return findViewRaw, 0, false
		}
		return findViewRaw, uint64(snap.LineCount), true
	}
}

// buildFindEntries lists what the current view shows, so the search follows
// the Model and AGUI views instead of only the Raw events.
func (r *Root) buildFindEntries(ed *Editor, view int) []findEntry {
	switch view {
	case findViewModel:
		lines := ed.modelLines
		if ed.hist != nil {
			lines = ed.histModelLines
		}
		entries := make([]findEntry, 0, len(lines))
		for i, line := range lines {
			entries = append(entries, findEntry{row: i, text: line})
		}
		return entries
	case findViewAgui:
		rows := ed.aguiRows
		if ed.hist != nil {
			rows = ed.histAguiRows
		}
		entries := make([]findEntry, 0, len(rows))
		for i, row := range rows {
			entries = append(entries, findEntry{row: i, text: aguiRowFindText(row)})
		}
		return entries
	default:
		var text string
		if ed.hist != nil {
			text = strings.Join(ed.histLines, "\n")
		} else {
			text = r.session(ed.ID).CopyText()
		}
		lines := strings.Split(text, "\n")
		entries := make([]findEntry, 0, len(lines))
		for i, line := range lines {
			entries = append(entries, findEntry{row: i, text: line})
		}
		return entries
	}
}

// aguiRowFindText is the text a rendered AGUI row shows, for searching.
func aguiRowFindText(row aguiRow) string {
	m := row.msg
	switch row.kind {
	case httpclient.AguiText:
		return row.text
	case httpclient.AguiToolCall:
		return strings.Join([]string{m.ToolName, m.Args, m.Result, m.Reason, m.UIContent}, "\n")
	case httpclient.AguiInterrupt:
		return strings.Join([]string{m.Text, m.UIContent}, "\n")
	default:
		return m.Text
	}
}

// responseFindBar is the floating find widget at the response area's top
// right: input, match count, previous/next and close.
func (r *Root) responseFindBar(c *ui.Context) {
	t := c.Theme()
	ed := r.editorByID(r.respFindEditor)
	if ed == nil {
		r.closeResponseFind()
		return
	}
	// Follow the view: switching Raw/Model/AGUI while the bar is open
	// re-targets the search instead of leaving it on stale lines.
	if view, version, ok := r.responseFindSource(ed); !ok {
		r.closeResponseFind()
		return
	} else if view != r.respFindView || version != r.respFindVersion {
		r.respFindView = view
		r.respFindVersion = version
		r.respFindEntries = r.buildFindEntries(ed, view)
		r.respFindLastQuery = "\x00"
	}
	ui.Row(c).Absolute().Top(t.Space(1)).Right(t.Space(1.5)).Gap(4).
		AlignItems(ui.Center).Padding(2, 6).Radius(6).
		Background(t.Surface).Border(1, t.Border).Width(t.Space(84)).
		ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind != ui.InputKeyDown || ev.Key != ui.KeyEnter {
				return
			}
			if ev.Mods&ui.Shift != 0 {
				r.stepResponseHit(-1)
			} else {
				r.stepResponseHit(1)
			}
		}).
		Children(func() {
			ui.Icon(c, iconSearch).FontSize(13).TextColor(t.TextMuted)
			input := ui.TextInput(c, &r.respFindQuery).
				Placeholder("搜索响应").Label("搜索响应").
				Height(24).Grow(1).Padding(0, 4)
			// Keep the caret in the find box so Enter always means
			// next/previous rather than activating a focused arrow button.
			input.Focus()
			q := strings.ToLower(strings.TrimSpace(r.respFindQuery))
			if q != r.respFindLastQuery {
				r.respFindLastQuery = q
				r.respFindHits = r.respFindHits[:0]
				if q != "" {
					for i, entry := range r.respFindEntries {
						if strings.Contains(strings.ToLower(entry.text), q) {
							r.respFindHits = append(r.respFindHits, i)
							if len(r.respFindHits) >= responseFindLimit {
								break
							}
						}
					}
				}
				r.respFindSel = 0
				r.updateFindRows()
				if len(r.respFindHits) > 0 {
					r.scrollResponseHit()
				}
			}
			switch {
			case q == "":
				ui.Text(c, "0/0").FontSize(10.5).TextColor(t.TextMuted)
			case len(r.respFindHits) == 0:
				ui.Text(c, "0/0").FontSize(10.5).TextColor(t.Danger)
			default:
				label := fmt.Sprintf("%d/%d", r.respFindSel+1, len(r.respFindHits))
				if len(r.respFindHits) >= responseFindLimit {
					label += "+"
				}
				ui.Text(c, label).FontSize(10.5).TextColor(t.TextMuted)
			}
			if iconButtonPlain(c, iconArrowUp, "上一个匹配").Disabled(len(r.respFindHits) == 0).Clicked() {
				r.stepResponseHit(-1)
			}
			if iconButtonPlain(c, iconArrowDown, "下一个匹配").Disabled(len(r.respFindHits) == 0).Clicked() {
				r.stepResponseHit(1)
			}
			if iconButtonPlain(c, iconX, "关闭搜索").Clicked() {
				r.closeResponseFind()
			}
		})
}

// stepResponseHit moves to the next/previous match, wrapping around, and
// keeps the find bar open as VSCode's find widget does.
func (r *Root) stepResponseHit(delta int) {
	n := len(r.respFindHits)
	if n == 0 {
		return
	}
	i := (r.respFindSel + delta) % n
	if i < 0 {
		i += n
	}
	r.respFindSel = i
	r.updateFindRows()
	r.scrollResponseHit()
	// Keep the caret in the find box, as VSCode's widget does, so Enter and
	// typing continue to work after clicking the arrows.
}

// scrollResponseHit centers the current match in its own view: Raw lines,
// Model lines and AGUI rows each keep the view the user is looking at.
func (r *Root) scrollResponseHit() {
	if r.respFindSel < 0 || r.respFindSel >= len(r.respFindHits) {
		return
	}
	hit := r.respFindHits[r.respFindSel]
	if hit < 0 || hit >= len(r.respFindEntries) {
		return
	}
	row := r.respFindEntries[hit].row
	ed := r.editorByID(r.respFindEditor)
	if ed == nil {
		return
	}
	ed.RespTab = 0
	if ed.hist != nil {
		switch r.respFindView {
		case findViewModel:
			ed.histStreamMode = 1
			ed.histModelList.ScrollTo(row, ui.Center)
		case findViewAgui:
			ed.histStreamMode = 2
			ed.histAguiList.ScrollTo(row, ui.Center)
		default:
			ed.histStreamMode = 0
			ed.histSelectedEvent = -1
			ed.histEventIdx = -1
			ed.histEventEd = nil
			ed.histList.ScrollTo(row, ui.Center)
		}
	} else {
		switch r.respFindView {
		case findViewModel:
			ed.StreamMode = 1
			ed.viewPicked = true
			ed.ModelList.ScrollTo(row, ui.Center)
		case findViewAgui:
			ed.StreamMode = 2
			ed.viewPicked = true
			ed.AguiList.ScrollTo(row, ui.Center)
		default:
			ed.StreamMode = 0
			ed.viewPicked = true
			ed.mcpViewMode = 1
			ed.RawList.ScrollTo(row, ui.Center)
		}
	}
	r.active = r.tabIndex(ed.ID)
	r.selected = ed.ID
	r.touchMRU(ed.ID)
}

func (r *Root) tabIndex(id string) int {
	for i, ed := range r.tabs {
		if ed.ID == id {
			return i
		}
	}
	return r.active
}
