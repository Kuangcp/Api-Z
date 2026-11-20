package ui

import (
	"strings"
	"testing"
)

func TestParseMCPMessage(t *testing.T) {
	msg, ok := parseMCPMessage([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"hello"}]}}`))
	if !ok || msg.Kind != "result" || msg.ID != "1" || !strings.Contains(msg.Summary, "hello") {
		t.Fatalf("result = %#v", msg)
	}
	msg, ok = parseMCPMessage([]byte(`{"jsonrpc":"2.0","method":"notifications/progress","params":{"progress":1}}`))
	if !ok || msg.Kind != "notification" || msg.Method != "notifications/progress" {
		t.Fatalf("notification = %#v", msg)
	}
	msg, ok = parseMCPMessage([]byte(`{"jsonrpc":"2.0","id":2,"error":{"code":-32602,"message":"bad args"}}`))
	if !ok || msg.Kind != "error" || msg.ID != "2" || msg.Summary != "bad args" {
		t.Fatalf("error = %#v", msg)
	}
	msg, ok = parseMCPMessage([]byte(`{"jsonrpc":"2.0","id":3,"result":{"resultType":"input_required","inputRequests":{"login":{"method":"elicitation/create"}}}}`))
	if !ok || msg.Kind != "input" || !strings.Contains(msg.Summary, "1") {
		t.Fatalf("input required = %#v", msg)
	}
}
