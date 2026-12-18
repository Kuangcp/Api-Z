package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
)

type mcpMessage struct {
	Kind    string
	Method  string
	ID      string
	Summary string
	Raw     []byte
}

func parseMCPMessage(data []byte) (mcpMessage, bool) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return mcpMessage{}, false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return mcpMessage{Kind: "raw", Summary: clipLine(string(raw), 120), Raw: append([]byte(nil), raw...)}, true
	}
	msg := mcpMessage{Raw: append([]byte(nil), raw...), Method: stringValue(doc["method"])}
	if errObj, ok := doc["error"].(map[string]any); ok {
		msg.Kind = "error"
		msg.Summary = stringValue(errObj["message"])
		if msg.Summary == "" {
			msg.Summary = compactJSON(doc["error"], 120)
		}
		if id, ok := doc["id"]; ok {
			msg.ID = fmt.Sprint(id)
		}
		return msg, true
	}
	if result, ok := doc["result"].(map[string]any); ok {
		if stringValue(result["resultType"]) == "input_required" || result["inputRequests"] != nil {
			msg.Kind = "input"
			msg.Summary = summarizeMCPInputRequired(result)
			if id, ok := doc["id"]; ok {
				msg.ID = fmt.Sprint(id)
			}
			return msg, true
		}
	} else if _, ok := doc["result"]; ok {
		msg.Kind = "result"
		msg.Summary = summarizeMCPResult(doc["result"])
		if id, ok := doc["id"]; ok {
			msg.ID = fmt.Sprint(id)
		}
		return msg, true
	}
	if _, ok := doc["result"]; ok {
		msg.Kind = "result"
		msg.Summary = summarizeMCPResult(doc["result"])
		if id, ok := doc["id"]; ok {
			msg.ID = fmt.Sprint(id)
		}
		return msg, true
	}
	if msg.Method != "" {
		if _, ok := doc["id"]; ok {
			msg.Kind = "request"
		} else {
			msg.Kind = "notification"
		}
		msg.Summary = msg.Method
		if name := mcpParamName(doc["params"]); name != "" {
			msg.Summary += " · " + name
		}
		return msg, true
	}
	msg.Kind = "message"
	msg.Summary = compactJSON(doc, 120)
	return msg, true
}

func mcpParamName(v any) string {
	params, _ := v.(map[string]any)
	if params == nil {
		return ""
	}
	if name := stringValue(params["name"]); name != "" {
		return name
	}
	return stringValue(params["uri"])
}

func summarizeMCPResult(v any) string {
	result, _ := v.(map[string]any)
	if result == nil {
		return compactJSON(v, 120)
	}
	if isErr, _ := result["isError"].(bool); isErr {
		return "isError=true"
	}
	if content, ok := result["content"].([]any); ok {
		var parts []string
		for _, raw := range content {
			item, _ := raw.(map[string]any)
			if item == nil {
				continue
			}
			if text := stringValue(item["text"]); text != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return clipLine(strings.Join(parts, " | "), 160)
		}
	}
	if structured, ok := result["structuredContent"]; ok {
		return compactJSON(structured, 160)
	}
	return compactJSON(result, 160)
}

func summarizeMCPInputRequired(result map[string]any) string {
	switch reqs := result["inputRequests"].(type) {
	case map[string]any:
		if len(reqs) > 0 {
			return fmt.Sprintf("需要输入 %d 项", len(reqs))
		}
	case []any:
		if len(reqs) > 0 {
			return fmt.Sprintf("需要输入 %d 项", len(reqs))
		}
	}
	return "需要输入"
}

func compactJSON(v any, limit int) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return clipLine(string(b), limit)
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func (ed *Editor) resetMCPResponse() {
	ed.mcpMsgs = nil
	ed.mcpSeenEvents = 0
	ed.mcpJSONSource = ""
	ed.mcpMsgSel = -1
	ed.mcpMsgEd = nil
	ed.mcpMsgList.FollowEnd = true
}

func (ed *Editor) updateMCPMessages(sess *app.Session, snap app.SessionSnapshot) {
	if snap.IsSSE {
		for i := ed.mcpSeenEvents; i < snap.Events; i++ {
			ev, ok := sess.Event(i)
			if !ok {
				continue
			}
			ed.appendMCPMessage([]byte(ev.Data))
		}
		ed.mcpSeenEvents = snap.Events
		return
	}
	if !snap.Done || ed.mcpJSONSource == snap.SpoolPath {
		return
	}
	ed.mcpJSONSource = snap.SpoolPath
	body := strings.TrimSpace(sess.CopyText())
	if body != "" {
		ed.appendMCPMessage([]byte(body))
	}
}

func (ed *Editor) appendMCPMessage(data []byte) {
	if msg, ok := parseMCPMessage(data); ok {
		ed.mcpMsgs = append(ed.mcpMsgs, msg)
	}
}

