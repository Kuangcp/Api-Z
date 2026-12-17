package ui

import (
	"testing"
	"time"

	"api-z/metrics"
)

func TestWindowPerfReportRecordsSegments(t *testing.T) {
	start := time.Now()
	frames := make([]windowFrame, 100)
	for i := range frames {
		f := windowFrame{at: start.Add(time.Duration(i) * 16 * time.Millisecond)}
		if i < 50 {
			f.total, f.build, f.layout, f.paint, f.present = 1600*time.Microsecond, 200*time.Microsecond, 100*time.Microsecond, 1100*time.Microsecond, 100*time.Microsecond
			f.allocs = 100
		} else {
			// Second half twice as slow and allocating twice as much: the
			// segment spread must show it.
			f.total, f.build, f.layout, f.paint, f.present = 3200*time.Microsecond, 400*time.Microsecond, 200*time.Microsecond, 2200*time.Microsecond, 200*time.Microsecond
			f.allocs = 200
		}
		frames[i] = f
	}
	rep := windowPerfReport(metrics.Env{}, frames)
	if len(rep.Cases) != 6 {
		t.Fatalf("cases = %d, want frame/build/paint/present/layout/interval", len(rep.Cases))
	}
	byName := map[string]metrics.Case{}
	for _, c := range rep.Cases {
		byName[c.Case] = c
	}
	frame := byName["frame"]
	if frame.Samples != 100 || frame.P50Ms < 1.0 || frame.P50Ms > 3.4 {
		t.Fatalf("frame case = %+v", frame)
	}
	if frame.SpreadPct < 20 {
		t.Fatalf("frame spread = %v%%, want the slow half to show", frame.SpreadPct)
	}
	if frame.AllocSpreadPct < 20 {
		t.Fatalf("alloc spread = %v%%, want the alloc halves to show", frame.AllocSpreadPct)
	}
	if byName["interval"].Samples != 99 {
		t.Fatalf("interval samples = %d", byName["interval"].Samples)
	}
	if byName["interval"].SpreadPct != 0 {
		t.Fatalf("steady interval spread = %v%%, want 0", byName["interval"].SpreadPct)
	}
}
