package main

import (
	"strings"
	"testing"

	"api-z/metrics"
)

func report(cases ...metrics.Case) *metrics.Report {
	rep := metrics.NewReport("headless")
	rep.Cases = cases
	return rep
}

func TestCompareSeparatesNoiseFromRegression(t *testing.T) {
	a := report(
		metrics.Case{Suite: "s", Case: "micro", Unit: "op", Size: 1, P50Ms: 0.100, P95Ms: 0.140, P99Ms: 0.180, AllocsPerOp: 40},
		metrics.Case{Suite: "s", Case: "tail", Unit: "frame", Size: 2, P50Ms: 2.000, P95Ms: 3.000, P99Ms: 4.000},
	)
	b := report(
		// +5%: inside the p50 band, and the alloc change is below the floor.
		metrics.Case{Suite: "s", Case: "micro", Unit: "op", Size: 1, P50Ms: 0.105, P95Ms: 0.150, P99Ms: 0.190, AllocsPerOp: 41},
		// +25% p50: beyond 5% and beyond the 0.2µs floor.
		metrics.Case{Suite: "s", Case: "tail", Unit: "frame", Size: 2, P50Ms: 2.500, P95Ms: 3.200, P99Ms: 4.100},
	)
	out, slower := compare(a, b, false)
	if slower != 1 {
		t.Fatalf("slower = %d, want 1 (only tail p50)\n%s", slower, out)
	}
	if !strings.Contains(out, "significant: 1 slower, 0 faster") {
		t.Fatalf("missing significance summary:\n%s", out)
	}
	if !strings.Contains(out, "noise band: p50 ±5%") {
		t.Fatalf("missing noise band legend:\n%s", out)
	}
}

func TestCompareIgnoresTinyAbsolutes(t *testing.T) {
	// 5.5µs → 6µs is +9%, but the shift (0.5µs) is above the 0.2µs floor,
	// so it counts; a 0.1µs → 0.11µs shift (+10%) stays under the floor.
	a := report(
		metrics.Case{Suite: "s", Case: "tiny", Unit: "op", P50Ms: 0.0001},
		metrics.Case{Suite: "s", Case: "small", Unit: "op", P50Ms: 0.0055},
	)
	b := report(
		metrics.Case{Suite: "s", Case: "tiny", Unit: "op", P50Ms: 0.00011},
		metrics.Case{Suite: "s", Case: "small", Unit: "op", P50Ms: 0.0060},
	)
	_, slower := compare(a, b, false)
	if slower != 1 {
		t.Fatalf("slower = %d, want 1 (only the 5.5µs case)", slower)
	}
}

func TestCompareTailFloor(t *testing.T) {
	// p95 +0.5ms (+50%) on a 1ms frame is tail jitter: under the 1ms tail
	// floor, so it must not count. A +2ms tail move is a real stall.
	a := report(metrics.Case{Suite: "s", Case: "frames", Unit: "frame", P95Ms: 1.0})
	b := report(metrics.Case{Suite: "s", Case: "frames", Unit: "frame", P95Ms: 1.5})
	if _, slower := compare(a, b, false); slower != 0 {
		t.Fatalf("0.5ms p95 move counted: slower = %d", slower)
	}
	b.Cases[0].P95Ms = 3.0
	if _, slower := compare(a, b, false); slower != 1 {
		t.Fatalf("2ms p95 move ignored: slower = %d", slower)
	}
}

func TestCompareAdaptsP50BandToRoundSpread(t *testing.T) {
	// 6% drift on a case whose rounds themselves spread 8% is noise.
	a := report(metrics.Case{Suite: "s", Case: "jittery", Unit: "op", P50Ms: 100, SpreadPct: 8})
	b := report(metrics.Case{Suite: "s", Case: "jittery", Unit: "op", P50Ms: 106})
	if _, slower := compare(a, b, false); slower != 0 {
		t.Fatalf("6%% drift with 8%% spread counted: slower = %d", slower)
	}
	// The adaptive band is capped at 15%: a 20% regression still counts.
	a.Cases[0].SpreadPct = 30
	b.Cases[0].P50Ms = 120
	if _, slower := compare(a, b, false); slower != 1 {
		t.Fatalf("20%% regression hidden by a wide spread: slower = %d", slower)
	}
}

func TestCompareAdaptsAllocBand(t *testing.T) {
	// +6.7% allocs with a 10% window spread is noise.
	a := report(metrics.Case{Suite: "frame", Case: "frame", Unit: "frame", AllocsPerOp: 300, AllocSpreadPct: 10})
	b := report(metrics.Case{Suite: "frame", Case: "frame", Unit: "frame", AllocsPerOp: 320})
	if _, slower := compare(a, b, false); slower != 0 {
		t.Fatalf("6.7%% alloc drift with 10%% spread counted: slower = %d", slower)
	}
	// Allocations doubling must still be caught (adaptive band caps at 20%).
	b.Cases[0].AllocsPerOp = 600
	if _, slower := compare(a, b, false); slower != 1 {
		t.Fatalf("doubled allocations hidden: slower = %d", slower)
	}
}

func TestCompareMissingCases(t *testing.T) {
	a := report(metrics.Case{Suite: "s", Case: "only-a", Unit: "op", P50Ms: 1})
	b := report(metrics.Case{Suite: "s", Case: "only-b", Unit: "op", P50Ms: 1})
	out, slower := compare(a, b, false)
	if slower != 0 {
		t.Fatalf("slower = %d, want 0", slower)
	}
	if !strings.Contains(out, "only-a") || !strings.Contains(out, "only-b") {
		t.Fatalf("cases missing from table:\n%s", out)
	}
}
