package ui

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/metrics"
)

// WindowPerfOptions configures the real-window benchmark.
type WindowPerfOptions struct {
	// Duration is the measured time after a fixed 2 s warmup.
	Duration time.Duration
}

const (
	windowPerfWarmup = 2 * time.Second
	// windowPerfBodyBytes is the AGUI text size rendered during the run,
	// matching the 600KB case the headless suite budgets.
	windowPerfBodyBytes = 600_000
)

var (
	windowFrameRE = regexp.MustCompile(`mygo: frame \d+ took ([0-9.]+) ms: build ([0-9.]+).*?layout ([0-9.]+), paint ([0-9.]+), present ([0-9.]+)`)
	windowAllocRE = regexp.MustCompile(`meanwhile the process made about ([0-9]+) allocations, ([0-9.]+) KB`)
)

type windowFrame struct {
	at                   time.Time
	total, build, layout time.Duration
	paint, present       time.Duration
	allocs               int64
	bytes                int64
}

// frameLogCollector parses mygo's MYGO_FRAME_STATS lines and forwards them.
type frameLogCollector struct {
	mu     sync.Mutex
	buf    []byte
	frames []windowFrame
}

func (c *frameLogCollector) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf = append(c.buf, p...)
	for {
		i := bytes.IndexByte(c.buf, '\n')
		if i < 0 {
			break
		}
		line := string(c.buf[:i])
		c.buf = c.buf[i+1:]
		c.parse(line)
	}
	return len(p), nil
}

func (c *frameLogCollector) parse(line string) {
	m := windowFrameRE.FindStringSubmatch(line)
	if m == nil {
		return
	}
	ms := func(s string) time.Duration {
		f, _ := strconv.ParseFloat(s, 64)
		return time.Duration(f * float64(time.Millisecond))
	}
	f := windowFrame{
		total:   ms(m[1]),
		build:   ms(m[2]),
		layout:  ms(m[3]),
		paint:   ms(m[4]),
		present: ms(m[5]),
	}
	const stamp = "2006/01/02 15:04:05.000000"
	if len(line) >= len(stamp) {
		if at, err := time.Parse(stamp, line[:len(stamp)]); err == nil {
			f.at = at
		}
	}
	if a := windowAllocRE.FindStringSubmatch(line); a != nil {
		f.allocs, _ = strconv.ParseInt(a[1], 10, 64)
		if kb, err := strconv.ParseFloat(a[2], 64); err == nil {
			f.bytes = int64(kb * 1024)
		}
	}
	c.frames = append(c.frames, f)
}

