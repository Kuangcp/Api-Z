package app

import (
	"testing"

	"api-z/httpclient"
)

func TestRunHintFromSpec(t *testing.T) {
	spec := httpclient.Spec{
		Headers: []httpclient.Header{
			{Name: "X-Thread-Id", Value: "T1"},
			{Name: "X-Run-Id", Value: "R1"},
		},
		Body: []byte(`{"metadata":{"conversation_id":"T2"},"previous_response_id":"resp_1"}`),
	}
	h := RunHintFromSpec(spec)
	if h.ThreadID != "T1" || h.RunID != "R1" || h.PreviousResponseID != "resp_1" {
		t.Fatalf("hint = %#v", h)
	}
	if got := RunGroupID(h); got != "thread:T1" {
		t.Fatalf("group = %q", got)
	}

	h = RunHintFromSpec(httpclient.Spec{Body: []byte(`{"threadId":"T3"}`)})
	if h.ThreadID != "T3" {
		t.Fatalf("camel hint = %#v", h)
	}
	h = RunHintFromSpec(httpclient.Spec{Body: []byte(`{"metadata":{"thread_id":"T4"}}`)})
	if h.ThreadID != "T4" {
		t.Fatalf("metadata hint = %#v", h)
	}
}

func TestRunHintFromMetaAndMerge(t *testing.T) {
	meta := RunHintFromMeta(`{"runKey":"R9","threadKey":"T9","previousResponseId":"p9"}`)
	if meta.RunID != "R9" || meta.ThreadID != "T9" || meta.PreviousResponseID != "p9" {
		t.Fatalf("meta = %#v", meta)
	}
	merged := MergeRunHints(meta, RunHint{RunID: "R2", ThreadID: "T2"})
	if merged.RunID != "R9" || merged.ThreadID != "T9" || merged.PreviousResponseID != "p9" {
		t.Fatalf("merged = %#v", merged)
	}
	if RunGroupID(RunHint{RunID: "R1"}) != "run:R1" || RunDisplayID("thread:T1") != "T1" {
		t.Fatalf("display/group mismatch")
	}
}
