package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-z/httpclient"
)

func TestSessionRunIdentityAndPersistence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r1\",\"threadId\":\"t1\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m1\",\"delta\":\"hi\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	paths := testPaths(t)
	store, err := OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	runs := NewAgentRuns(store)
	sess := NewSession("req-run", paths, store, nil)
	sess.SetAgentRuns(runs)
	sess.Start(httpclient.Spec{Method: "GET", URL: srv.URL, RequestTimeout: 5 * time.Second})
	sess.Wait()

	snap := sess.Snapshot()
	if snap.RunID != "thread:t1" || snap.ThreadID != "t1" {
		t.Fatalf("snapshot run = %q thread = %q", snap.RunID, snap.ThreadID)
	}
	list, err := store.ListExchanges("req-run", 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("exchanges = %#v err = %v", list, err)
	}
	if list[0].RunID != "thread:t1" || list[0].ThreadID != "t1" {
		t.Fatalf("exchange run = %#v", list[0])
	}
	har, err := ReadHARResponse(list[0].HARPath)
	if err != nil || har.RunID != "thread:t1" || har.ThreadID != "t1" {
		t.Fatalf("har run = %#v err = %v", har, err)
	}
	run, ok := runs.Run("thread:t1")
	if !ok || len(run.Requests) != 1 || run.Requests[0].RequestID != "req-run" {
		t.Fatalf("run = %#v ok=%v", run, ok)
	}
}
