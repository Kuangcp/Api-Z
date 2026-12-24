package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"api-z/app"
	"api-z/httpclient"
)

func (ed *Editor) responsePane(c *ui.Context) {
	if ed.hist != nil {
		ed.historyPane(c)
		return
	}
	if ed.isWS() {
		ed.wsResponsePane(c)
		return
	}
	sess := ed.root.session(ed.ID)
	snap := sess.Snapshot()
	if snap.Done && snap.Status > 0 {
		ed.root.status = fmt.Sprintf("%s %d · %dms · %s", ed.Method, snap.Status, snap.DurationMS, app.FormatBytes(snap.Bytes))
	}

	if snap.AguiVer != ed.aguiVer {
		ed.aguiVer = snap.AguiVer
		ed.refreshAguiRows(sess.AguiSnapshot())
	}
	if ed.aguiFocusPending && ed.aguiFocus != "" {
		for i, row := range ed.aguiRows {
			if row.msg.ToolCallID == ed.aguiFocus {
				ed.AguiList.ScrollTo(i, ui.Center)
				ed.aguiFocusPending = false
				break
			}
		}
	}
	if snap.ModelVer != ed.modelVer {
		text := sess.ModelText()
		ed.modelVer = snap.ModelVer
		ed.modelLines = strings.Split(text, "\n")
	}
	if ed.jsonEd != nil {
		ed.jsonEd.Font = ed.root.bodyEditorFont()
	}
	if ed.jsonSource != "" && ed.jsonSource != snap.SpoolPath {
		ed.jsonOpen = false
		ed.jsonEd = nil
		ed.jsonSource = ""
	}
	isMCP := mcpRequestIsMCP(ed)
	ed.updateAssertionResults(sess, snap)
	if !isMCP {
		ed.autoSelectSSEView(sess, snap)
		ed.maybeAutoOpenJSON(sess, snap)
	}

	ui.Column(c).Fill().Children(func() {
		ed.responseToolbar(c, sess, snap)
		ed.responseTabs(c, sess, snap)
		switch ed.RespTab {
		case 1:
			spec, sent := sess.Spec()
			var requestHeaders []string
			if sent {
				requestHeaders = requestHeaderLines(spec)
			}
			ed.responseHeaders(c, requestHeaders, snap.Headers)
			return
		case 2:
			ed.responseRequest(c, sess)
			return
		case 3:
			ed.assertionResultsView(c)
			return
		}
		if isMCP {
			if ed.mcpViewMode == 0 {
				ed.mcpResponseView(c, sess, snap)
			} else {
				ed.rawView(c, sess, snap)
			}
			return
		}
		if ed.StreamMode == 0 && ed.jsonOpen && ed.jsonEd != nil {
			if ed.jsonTreeMode == 1 {
				ed.jsonTreeView(c, sess, snap)
			} else {
				editor.View(c, ed.jsonEd).Grow(1).FillWidth()
			}
			return
		}
		mode := ed.StreamMode
		if !app.IsSSEContentType(snap.ContentType) {
			mode = 0
		}
		switch mode {
		case 0:
			ed.rawView(c, sess, snap)
		case 1:
			ed.modelView(c, snap)
		case 2:
			ed.aguiView(c, snap)
		case 3:
			ed.runView(c, snap)
		}
	})
}

func (ed *Editor) responseToolbar(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	t := c.Theme()
	ui.Row(c).Padding(4, 8).Gap(10).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		statusColor := t.TextMuted
		statusText := "未发送"
		if snap.Failed {
			statusColor = t.Danger
			statusText = "失败"
		} else if snap.Status > 0 {
			statusText = fmt.Sprintf("%d %s", snap.Status, snap.StatusText)
			if snap.Status >= 400 {
				statusColor = t.Danger
			} else if snap.Status >= 300 {
				statusColor = t.Warning
			} else {
				statusColor = t.Success
			}
		} else if snap.Running {
			statusText = "请求中…"
		}
		ui.Text(c, statusText).FontSize(12).Bold().TextColor(statusColor)
		if snap.DurationMS > 0 {
			ui.Text(c, fmt.Sprintf("%dms", snap.DurationMS)).FontSize(11).TextColor(t.TextMuted)
		}
		if snap.Bytes > 0 {
			ui.Text(c, app.FormatBytes(snap.Bytes)).FontSize(11).TextColor(t.TextMuted)
		}
		if snap.UploadTotal > 0 {
			ui.Text(c, fmt.Sprintf("↑ %s / %s", app.FormatBytes(snap.UploadBytes), app.FormatBytes(snap.UploadTotal))).
				FontSize(11).TextColor(t.TextMuted)
		}
		if summary := ed.assertionSummary(); summary != "" {
			ui.Text(c, summary).FontSize(11).Bold().TextColor(assertionResultColor(t, ed.assertionsAllPass()))
		}
		if snap.Cancelled {
			ui.Text(c, "已取消").FontSize(11).TextColor(t.Warning)
		}
		if snap.IsSSE {
			metrics := []string{fmt.Sprintf("Event %d", snap.Events)}
			if snap.TTFTMS > 0 {
				metrics = append(metrics, fmt.Sprintf("TTFT %dms", snap.TTFTMS))
			}
			if snap.TPOTMS > 0 {
				metrics = append(metrics, fmt.Sprintf("TPOT %dms", snap.TPOTMS))
			}
			if text := usageText(snap.Usage); text != "" {
				metrics = append(metrics, text)
			}
			line := ui.Text(c, strings.Join(metrics, " · ")).FontSize(11).TextColor(t.TextMuted).SingleLine()
			if tip := usageTooltip(snap.Usage); tip != "" {
				line.Tooltip(tip)
			}
			if est, ok := ed.estimateCost(snap.Model, snap.Usage); ok {
				ui.Text(c, app.FormatCost(est.TotalCost, est.Currency)).FontSize(11).
					TextColor(t.TextMuted).Tooltip(costTooltip(est))
			}
		}
		if snap.Truncated {
			ui.Text(c, "已截断显示").FontSize(11).TextColor(t.Warning)
		}
		ui.Box(c).Grow(1)
		ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
			if !mcpRequestIsMCP(ed) {
				iconMenuButtonPlain(c, iconPlay, "Fixture", func(m *ui.Menu) {
					if snap.Running {
						m.Item("请求运行中，稍后可录制/回放").Disabled(true)
						return
					}
					if snap.Done && snap.IsSSE {
						if m.Item("保存当前响应为 Fixture").Chosen() {
							if _, err := ed.saveResponseFixture(sess); err != nil {
								c.Toast("保存 Fixture 失败: " + err.Error())
							} else {
								c.Toast("已保存 Fixture")
							}
						}
					} else {
						m.Item("当前响应不可录制（需完成的 SSE）").Disabled(true)
					}
					m.Separator()
					list, err := app.ListFixtures(ed.root.paths)
					if err != nil || len(list) == 0 {
						m.Item("暂无 Fixture").Disabled(true)
						return
					}
					for i, fx := range list {
						if i >= 10 {
							break
						}
						if m.Item("回放 " + fx.Name).Chosen() {
							ed.replayFixture(fx)
						}
					}
				})
			}
			iconMenuButtonPlain(c, iconHistory, "历史", func(m *ui.Menu) {
				list, err := ed.root.store.ListExchanges(ed.ID, 10)
				clear := m.Item("清空历史")
				if snap.Running || err != nil || len(list) == 0 {
					clear.Disabled(true)
				}
				if clear.Chosen() {
					ed.root.beginClearHistory(ed.ID, ed.Name)
				}
				m.Separator()
				if err != nil || len(list) == 0 {
					m.Item("暂无历史").Disabled(true)
					return
				}
				for _, e := range list {
					label := fmt.Sprintf("%s  %d  %s", time.UnixMilli(e.SavedAt).Format("01-02 15:04"), e.Status, app.FormatBytes(e.SizeBytes))
					if m.Item(label).Chosen() {
						ed.openHistory(e.HARPath)
					}
				}
			})
			if iconButtonPlain(c, iconCopy, "复制").Clicked() {
				if app.IsSSEContentType(snap.ContentType) && ed.StreamMode == 1 {
					c.WriteClipboard(sess.ModelText())
					c.Toast("已复制 Model 文本")
				} else {
					c.WriteClipboard(sess.CopyText())
					c.Toast("已复制响应正文")
				}
			}
		})
		if snap.Error != "" {
			ui.Text(c, snap.Error).FontSize(11).TextColor(t.Danger).SingleLine().MaxWidth(360).
				Tooltip(snap.Error)
		}
	})
}