func (ed *Editor) mcpResponseView(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	t := c.Theme()
	ed.updateMCPMessages(sess, snap)
	if ed.mcpMsgSel >= len(ed.mcpMsgs) {
		ed.mcpMsgSel = -1
		ed.mcpMsgEd = nil
	}
	if len(ed.mcpMsgs) == 0 {
		msg := "等待 MCP 响应…"
		if snap.Done {
			msg = "没有解析到 MCP JSON-RPC 消息"
		}
		if snap.Error != "" {
			msg = snap.Error
		}
		ui.Text(c, msg).Padding(12).TextColor(t.TextMuted)
		return
	}
	list := func() {
		ui.List(c, &ed.mcpMsgList, len(ed.mcpMsgs), func(i int) {
			msg := ed.mcpMsgs[i]
			selected := i == ed.mcpMsgSel
			btn := ui.ButtonBase(c).Label("MCP 消息").Justify(ui.Start).Padding(2, 6).Radius(4)
			if selected {
				btn.Background(t.Accent.Alpha(0.14))
			} else if btn.Hovered() {
				btn.Background(t.SurfaceHover)
			}
			btn.Children(func() {
				ui.Text(c, mcpKindLabel(msg.Kind)).FontSize(10).Bold().
					TextColor(mcpKindColor(t, msg.Kind)).Width(60)
				method := msg.Method
				if method == "" {
					method = msg.Kind
				}
				ui.Text(c, method).Font("monospace").FontSize(11).Width(160)
				if msg.ID != "" {
					ui.Text(c, "#"+msg.ID).Font("monospace").FontSize(10).TextColor(t.TextMuted).Width(60)
				}
				ui.Text(c, msg.Summary).FontSize(11).TextColor(t.TextMuted).SingleLine().Grow(1)
			})
			if btn.Clicked() {
				if ed.mcpMsgSel == i {
					ed.mcpMsgSel = -1
					ed.mcpMsgEd = nil
				} else {
					ed.mcpMsgSel = i
					ed.mcpMsgEd = mcpMessageEditor(msg, ed.root.bodyEditorFont())
				}
			}
		}).Grow(1)
	}
	if ed.mcpMsgEd != nil {
		ui.SplitVerticalPercent(c, &ed.mcpMsgSplit, list, func() {
			// The list runs first: clicking the selected row clears the
			// selection in this same frame, so re-read the state instead of
			// dereferencing the editor captured before the split.
			if ed.mcpMsgEd == nil || ed.mcpMsgSel < 0 || ed.mcpMsgSel >= len(ed.mcpMsgs) {
				ui.Column(c).Fill()
				return
			}
			msgEd := ed.mcpMsgEd
			selectedMsg := ed.mcpMsgs[ed.mcpMsgSel]
			ui.Column(c).Fill().BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
				ui.Row(c).Padding(4, 8).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "MCP JSON").FontSize(11.5).Bold()
					if selectedMsg.Kind == "input" {
						ui.Text(c, "需要客户端输入").FontSize(11).TextColor(t.Warning)
					}
					ui.Spacer(c)
					if selectedMsg.Kind == "input" {
						if ui.Button(c, "填写输入并重试").Clicked() {
							ed.root.openMCPRetry(ed, selectedMsg)
						}
					}
					if ui.Button(c, "复制 JSON").Clicked() {
						c.WriteClipboard(msgEd.Buffer.String())
						c.Toast("已复制 MCP JSON")
					}
				})
				msgEd.Font = ed.root.bodyEditorFont()
				editor.View(c, msgEd).Grow(1).FillWidth()
			})
		}).Grow(1)
	} else {
		list()
	}
}

func mcpMessageEditor(msg mcpMessage, font ui.Font) *editor.State {
	raw := msg.Raw
	if json.Valid(raw) {
		var buf bytes.Buffer
		if json.Indent(&buf, raw, "", "  ") == nil {
			raw = buf.Bytes()
		}
	}
	b := editor.NewBuffer(string(raw))
	b.SetLanguage(editor.LanguageFor("response.json"))
	return &editor.State{Buffer: b, ReadOnly: true, Font: font, GutterDigits: gutterDigits}
}

func mcpKindLabel(kind string) string {
	switch kind {
	case "notification":
		return "通知"
	case "result":
		return "结果"
	case "error":
		return "错误"
	case "request":
		return "请求"
	case "input":
		return "输入"
	case "raw":
		return "文本"
	default:
		return "消息"
	}
}

func mcpKindColor(t *ui.Theme, kind string) ui.Color {
	switch kind {
	case "error":
		return t.Danger
	case "result":
		return t.Success
	case "request":
		return t.Warning
	case "input":
		return t.Warning
	case "notification":
		return t.Accent
	default:
		return t.TextMuted
	}
}