func (c *frameLogCollector) snapshot(since time.Time) []windowFrame {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]windowFrame, 0, len(c.frames))
	for _, f := range c.frames {
		if f.at.IsZero() || f.at.Before(since) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// RunWindowPerf opens a real window and renders a 600KB AGUI response,
// parsing mygo frame statistics into a JSON report. Output goes to
// <config>/perf-ui/ and the temporary data to perf-ui/tmp/<runID>/, never
// to the user's data directories.
func RunWindowPerf(opts WindowPerfOptions) error {
	if opts.Duration <= 0 {
		opts.Duration = 15 * time.Second
	}
	if err := os.Setenv("MYGO_FRAME_STATS", "all"); err != nil {
		return err
	}
	base, err := perfUIBaseDir()
	if err != nil {
		return err
	}
	runID := time.Now().Format("20060102_150405")
	env := metrics.CaptureEnv()
	if env.Revision == "unknown" {
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			env.Revision = strings.TrimSpace(string(out))
		}
	}
	runDir := filepath.Join(base, "tmp", runID+"_"+env.Revision+"_"+safeName(env.Host))
	paths := app.PathsAt(filepath.Join(runDir, "data"), filepath.Join(runDir, "config"))
	if err := paths.Ensure(); err != nil {
		return err
	}
	if err := app.InitLogs(paths.LogDir); err != nil {
		app.LogWarn("perf", "log init failed", "err", err.Error())
	}
	defer app.CloseLogs()

	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"type\":\"RUN_STARTED\",\"runId\":\"r\",\"threadId\":\"t\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_START\",\"messageId\":\"m\",\"role\":\"assistant\"}\n\n")
		fl.Flush()
		fmt.Fprintf(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"messageId\":\"m\",\"delta\":%q}\n\n",
			strings.Repeat("0123456789", windowPerfBodyBytes/10))
		fmt.Fprint(w, "data: {\"type\":\"TEXT_MESSAGE_END\",\"messageId\":\"m\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
		fl.Flush()
	}))
	defer srv.Close()

	cid, err := store.CreateCollection("perf")
	if err != nil {
		return err
	}
	rid, err := store.CreateRequest(cid, "", "Large AGUI")
	if err != nil {
		return err
	}
	if err := store.SaveRequest(app.Request{
		ID: rid, Name: "Large AGUI", Method: "GET", URL: srv.URL,
		HeadersText: "Accept: text/event-stream",
	}); err != nil {
		return err
	}
	tree, err := store.LoadTree()
	if err != nil {
		return err
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.openRequest(rid)
	if ed := root.editorByID(rid); ed != nil {
		ed.send()
	}
	if sess := root.session(rid); sess != nil {
		sess.Wait()
	}
	if ed := root.editorByID(rid); ed != nil {
		ed.StreamMode = 2
		ed.RespTab = 0
		ed.ReqTab = 0
	}

	collector := &frameLogCollector{}
	logFile, err := os.Create(filepath.Join(runDir, "frames.log"))
	if err != nil {
		return err
	}
	defer logFile.Close()
	oldWriter, oldFlags := log.Writer(), log.Flags()
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.SetOutput(io.MultiWriter(os.Stderr, logFile, collector))
	defer func() {
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
	}()

	mygo.App.SetName("api-z.perf-ui")
	runStarted := time.Now()
	var (
		win      *mygo.Window
		measure  time.Time
		quitOnce sync.Once
	)
	quit := func() {
		quitOnce.Do(func() { mygo.App.Quit() })
	}
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "api-z perf-ui",
			Width:     1280,
			Height:    800,
			Frameless: true,
			Content:   mygoui.View(root.View),
		})
		root.Attach(win)
		measure = time.Now().Add(windowPerfWarmup)
		go func() {
			ticker := time.NewTicker(16 * time.Millisecond)
			defer ticker.Stop()
			deadline := measure.Add(opts.Duration)
			for now := range ticker.C {
				if now.After(deadline) {
					break
				}
				win.Update(func() {})
			}
			time.Sleep(250 * time.Millisecond) // let the last frame land
			quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	frames := collector.snapshot(measure)
	if len(frames) < 10 {
		return fmt.Errorf("perf-ui: only %d frames captured", len(frames))
	}
	report := windowPerfReport(env, frames)
	report.DurationMs = time.Since(runStarted).Milliseconds()
	path := os.Getenv("API_Z_PERF_UI_OUT")
	if path == "" {
		path = filepath.Join(base, runID+"_"+env.Revision+"_"+safeName(env.Host)+".json")
	}
	if err := report.WriteJSON(path); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "perf-ui: report written to %s (data in %s)\n", path, runDir)
	return nil
}

func perfUIBaseDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("API_Z_PERF_UI_DIR")); v != "" {
		return v, nil
	}
	paths, err := app.DefaultPaths()
	if err != nil {
		return "", err
	}
	return filepath.Join(paths.ConfigDir, "perf-ui"), nil
}

func windowPerfReport(env metrics.Env, frames []windowFrame) *metrics.Report {
	rep := metrics.NewReport("window")
	rep.Env = env
	total := make([]time.Duration, len(frames))
	build := make([]time.Duration, len(frames))
	layout := make([]time.Duration, len(frames))
	paint := make([]time.Duration, len(frames))
	present := make([]time.Duration, len(frames))
	intervals := make([]time.Duration, 0, len(frames)-1)
	var allocs, bytes int64
	for i, f := range frames {
		total[i], build[i], layout[i] = f.total, f.build, f.layout
		paint[i], present[i] = f.paint, f.present
		allocs += f.allocs
		bytes += f.bytes
		if i > 0 && !frames[i-1].at.IsZero() && !f.at.IsZero() {
			if d := f.at.Sub(frames[i-1].at); d > 0 && d < time.Second {
				intervals = append(intervals, d)
			}
		}
	}
	n := int64(len(frames))
	frameCase := windowCase("frame", "frame", total, allocs/n, bytes/n, len(frames), "")
	frameCase.SpreadPct = windowP50Spread(frames, func(f windowFrame) time.Duration { return f.total })
	frameCase.AllocSpreadPct = windowAllocSpread(frames)
	rep.Add(frameCase)
	for _, item := range []struct {
		name string
		pick func(windowFrame) time.Duration
	}{
		{"build", func(f windowFrame) time.Duration { return f.build }},
		{"paint", func(f windowFrame) time.Duration { return f.paint }},
		{"present", func(f windowFrame) time.Duration { return f.present }},
		{"layout", func(f windowFrame) time.Duration { return f.layout }},
	} {
		item := item
		c := windowCase("frame", item.name, windowSeries(frames, item.pick), 0, 0, len(frames), "")
		c.SpreadPct = windowP50Spread(frames, item.pick)
		rep.Add(c)
	}
	note := ""
	if len(intervals) > 0 {
		med := metrics.Median(intervals)
		jank := 0
		for _, d := range intervals {
			if d > 2*med {
				jank++
			}
		}
		note = fmt.Sprintf("frame interval p50=%s; jank(>2x median)=%.1f%%", med, float64(jank)*100/float64(len(intervals)))
	}
	intervalCase := windowCase("frame", "interval", intervals, 0, 0, len(intervals), note)
	intervalCase.SpreadPct = durationP50Spread(intervals)
	rep.Add(intervalCase)
	return rep
}