// responseViewSelect is the Raw/Model/AGUI picker in the response toolbar:
// it follows the 12.5px tabs beside it instead of the default form select,
// and its popup rows are smaller than the widget's own.
func responseViewSelect(c *ui.Context, cur *string, modes []string, label string) bool {
	t := c.Theme()
	sel := ui.SelectBase(c, cur)
	trigger := sel.Trigger
	// Select sets a 140px min-width of its own; clear it so the compact
	// width takes effect.
	trigger.Label(label).MinWidth(0).Width(76).Height(22).MarginY(t.Space(0.5)).
		Padding(0, t.Space(1.5)).Radius(t.Space(1)).Gap(t.Space(1.5)).
		Background(t.Surface).Border(1, t.Border).
		Justify(ui.SpaceBetween).AlignItems(ui.Center)
	if trigger.Hovered() {
		trigger.Background(t.SurfaceHover)
	}
	trigger.Children(func() {
		ui.Text(c, *cur).FontSize(12.5).SingleLine()
		ui.Icon(c, iconChevronDown).FontSize(12).TextColor(t.TextMuted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(t.Space(0.75)).Background(t.Surface).Border(1, t.Border).
			Radius(t.Space(1.5))
		for _, m := range modes {
			item := sel.Item(m).Padding(t.Space(0.75), t.Space(1.75)).Radius(t.Space(1))
			if item.Highlighted() {
				item.Background(t.Accent.Alpha(0.14))
			}
			item.Children(func() { ui.Text(c, m).FontSize(12).SingleLine() })
		}
	})
	return trigger.Changed()
}

func (ed *Editor) responseTabs(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	ui.Row(c).Gap(8).PaddingEnd(8).AlignItems(ui.Center).Children(func() {
		compactTabs(c, &ed.RespTab, "Body", "Headers", "Request", "断言")
		ui.Spacer(c)
		if ed.RespTab == 0 {
			if mcpRequestIsMCP(ed) {
				ui.Segmented(c, &ed.mcpViewMode, "MCP", "Raw").Label("MCP 响应视图")
			} else {
				canJSON := snap.Done && !snap.IsSSE && app.IsJSONContentType(snap.ContentType)
				modelSSE := app.IsSSEContentType(snap.ContentType) && ed.StreamMode == 1
				if canJSON || modelSSE {
					label := "JSON"
					if modelSSE {
						label = "Markdown"
					}
					on := (canJSON && ed.jsonOpen) || (modelSSE && ed.modelMarkdown)
					if iconToggleButton(c, iconFormat, label, on).Clicked() {
						if modelSSE {
							ed.toggleModelMarkdown()
						} else {
							ed.toggleJSON(sess, snap)
						}
					}
				}
				if ed.jsonOpen && canJSON {
					ui.Segmented(c, &ed.jsonTreeMode, "文本", "树").Label("JSON 视图")
				}
				if app.IsSSEContentType(snap.ContentType) {
					modes := []string{"Raw", "Model", "AGUI"}
					if snap.ThreadID != "" || (snap.RunID != "" && !strings.HasPrefix(snap.RunID, "pending:")) {
						modes = append(modes, "Run")
					}
					mode := ed.StreamMode
					if mode < 0 || mode >= len(modes) {
						mode = 0
						ed.StreamMode = 0
					}
					cur := modes[mode]
					if responseViewSelect(c, &cur, modes, "响应视图") {
						ed.viewPicked = true
						for i, name := range modes {
							if name == cur {
								ed.StreamMode = i
							}
						}
					}
				}
			}
		}
	})
}

func (ed *Editor) openHistory(path string) {
	resp, err := app.ReadHARResponse(path)
	if err != nil {
		ed.root.err = "读取历史失败: " + err.Error()
		return
	}
	ed.hist = &resp
	if ed.root != nil {
		ed.root.closeResponseFind()
	}
	if ed.RespTab > 2 {
		ed.RespTab = 0
	}
	body := strings.TrimSuffix(resp.Body, "\n")
	if body == "" {
		ed.histLines = []string{"（正文未保存，或超过 64MiB）"}
	} else {
		ed.histLines = strings.Split(body, "\n")
	}
	ed.histJSON = false
	ed.histJSONEd = nil
	ed.histStreamMode = 0
	ed.histSelectedEvent = -1
	ed.histEventIdx = -1
	ed.histEventEd = nil
	ed.histEvents = nil
	ed.histLineEvent = nil
	ed.histModelLines = nil
	ed.histUsage = httpclient.TokenUsage{}
	ed.histModel = app.ModelFromBody([]byte(resp.RequestBody))
	ed.histAguiRows = nil
	ed.histRunID = resp.RunID
	ed.histRunRows = nil
	ed.histRunSteps = nil
	ed.aguiFocus = ""
	ed.aguiFocusPending = false
	ed.histAguiFocusPending = false
	if resp.RunID != "" && ed.root != nil && ed.root.store != nil {
		ed.histRunRows, _ = ed.root.store.ListExchangesByRun(resp.RunID)
		ed.histRunSteps, _ = ed.root.store.ListRunSteps(resp.RunID)
	}
	if resp.IsSSE && body != "" {
		ed.parseHistorySSE()
	}
	ed.root.status = fmt.Sprintf("历史 %d · %dms · %s", resp.Status, resp.DurationMS, app.FormatBytes(resp.SizeBytes))
}

func (ed *Editor) historyPane(c *ui.Context) {
	t := c.Theme()
	resp := ed.hist
	if ed.histAguiFocusPending && ed.aguiFocus != "" {
		for i, row := range ed.histAguiRows {
			if row.msg.ToolCallID == ed.aguiFocus {
				ed.histAguiList.ScrollTo(i, ui.Center)
				ed.histAguiFocusPending = false
				break
			}
		}
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(4, 8).Gap(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, "历史").FontSize(12).Bold().TextColor(t.Warning)
			ui.Text(c, fmt.Sprintf("%d %s", resp.Status, resp.StatusText)).FontSize(12)
			if resp.Cancelled {
				ui.Text(c, "已取消").FontSize(11).TextColor(t.Warning)
			}
			ui.Text(c, fmt.Sprintf("%dms", resp.DurationMS)).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, app.FormatBytes(resp.SizeBytes)).FontSize(11).TextColor(t.TextMuted)
			if resp.IsSSE {
				ui.Text(c, fmt.Sprintf("Event %d", resp.EventCount)).FontSize(11).TextColor(t.TextMuted)
			}
			if resp.TTFTMS > 0 {
				ui.Text(c, fmt.Sprintf("TTFT %dms", resp.TTFTMS)).FontSize(11).TextColor(t.TextMuted)
			}
			if resp.TPOTMS > 0 {
				ui.Text(c, fmt.Sprintf("TPOT %dms", resp.TPOTMS)).FontSize(11).TextColor(t.TextMuted)
			}
			if text := usageText(ed.histUsage); text != "" {
				ui.Text(c, text).FontSize(11).TextColor(t.TextMuted).Tooltip(usageTooltip(ed.histUsage))
			}
			if est, ok := ed.estimateCost(ed.histModel, ed.histUsage); ok {
				ui.Text(c, app.FormatCost(est.TotalCost, est.Currency)).FontSize(11).
					TextColor(t.TextMuted).Tooltip(costTooltip(est))
			}
			if resp.IsSSE {
				modes := []string{"Raw", "Model", "AGUI"}
				if ed.histRunID != "" {
					modes = append(modes, "Run")
				}
				mode := ed.histStreamMode
				if mode < 0 || mode >= len(modes) {
					mode = 0
					ed.histStreamMode = 0
				}
				cur := modes[mode]
				if responseViewSelect(c, &cur, modes, "历史响应视图") {
					for i, name := range modes {
						if name == cur {
							ed.histStreamMode = i
						}
					}
				}
			}
			ui.Box(c).Grow(1)
			if iconButton(c, iconCopy, "复制").Clicked() {
				if ed.histStreamMode == 1 {
					c.WriteClipboard(strings.Join(ed.histModelLines, "\n"))
					c.Toast("已复制历史 Model 文本")
				} else {
					c.WriteClipboard(resp.Body)
					c.Toast("已复制历史正文")
				}
			}
			if ui.Button(c, "返回实时").Clicked() {
				ed.hist = nil
				ed.histLines = nil
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			compactTabs(c, &ed.RespTab, "Body", "Headers", "Request", "断言")
			ui.Spacer(c)
			if ed.RespTab == 0 && (ed.histStreamMode == 0 || ed.histStreamMode == 1) {
				markdownMode := ed.histStreamMode == 1
				label := "JSON"
				if markdownMode {
					label = "Markdown"
				}
				on := ed.histJSON && !markdownMode || ed.histModelMarkdown
				if iconToggleButton(c, iconFormat, label, on).Clicked() {
					if markdownMode {
						ed.histModelMarkdown = !ed.histModelMarkdown
						ed.histModelMdRows = nil
					} else {
						if ed.histJSONEd == nil {
							raw := resp.Body
							var buf bytes.Buffer
							if err := json.Indent(&buf, []byte(raw), "", "  "); err == nil {
								raw = buf.String()
							}
							b := editor.NewBuffer(raw)
							b.SetLanguage(editor.LanguageFor("response.json"))
							ed.histJSONEd = &editor.State{Buffer: b, ReadOnly: true, GutterDigits: gutterDigits}
						}
						ed.histJSON = !ed.histJSON
					}
				}
			}
		})
		if ed.RespTab == 1 {
			ed.responseHeaders(c, resp.RequestHeaders, resp.Headers)
			return
		}
		if ed.RespTab == 2 {
			ed.historyRequest(c, resp)
			return
		}
		if ed.histJSON && ed.histJSONEd != nil && ed.histStreamMode == 0 {
			ed.histJSONEd.Font = ed.root.bodyEditorFont()
			editor.View(c, ed.histJSONEd).Grow(1).FillWidth()
			return
		}
		switch ed.histStreamMode {
		case 1:
			if ed.histModelMarkdown {
				if ed.histModelMdRows == nil {
					ed.histModelMdRows = splitMarkdown(strings.Join(ed.histModelLines, "\n"), aguiChunkSize)
				}
				ui.List(c, &ed.histModelList, len(ed.histModelMdRows), func(i int) {
					ed.root.findRow(c, ed, findViewModel, i, func() {
						ui.Column(c).MaxWidth(920).Children(func() {
							markdown.View(c, ed.histModelMdRows[i], &ed.md)
						})
					})
				}).Grow(1).Padding(10, 12)
				break
			}
			ui.List(c, &ed.histModelList, len(ed.histModelLines), func(i int) {
				ed.root.findRow(c, ed, findViewModel, i, func() {
					line := ed.histModelLines[i]
					if line == "" {
						line = " "
					}
					if ed.ResponseWrap {
						ui.Text(c, clipLine(line, 4096)).Font(ed.root.bodyFontFamily("monospace")).
							FontSize(ed.root.bodyTextSize(12)).Wrap()
						return
					}
					clip := ed.responseLineClip(c, 4096)
					panResponseRow(c, ed.respPanX, func() {
						ui.Text(c, clipLine(line, clip)).Font(ed.root.bodyFontFamily("monospace")).
							FontSize(ed.root.bodyTextSize(12)).SingleLine()
					})
				})
			}).Grow(1).Selectable().HandleInput(func(ev ui.InputEvent) bool { return shiftWheelPan(ev, &ed.respPanX) })
		case 2:
			ui.List(c, &ed.histAguiList, len(ed.histAguiRows), func(i int) {
				ed.root.findRow(c, ed, findViewAgui, i, func() {
					ed.aguiRow(c, ed.histAguiRows[i], false, ed.root.findRowState(ed, findViewAgui, i))
				})
			}).Grow(1).Padding(10, 12).Gap(10)
		case 3:
			ed.histRunView(c)
		default:
			ed.historyRawView(c, resp)
		}
	})
}

