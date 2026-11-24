package httpclient

import (
	"fmt"
	"time"
)

func isAnthropicEvent(typ string) bool {
	switch typ {
	case "message_start", "message_delta", "message_stop",
		"content_block_start", "content_block_delta", "content_block_stop",
		"ping", "error":
		return true
	}
	return false
}

// applyAnthropicLocked folds Messages streaming events into the same message
// list. Content blocks are keyed by their wire index so text, thinking and
// parallel tool_use blocks keep their ordering.
func (s *AguiState) applyAnthropicLocked(typ string, obj map[string]any, at time.Time) {
	switch typ {
	case "content_block_start":
		idx := intValue(obj["index"])
		block, _ := obj["content_block"].(map[string]any)
		if block == nil {
			return
		}
		s.anthropicStartBlockLocked(idx, block, at)
	case "content_block_delta":
		idx := intValue(obj["index"])
		delta, _ := obj["delta"].(map[string]any)
		if delta == nil {
			return
		}
		s.anthropicDeltaLocked(idx, delta, at)
	case "content_block_stop":
		if m := s.anthropicBlocks[intValue(obj["index"])]; m != nil {
			m.complete = true
		}
	case "message_stop":
		s.finishAnthropicLocked()
	case "error":
		s.failAnthropicLocked(anthropicError(obj))
	case "ping":
		// keep-alive
	}
}

func (s *AguiState) anthropicStartBlockLocked(idx int, block map[string]any, at time.Time) {
	m := &aguiMessage{role: "assistant", startedAt: at}
	switch str(block["type"]) {
	case "text":
		m.kind = AguiText
		m.text.WriteString(str(block["text"]))
	case "thinking":
		m.kind = AguiReasoning
		m.text.WriteString(str(block["thinking"]))
	case "redacted_thinking":
		m.kind = AguiReasoning
		m.text.WriteString("[redacted thinking]")
		m.complete = true
	case "tool_use", "server_tool_use":
		m.kind = AguiToolCall
		m.toolCallID = str(block["id"])
		m.toolName = str(block["name"])
		if input, ok := block["input"]; ok {
			text := contentText(input)
			if text != "" && text != "{}" {
				m.args.WriteString(text)
			}
		}
	default:
		return
	}
	s.anthropicBlocks[idx] = m
	s.messages = append(s.messages, m)
}

func (s *AguiState) anthropicDeltaLocked(idx int, delta map[string]any, at time.Time) {
	m := s.anthropicBlocks[idx]
	switch str(delta["type"]) {
	case "text_delta":
		if m == nil || m.kind != AguiText {
			m = &aguiMessage{kind: AguiText, role: "assistant", startedAt: at}
			s.anthropicBlocks[idx] = m
			s.messages = append(s.messages, m)
		}
		m.text.WriteString(str(delta["text"]))
	case "thinking_delta":
		if m == nil || m.kind != AguiReasoning {
			m = &aguiMessage{kind: AguiReasoning, startedAt: at}
			s.anthropicBlocks[idx] = m
			s.messages = append(s.messages, m)
		}
		m.text.WriteString(str(delta["thinking"]))
	case "input_json_delta":
		if m == nil || m.kind != AguiToolCall {
			m = &aguiMessage{kind: AguiToolCall, toolCallID: fmt.Sprintf("toolu_%d", idx), startedAt: at}
			s.anthropicBlocks[idx] = m
			s.messages = append(s.messages, m)
		}
		m.args.WriteString(str(delta["partial_json"]))
	case "signature_delta", "citations_delta":
		// Signatures and citations are not rendered in the Agent card.
	}
}

func (s *AguiState) finishAnthropicLocked() {
	for _, m := range s.anthropicBlocks {
		m.complete = true
	}
	s.anthropicBlocks = map[int]*aguiMessage{}
	if s.status == AguiRunning {
		s.status = AguiFinished
	}
}

func (s *AguiState) failAnthropicLocked(message string) {
	for _, m := range s.anthropicBlocks {
		m.complete = true
	}
	s.anthropicBlocks = map[int]*aguiMessage{}
	s.status = AguiError
	s.errMsg = defaultStr(message, "Anthropic stream error")
}

func anthropicError(obj map[string]any) string {
	if e, ok := obj["error"].(map[string]any); ok {
		return str(e["message"])
	}
	return str(obj["message"])
}
