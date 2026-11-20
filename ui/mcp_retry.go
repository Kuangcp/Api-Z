package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func defaultMCPInputResponses(msg mcpMessage) map[string]any {
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	_ = json.Unmarshal(msg.Raw, &envelope)
	requests, _ := envelope.Result["inputRequests"].(map[string]any)
	out := map[string]any{}
	for key, raw := range requests {
		req, _ := raw.(map[string]any)
		method := stringValue(req["method"])
		switch method {
		case "elicitation/create":
			out[key] = map[string]any{"action": "accept", "content": map[string]any{}}
		case "sampling/createMessage":
			out[key] = map[string]any{
				"role": "assistant", "content": map[string]any{"type": "text", "text": ""},
				"model": "", "stopReason": "endTurn",
			}
		case "roots/list":
			out[key] = map[string]any{"roots": []any{}}
		default:
			out[key] = map[string]any{}
		}
	}
	return out
}

func (r *Root) openMCPRetry(ed *Editor, msg mcpMessage) {
	if ed == nil {
		return
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	_ = json.Unmarshal(msg.Raw, &envelope)
	raw, _ := json.MarshalIndent(defaultMCPInputResponses(msg), "", "  ")
	r.mcpRetryOpen = true
	r.mcpRetryEditorID = ed.ID
	r.mcpRetryText = string(raw)
	r.mcpRetryState = stringValue(envelope.Result["requestState"])
	r.mcpRetryErr = ""
}

func (r *Root) mcpRetryModal(c *ui.Context) {
	if !r.mcpRetryOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.mcpRetryOpen, func() {
		ui.Text(c, "填写 MRTR 输入并重试").FontSize(15).Bold()
		ui.Text(c, "服务器要求补充输入。编辑 inputResponses JSON；requestState 会原样回传。").
			FontSize(11).TextColor(t.TextMuted)
		ui.TextArea(c, &r.mcpRetryText).Font("monospace").Height(300).Grow(1)
		if r.mcpRetryErr != "" {
			ui.Text(c, r.mcpRetryErr).FontSize(12).TextColor(t.Danger)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Clicked() {
				r.mcpRetryOpen = false
			}
			if ui.PrimaryButton(c, "重试").Clicked() {
				r.applyMCPRetry()
			}
		})
	}).Width(760).Height(560)
}

func (r *Root) applyMCPRetry() {
	ed := r.editorByID(r.mcpRetryEditorID)
	if ed == nil {
		r.mcpRetryErr = "请求标签已关闭"
		return
	}
	var responses map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(r.mcpRetryText)), &responses); err != nil || responses == nil {
		r.mcpRetryErr = "inputResponses 必须是 JSON 对象"
		return
	}
	body, err := buildMCPRetryBody(ed.Body, responses, r.mcpRetryState)
	if err != nil {
		r.mcpRetryErr = err.Error()
		return
	}
	ed.Body = body
	ed.resetBodyEditor()
	ed.Dirty = true
	r.mcpRetryOpen = false
	r.mcpRetryErr = ""
	ed.send()
}

func buildMCPRetryBody(original string, responses map[string]any, requestState string) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(original)), &doc); err != nil || doc == nil {
		return "", fmt.Errorf("原始 MCP 请求不是 JSON 对象")
	}
	params, _ := doc["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
		doc["params"] = params
	}
	params["inputResponses"] = responses
	if requestState != "" {
		params["requestState"] = requestState
	} else {
		delete(params, "requestState")
	}
	delete(doc, "id")
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