func (ed *Editor) historyRawView(c *ui.Context, resp *app.HARResponse) {
	n := len(ed.histLines)
	list := func() {
		ui.List(c, &ed.histList, n, func(i int) {
			ed.root.findRow(c, ed, findViewRaw, i, func() {
				line := ed.histLines[i]
				event := -1
				if resp.IsSSE && i < len(ed.histLineEvent) {
					event = ed.histLineEvent[i]
				}
				if event >= 0 {
					selected := event == ed.histSelectedEvent
					ed.sseEventRow(c, line, event, selected, ed.respPanX, func() {
						if ed.histSelectedEvent == event {
							ed.histSelectedEvent = -1
							ed.histEventIdx = -1
							ed.histEventEd = nil
						} else {
							ed.histSelectedEvent = event
							ed.histEventIdx = -1
							ed.histEventEd = nil
						}
					})
					return
				}
				if line == "" {
					line = " "
				}
				if ed.ResponseWrap {
					ui.Text(c, clipLine(line, 4096)).Font(ed.root.bodyFontFamily("monospace")).
						FontSize(ed.root.bodyTextSize(12)).Wrap()
					return
				}
				clip := ed.responseLineClip(c, 4096)
				panResponseRow(c, ed.respPanX, func() {
					ui.Text(c, clipLine(line, clip)).Font(ed.root.bodyFontFamily("monospace")).
						FontSize(ed.root.bodyTextSize(12)).SingleLine()
				})
			})
		}).Grow(1).Selectable().HandleInput(func(ev ui.InputEvent) bool { return shiftWheelPan(ev, &ed.respPanX) })
	}
	if resp.IsSSE && ed.histSelectedEvent >= 0 {
		ed.ensureHistEventEditor()
	}
	if resp.IsSSE && ed.histSelectedEvent >= 0 {
		ui.SplitVerticalPercent(c, &ed.histEventSplit, list, func() {
			ed.histEventPanel(c)
		}).Grow(1)
	} else {
		list()
	}
}

