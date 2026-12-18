package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
)

// wsListHorizontalWidth gives every row the same wide canvas, so one
// horizontal scrollbar moves all message contents together.
const wsListHorizontalWidth = 2400

func (ed *Editor) connectWS() {
	if ed.wsSess != nil {
		state := ed.wsSess.Snapshot().State
		if state == app.WSStateConnecting || state == app.WSStateOpen {
			return
		}
	}
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	opts, err := app.BuildWSDialOptions(ed.URL, ed.Headers, ed.Params, auth, ed.root.env.Map(), ed.wsSettings)
	if err != nil {
		ed.root.err = "WebSocket 连接失败: " + err.Error()
		return
	}
	settings := ed.wsSettings
	settings.Heartbeat.Payload = app.ApplyVariables(settings.Heartbeat.Payload, ed.root.env.Map())
	sess := app.NewWSSession(ed.ID, ed.root.paths, ed.root.client)
	if win := ed.root.win; win != nil {
		sess.SetNotify(func() { win.Update(func() {}) })
	}
	sess.SetNotifyInterval(ed.root.notifyIntervalFor(ed.ID))
	if err := sess.Start(opts, settings); err != nil {
		ed.root.err = "WebSocket 连接失败: " + err.Error()
		return
	}
	ed.wsSess = sess
	ed.wsSelected = -1
	ed.wsPayload = ""
	ed.wsPayloadEd = nil
	ed.wsIdx = nil
	ed.wsIdxLen, ed.wsIdxFirst = 0, 0
	ed.wsErr = ""
	ed.root.err = ""
	ed.root.status = "WebSocket 连接中: " + app.RedactURL(opts.URL)
}

func (ed *Editor) wsSettingsPane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		ui.Text(c, "WebSocket 设置").FontSize(13).Bold()
		ui.Text(c, "握手复用 Headers/Params/Auth/环境变量；Sec-WebSocket-* 由客户端接管。").
			FontSize(10.5).TextColor(t.TextMuted)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "子协议").Width(100).TextColor(t.TextMuted)
			if ui.TextInput(c, &ed.wsSettings.Subprotocols).Placeholder("chat, json").Grow(1).Changed() {
				ed.Dirty = true
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Origin").Width(100).TextColor(t.TextMuted)
			if ui.TextInput(c, &ed.wsSettings.Origin).Placeholder("留空不发送").Grow(1).Changed() {
				ed.Dirty = true
			}
		})
		if ui.Checkbox(c, &ed.wsSettings.Compression, "启用 permessage-deflate 压缩").Changed() {
			ed.Dirty = true
		}

		ui.Box(c).Height(1).Margin(4, 0).Background(t.Border)
		ui.Text(c, "连接 / 保活").FontSize(12).Bold()
		ed.wsIntField(c, "握手超时（ms）", &ed.wsSettings.HandshakeMS)
		ed.wsIntField(c, "协议 Ping 间隔（ms）", &ed.wsSettings.PingIntervalMS)
		readMB := int(ed.wsSettings.ReadLimitBytes / (1 << 20))
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "单帧上限（MB）").Width(180).TextColor(t.TextMuted)
			val := strconv.Itoa(readMB)
			if ui.TextInput(c, &val).Width(100).Changed() {
				if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n > 0 {
					ed.wsSettings.ReadLimitBytes = int64(n) << 20
					ed.Dirty = true
				}
			}
		})

		ui.Box(c).Height(1).Margin(4, 0).Background(t.Border)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "应用心跳").FontSize(12).Bold()
			if ui.Checkbox(c, &ed.wsSettings.Heartbeat.Enabled, "启用").Changed() {
				ed.Dirty = true
			}
		})
		ed.wsIntField(c, "心跳间隔（ms）", &ed.wsSettings.Heartbeat.IntervalMS)
		ui.Text(c, "心跳 payload（支持 {{变量}}；留空则改发协议 Ping）").FontSize(11).TextColor(t.TextMuted)
		if ui.TextArea(c, &ed.wsSettings.Heartbeat.Payload).Font("monospace").Height(90).Changed() {
			ed.Dirty = true
		}
		ui.Text(c, "默认不启用应用心跳，避免向真实服务误发消息；协议 Ping 用于保活。").
			FontSize(10.5).TextColor(t.TextMuted)
	})
}

