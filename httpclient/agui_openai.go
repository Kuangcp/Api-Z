package httpclient

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// applyOpenAIChatLocked folds one Chat Completions chunk into messages. The
// stream has no event type, so the caller dispatches on the presence of
// "choices". Reasoning fields used by DeepSeek/vLLM/OpenRouter are accepted.
func (s *AguiState) applyOpenAIChatLocked(obj map[string]any, at time.Time) {
	choices, _ := obj["choices"].([]any)
	if len(choices) == 0 {
		return
	}
	c, _ := choices[0].(map[string]any)
	if c == nil {
		return
	}
	delta, _ := c["delta"].(map[string]any)
	if delta == nil {
		// Some SSE proxies send the completed message in one event.
		delta, _ = c["message"].(map[string]any)
	}
	if delta != nil {
		reasoning := str(delta["reasoning_content"])
		if reasoning == "" {
			reasoning = str(delta["reasoning"])
		}
		if reasoning != "" {
			s.appendChatReasoningLocked(reasoning)
		}
		if text := str(delta["content"]); text != "" {
			s.appendChatTextLocked(text, str(delta["role"]))
		}
		if calls, ok := delta["tool_calls"].([]any); ok {
			s.appendChatToolCallsLocked(calls, at)
		}
	}
	if str(c["finish_reason"]) != "" {
		s.finishChatLocked()
	}
}

func (s *AguiState) appendChatTextLocked(delta, role string) {
	if s.pendingReasoning != nil {
		s.finishReasoning()
	}
	if s.pendingText == nil {
		s.pendingText = &aguiMessage{kind: AguiText, role: defaultStr(role, "assistant")}
		s.messages = append(s.messages, s.pendingText)
	} else if s.pendingText.role == "" && role != "" {
		s.pendingText.role = role
	}
	s.pendingText.text.WriteString(delta)
}

func (s *AguiState) appendChatReasoningLocked(delta string) {
	if s.pendingText != nil {
		s.finishText()
	}
	if s.pendingReasoning == nil {
		s.pendingReasoning = &aguiMessage{kind: AguiReasoning}
		s.messages = append(s.messages, s.pendingReasoning)
	}
	s.pendingReasoning.text.WriteString(delta)
}

func (s *AguiState) appendChatToolCallsLocked(calls []any, at time.Time) {
	s.finishText()
	s.finishReasoning()
	for i, raw := range calls {
		call, _ := raw.(map[string]any)
		if call == nil {
			continue
		}
		idx := i
		if v, ok := call["index"]; ok {
			idx = intValue(v)
		}
		id := str(call["id"])
		name := str(call["name"])
		args := call["arguments"]
		if fn, ok := call["function"].(map[string]any); ok {
			if v := str(fn["name"]); v != "" {
				name = v
			}
			if v, ok := fn["arguments"]; ok {
				args = v
			}
		}
		tc := s.chatTools[idx]
		if tc == nil {
			tc = &aguiMessage{
				kind:       AguiToolCall,
				toolCallID: defaultStr(id, fmt.Sprintf("call_%d", idx)),
				startedAt:  at,
			}
			s.chatTools[idx] = tc
			s.messages = append(s.messages, tc)
		} else if id != "" {
			tc.toolCallID = id
		}
		if tc.toolName == "" && name != "" {
			tc.toolName = name
		}
		appendToolArgs(tc, args)
	}
}

func appendToolArgs(tc *aguiMessage, v any) {
	switch x := v.(type) {
	case nil:
	case string:
		tc.args.WriteString(x)
	default:
		// Some providers send the completed object instead of a delta.
		if tc.args.Len() == 0 {
			tc.args.WriteString(contentText(x))
		}
	}
}

func (s *AguiState) finishChatLocked() {
	s.finishText()
	s.finishReasoning()
	for _, tc := range s.chatTools {
		tc.complete = true
	}
	s.chatTools = map[int]*aguiMessage{}
	if s.status == AguiRunning {
		s.status = AguiFinished
	}
}