func (ed *Editor) toggleJSON(sess *app.Session, snap app.SessionSnapshot) {
	if ed.jsonOpen {
		ed.jsonOpen = false
		return
	}
	ed.openJSON(sess, snap)
}

func (ed *Editor) openJSON(sess *app.Session, snap app.SessionSnapshot) {
	raw := sess.CopyText()
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err == nil {
		raw = buf.String()
	}
	b := editor.NewBuffer(raw)
	b.SetLanguage(editor.LanguageFor("response.json"))
	ed.jsonEd = &editor.State{Buffer: b, ReadOnly: true, Font: ed.root.bodyEditorFont(), GutterDigits: gutterDigits}
	ed.jsonSource = snap.SpoolPath
	ed.jsonTreeSource = ""
	ed.jsonTreeRoot = nil
	ed.jsonTreeRows = nil
	ed.jsonTreeLoading = false
	ed.jsonTreeLoadingSource = ""
	ed.jsonTreeError = ""
	ed.jsonOpen = true
}

// maybeAutoOpenJSON shows formatted JSON once per response when the server
// declared a JSON content type. A manual toggle afterwards is respected.
func (ed *Editor) maybeAutoOpenJSON(sess *app.Session, snap app.SessionSnapshot) {
	if !snap.Done || snap.IsSSE || snap.Binary || !app.IsJSONContentType(snap.ContentType) {
		return
	}
	if ed.jsonAutoSource == snap.SpoolPath {
		return
	}
	ed.jsonAutoSource = snap.SpoolPath
	ed.openJSON(sess, snap)
}

// respPanWidth is the wide canvas line-based response views lay rows out
// on, so Shift+wheel can reveal text past the viewport without wrapping.
const respPanWidth = 40000

// shiftWheelPan turns Shift+wheel into a horizontal pan of the response
// content. Plain wheel returns false so vertical scrolling still works.
func shiftWheelPan(ev ui.InputEvent, x *float32) bool {
	if ev.Kind != ui.InputScroll || ev.Mods&ui.Shift == 0 || ev.DX != 0 || ev.DY == 0 {
		return false
	}
	*x += ev.DY * 3
	if *x < 0 {
		*x = 0
	}
	if *x > respPanWidth-400 {
		*x = respPanWidth - 400
	}
	return true
}

func panResponseRow(c *ui.Context, pan float32, body func()) {
	ui.Row(c).Width(respPanWidth).Translate(-pan, 0).Children(body)
}

// responseLineClip limits a single-line row to the text its pane can show,
// plus what the horizontal pan has revealed. Shaping the rest never reaches
// the screen, but costs a frame: a fast scrollbar drag mounts dozens of
// rows, and a 4 KB cap made each one a large text layout.
func (ed *Editor) responseLineClip(c *ui.Context, max int) int {
	w, _ := c.Size()
	return responseClipLen(w-ed.root.sidebarWidth, ed.respPanX, max)
}

func responseClipLen(pane, pan float32, max int) int {
	pane -= 16
	if pane < 320 {
		pane = 320
	}
	// 7 DIPs per monospace cell at the default 12 DIP body size.
	n := int((pane+pan)/7) + 8
	if n < 128 {
		n = 128
	}
	if n > max {
		n = max
	}
	return n
}