func (ed *Editor) wsIntField(c *ui.Context, label string, target *int) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(180).TextColor(t.TextMuted)
		val := strconv.Itoa(*target)
		if ui.TextInput(c, &val).Width(120).Changed() {
			if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n >= 0 {
				*target = n
				ed.Dirty = true
			}
		}
	})
}

func (ed *Editor) setWSPayload(payload string, binary bool) {
	ed.wsPayload = payload
	ed.wsPayloadBin = binary
	ed.wsPayloadEd = nil
	if binary {
		return
	}
	raw := strings.TrimSpace(payload)
	if raw == "" || !json.Valid([]byte(raw)) {
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return
	}
	b := editor.NewBuffer(buf.String())
	b.SetLanguage(editor.LanguageFor("response.json"))
	ed.wsPayloadEd = &editor.State{Buffer: b, ReadOnly: true, Font: ed.root.bodyEditorFont(), GutterDigits: gutterDigits}
}

func (ed *Editor) wsResponsePane(c *ui.Context) {
	t := c.Theme()
	if ed.wsSess == nil {
		ui.Column(c).Fill().Gap(8).Children(func() {
			ui.Text(c, "未连接 WebSocket").FontSize(13).Bold().TextColor(t.TextMuted)
			ui.Text(c, "点击发送（或下方连接）建立连接；URL 建议使用 ws:// 或 wss://。").
				FontSize(11).TextColor(t.TextMuted)
			if iconButton(c, iconPlug, "连接").Clicked() {
				ed.connectWS()
			}
		})
		return
	}
	snap := ed.wsSess.Snapshot()
	total := ed.wsSess.FrameLen()
	frameCount := total
	if ed.wsHideHeartbeat {
		frameCount = ed.wsVisibleCount(total)
	}
	// FollowEnd 自带“滚离底部暂停、回到底部恢复”的行为，无需额外开关。
	ed.wsList.FollowEnd = true
	wsFont := ed.root.wsFontFamily()
	wsSize := ed.root.wsTextSize(13)
	subSize := wsSize - 1
	if subSize < 9 {
		subSize = 9
	}
	arrowSize := wsSize + 2
	typeWidth := subSize * 1.1
	if typeWidth < 12 {
		typeWidth = 12
	}
	ui.Column(c).Fill().Children(func() {
		ed.wsToolbar(c, snap)
		listView := func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.List(c, &ed.wsList, frameCount, func(i int) {
					fi := i
					if ed.wsHideHeartbeat {
						fi = ed.wsFrameIndex(i)
					}
					f, ok := ed.wsSess.FrameAt(fi)
					if !ok {
						return
					}
					row := ui.Row(c).Width(wsListHorizontalWidth).Translate(-ed.wsHScroll.X, 0).
						Gap(0).AlignItems(ui.Center).Padding(1, 4)
					if fi == ed.wsSelected {
						row.Background(t.Accent.Alpha(0.14))
					}
					row.Children(func() {
						dirIcon, dirColor, dirLabel := iconArrowDown, t.Success, "接收"
						if f.Dir == "out" {
							dirIcon, dirColor, dirLabel = iconArrowUp, t.Accent, "发送"
						}
						ui.Icon(c, dirIcon).FontSize(arrowSize).TextColor(dirColor).
							Width(arrowSize).Tooltip(dirLabel)
						ui.Text(c, f.At.Format("15:04:05.000")).Font(wsFont).FontSize(subSize).
							TextColor(t.TextMuted).SingleLine()
						ui.Box(c).Width(1).Height(1)
						letter, kindLabel := wsKindLetter(f)
						kindColor := t.Success
						switch letter {
						case "H":
							kindColor = t.Warning
						case "B":
							kindColor = t.Accent
						}
						ui.Text(c, letter).Font(wsFont).FontSize(subSize).Bold().
							TextColor(kindColor).Width(typeWidth).Tooltip(kindLabel)
						ui.Box(c).Width(2).Height(1)
						text := f.Preview
						if text == "" {
							text = fmt.Sprintf("(%s %d B)", f.Type, f.Size)
						}
						ui.Text(c, clipLine(text, 2000)).Font(wsFont).FontSize(wsSize).
							SingleLine().Grow(1)
					})
					if row.Clicked() {
						if ed.wsSelected == fi {
							ed.wsSelected = -1
							ed.wsPayload = ""
							ed.wsPayloadEd = nil
						} else {
							ed.wsSelected = fi
							payload, _ := ed.wsSess.FramePayload(fi)
							ed.setWSPayload(payload, f.Type == "binary")
						}
					}
				}).Grow(1).HandleInput(ed.shiftWheelHorizontal).Children(func() {
					if frameCount == 0 {
						if total > 0 {
							ui.Text(c, "心跳与 Ping/Pong 已隐藏").Padding(12).TextColor(t.TextMuted)
						} else if snap.State == app.WSStateOpen {
							ui.Text(c, "已连接，暂无消息").Padding(12).TextColor(t.TextMuted)
						}
					}
				})
				// 独立的横向滚动条驱动所有行共享偏移；放在 List 外面，
				// 这样 List 自己的竖向滚动条仍在可视区域右边缘。
				ui.ScrollHorizontal(c).Height(14).TrackScroll(&ed.wsHScroll).Children(func() {
					ui.Box(c).Width(wsListHorizontalWidth).Height(1)
				})
			})
		}
		if ed.wsSelected < 0 {
			listView()
		} else {
			ui.SplitVerticalPercent(c, &ed.wsSplit, listView, func() {
				ui.Column(c).Fill().Padding(6).Children(func() {
					label := "Payload"
					switch {
					case ed.wsPayloadBin:
						label = "Binary payload（base64）"
					case ed.wsPayloadEd != nil:
						label = "JSON payload"
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
						ui.Spacer(c)
						if iconButtonPlain(c, iconCopy, "复制 payload").Clicked() {
							c.WriteClipboard(ed.wsPayload)
							c.Toast("已复制 payload")
						}
						if iconButtonPlain(c, iconX, "关闭预览").Clicked() {
							ed.wsSelected = -1
							ed.wsPayload = ""
							ed.wsPayloadEd = nil
						}
					})
					if ed.wsPayloadEd != nil {
						ed.wsPayloadEd.Font = ed.root.bodyEditorFont()
						editor.View(c, ed.wsPayloadEd).Grow(1).FillWidth()
						return
					}
					ui.Text(c, clipLine(ed.wsPayload, 8192)).Font("monospace").FontSize(11)
				})
			}).Grow(1)
		}
		ed.wsComposer(c, snap)
	})
}

