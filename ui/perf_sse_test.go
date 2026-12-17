package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-z/app"
	"api-z/httpclient"
)

// TestSessionManyEventsPerf measures the streaming hot path (SSE parse +
// AGUI/model state) for 10k events through app.Session, with no UI frames.
func TestSessionManyEventsPerf(t *testing.T) {
	perfGate(t)
	const n = 10_000
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		for i := range n {
			fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":\"0123456789\"}\n\n")
			if i%200 == 0 {
				fl.Flush()
			}
		}
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	res := perfCaseSetup(t, "sse", "parse-10k-events", n, 3, func() func() {
		s := app.NewSession("perf-many", app.PathsAt(t.TempDir(), t.TempDir()), nil, nil)
		return func() {
			s.Start(httpclient.Spec{Method: "GET", URL: srv.URL, RequestTimeout: 10 * time.Second})
			s.Wait()
		}
	})
	perfNotes(t, "sse", "parse-10k-events", "10k AGUI deltas, no UI frames")
	checkBudget(t, "sse parse-10k-events p50", res.P50, time.Second)
}
