package ui

import (
	"testing"
	"time"

	"api-z/httpclient"
)

// TestSSEParseEventsPerf measures the streaming hot path in-process: SSE
// line parse + AGUI state apply for 10k deltas, with no HTTP or spool I/O,
// so run-to-run diffs are not dominated by network scheduling.
func TestSSEParseEventsPerf(t *testing.T) {
	perfGate(t)
	const n = 10_000
	lines := make([]string, 0, 2*n+10)
	lines = append(lines,
		`data: {"type":"RUN_STARTED"}`, "",
		`data: {"type":"TEXT_MESSAGE_START","messageId":"m","role":"assistant"}`, "",
	)
	for range n {
		lines = append(lines, `data: {"type":"TEXT_MESSAGE_CONTENT","messageId":"m","delta":"0123456789"}`, "")
	}
	lines = append(lines,
		`data: {"type":"TEXT_MESSAGE_END","messageId":"m"}`, "",
		`data: {"type":"RUN_FINISHED"}`, "",
	)
	at := time.Time{}
	res := perfCaseUnit(t, "sse", "parse-10k-events", "op", n, 10, func() {
		var parser httpclient.SSEParser
		state := httpclient.NewAguiState()
		for _, line := range lines {
			if ev, ok := parser.Line(line, at); ok {
				state.Apply(ev)
			}
		}
	})
	perfNotes(t, "sse", "parse-10k-events", "10k AGUI deltas through SSEParser+AguiState, no I/O")
	checkBudget(t, "sse parse-10k-events p50", res.P50, 250*time.Millisecond)
}