func (ed *Editor) rawView(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	t := c.Theme()
	if snap.Binary {
		ed.binaryView(c, snap)
		return
	}
	n := snap.LineCount
	if snap.IsSSE && ed.SelectedEvent >= snap.Events {
		ed.SelectedEvent = -1
		ed.eventIdx = -1
		ed.eventEd = nil
	}
	if snap.IsSSE && ed.SelectedEvent >= 0 {
		ed.ensureEventEditor(sess, ed.SelectedEvent)
	}
	if snap.Running {
		ed.RawList.FollowEnd = true
	}
	ui.Column(c).Grow(1).Children(func() {
		list := func() {
			ui.List(c, &ed.RawList, n, func(i int) {
				ed.root.findRow(c, ed, findViewRaw, i, func() {
					line := sess.Line(i)
					if line == "" {
						line = " "
					}
					event := -1
					if snap.IsSSE {
						event = sess.LineEvent(i)
					}
					if event >= 0 {
						ed.sseEventRow(c, line, event, event == ed.SelectedEvent, ed.respPanX, func() {
							if ed.SelectedEvent == event {
								ed.SelectedEvent = -1
								ed.eventIdx = -1
								ed.eventEd = nil
							} else {
								ed.SelectedEvent = event
								ed.eventIdx = -1
								ed.eventEd = nil
							}
						})
						return
					}
					if ed.ResponseWrap {
						ui.Text(c, clipLine(line, 4096)).Font(ed.root.bodyFontFamily("monospace")).
							FontSize(ed.root.bodyTextSize(12)).Wrap()
						return
					}
					clip := ed.responseLineClip(c, 4096)
					panResponseRow(c, ed.respPanX, func() {
						ui.Text(c, clipLine(line, clip)).Font(ed.root.bodyFontFamily("monospace")).
							FontSize(ed.root.bodyTextSize(12)).SingleLine()
					})
				})
			}).Grow(1).Selectable().HandleInput(func(ev ui.InputEvent) bool { return shiftWheelPan(ev, &ed.respPanX) }).Children(func() {
				if n == 0 {
					msg := "等待响应…"
					if snap.Done {
						msg = "响应为空"
					}
					ui.Text(c, msg).Padding(12).TextColor(t.TextMuted)
				}
			})
		}
		if snap.IsSSE && ed.SelectedEvent >= 0 {
			ui.SplitVerticalPercent(c, &ed.EventSplit, list, func() {
				ed.sseEventPanel(c, sess, snap)
			}).Grow(1)
		} else {
			list()
		}
	})
}

// sseLine renders one SSE display line with a small muted timestamp. The
// transport's "data:" prefix is not shown; the payload keeps normal size.
func (ed *Editor) sseLine(c *ui.Context, line string) {
	t := c.Theme()
	family := ed.root.bodyFontFamily("monospace")
	size := ed.root.bodyTextSize(12)
	ts, rest := splitSSETimestamp(line)
	if ts != "" {
		ui.Text(c, ts).Font(family).FontSize(size - 1).TextColor(t.TextMuted)
		ui.Box(c).Width(4)
	}
	switch {
	case rest == "":
		ui.Text(c, " ").Font(family).FontSize(size)
	case strings.HasPrefix(rest, "data:"):
		payload := strings.TrimPrefix(rest, "data:")
		payload = strings.TrimPrefix(payload, " ")
		text := ui.Text(c, clipLine(payload, 4096)).Font(family).FontSize(size)
		if ed.ResponseWrap {
			text.Wrap().Grow(1)
		} else {
			text.SingleLine()
		}
	default:
		text := ui.Text(c, clipLine(rest, 4096)).Font(family).FontSize(size)
		if ed.ResponseWrap {
			text.Wrap().Grow(1)
		} else {
			text.SingleLine()
		}
	}
}

func splitSSETimestamp(line string) (string, string) {
	if len(line) < 13 {
		return "", line
	}
	for i := 0; i < 12; i++ {
		ch := line[i]
		switch i {
		case 2, 5:
			if ch != ':' {
				return "", line
			}
		case 8:
			if ch != '.' {
				return "", line
			}
		default:
			if ch < '0' || ch > '9' {
				return "", line
			}
		}
	}
	if line[12] != ' ' {
		return "", line
	}
	return line[:12], line[13:]
}

func (ed *Editor) ensureEventEditor(sess *app.Session, idx int) {
	if ed.eventIdx == idx {
		return
	}
	ed.eventIdx = idx
	ed.eventEd = nil
	ev, ok := sess.Event(idx)
	if !ok {
		return
	}
	raw := strings.TrimSpace(ev.Data)
	if raw == "" || !json.Valid([]byte(raw)) {
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return
	}
	b := editor.NewBuffer(buf.String())
	b.SetLanguage(editor.LanguageFor("response.json"))
	ed.eventEd = &editor.State{Buffer: b, ReadOnly: true, Font: ed.root.bodyEditorFont(), GutterDigits: gutterDigits}
}

func (ed *Editor) sseEventPanel(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	t := c.Theme()
	// The list runs first: clicking another row or closing the panel changes
	// the selection in this same frame.
	if ed.SelectedEvent < 0 {
		ui.Column(c).Fill()
		return
	}
	ev, ok := sess.Event(ed.SelectedEvent)
	if !ok {
		ui.Column(c).Fill()
		return
	}
	raw := strings.TrimSpace(ev.Data)
	label := "SSE payload"
	if ed.eventEd != nil {
		label = "JSON payload"
	}
	ui.Column(c).Fill().Padding(6).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf("Event #%d", ed.SelectedEvent+1)).FontSize(11.5).Bold()
			if !ev.At.IsZero() {
				ui.Text(c, ev.At.Format("15:04:05.000")).Font("monospace").FontSize(11).
					TextColor(t.TextMuted)
			}
			ui.Spacer(c)
			if iconButtonPlain(c, iconCopy, "复制 payload").Clicked() {
				c.WriteClipboard(raw)
				c.Toast("已复制 payload")
			}
			if iconButtonPlain(c, iconX, "关闭预览").Clicked() {
				ed.SelectedEvent = -1
				ed.eventIdx = -1
				ed.eventEd = nil
			}
		})
		if ed.eventEd != nil {
			ed.eventEd.Font = ed.root.bodyEditorFont()
			editor.View(c, ed.eventEd).Grow(1).FillWidth()
			return
		}
		ui.Text(c, clipLine(raw, 8192)).Font("monospace").FontSize(11)
	})
}

func (ed *Editor) modelView(c *ui.Context, snap app.SessionSnapshot) {
	t := c.Theme()
	if len(ed.modelLines) == 0 {
		ui.Text(c, "没有可提取的模型文本（SSE 的 JSON delta；可在 设置 → 响应 → SSE 配置提取路径）").Padding(12).TextColor(t.TextMuted)
		return
	}
	if ed.modelMarkdown {
		ed.syncModelMarkdownRows()
		if len(ed.modelMdRows) > 0 {
			last := len(ed.modelMdRows) - 1
			ui.List(c, &ed.ModelList, len(ed.modelMdRows), func(i int) {
				ed.root.findRow(c, ed, findViewModel, i, func() {
					chunk := ed.modelMdRows[i]
					ui.Column(c).MaxWidth(920).Children(func() {
						if snap.Running && i == last {
							markdown.Stream(c, chunk, &ed.md)
						} else {
							markdown.View(c, chunk, &ed.md)
						}
					})
				})
			}).Grow(1).Padding(10, 12)
		}
		return
	}
	if snap.Running {
		ed.ModelList.FollowEnd = true
	}
	ui.List(c, &ed.ModelList, len(ed.modelLines), func(i int) {
		ed.root.findRow(c, ed, findViewModel, i, func() {
			line := ed.modelLines[i]
			if line == "" {
				line = " "
			}
			if ed.ResponseWrap {
				ui.Text(c, clipLine(line, 4096)).Font(ed.root.bodyFontFamily("monospace")).
					FontSize(ed.root.bodyTextSize(12)).Wrap()
				return
			}
			clip := ed.responseLineClip(c, 4096)
			panResponseRow(c, ed.respPanX, func() {
				ui.Text(c, clipLine(line, clip)).Font(ed.root.bodyFontFamily("monospace")).
					FontSize(ed.root.bodyTextSize(12)).SingleLine()
			})
		})
	}).Grow(1).Selectable().HandleInput(func(ev ui.InputEvent) bool { return shiftWheelPan(ev, &ed.respPanX) })
}

