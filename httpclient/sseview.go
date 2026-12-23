package httpclient

import (
	"encoding/json"
	"strings"
)

// SSEViewKind is the response view the format of an SSE stream calls for.
type SSEViewKind uint8

const (
	SSEViewRaw SSEViewKind = iota
	SSEViewModel
	SSEViewAgui
)

// SniffSSEView inspects the first limit events (every event when limit <= 0)
// and reports the response view their format fits: AG-UI protocol events pick
// the AGUI view, vendor model deltas (OpenAI Chat/Responses, Anthropic, or a
// bare "delta" string) pick Model, and anything else stays Raw.
func SniffSSEView(events []SSEEvent, limit int) SSEViewKind {
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	agui, model := 0, 0
	for _, ev := range events {
		switch sseViewKind(ev.Data) {
		case SSEViewAgui:
			agui++
		case SSEViewModel:
			model++
		}
	}
	if agui > 0 && agui >= model {
		return SSEViewAgui
	}
	if model > 0 {
		return SSEViewModel
	}
	return SSEViewRaw
}

// sseViewKind classifies one event's payload.
func sseViewKind(data string) SSEViewKind {
	if data == "" || data == "[DONE]" {
		return SSEViewRaw
	}
	obj := map[string]any{}
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return SSEViewRaw
	}
	if typ := str(obj["type"]); typ != "" {
		if isAguiViewEvent(typ) {
			return SSEViewAgui
		}
		if strings.HasPrefix(typ, "response.") || isAnthropicEvent(typ) {
			return SSEViewModel
		}
		return SSEViewRaw
	}
	if _, ok := obj["choices"]; ok {
		return SSEViewModel
	}
	if _, ok := obj["delta"]; ok {
		return SSEViewModel
	}
	return SSEViewRaw
}

// isAguiViewEvent reports the AG-UI protocol event types the AGUI view
// renders, as opposed to a vendor's model streaming format.
func isAguiViewEvent(typ string) bool {
	switch typ {
	case "MESSAGES_SNAPSHOT", "CUSTOM", "RAW":
		return true
	}
	for _, prefix := range []string{
		"RUN_", "TEXT_MESSAGE_", "REASONING_", "TOOL_CALL_", "STEP_", "STATE_", "ACTIVITY_",
	} {
		if strings.HasPrefix(typ, prefix) {
			return true
		}
	}
	return false
}
