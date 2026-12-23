package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (r *Root) openResponseFind() {
	ed := r.activeEditor()
	if ed == nil {
		r.status = "没有打开的请求"
		return
	}
	r.respFindHistory = ed.hist != nil
	text := ""
	if ed.hist != nil {
		text = strings.TrimSuffix(ed.hist.Body, "\n")
	} else {
		text = r.session(ed.ID).CopyText()
	}
	if text == "" {
		r.status = "响应为空，暂无可搜索内容"
		return
	}
	r.respFindOpen = true
	r.respFindQuery = ""
	r.respFindLastQuery = "\x00"
	r.respFindLines = strings.Split(text, "\n")
	r.respFindHits = nil
	r.respFindSel = 0
	r.respFindEditor = ed.ID
	r.respFindList = ui.ListState{}
}

func (r *Root) responseFind(c *ui.Context) {
	if !r.respFindOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.respFindOpen, func() {
		ui.Text(c, "搜索响应").FontSize(15).Bold()
		input := ui.TextInput(c, &r.respFindQuery).
			Placeholder("搜索 Raw/响应正文；Enter 跳到第一个结果").AutoFocus()
		q := strings.ToLower(strings.TrimSpace(r.respFindQuery))
		if q != r.respFindLastQuery {
			r.respFindLastQuery = q
			r.respFindHits = r.respFindHits[:0]
			if q != "" {
				for i, line := range r.respFindLines {
					if strings.Contains(strings.ToLower(line), q) {
						r.respFindHits = append(r.respFindHits, i)
						if len(r.respFindHits) >= 500 {
							break
						}
					}
				}
			}
		}
		if q == "" {
			ui.Text(c, "输入关键字搜索当前响应正文。").FontSize(11).TextColor(t.TextMuted)
		} else {
			label := fmt.Sprintf("%d 处匹配", len(r.respFindHits))
			if len(r.respFindHits) == 500 {
				label += "（上限）"
			}
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		}
		if len(r.respFindHits) == 0 {
			if q != "" {
				ui.Text(c, "没有匹配内容").FontSize(12).TextColor(t.TextMuted).Padding(8)
			}
		} else {
			ui.List(c, &r.respFindList, len(r.respFindHits), func(i int) {
				lineNo := r.respFindHits[i]
				line := r.respFindLines[lineNo]
				btn := ui.ButtonBase(c).Label(fmt.Sprintf("第 %d 行", lineNo+1)).
					Justify(ui.Start).Padding(3, 6).Radius(4)
				if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
				btn.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", lineNo+1)).Font("monospace").
						FontSize(10.5).TextColor(t.TextMuted).Width(58)
					ui.Text(c, clipLine(line, 600)).Font("monospace").FontSize(11).
						SingleLine().Grow(1)
				})
				if btn.Clicked() {
					r.jumpResponseLine(lineNo)
				}
			}).Height(360)
			if input.Submitted() {
				r.jumpResponseLine(r.respFindHits[0])
			}
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Clicked() {
				r.respFindOpen = false
			}
		})
	}).Width(820).Height(560)
}

func (r *Root) jumpResponseLine(line int) {
	ed := r.editorByID(r.respFindEditor)
	if ed != nil {
		ed.RespTab = 0
		if r.respFindHistory {
			ed.histStreamMode = 0
			ed.histSelectedEvent = -1
			ed.histEventIdx = -1
			ed.histEventEd = nil
			ed.histList.ScrollTo(line, ui.Center)
		} else {
			ed.StreamMode = 0
			ed.viewPicked = true
			ed.mcpViewMode = 1
			ed.RawList.ScrollTo(line, ui.Center)
		}
		r.active = r.tabIndex(ed.ID)
		r.selected = ed.ID
		r.touchMRU(ed.ID)
	}
	r.respFindOpen = false
}

func (r *Root) tabIndex(id string) int {
	for i, ed := range r.tabs {
		if ed.ID == id {
			return i
		}
	}
	return r.active
}