func windowSeries(frames []windowFrame, pick func(windowFrame) time.Duration) []time.Duration {
	out := make([]time.Duration, len(frames))
	for i, f := range frames {
		out[i] = pick(f)
	}
	return out
}

// windowP50Spread is the spread of per-segment p50s, in percent: a long
// window run has no rounds, so its own drift is the noise estimate.
func windowP50Spread(frames []windowFrame, pick func(windowFrame) time.Duration) float64 {
	parts := windowFrameParts(frames, 5)
	vals := make([]float64, 0, len(parts))
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		ds := make([]time.Duration, len(part))
		for i, f := range part {
			ds[i] = pick(f)
		}
		vals = append(vals, float64(metrics.Median(ds)))
	}
	return pctSpread(vals)
}

func windowAllocSpread(frames []windowFrame) float64 {
	parts := windowFrameParts(frames, 5)
	vals := make([]float64, 0, len(parts))
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		var sum int64
		for _, f := range part {
			sum += f.allocs
		}
		vals = append(vals, float64(sum)/float64(len(part)))
	}
	return pctSpread(vals)
}

func durationP50Spread(ds []time.Duration) float64 {
	parts := durationParts(ds, 5)
	vals := make([]float64, 0, len(parts))
	for _, part := range parts {
		if len(part) > 0 {
			vals = append(vals, float64(metrics.Median(part)))
		}
	}
	return pctSpread(vals)
}

func windowFrameParts(frames []windowFrame, n int) [][]windowFrame {
	if n <= 0 || len(frames) == 0 {
		return nil
	}
	out := make([][]windowFrame, 0, n)
	for i := range n {
		lo := i * len(frames) / n
		hi := (i + 1) * len(frames) / n
		if hi > lo {
			out = append(out, frames[lo:hi])
		}
	}
	return out
}

func durationParts(ds []time.Duration, n int) [][]time.Duration {
	if n <= 0 || len(ds) == 0 {
		return nil
	}
	out := make([][]time.Duration, 0, n)
	for i := range n {
		lo := i * len(ds) / n
		hi := (i + 1) * len(ds) / n
		if hi > lo {
			out = append(out, ds[lo:hi])
		}
	}
	return out
}

// pctSpread is (max-min)/median*100; 0 below two samples.
func pctSpread(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	med := sorted[len(sorted)/2]
	if med <= 0 {
		return 0
	}
	return (sorted[len(sorted)-1] - sorted[0]) / med * 100
}

func windowCase(suite, name string, ds []time.Duration, allocs, bytes int64, samples int, notes string) metrics.Case {
	c := metrics.Case{
		Suite:       suite,
		Case:        name,
		Unit:        "frame",
		Samples:     samples,
		AllocsPerOp: allocs,
		BytesPerOp:  bytes,
		Notes:       notes,
	}
	if len(ds) == 0 {
		return c
	}
	c.P50Ms = metrics.Median(ds).Seconds() * 1000
	c.P90Ms = metrics.Pct(ds, 0.90).Seconds() * 1000
	c.P95Ms = metrics.Pct(ds, 0.95).Seconds() * 1000
	c.P99Ms = metrics.Pct(ds, 0.99).Seconds() * 1000
	maxDur := ds[0]
	for _, d := range ds {
		if d > maxDur {
			maxDur = d
		}
	}
	c.MaxMs = maxDur.Seconds() * 1000
	return c
}

func safeName(s string) string {
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}
