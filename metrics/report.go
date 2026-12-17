package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// ReportSchema is the structure version of a report; bump it only for
// breaking field changes.
const ReportSchema = 1

// Report is one performance run's snapshot. Durations are milliseconds
// (float64) so the JSON stays readable and cross-host comparisons only
// care about magnitude.
type Report struct {
	Schema     int    `json:"schema"`
	Kind       string `json:"kind"`
	StartedAt  string `json:"startedAt"`
	DurationMs int64  `json:"durationMs"`
	Env        Env    `json:"env"`
	Cases      []Case `json:"cases"`

	start time.Time
}

// Env fingerprints the machine and build; check it before comparing runs
// from different hosts.
type Env struct {
	Host        string  `json:"host"`
	OS          string  `json:"os"`
	Arch        string  `json:"arch"`
	NumCPU      int     `json:"numCPU"`
	GOMAXPROCS  int     `json:"gomaxprocs"`
	CPUModel    string  `json:"cpuModel,omitempty"`
	TotalMemMB  int     `json:"totalMemMB,omitempty"`
	GoVersion   string  `json:"goVersion"`
	Revision    string  `json:"revision"`
	Dirty       bool    `json:"dirty"`
	MyGoVersion string  `json:"mygoVersion,omitempty"`
	LoadAvg1    float64 `json:"loadAvg1,omitempty"`
	CPUGovernor string  `json:"cpuGovernor,omitempty"`
}

// Case is one scenario's samples. Unit is "frame" (one rendered frame) or
// "op" (one call).
type Case struct {
	Suite   string  `json:"suite"`
	Case    string  `json:"case"`
	Size    int     `json:"size,omitempty"`
	Unit    string  `json:"unit"`
	Samples int     `json:"samples"`
	Rounds  int     `json:"rounds,omitempty"`
	P50Ms   float64 `json:"p50Ms"`
	P90Ms   float64 `json:"p90Ms"`
	P95Ms   float64 `json:"p95Ms,omitempty"`
	P99Ms   float64 `json:"p99Ms"`
	MaxMs   float64 `json:"maxMs"`
	// SpreadPct is the p50 spread across aggregated rounds,
	// (max-min)/median*100; 0 for a single round. perfcompare widens the
	// p50 noise band by it so machine jitter does not read as a regression.
	SpreadPct float64 `json:"spreadPct,omitempty"`
	// AllocSpreadPct is the same spread for AllocsPerOp; window runs use it
	// because per-frame allocations move with the frames actually painted.
	AllocSpreadPct float64 `json:"allocSpreadPct,omitempty"`
	AllocsPerOp    int64   `json:"allocsPerOp,omitempty"`
	BytesPerOp     int64   `json:"bytesPerOp,omitempty"`
	Notes          string  `json:"notes,omitempty"`
}

// NewReport creates a report with the current environment fingerprint.
func NewReport(kind string) *Report {
	now := time.Now()
	return &Report{
		Schema:    ReportSchema,
		Kind:      kind,
		StartedAt: now.UTC().Format(time.RFC3339),
		Env:       CaptureEnv(),
		start:     now,
	}
}

// Add appends one scenario result.
func (r *Report) Add(c Case) {
	r.Cases = append(r.Cases, c)
}

// Finish records the total duration; repeated calls keep the first value.
func (r *Report) Finish() {
	if r.DurationMs != 0 || r.start.IsZero() {
		return
	}
	r.DurationMs = time.Since(r.start).Milliseconds()
}

// WriteJSON writes the report to path (creating directories, 0644, with a
// trailing newline).
func (r *Report) WriteJSON(path string) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// CaptureEnv fingerprints the environment; fields that cannot be read stay
// empty and never fail the run.
func CaptureEnv() Env {
	env := Env{
		Host:       "unknown",
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		NumCPU:     runtime.NumCPU(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		GoVersion:  runtime.Version(),
		Revision:   "unknown",
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		env.Host = host
	}
	env.CPUModel, env.TotalMemMB = hostInfo()
	env.LoadAvg1, env.CPUGovernor = hostState()
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				env.Revision = shortRevision(s.Value)
			case "vcs.modified":
				env.Dirty = s.Value == "true"
			}
		}
		for _, d := range info.Deps {
			if d.Path == "github.com/egoist/mygo" {
				env.MyGoVersion = d.Version
				break
			}
		}
	}
	return env
}

func shortRevision(rev string) string {
	if rev == "" {
		return "unknown"
	}
	if len(rev) > 7 {
		return rev[:7]
	}
	return rev
}

// hostState reads the 1-minute load average and CPU governor; other
// platforms return zero values.
func hostState() (load1 float64, governor string) {
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		if fields := strings.Fields(string(data)); len(fields) > 0 {
			if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
				load1 = v
			}
		}
	}
	if data, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"); err == nil {
		governor = strings.TrimSpace(string(data))
	}
	return load1, governor
}

// hostInfo reads the CPU model and memory on Linux; other platforms return
// empty values.
func hostInfo() (cpuModel string, totalMemMB int) {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "model name") {
				if _, v, ok := strings.Cut(line, ":"); ok {
					cpuModel = strings.TrimSpace(v)
					break
				}
			}
		}
	}
	data, err = os.ReadFile("/proc/meminfo")
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(line, "MemTotal:") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
					totalMemMB = int(kb / 1024)
				}
			}
			break
		}
	}
	return cpuModel, totalMemMB
}
