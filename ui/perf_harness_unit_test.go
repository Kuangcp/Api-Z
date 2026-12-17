package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-z/metrics"
)

func TestPerfFileNameSanitizes(t *testing.T) {
	got := perfFileName("kcp-manjaro", "9f3c2ab")
	if !strings.HasSuffix(got, "_9f3c2ab_kcp-manjaro.json") {
		t.Fatalf("name = %q", got)
	}
	if _, err := time.Parse("20060102_150405", got[:15]); err != nil {
		t.Fatalf("name should start with local YYYYMMDD_HHMMSS: %q", got)
	}
	if got := perfFileName("a b/c", ""); !strings.HasSuffix(got, "_unknown_a-b-c.json") {
		t.Fatalf("name = %q", got)
	}
}

func TestPerfAggregateCasesTakesMedianAcrossRounds(t *testing.T) {
	old := perfReport
	perfReport = metrics.NewReport("headless")
	t.Cleanup(func() { perfReport = old })

	for _, p := range []float64{1, 3, 2} {
		perfReport.Add(metrics.Case{
			Suite: "ui", Case: "frame", Size: 10, Unit: "frame", Samples: 5,
			P50Ms: p, P90Ms: p * 2, P95Ms: p * 3, P99Ms: p * 4, MaxMs: p * 5,
			AllocsPerOp: int64(p * 10), BytesPerOp: int64(p * 100),
		})
	}
	perfAggregateCases()
	if len(perfReport.Cases) != 1 {
		t.Fatalf("cases = %d", len(perfReport.Cases))
	}
	got := perfReport.Cases[0]
	if got.Rounds != 3 || got.Samples != 15 {
		t.Fatalf("rounds/samples = %d/%d", got.Rounds, got.Samples)
	}
	if got.P50Ms != 2 || got.P95Ms != 6 || got.P99Ms != 8 || got.MaxMs != 10 {
		t.Fatalf("percentiles = %+v", got)
	}
	if got.AllocsPerOp != 20 || got.BytesPerOp != 200 {
		t.Fatalf("allocs = %d/%d", got.AllocsPerOp, got.BytesPerOp)
	}
	if got.SpreadPct != 100 {
		t.Fatalf("spread = %v, want (3-1)/2*100 = 100", got.SpreadPct)
	}
}

func TestPerfWriteToWritesJSON(t *testing.T) {
	old := perfReport
	perfReport = metrics.NewReport("headless")
	perfReport.Add(metrics.Case{Suite: "unit", Case: "write", Unit: "op", Samples: 1, P50Ms: 1})
	t.Cleanup(func() { perfReport = old })

	path := filepath.Join(t.TempDir(), "report.json")
	if err := perfWriteTo(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"suite": "unit"`) {
		t.Fatalf("report = %s", data)
	}
}

func TestPerfWriteNoopWithoutReport(t *testing.T) {
	old := perfReport
	perfReport = nil
	t.Cleanup(func() { perfReport = old })

	path := filepath.Join(t.TempDir(), "report.json")
	if err := perfWriteTo(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("report should not be written without API_Z_PERF, stat err = %v", err)
	}
}

type budgetRecorder struct {
	failed int
}

func (b *budgetRecorder) Errorf(string, ...any) { b.failed++ }

func TestCheckBudgetReportsEveryMiss(t *testing.T) {
	rec := &budgetRecorder{}
	checkBudget(rec, "x", 20*time.Millisecond, 10*time.Millisecond)
	checkBudget(rec, "y", 5*time.Millisecond, 10*time.Millisecond)
	if rec.failed != 1 {
		t.Fatalf("failed = %d, want 1", rec.failed)
	}
}