// shiftWheelHorizontal turns Shift+wheel over the message list into a
// horizontal scroll of the shared canvas instead of a vertical one.
func (ed *Editor) shiftWheelHorizontal(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll || ev.Mods&ui.Shift == 0 || ev.DX != 0 || ev.DY == 0 {
		return false
	}
	x := ed.wsHScroll.X + ev.DY
	if max := ed.wsHScroll.MaxX; max > 0 && x > max {
		x = max
	}
	if x < 0 {
		x = 0
	}
	ed.wsHScroll.X = x
	return true
}

// wsVisibleCount returns how many frames remain after hiding heartbeat,
// ping and pong entries. The index cache is rebuilt only when frames are
// truncated or the session resets, so the per-frame cost is O(new frames).
func (ed *Editor) wsVisibleCount(total int) int {
	if !ed.wsHideHeartbeat {
		return total
	}
	if total == 0 {
		ed.wsIdx = ed.wsIdx[:0]
		ed.wsIdxLen, ed.wsIdxFirst = 0, 0
		return 0
	}
	first := 0
	if f, ok := ed.wsSess.FrameAt(0); ok {
		first = f.Index
	}
	if total < ed.wsIdxLen || first != ed.wsIdxFirst || ed.wsIdxLen == 0 {
		ed.wsIdx = ed.wsIdx[:0]
		ed.wsIdxLen = 0
	}
	for i := ed.wsIdxLen; i < total; i++ {
		f, ok := ed.wsSess.FrameAt(i)
		if !ok {
			continue
		}
		if !wsHeartbeatFrame(f) {
			ed.wsIdx = append(ed.wsIdx, i)
		}
	}
	ed.wsIdxLen = total
	ed.wsIdxFirst = first
	return len(ed.wsIdx)
}

func (ed *Editor) wsFrameIndex(i int) int {
	if i < 0 || i >= len(ed.wsIdx) {
		return 0
	}
	return ed.wsIdx[i]
}

func wsHeartbeatFrame(f app.WSFrameSummary) bool {
	if f.Heartbeat {
		return true
	}
	return f.Type == "ping" || f.Type == "pong"
}

