package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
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

func TestMCPResponseDeselectDoesNotPanic(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	sess := app.NewSession("test-mcp-response", paths, store, root.client)
	msgs := []mcpMessage{
		{Kind: "result", Summary: "first", Raw: []byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`)},
		{Kind: "result", Summary: "second", Raw: []byte(`{"jsonrpc":"2.0","id":2,"result":{"ok":true}}`)},
	}
	ed := &Editor{
		root: root, mcpMsgs: msgs, mcpMsgSel: 0,
		mcpMsgEd:    mcpMessageEditor(msgs[0], root.bodyEditorFont()),
		mcpMsgSplit: 65,
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ed.mcpResponseView(c, sess, app.SessionSnapshot{})
	}, 900, 600)
	tt.Frame()

	if err := tt.Click("MCP 消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ed.mcpMsgEd != nil || ed.mcpMsgSel != -1 {
		t.Fatalf("deselect = sel %d ed %v", ed.mcpMsgSel, ed.mcpMsgEd != nil)
	}
}