// applyOpenAIResponsesLocked folds a Responses API event into messages. All
// events after response.created carry a dotted type, so the caller dispatches
// on that prefix and never falls through to the generic delta extractor.
func (s *AguiState) applyOpenAIResponsesLocked(typ string, obj map[string]any, at time.Time) {
	switch typ {
	case "response.created", "response.completed", "response.incomplete", "response.failed":
		if resp, ok := obj["response"].(map[string]any); ok {
			if id := str(resp["id"]); id != "" && s.runID == "" {
				s.runID = id
			}
		}
	}
	switch typ {
	case "response.output_item.added":
		item, _ := obj["item"].(map[string]any)
		if item != nil {
			s.respAddItemLocked(item, at)
		}
	case "response.output_text.delta":
		m := s.respEnsureItemLocked(str(obj["item_id"]), AguiText, "assistant", at)
		m.text.WriteString(str(obj["delta"]))
	case "response.function_call_arguments.delta":
		m := s.respEnsureItemLocked(str(obj["item_id"]), AguiToolCall, "", at)
		m.args.WriteString(str(obj["delta"]))
	case "response.function_call_arguments.done":
		m := s.respEnsureItemLocked(str(obj["item_id"]), AguiToolCall, "", at)
		if full := contentText(obj["arguments"]); full != "" {
			m.args.Reset()
			m.args.WriteString(full)
		}
		m.complete = true
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		m := s.respEnsureItemLocked(str(obj["item_id"]), AguiReasoning, "", at)
		m.text.WriteString(str(obj["delta"]))
	case "response.output_item.done":
		item, _ := obj["item"].(map[string]any)
		if item == nil {
			return
		}
		if m := s.respItems[str(item["id"])]; m != nil {
			s.respUpdateItemLocked(m, item)
			m.complete = true
		}
	case "response.completed", "response.incomplete":
		s.finishResponsesLocked()
	case "response.failed":
		s.failResponsesLocked(responsesError(obj))
	case "response.error", "error":
		s.failResponsesLocked(responsesError(obj))
	}
}

func (s *AguiState) respAddItemLocked(item map[string]any, at time.Time) {
	id := str(item["id"])
	switch str(item["type"]) {
	case "message":
		m := s.respEnsureItemLocked(id, AguiText, defaultStr(str(item["role"]), "assistant"), at)
		if m.text.Len() == 0 {
			m.text.WriteString(responsesContentText(item["content"]))
		}
	case "function_call":
		m := s.respEnsureItemLocked(id, AguiToolCall, "", at)
		if v := str(item["call_id"]); v != "" {
			m.toolCallID = v
		} else if v := str(item["id"]); v != "" && m.toolCallID == "" {
			m.toolCallID = v
		}
		if v := str(item["name"]); v != "" {
			m.toolName = v
		}
		if args := contentText(item["arguments"]); args != "" && m.args.Len() == 0 {
			m.args.WriteString(args)
		}
	case "reasoning":
		m := s.respEnsureItemLocked(id, AguiReasoning, "", at)
		if m.text.Len() == 0 {
			m.text.WriteString(responsesContentText(item["summary"]))
		}
	}
}

func (s *AguiState) respEnsureItemLocked(id string, kind AguiKind, role string, at time.Time) *aguiMessage {
	if id == "" {
		id = "item"
	}
	if m := s.respItems[id]; m != nil {
		return m
	}
	m := &aguiMessage{kind: kind, id: id, role: role, startedAt: at}
	s.respItems[id] = m
	s.messages = append(s.messages, m)
	return m
}

func (s *AguiState) respUpdateItemLocked(m *aguiMessage, item map[string]any) {
	switch str(item["type"]) {
	case "function_call":
		if v := str(item["call_id"]); v != "" {
			m.toolCallID = v
		}
		if v := str(item["name"]); v != "" {
			m.toolName = v
		}
		if args := contentText(item["arguments"]); args != "" {
			m.args.Reset()
			m.args.WriteString(args)
		}
	case "message":
		if m.text.Len() == 0 {
			m.text.WriteString(responsesContentText(item["content"]))
		}
	case "reasoning":
		if m.text.Len() == 0 {
			m.text.WriteString(responsesContentText(item["summary"]))
		}
	}
}

func (s *AguiState) finishResponsesLocked() {
	s.finishText()
	s.finishReasoning()
	for _, m := range s.respItems {
		m.complete = true
	}
	s.respItems = map[string]*aguiMessage{}
	if s.status == AguiRunning {
		s.status = AguiFinished
	}
}

func (s *AguiState) failResponsesLocked(msg string) {
	s.finishText()
	s.finishReasoning()
	for _, m := range s.respItems {
		m.complete = true
	}
	s.respItems = map[string]*aguiMessage{}
	s.status = AguiError
	s.errMsg = defaultStr(msg, "response failed")
}

func responsesError(obj map[string]any) string {
	if msg := str(obj["message"]); msg != "" {
		return msg
	}
	if resp, ok := obj["response"].(map[string]any); ok {
		if e, ok := resp["error"].(map[string]any); ok {
			if msg := str(e["message"]); msg != "" {
				return msg
			}
		}
	}
	if e, ok := obj["error"].(map[string]any); ok {
		return str(e["message"])
	}
	return ""
}

// responsesContentText flattens Responses content/summary parts without
// turning the whole array into JSON.
func responsesContentText(v any) string {
	parts, ok := v.([]any)
	if !ok {
		return contentText(v)
	}
	var b strings.Builder
	for _, raw := range parts {
		part, _ := raw.(map[string]any)
		if part == nil {
			continue
		}
		if text := str(part["text"]); text != "" {
			b.WriteString(text)
		}
	}
	return b.String()
}

func intValue(v any) int {
	switch n := v.(type) {
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case float64:
		return int(n)
	}
	return 0
}