// syncModelMarkdownRows rechunks the Model text for Markdown rendering only
// when the model version moved, so no frame re-splits a 600KB reply.
func (ed *Editor) syncModelMarkdownRows() {
	if ed.modelMdVer == ed.modelVer && ed.modelMdRows != nil {
		return
	}
	ed.modelMdRows = splitMarkdown(strings.Join(ed.modelLines, "\n"), aguiChunkSize)
	ed.modelMdVer = ed.modelVer
}

// toggleModelMarkdown switches the Model view between plain text and
// rendered Markdown, dropping the cached chunks when it turns off.
func (ed *Editor) toggleModelMarkdown() {
	ed.modelMarkdown = !ed.modelMarkdown
	if !ed.modelMarkdown {
		ed.modelMdRows = nil
	}
}

func (ed *Editor) aguiView(c *ui.Context, snap app.SessionSnapshot) {
	t := c.Theme()
	if len(ed.aguiRows) == 0 {
		ui.Text(c, "没有可识别的流事件（AG-UI，或 OpenAI Chat/Responses 的 SSE）").Padding(12).TextColor(t.TextMuted)
		return
	}
	if snap.Running {
		ed.AguiList.FollowEnd = true
	}
	ui.List(c, &ed.AguiList, len(ed.aguiRows), func(i int) {
		ed.root.findRow(c, ed, findViewAgui, i, func() {
			ed.aguiRow(c, ed.aguiRows[i], snap.Running, ed.root.findRowState(ed, findViewAgui, i))
		})
	}).Grow(1).Padding(10, 12).Gap(10)
}

// aguiChunkSize bounds one Markdown block. A 600 KB reply split at 8 KB
// still shaped an 8 KB paragraph on every streaming frame; 1 KB keeps the
// visible tail small enough for the 16 ms budget.
const aguiChunkSize = 1024

// buildAguiRows flattens a finished run for the history view. Live runs use
// refreshAguiRows, which only re-splits the growing tail.
func buildAguiRows(snap httpclient.AguiSnapshot) []aguiRow {
	rows, _ := buildAguiRowsSpans(snap)
	return rows
}

func buildAguiRowsSpans(snap httpclient.AguiSnapshot) ([]aguiRow, []aguiMsgSpan) {
	rows := make([]aguiRow, 0, len(snap.Messages))
	spans := make([]aguiMsgSpan, 0, len(snap.Messages))
	for _, m := range snap.Messages {
		spans = append(spans, appendAguiMessageRows(&rows, m))
	}
	return rows, spans
}

func appendAguiMessageRows(rows *[]aguiRow, m httpclient.AguiMessage) aguiMsgSpan {
	span := aguiMsgSpan{key: aguiKeyOf(m), start: len(*rows), textLen: len(m.Text)}
	if m.Kind != httpclient.AguiText {
		*rows = append(*rows, aguiRow{kind: m.Kind, msg: m, first: true, last: true})
		span.count = 1
		return span
	}
	chunks := splitMarkdown(m.Text, aguiChunkSize)
	for i, chunk := range chunks {
		row := aguiRow{kind: m.Kind, msg: m, text: chunk, first: i == 0, last: i == len(chunks)-1}
		if i == 0 {
			row.role = m.Role
		}
		*rows = append(*rows, row)
	}
	span.count = len(chunks)
	return span
}

func aguiKeyOf(m httpclient.AguiMessage) aguiMsgKey {
	return aguiMsgKey{kind: m.Kind, id: m.ID, role: m.Role}
}

// refreshAguiRows folds a new snapshot into the rows. The common case is
// one text message growing at the end: keep every finished chunk, re-split
// the partial tail plus the appended bytes, and update the message fields
// on its rows. Anything else (a replaced text, an earlier message changed,
// messages removed) rebuilds, which is safe because it is rare.
func (ed *Editor) refreshAguiRows(snap httpclient.AguiSnapshot) {
	prev := ed.agui
	cur := snap.Messages
	if len(ed.aguiSpans) == len(prev.Messages) {
		changed := -1
		for i := 0; i < len(prev.Messages) && i < len(cur); i++ {
			if prev.Messages[i] != cur[i] || ed.aguiSpans[i].key != aguiKeyOf(cur[i]) {
				changed = i
				break
			}
		}
		switch {
		case changed == -1 && len(cur) == len(prev.Messages):
			ed.agui = snap
			return
		case changed == -1 && len(cur) > len(prev.Messages):
			for _, m := range cur[len(prev.Messages):] {
				ed.aguiSpans = append(ed.aguiSpans, appendAguiMessageRows(&ed.aguiRows, m))
			}
			ed.agui = snap
			return
		case changed == len(cur)-1 && changed == len(prev.Messages)-1:
			old, now := prev.Messages[changed], cur[changed]
			if old.Kind == now.Kind && old.ID == now.ID && old.Role == now.Role {
				if now.Kind == httpclient.AguiText && strings.HasPrefix(now.Text, old.Text) {
					ed.appendAguiTail(&ed.aguiSpans[changed], now)
					ed.agui = snap
					return
				}
				if now.Kind != httpclient.AguiText {
					span := &ed.aguiSpans[changed]
					for i := span.start; i < span.start+span.count; i++ {
						ed.aguiRows[i].msg = now
					}
					ed.agui = snap
					return
				}
			}
		}
	}
	ed.aguiRows, ed.aguiSpans = buildAguiRowsSpans(snap)
	ed.agui = snap
}

