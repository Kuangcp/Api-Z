package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"api-z/app"
	"api-z/metrics"
)

// TestMain runs the headless perf harness when API_Z_PERF is set: the
// report is written on exit so one run yields a single JSON.
func TestMain(m *testing.M) {
	perfInit()
	code := m.Run()
	perfWrite()
	os.Exit(code)
}

// perfReport is non-nil when this run has API_Z_PERF / API_Z_PERF_OUT, so
// every perfCase adds to it.
var perfReport *metrics.Report

func perfEnabled() bool {
	return os.Getenv("API_Z_PERF") != "" || os.Getenv("API_Z_PERF_OUT") != ""
}

func perfInit() {
	if !perfEnabled() {
		return
	}
	rep := metrics.NewReport("headless")
	if rep.Env.Revision == "unknown" {
		// go test binaries carry no VCS fingerprint; fall back to git.
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			if rev := strings.TrimSpace(string(out)); rev != "" {
				rep.Env.Revision = rev
			}
		}
	}
	perfReport = rep
}

// perfResult is one scenario's percentiles; tests use it for budget
// assertions.
type perfResult struct {
	P50, P90, P95, P99, Max time.Duration
}

// perfCase samples fn samples times as one "frame".
func perfCase(t *testing.T, suite, name string, size, samples int, fn func()) perfResult {
	t.Helper()
	return perfCaseUnit(t, suite, name, "frame", size, samples, fn)
}

// perfCaseUnit is perfCase with an explicit unit ("frame" or "op").
func perfCaseUnit(t *testing.T, suite, name, unit string, size, samples int, fn func()) perfResult {
	t.Helper()
	return perfSample(t, suite, name, unit, size, samples, 1, func() func() { return fn })
}

// perfCasesBatched times batch calls of fn per sample and reports per-call
// values: microsecond-scale operations otherwise move with scheduler noise
// and CPU frequency, making run-to-run diffs useless.
func perfCasesBatched(t *testing.T, suite, name, unit string, size, samples, batch int, fn func()) perfResult {
	t.Helper()
	return perfSample(t, suite, name, unit, size, samples, batch, func() func() {
		return func() {
			for range batch {
				fn()
			}
		}
	})
}

// perfCaseSetup calls setup before each sample (not timed) and times only
// the returned step, for one-off costs like a first frame.
func perfCaseSetup(t *testing.T, suite, name string, size, samples int, setup func() func()) perfResult {
	t.Helper()
	return perfSample(t, suite, name, "frame", size, samples, 1, setup)
}

