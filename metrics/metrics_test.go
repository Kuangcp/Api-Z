package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPercentileAndMedian(t *testing.T) {
	sorted := []time.Duration{1, 2, 3, 4, 5}
	if got := Percentile(sorted, 0.5); got != 3 {
		t.Fatalf("p50 = %v", got)
	}
	if got := Percentile(sorted, 0.9); got != 4 {
		t.Fatalf("p90 = %v", got)
	}
	if got := Percentile(nil, 0.5); got != 0 {
		t.Fatalf("empty = %v", got)
	}
	samples := []time.Duration{5, 1, 3}
	if got := Median(samples); got != 3 {
		t.Fatalf("median = %v", got)
	}
	if samples[0] != 5 {
		t.Fatalf("Pct/Median reordered the caller's slice: %v", samples)
	}
}

func TestSamplerRing(t *testing.T) {
	s := NewSampler(3)
	s.Add(3 * time.Millisecond)
	s.Add(1 * time.Millisecond)
	s.Add(2 * time.Millisecond)
	s.Add(4 * time.Millisecond) // evicts 3ms
	if got := s.Sorted(); len(got) != 3 || got[0] != 1*time.Millisecond || got[2] != 4*time.Millisecond {
		t.Fatalf("sorted = %v", got)
	}
	if got := s.Median(); got != 2*time.Millisecond {
		t.Fatalf("median = %v", got)
	}
	if got := s.P90(); got != 2*time.Millisecond {
		t.Fatalf("p90 = %v", got)
	}
}

func TestReportWriteJSON(t *testing.T) {
	rep := NewReport("headless")
	rep.Env.Host = "test-host"
	rep.Add(Case{Suite: "s", Case: "c", Size: 1, Unit: "frame", Samples: 2, P50Ms: 1.5, P90Ms: 2, P99Ms: 3, MaxMs: 4})
	path := filepath.Join(t.TempDir(), "nested", "report.json")
	if err := rep.WriteJSON(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != ReportSchema || got.Kind != "headless" || len(got.Cases) != 1 {
		t.Fatalf("report = %+v", got)
	}
	if got.Cases[0].P50Ms != 1.5 || got.Env.Host != "test-host" {
		t.Fatalf("case/env = %+v %+v", got.Cases[0], got.Env)
	}
}

func TestCaptureEnvFillsStableFields(t *testing.T) {
	env := CaptureEnv()
	if env.Host == "" || env.OS == "" || env.Arch == "" || env.GoVersion == "" {
		t.Fatalf("env = %+v", env)
	}
	if env.Revision == "" {
		t.Fatal("revision should never be empty")
	}
}
