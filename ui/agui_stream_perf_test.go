package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

func TestRefreshAguiRowsAppendsTail(t *testing.T) {
	msg := httpclient.AguiMessage{
		Kind: httpclient.AguiText,
		ID:   "m",
		Role: "assistant",
		Text: strings.Repeat("a", 2500),
	}
	ed := &Editor{}
	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg}})

	if got, want := len(ed.aguiRows), 3; got != want {
		t.Fatalf("rows after first snapshot = %d, want %d", got, want)
	}
	first := ed.aguiRows[0].text

	msg.Text += strings.Repeat("b", 100)
	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg}})
	if ed.aguiRows[0].text != first {
		t.Fatalf("appending re-split a finished chunk: %q -> %q", first, ed.aguiRows[0].text)
	}
	if got := joinAguiText(ed.aguiRows); got != msg.Text {
		t.Fatalf("rows hold %d bytes, want %d", len(got), len(msg.Text))
	}

	msg.Complete = true
	rows := len(ed.aguiRows)
	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg}})
	if len(ed.aguiRows) != rows {
		t.Fatalf("completing a message changed its rows: %d -> %d", rows, len(ed.aguiRows))
	}
	if !ed.aguiRows[len(ed.aguiRows)-1].msg.Complete {
		t.Fatal("completed message did not update its rows")
	}

	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg, snapToolCall()}})
	if last := ed.aguiRows[len(ed.aguiRows)-1]; last.kind != httpclient.AguiToolCall {
		t.Fatalf("appended message kind = %v, want tool call", last.kind)
	}
	tool := snapToolCall()
	tool.Result = "ok"
	rows = len(ed.aguiRows)
	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg, tool}})
	if len(ed.aguiRows) != rows {
		t.Fatalf("tool result changed row count: %d -> %d", rows, len(ed.aguiRows))
	}
	if last := ed.aguiRows[len(ed.aguiRows)-1]; last.msg.Result != "ok" {
		t.Fatalf("tool result row = %q", last.msg.Result)
	}

	msg.Text = "replaced"
	ed.refreshAguiRows(httpclient.AguiSnapshot{Messages: []httpclient.AguiMessage{msg}})
	if len(ed.aguiRows) != 1 || ed.aguiRows[0].text != "replaced" {
		t.Fatalf("replaced text rows = %+v", ed.aguiRows)
	}
}

func snapToolCall() httpclient.AguiMessage {
	return httpclient.AguiMessage{
		Kind: httpclient.AguiToolCall, ID: "tool", ToolName: "search", Complete: true,
	}
}

func joinAguiText(rows []aguiRow) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(row.text)
	}
	return b.String()
}

func TestRootAguiStreamingFrames(t *testing.T) {
	const deltas = 600
	delta := strings.Repeat("streaming text line with spaces. ", 6)
	var done atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		fl.Flush()
		for range deltas {
			fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":%q}\n\n", delta)
			fl.Flush()
			time.Sleep(time.Millisecond)
		}
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
		done.Store(true)
	}))
	defer srv.Close()

	paths := app.PathsAt(t.TempDir(), t.TempDir())
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Stream")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Stream", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: text/event-stream"})
	tree, err := store.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1400, 900)
	tt.Frame()
	if err := tt.Click("GET Stream"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if ed := root.editorByID(rid); ed != nil {
		ed.StreamMode = 2
	}
	sess := root.session(rid)
	var times []time.Duration
	for !done.Load() {
		start := time.Now()
		tt.Frame()
		times = append(times, time.Since(start))
	}
	sess.Wait()
	tt.Frame()
	if len(times) == 0 {
		t.Fatal("stream finished before any frame was measured")
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	p := func(q float64) time.Duration { return times[int(float64(len(times)-1)*q)] }
	var sum time.Duration
	for _, d := range times {
		sum += d
	}
	t.Logf("AGUI streaming frames=%d text=%d bytes mean=%s p50=%s p90=%s p99=%s max=%s",
		len(times), deltas*len(delta), sum/time.Duration(len(times)), p(0.5), p(0.9), p(0.99), times[len(times)-1])
	if got := p(0.9); got > 16*time.Millisecond {
		t.Fatalf("AGUI streaming p90 %s exceeds 16ms budget", got)
	}
}