func perfSample(t *testing.T, suite, name, unit string, size, samples, batch int, prepare func() func()) perfResult {
	t.Helper()
	if samples <= 0 {
		samples = 1
	}
	// Warm up code paths, allocator, page cache and text shaping before
	// timing; frame workloads need the most (first measured frames ran 2x
	// slower than steady state).
	// CPU/timer frequency ramp and cache warming; short loops otherwise
	// move with the first frames after a process starts.
	const warmup = 10
	for range warmup {
		prepare()()
	}
	times := make([]time.Duration, samples)
	runtime.GC()
	// No ReadMemStats in the timed loop: it perturbs the next frame's time.
	// Frame scenarios allocate little, so disabling GC keeps background
	// marking from moving the median; op scenarios (large parses) keep GC
	// and collect before each sample outside the timer.
	if unit == "frame" {
		defer debug.SetGCPercent(debug.SetGCPercent(-1))
		defer runtime.GC()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := range samples {
		if unit == "op" {
			runtime.GC()
		}
		step := prepare()
		start := time.Now()
		step()
		times[i] = time.Since(start)
	}
	// Sample allocations outside the timer; the first few samples suffice.
	allocSamples := min(samples, 5)
	var mallocs, bytes uint64
	var before, after runtime.MemStats
	for range allocSamples {
		step := prepare()
		runtime.ReadMemStats(&before)
		step()
		runtime.ReadMemStats(&after)
		mallocs += after.Mallocs - before.Mallocs
		bytes += after.TotalAlloc - before.TotalAlloc
	}

	div := func(d time.Duration) time.Duration { return d / time.Duration(batch) }
	for i := range times {
		times[i] = div(times[i])
	}
	res := perfResult{
		P50: metrics.Median(times),
		P90: metrics.Pct(times, 0.90),
		P95: metrics.Pct(times, 0.95),
		P99: metrics.Pct(times, 0.99),
	}
	for _, d := range times {
		if d > res.Max {
			res.Max = d
		}
	}
	if perfReport != nil {
		perfReport.Add(metrics.Case{
			Suite:       suite,
			Case:        name,
			Size:        size,
			Unit:        unit,
			Samples:     samples,
			P50Ms:       float64(res.P50) / float64(time.Millisecond),
			P90Ms:       float64(res.P90) / float64(time.Millisecond),
			P95Ms:       float64(res.P95) / float64(time.Millisecond),
			P99Ms:       float64(res.P99) / float64(time.Millisecond),
			MaxMs:       float64(res.Max) / float64(time.Millisecond),
			AllocsPerOp: int64(mallocs) / int64(allocSamples) / int64(batch),
			BytesPerOp:  int64(bytes) / int64(allocSamples) / int64(batch),
		})
	}
	t.Logf("perf %s/%s size=%d samples=%d p50=%v p90=%v p99=%v", suite, name, size, samples, res.P50, res.P90, res.P99)
	return res
}

// perfRecord adds a pre-measured set of samples to the report, for suites
// whose timing loop cannot be a single perfCase closure (streaming).
func perfRecord(t *testing.T, suite, name, unit string, size int, times []time.Duration) {
	t.Helper()
	if len(times) == 0 {
		return
	}
	sorted := append([]time.Duration(nil), times...)
	slices.Sort(sorted)
	var sum time.Duration
	for _, d := range times {
		sum += d
	}
	var maxDur time.Duration
	for _, d := range times {
		if d > maxDur {
			maxDur = d
		}
	}
	t.Logf("perf %s/%s size=%d samples=%d mean=%v p50=%v p90=%v p99=%v", suite, name, size,
		len(times), sum/time.Duration(len(times)), metrics.Pct(sorted, 0.5), metrics.Pct(sorted, 0.9), metrics.Pct(sorted, 0.99))
	if perfReport == nil {
		return
	}
	perfReport.Add(metrics.Case{
		Suite:   suite,
		Case:    name,
		Size:    size,
		Unit:    unit,
		Samples: len(times),
		P50Ms:   float64(metrics.Pct(sorted, 0.5)) / float64(time.Millisecond),
		P90Ms:   float64(metrics.Pct(sorted, 0.9)) / float64(time.Millisecond),
		P95Ms:   float64(metrics.Pct(sorted, 0.95)) / float64(time.Millisecond),
		P99Ms:   float64(metrics.Pct(sorted, 0.99)) / float64(time.Millisecond),
		MaxMs:   float64(maxDur) / float64(time.Millisecond),
	})
}

// perfNotes adds a note to the latest case with this suite/name (data size,
// workload description).
func perfNotes(t *testing.T, suite, name, notes string) {
	t.Helper()
	if perfReport == nil {
		return
	}
	for i := len(perfReport.Cases) - 1; i >= 0; i-- {
		c := &perfReport.Cases[i]
		if c.Suite == suite && c.Case == name {
			c.Notes = notes
			return
		}
	}
	t.Fatalf("perfNotes: case %s/%s not recorded", suite, name)
}

// perfGate admits only heavy scenarios: skipped under -short and without
// API_Z_PERF.
func perfGate(t *testing.T) {
	t.Helper()
	skipPerf(t)
	if perfReport == nil {
		t.Skip("重场景基准只在 API_Z_PERF=1 / API_Z_PERF_OUT 下运行")
	}
}

// skipPerf skips performance budget tests under -short; they stay in the
// normal suite otherwise so a regression fails make test too.
func skipPerf(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("性能基准在 -short 模式跳过")
	}
}

// perfFileName yields <local time>_<rev>_<host>.json, sanitizing the host.
func perfFileName(host, rev string) string {
	if rev == "" {
		rev = "unknown"
	}
	if host == "" {
		host = "unknown"
	}
	var b strings.Builder
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return fmt.Sprintf("%s_%s_%s.json", time.Now().Format("20060102_150405"), rev, b.String())
}