// wsKindLetter maps a frame to the single-letter type column and its tooltip.
func wsKindLetter(f app.WSFrameSummary) (string, string) {
	switch {
	case f.Heartbeat:
		return "H", "心跳"
	case f.Type == "binary":
		return "B", "二进制"
	case f.Type == "ping":
		return "H", "心跳（Ping）"
	case f.Type == "pong":
		return "H", "心跳（Pong）"
	default:
		return "T", "文本"
	}
}

func (ed *Editor) wsToolbar(c *ui.Context, snap app.WSSnapshot) {
	t := c.Theme()
	ui.Row(c).Padding(4, 8).Gap(10).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		color := t.TextMuted
		switch snap.State {
		case app.WSStateOpen:
			color = t.Success
		case app.WSStateFailed:
			color = t.Danger
		case app.WSStateConnecting, app.WSStateClosing:
			color = t.Warning
		}
		ui.Text(c, snap.State).FontSize(12).Bold().TextColor(color)
		if snap.Handshake.Status > 0 {
			ui.Text(c, fmt.Sprintf("握手 %d", snap.Handshake.Status)).FontSize(10.5).TextColor(t.TextMuted)
		}
		ui.Text(c, fmt.Sprintf("↑%d ↓%d · %s", snap.SentFrames, snap.RecvFrames,
			app.FormatBytes(snap.SentBytes+snap.RecvBytes))).FontSize(10.5).TextColor(t.TextMuted)
		ui.Spacer(c)
		if label, detail := wsCloseStatus(snap); label != "" {
			ui.Text(c, label).FontSize(10.5).Bold().TextColor(t.Danger).Tooltip(detail)
		}
		if snap.State == app.WSStateOpen || snap.State == app.WSStateConnecting {
			if iconButtonColor(c, iconUnplug, "断开", t.Danger).Clicked() {
				ed.closeWS()
			}
		} else if iconButton(c, iconPlug, "连接").Clicked() {
			ed.connectWS()
		}
		hideIcon, hideLabel := iconEye, "隐藏心跳与 Ping/Pong"
		if ed.wsHideHeartbeat {
			hideIcon, hideLabel = iconEyeOff, "显示心跳与 Ping/Pong"
		}
		if iconButtonPlain(c, hideIcon, hideLabel).Clicked() {
			ed.wsHideHeartbeat = !ed.wsHideHeartbeat
		}
	})
}

// wsCloseStatus returns the short label shown before the connect icon and
// the tooltip detail. A normal close (1000) is not an error.
func wsCloseStatus(snap app.WSSnapshot) (string, string) {
	if snap.CloseCode < 0 {
		snap.CloseCode = 0
	}
	if snap.CloseCode == 1000 && snap.Error == "" {
		return "", ""
	}
	if snap.CloseCode == 0 && snap.Error == "" {
		return "", ""
	}
	label := "连接错误"
	var parts []string
	if snap.CloseCode > 0 {
		label = fmt.Sprintf("关闭码 %d", snap.CloseCode)
		closeText := fmt.Sprintf("close %d", snap.CloseCode)
		if snap.CloseReason != "" {
			closeText += " " + snap.CloseReason
		}
		parts = append(parts, closeText)
	}
	if snap.Error != "" {
		parts = append(parts, snap.Error)
	}
	return label, strings.Join(parts, "\n")
}

func (ed *Editor) reloadWSHistory() {
	if ed.root.store == nil {
		return
	}
	entries, err := ed.root.store.LoadWSHistory(ed.ID)
	if err != nil {
		ed.wsHistoryErr = "读取发送历史失败: " + err.Error()
		return
	}
	ed.wsHistoryErr = ""
	ed.wsHistory = entries
}