func (ed *Editor) appendAguiTail(span *aguiMsgSpan, m httpclient.AguiMessage) {
	start := span.start
	tail := ""
	if span.count > 0 {
		last := start + span.count - 1
		tail = ed.aguiRows[last].text
		ed.aguiRows = ed.aguiRows[:last]
	}
	if span.textLen <= len(m.Text) {
		tail += m.Text[span.textLen:]
	}
	chunks := splitMarkdown(tail, aguiChunkSize)
	for i, chunk := range chunks {
		row := aguiRow{
			kind:  m.Kind,
			msg:   m,
			text:  chunk,
			first: span.count <= 1 && i == 0,
			last:  i == len(chunks)-1,
		}
		if row.first {
			row.role = m.Role
		}
		ed.aguiRows = append(ed.aguiRows, row)
	}
	span.count = len(ed.aguiRows) - start
	span.textLen = len(m.Text)
	for i := start; i < start+span.count; i++ {
		ed.aguiRows[i].msg = m
	}
}

// splitMarkdown chunks Markdown for rendering without breaking a table
// across views: blocks are packed up to n bytes, and a table longer than n is
// split by rows with its header and separator repeated in every chunk, so no
// chunk starts with naked table rows that would render as literal pipes.
func splitMarkdown(s string, n int) []string {
	if len(s) <= n {
		return []string{s}
	}
	lines := splitLinesKeepEnds(s)
	var out []string
	var buf strings.Builder
	flush := func() {
		if strings.TrimSpace(buf.String()) != "" {
			out = append(out, buf.String())
		}
		buf.Reset()
	}
	for i := 0; i < len(lines); {
		if end, closing, ok := markdownFenceAt(lines, i); ok {
			flush()
			out = append(out, splitMarkdownFence(lines[i:end], closing != "", n)...)
			i = end
			continue
		}
		if end, ok := markdownTableEnd(lines, i); ok {
			flush()
			out = append(out, splitMarkdownTable(lines[i:end], n)...)
			i = end
			continue
		}
		line := lines[i]
		if len(line) > n {
			flush()
			out = append(out, splitText(line, n)...)
			i++
			continue
		}
		if buf.Len() > 0 && buf.Len()+len(line) > n {
			flush()
		}
		buf.WriteString(line)
		i++
	}
	flush()
	return out
}

// splitLinesKeepEnds splits s into lines that keep their trailing newline.
func splitLinesKeepEnds(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

// markdownFenceAt reports whether lines[i] opens a fenced code block, where
// the block ends (after the closing fence, or at the end while still open)
// and the closing fence line when there is one.
func markdownFenceAt(lines []string, i int) (int, string, bool) {
	ch, count, ok := markdownFenceMarker(lines[i])
	if !ok {
		return 0, "", false
	}
	for j := i + 1; j < len(lines); j++ {
		if markdownFenceCloses(lines[j], ch, count) {
			return j + 1, lines[j], true
		}
	}
	return len(lines), "", true
}

// markdownFenceMarker reports the fence character and run length of an
// opening (or closing) ``` / ~~~ line.
func markdownFenceMarker(line string) (byte, int, bool) {
	t := strings.TrimLeft(line, " \t")
	if len(t) < 3 {
		return 0, 0, false
	}
	ch := t[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(t) && t[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// markdownFenceCloses reports a closing fence line for the given marker.
func markdownFenceCloses(line string, ch byte, n int) bool {
	t := strings.TrimSpace(line)
	if len(t) < n {
		return false
	}
	for k := 0; k < n; k++ {
		if t[k] != ch {
			return false
		}
	}
	return strings.TrimSpace(t[n:]) == ""
}

// splitMarkdownFence splits a fenced code block, repeating the opening fence
// (and the closing one when the block has it) in every chunk, so a chunk
// never starts with naked code lines that would render as prose.
func splitMarkdownFence(block []string, closed bool, n int) []string {
	opening := block[0]
	body := block[1:]
	closing := ""
	if closed && len(body) > 0 {
		closing = body[len(body)-1]
		body = body[:len(body)-1]
	}
	total := len(opening) + len(closing)
	for _, line := range body {
		total += len(line)
	}
	if total <= n || len(body) == 0 {
		return []string{strings.Join(block, "")}
	}
	out := make([]string, 0, total/n+2)
	emit := func(cur string) {
		out = append(out, cur+closing)
	}
	var buf strings.Builder
	buf.WriteString(opening)
	for _, line := range body {
		if len(line) > n {
			if buf.Len() > len(opening) {
				emit(buf.String())
				buf.Reset()
				buf.WriteString(opening)
			}
			for _, part := range splitText(line, n) {
				out = append(out, opening+part+closing)
			}
			continue
		}
		if buf.Len() > len(opening) && buf.Len()+len(line)+len(closing) > n {
			emit(buf.String())
			buf.Reset()
			buf.WriteString(opening)
		}
		buf.WriteString(line)
	}
	if buf.Len() > len(opening) {
		emit(buf.String())
	}
	return out
}

// markdownTableEnd reports where the table starting at lines[i] ends, when
// lines[i] is a header row followed by the |---| separator.
func markdownTableEnd(lines []string, i int) (int, bool) {
	head := strings.TrimSpace(lines[i])
	if !strings.HasPrefix(head, "|") || i+1 >= len(lines) || !isMarkdownTableDelimiter(lines[i+1]) {
		return 0, false
	}
	j := i + 2
	for j < len(lines) {
		row := strings.TrimSpace(lines[j])
		if row == "" || !strings.HasPrefix(row, "|") {
			break
		}
		j++
	}
	return j, true
}

// isMarkdownTableDelimiter reports a |---|:---:| table separator line.
func isMarkdownTableDelimiter(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || !strings.Contains(t, "|") || !strings.Contains(t, "-") {
		return false
	}
	for _, r := range t {
		switch r {
		case '|', '-', ':', ' ', '\t':
		default:
			return false
		}
	}
	return true
}

// splitMarkdownTable splits a table by rows, repeating header and separator
// at the start of every chunk so each chunk renders as a complete table.
func splitMarkdownTable(rows []string, n int) []string {
	if len(rows) <= 2 {
		return []string{strings.Join(rows, "")}
	}
	head := rows[0] + rows[1]
	out := make([]string, 0, len(rows)/4+1)
	var buf strings.Builder
	buf.WriteString(head)
	for _, row := range rows[2:] {
		if buf.Len() > len(head) && buf.Len()+len(row) > n {
			out = append(out, buf.String())
			buf.Reset()
			buf.WriteString(head)
		}
		buf.WriteString(row)
	}
	if strings.TrimSpace(buf.String()) != "" {
		out = append(out, buf.String())
	}
	return out
}

func splitText(s string, n int) []string {
	if len(s) <= n {
		return []string{s}
	}
	var out []string
	for len(s) > n {
		cut := n
		if i := strings.LastIndexByte(s[:n], '\n'); i > n/2 {
			cut = i + 1
		}
		for cut > 0 && s[cut]&0xC0 == 0x80 {
			cut--
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func (ed *Editor) aguiRow(c *ui.Context, row aguiRow, running bool, find findRowStyle) {
	t := c.Theme()
	m := row.msg
	switch row.kind {
	case httpclient.AguiText:
		ui.Column(c).MaxWidth(920).Children(func() {
			if row.first && row.role != "" && row.role != "assistant" {
				ui.Text(c, "["+row.role+"]").FontSize(10.5).TextColor(t.TextMuted)
			}
			if running && !m.Complete && row.last {
				markdown.Stream(c, row.text, &ed.md)
			} else {
				markdown.View(c, row.text, &ed.md)
			}
		})
	case httpclient.AguiToolCall:
		card := ui.Column(c).Padding(8).Radius(8).Gap(4)
		switch {
		case ed.aguiFocus != "" && ed.aguiFocus == m.ToolCallID:
			card.Border(1, t.Accent).Background(t.Accent.Alpha(0.08))
		case find.current:
			card.Border(2, t.Accent).Background(t.Surface)
		case find.hit:
			card.Border(1, t.Accent.Alpha(0.6)).Background(t.Surface)
		default:
			card.Border(1, t.Border).Background(t.Surface)
		}
		card.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "工具").FontSize(10.5).TextColor(t.TextMuted)
				ui.Text(c, defaultString(m.ToolName, "(unnamed)")).FontSize(12).Bold()
				if m.DurationMS > 0 {
					ui.Text(c, fmt.Sprintf("%dms", m.DurationMS)).FontSize(10.5).TextColor(t.TextMuted)
				}
				if running && !m.Complete {
					ui.Text(c, "运行中…").FontSize(10.5).TextColor(t.Warning)
				}
				ui.Spacer(c)
				if m.ToolCallID != "" {
					ui.Text(c, m.ToolCallID).FontSize(10).TextColor(t.TextMuted).SingleLine().MaxWidth(240)
				}
			})
			if m.Args != "" {
				ui.Text(c, "参数").FontSize(10.5).TextColor(t.TextMuted)
				ui.Text(c, truncate(m.Args, 16_000)).Font("monospace").FontSize(11.5).MaxLines(8).Selectable()
			}
			if m.Result != "" {
				ui.Text(c, "结果").FontSize(10.5).TextColor(t.TextMuted)
				ui.Text(c, truncate(m.Result, 32_000)).Font("monospace").FontSize(11.5).MaxLines(12).Selectable()
			}
		})
	case httpclient.AguiReasoning:
		ui.Column(c).Padding(8).Radius(8).Background(t.SurfaceHover).Gap(2).Children(func() {
			ui.Text(c, "思考").FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, truncate(m.Text, 16_000)).FontSize(12).TextColor(t.TextMuted).MaxLines(8).Selectable()
		})
	case httpclient.AguiInterrupt:
		ui.Column(c).Padding(10).Radius(8).Border(1, t.Warning).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "中断").FontSize(10.5).Bold().TextColor(t.Warning)
				if m.Reason != "" {
					ui.Text(c, "· "+m.Reason).FontSize(10.5).TextColor(t.TextMuted)
				}
				if m.ToolName != "" {
					ui.Text(c, "· "+m.ToolName).FontSize(10.5).TextColor(t.Accent)
				}
			})
			if m.Text != "" {
				ui.Text(c, m.Text).FontSize(12).Selectable()
			}
			if m.UIType != "" || m.UIContent != "" {
				ui.Text(c, "UI 组件").FontSize(10.5).TextColor(t.TextMuted)
				if m.UIType != "" {
					ui.Text(c, m.UIType).FontSize(11).Bold().TextColor(t.Warning)
				}
				if m.UIContent != "" {
					ui.Text(c, truncate(m.UIContent, 32_000)).Font("monospace").FontSize(11.5).MaxLines(12).
						Selectable().TextColor(t.Text)
				}
			}
		})
	}
}