// perfAggregateCases merges the same case from -count=N rounds: each
// percentile and allocation figure is the median over rounds, samples add
// up, Rounds records the count. Single-round reports stay untouched.
func perfAggregateCases() {
	if perfReport == nil || len(perfReport.Cases) == 0 {
		return
	}
	type key struct {
		suite, name string
		size        int
	}
	groups := map[key][]metrics.Case{}
	order := make([]key, 0, len(perfReport.Cases))
	for _, c := range perfReport.Cases {
		k := key{c.Suite, c.Case, c.Size}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	if len(order) == len(perfReport.Cases) {
		return
	}
	merged := make([]metrics.Case, 0, len(order))
	for _, k := range order {
		cs := groups[k]
		out := cs[len(cs)-1] // metadata (Unit, Notes) from the last round
		out.Samples = 0
		out.Rounds = len(cs)
		for _, c := range cs {
			out.Samples += c.Samples
		}
		out.P50Ms = medianFloat(cs, func(c metrics.Case) float64 { return c.P50Ms })
		out.P90Ms = medianFloat(cs, func(c metrics.Case) float64 { return c.P90Ms })
		out.P95Ms = medianFloat(cs, func(c metrics.Case) float64 { return c.P95Ms })
		out.P99Ms = medianFloat(cs, func(c metrics.Case) float64 { return c.P99Ms })
		out.MaxMs = medianFloat(cs, func(c metrics.Case) float64 { return c.MaxMs })
		out.SpreadPct = spreadPct(cs, func(c metrics.Case) float64 { return c.P50Ms })
		out.AllocSpreadPct = spreadPct(cs, func(c metrics.Case) float64 { return float64(c.AllocsPerOp) })
		out.AllocsPerOp = medianInt(cs, func(c metrics.Case) int64 { return c.AllocsPerOp })
		out.BytesPerOp = medianInt(cs, func(c metrics.Case) int64 { return c.BytesPerOp })
		merged = append(merged, out)
	}
	perfReport.Cases = merged
}

// spreadPct is (max-min)/median*100 across rounds: the run-to-run jitter
// this machine showed for the case.
func spreadPct(cs []metrics.Case, get func(metrics.Case) float64) float64 {
	if len(cs) < 2 {
		return 0
	}
	lo, hi := get(cs[0]), get(cs[0])
	for _, c := range cs[1:] {
		v := get(c)
		lo = min(lo, v)
		hi = max(hi, v)
	}
	med := medianFloat(cs, get)
	if med <= 0 {
		return 0
	}
	return (hi - lo) / med * 100
}

func medianFloat(cs []metrics.Case, get func(metrics.Case) float64) float64 {
	vals := make([]float64, len(cs))
	for i, c := range cs {
		vals[i] = get(c)
	}
	slices.Sort(vals)
	return vals[len(vals)/2]
}

func medianInt(cs []metrics.Case, get func(metrics.Case) int64) int64 {
	vals := make([]int64, len(cs))
	for i, c := range cs {
		vals[i] = get(c)
	}
	slices.Sort(vals)
	return vals[len(vals)/2]
}

// perfWriteTo writes the current report to path, or does nothing without
// one.
func perfWriteTo(path string) error {
	if perfReport == nil {
		return nil
	}
	perfAggregateCases()
	perfReport.Finish()
	return perfReport.WriteJSON(path)
}

// perfWrite writes the report before TestMain exits: API_Z_PERF_OUT wins,
// otherwise it goes to <config>/perf/.
func perfWrite() {
	if perfReport == nil {
		return
	}
	path := os.Getenv("API_Z_PERF_OUT")
	if path == "" {
		paths, err := app.DefaultPaths()
		if err != nil {
			fmt.Fprintf(os.Stderr, "perf: resolve config dir: %v\n", err)
			return
		}
		path = filepath.Join(paths.ConfigDir, "perf", perfFileName(perfReport.Env.Host, perfReport.Env.Revision))
	}
	if err := perfWriteTo(path); err != nil {
		fmt.Fprintf(os.Stderr, "perf: write report: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "perf: report written to %s\n", path)
}

type budgetT interface {
	Errorf(format string, args ...any)
}

// checkBudget uses Errorf, not Fatalf, so one exceeding size does not stop
// the rest.
func checkBudget(t budgetT, label string, got, lim time.Duration) {
	if lim > 0 && got > lim {
		t.Errorf("%s %v exceeds %v", label, got, lim)
	}
}