func (ed *Editor) wsHistoryPicker(c *ui.Context, anchor ui.Element) {
	if !ed.wsHistoryOpen {
		return
	}
	t := c.Theme()
	ui.Popover(c, anchor, &ed.wsHistoryOpen, func() {
		ui.Column(c).Width(720).Height(420).Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "发送历史").FontSize(12).Bold()
				ui.Spacer(c)
				ui.Text(c, "最近 100 条 · 双击填入").FontSize(10).TextColor(t.TextMuted)
				if len(ed.wsHistory) > 0 {
					label := "清空"
					if ed.wsHistoryClear {
						label = "确认清空"
					}
					if ui.Button(c, label).Clicked() {
						if !ed.wsHistoryClear {
							ed.wsHistoryClear = true
						} else if ed.root.store != nil {
							if err := ed.root.store.ClearWSHistory(ed.ID); err != nil {
								ed.wsHistoryErr = "清空发送历史失败: " + err.Error()
							} else {
								ed.wsHistoryErr = ""
								ed.reloadWSHistory()
							}
							ed.wsHistoryClear = false
						}
					}
				}
			})
			if ed.wsHistoryErr != "" {
				ui.Text(c, ed.wsHistoryErr).FontSize(10.5).TextColor(t.Danger)
			}
			if len(ed.wsHistory) == 0 {
				ui.Text(c, "暂无发送记录；发送消息后会记录在这里。").FontSize(11).TextColor(t.TextMuted)
				return
			}
			ui.Scroll(c).Grow(1).Children(func() {
				entries := ed.wsHistory
				for i := range entries {
					entry := entries[i]
					label := clipLine(strings.ReplaceAll(entry.Text, "\n", " "), 200)
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						btn := ui.ButtonBase(c).Label(label).Justify(ui.Start).Padding(5, 7).Radius(4).Grow(1)
						btn.Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, time.UnixMilli(entry.SentAt).Format("01-02 15:04:05")).
									Font("monospace").FontSize(10).TextColor(t.TextMuted).Width(112)
								ui.Text(c, label).Font("monospace").FontSize(11).TextColor(t.Text).
									SingleLine().Grow(1).Tooltip(entry.Text)
							})
						})
						if btn.DoubleClicked() {
							ed.wsInput = entry.Text
							ed.wsErr = ""
							ed.wsHistoryOpen = false
						}
						if iconButtonPlain(c, iconX, "删除该条历史").Clicked() && ed.root.store != nil {
							if err := ed.root.store.DeleteWSHistory(ed.ID, entry.Text); err != nil {
								ed.wsHistoryErr = "删除发送历史失败: " + err.Error()
							} else {
								ed.wsHistoryErr = ""
								ed.reloadWSHistory()
								ed.wsHistoryClear = false
							}
						}
					})
				}
			})
		})
	})
}

func (ed *Editor) wsComposer(c *ui.Context, snap app.WSSnapshot) {
	t := c.Theme()
	ui.Column(c).Padding(6).Gap(4).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
			ui.TextArea(c, &ed.wsInput).Placeholder("文本消息，支持 {{变量}}").Font("monospace").
				Lines(1, 6).Grow(1).Changed()
			ui.Column(c).Gap(4).AlignItems(ui.End).Children(func() {
				ui.Row(c).Gap(4).Children(func() {
					snippetBtn := iconButtonPlain(c, iconClipboardList, "片段")
					if snippetBtn.Clicked() {
						ed.wsSnippetOpen = !ed.wsSnippetOpen
					}
					ed.wsSnippetPicker(c, snippetBtn)
					historyBtn := iconButtonPlain(c, iconHistory, "发送历史")
					if historyBtn.Clicked() {
						ed.wsHistoryOpen = !ed.wsHistoryOpen
						if ed.wsHistoryOpen {
							ed.wsHistoryClear = false
							ed.reloadWSHistory()
						}
					}
					ed.wsHistoryPicker(c, historyBtn)
				})
				if accentIconButton(c, iconSend, "发送").Height(sendButtonHeight).
					Disabled(snap.State != app.WSStateOpen).Clicked() {
					ed.sendWSText()
				}
			})
		})
		if ed.wsErr != "" {
			ui.Text(c, ed.wsErr).FontSize(10.5).TextColor(t.Danger)
		}
	})
}

func (ed *Editor) sendWSText() {
	if ed.wsSess == nil {
		return
	}
	payload := strings.TrimSpace(app.ApplyVariables(ed.wsInput, ed.root.env.Map()))
	if payload == "" {
		ed.wsErr = "消息为空"
		return
	}
	if err := ed.wsSess.SendText(payload); err != nil {
		ed.wsErr = err.Error()
		return
	}
	if ed.root.store != nil {
		if err := ed.root.store.AddWSHistory(ed.ID, payload); err != nil {
			app.LogWarn("exec", "ws history save failed", "request", ed.ID, "err", err.Error())
		} else if ed.wsHistoryOpen {
			ed.reloadWSHistory()
		}
	}
	ed.wsErr = ""
	ed.wsInput = ""
}