// clipLine limits a raw line's laid-out text. SSE data lines can be
// hundreds of kilobytes; shaping all of one to ellipsize it blocks the
// frame. Copy still returns the full response.
func clipLine(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + " …"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…（已截断）"
}

func defaultString(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func usageText(u httpclient.TokenUsage) string {
	if u.PromptTokens == 0 && u.CompletionTokens == 0 && u.TotalTokens == 0 &&
		u.CachedTokens == 0 && u.ReasoningTokens == 0 {
		return ""
	}
	total := u.TotalTokens
	if total == 0 {
		total = u.PromptTokens + u.CompletionTokens
	}
	if u.PromptTokens == 0 && u.CompletionTokens == 0 {
		return fmt.Sprintf("Token %d", total)
	}
	if total > 0 {
		return fmt.Sprintf("Token %d/%d (%d)", u.PromptTokens, u.CompletionTokens, total)
	}
	return fmt.Sprintf("Token %d/%d", u.PromptTokens, u.CompletionTokens)
}

func usageTooltip(u httpclient.TokenUsage) string {
	if u.PromptTokens == 0 && u.CompletionTokens == 0 && u.TotalTokens == 0 &&
		u.CachedTokens == 0 && u.ReasoningTokens == 0 {
		return ""
	}
	parts := []string{fmt.Sprintf("输入 %d", u.PromptTokens), fmt.Sprintf("输出 %d", u.CompletionTokens)}
	if u.TotalTokens > 0 {
		parts = append(parts, fmt.Sprintf("总计 %d", u.TotalTokens))
	}
	if u.CachedTokens > 0 {
		parts = append(parts, fmt.Sprintf("缓存命中 %d", u.CachedTokens))
	}
	if u.ReasoningTokens > 0 {
		parts = append(parts, fmt.Sprintf("推理 %d", u.ReasoningTokens))
	}
	return strings.Join(parts, " · ")
}

// sseViewSniffEvents is how many leading events decide the initial view.
const sseViewSniffEvents = 5

// autoSelectSSEView picks Raw, Model or AGUI from the format of the first SSE
// events. It decides once per response, and never overrides a view the user
// picked before the sniff finished.
func (ed *Editor) autoSelectSSEView(sess *app.Session, snap app.SessionSnapshot) {
	if ed.viewSniffed || ed.viewPicked || !app.IsSSEContentType(snap.ContentType) {
		return
	}
	if snap.Events < sseViewSniffEvents && !snap.Done {
		return
	}
	events := make([]httpclient.SSEEvent, 0, sseViewSniffEvents)
	for i := range min(snap.Events, sseViewSniffEvents) {
		if ev, ok := sess.Event(i); ok {
			events = append(events, ev)
		}
	}
	ed.viewSniffed = true
	switch httpclient.SniffSSEView(events, sseViewSniffEvents) {
	case httpclient.SSEViewAgui:
		ed.StreamMode = 2
	case httpclient.SSEViewModel:
		ed.StreamMode = 1
	default:
		ed.StreamMode = 0
	}
}
