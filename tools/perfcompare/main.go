// Command perfcompare prints two performance reports side by side.
//
// Usage: go run ./tools/perfcompare [-c] [-d] [-f] A.json B.json
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"api-z/app"
	"api-z/metrics"
)

const (
	colorRed   = "\x1b[31m"
	colorGreen = "\x1b[32m"
	colorReset = "\x1b[0m"
	// timeFloorMs 是 p50 时间指标被认真对待的最小绝对变化（0.2µs）：微秒级
	// 场景上几个百分点的抖动没有解释价值。
	timeFloorMs = 0.0002
	// tailFloorMs 是 p95/p99 的绝对下限（1ms）：帧尾延迟天然双峰，
	// 亚毫秒的尾部移动多半是调度噪声；真正的卡顿会明显超过它。
	tailFloorMs = 1.0
	// allocFloor 同理，分配次数少于两次的变化视为噪声。
	allocFloor = 2.0
)

const usage = "usage: perfcompare [-c] [-d] [-f] A.json B.json\n" +
	"  -d  只给文件名时到 <配置目录>/perf 与 perf-ui 下查找\n" +
	"  -f  有显著变慢（超出噪声带）时退出码 1，用于 CI 门禁"

func main() {
	color := false
	useReportDirs := false
	failOnRegression := false
	var files []string
	for _, arg := range os.Args[1:] {
		// make perf-diff ARGS=-c,-d 会把逗号分隔的开关作为单个参数传进来。
		toks := []string{arg}
		if strings.HasPrefix(arg, "-") && strings.Contains(arg, ",") {
			toks = strings.Split(arg, ",")
		}
		for _, tok := range toks {
			switch tok {
			case "-c", "--color":
				color = true
			case "-d", "--dirs":
				useReportDirs = true
			case "-f", "--fail":
				failOnRegression = true
			case "-h", "--help":
				fmt.Println(usage)
				return
			default:
				files = append(files, tok)
			}
		}
	}
	if len(files) != 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if useReportDirs {
		var err error
		for i := range files {
			if files[i], err = resolveReport(files[i], reportDirs()); err != nil {
				fmt.Fprintln(os.Stderr, "perfcompare:", err)
				os.Exit(1)
			}
		}
	}
	a, err := load(files[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "perfcompare:", err)
		os.Exit(1)
	}
	b, err := load(files[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "perfcompare:", err)
		os.Exit(1)
	}
	out, slower := compare(a, b, color)
	fmt.Print(out)
	if failOnRegression && slower > 0 {
		fmt.Fprintf(os.Stderr, "perfcompare: %d metric(s) slower beyond the noise band\n", slower)
		os.Exit(1)
	}
}

// reportDirs 是性能报告可能落盘的目录：headless 基准写 perf/，窗口压测写 perf-ui/。
func reportDirs() []string {
	paths, err := app.DefaultPaths()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(paths.ConfigDir, "perf"), filepath.Join(paths.ConfigDir, "perf-ui")}
}

// resolveReport 把 -d 下的文件名解析成实际路径；带目录的现成路径直接使用。
func resolveReport(name string, dirs []string) (string, error) {
	if _, err := os.Stat(name); err == nil {
		return name, nil
	}
	tried := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		tried = append(tried, path)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("找不到报告 %q；已查找 %s", name, strings.Join(tried, "、"))
}

func load(path string) (*metrics.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r metrics.Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

type caseKey struct {
	suite, name string
	size        int
}

// metricCell 是一个指标在 A/B 两份报告里的格式化值与变化率。
type metricCell struct {
	a, b, delta string
	pct         float64 // 无法比较时为 NaN
	sig         bool    // 超出该指标的噪声带
}

type caseRow struct {
	key    caseKey
	values []metricCell
}

type metricSpec struct {
	name string
	// noise 是百分数噪声带：带内变化视为测量误差，不着色、不计入显著项。
	// 尾部指标天然更抖（调度/GC 尾延迟），所以带宽比 p50 宽。
	noise float64
	// value 返回该指标的数值、是否按毫秒显示，以及报告里是否有这一项
	// （旧报告的 p95 为零值，按缺失处理）。
	value func(c metrics.Case) (v float64, ms, known bool)
}

var metricSpecs = []metricSpec{
	{"p50", 5, func(c metrics.Case) (float64, bool, bool) { return c.P50Ms, true, true }},
	{"p95", 20, func(c metrics.Case) (float64, bool, bool) { return c.P95Ms, true, c.P95Ms > 0 }},
	{"p99", 25, func(c metrics.Case) (float64, bool, bool) { return c.P99Ms, true, true }},
	{"allocs", 5, func(c metrics.Case) (float64, bool, bool) { return float64(c.AllocsPerOp), false, true }},
}

// significant 判断一格的相对变化是否超出噪声带，并要求绝对变化也够大：
// 纯百分比在微秒级场景会把无意义的抖动标成回归。
func (s metricSpec) significant(pct, a, b float64, ms bool, noise float64) bool {
	if math.IsNaN(pct) || math.Abs(pct) <= noise {
		return false
	}
	floor := allocFloor
	if ms {
		floor = timeFloorMs
		if s.name == "p95" || s.name == "p99" {
			floor = tailFloorMs
		}
	}
	return math.Abs(b-a) >= floor
}

// compare 把两份报告按 suite/case/size 并集对齐，一个用例一行，每个指标一组 A→B 列。
// color 为真时，变化超过 5% 的单元标红（变慢）或标绿（变快）。
func compare(a, b *metrics.Report, color bool) (string, int) {
	var out strings.Builder
	fmt.Fprintf(&out, "A: %s  host=%s  go=%s  rev=%s  load=%.2f\n", a.StartedAt, a.Env.Host, a.Env.GoVersion, a.Env.Revision, a.Env.LoadAvg1)
	fmt.Fprintf(&out, "B: %s  host=%s  go=%s  rev=%s  load=%.2f\n", b.StartedAt, b.Env.Host, b.Env.GoVersion, b.Env.Revision, b.Env.LoadAvg1)
	if diff := envDiff(a.Env, b.Env); diff != "" {
		fmt.Fprintf(&out, "env differs: %s\n", diff)
	}
	out.WriteString("\n")

	index := func(r *metrics.Report) map[caseKey]metrics.Case {
		m := make(map[caseKey]metrics.Case, len(r.Cases))
		for _, c := range r.Cases {
			m[caseKey{c.Suite, c.Case, c.Size}] = c
		}
		return m
	}
	am, bm := index(a), index(b)
	keys := make([]caseKey, 0, len(am)+len(bm))
	seen := map[caseKey]bool{}
	for k := range am {
		keys = append(keys, k)
		seen[k] = true
	}
	for k := range bm {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].suite != keys[j].suite {
			return keys[i].suite < keys[j].suite
		}
		if keys[i].name != keys[j].name {
			return keys[i].name < keys[j].name
		}
		return keys[i].size < keys[j].size
	})

	rows := make([]caseRow, 0, len(keys))
	for _, k := range keys {
		ac, aok := am[k]
		bc, bok := bm[k]
		vals := make([]metricCell, len(metricSpecs))
		for i, spec := range metricSpecs {
			av, ms, aknown := spec.value(ac)
			bv, _, bknown := spec.value(bc)
			avok, bvok := aok && aknown, bok && bknown
			p := pctOf(avok, av, bvok, bv)
			noise := spec.noise
			switch spec.name {
			case "p50":
				// The machine's own round/window p50 spread widens the band,
				// capped so a >15% regression cannot hide.
				spread := math.Max(ac.SpreadPct, bc.SpreadPct)
				noise = math.Max(noise, math.Min(spread, 15))
			case "allocs":
				// Per-frame allocations move with what got painted; a window
				// report's segment spread says how much.
				spread := math.Max(ac.AllocSpreadPct, bc.AllocSpreadPct)
				noise = math.Max(noise, math.Min(spread, 20))
			}
			vals[i] = metricCell{
				a:     valueCell(avok, av, ms),
				b:     valueCell(bvok, bv, ms),
				delta: pctCell(p),
				pct:   p,
				sig:   avok && bvok && spec.significant(p, av, bv, ms, noise),
			}
		}
		rows = append(rows, caseRow{key: k, values: vals})
	}
	writeTable(&out, rows, color)

	slower, faster := 0, 0
	for _, r := range rows {
		for _, v := range r.values {
			if !v.sig {
				continue
			}
			if v.pct > 0 {
				slower++
			} else {
				faster++
			}
		}
	}
	fmt.Fprintf(&out, "\nnoise band: p50 ±5%% (widened to the round/window spread, cap 15%%), p95 ±20%%, p99 ±25%%, allocs ±5%% (cap 20%%)\n")
	fmt.Fprintf(&out, "time floors: p50 0.2µs, p95/p99 1ms\n")
	fmt.Fprintf(&out, "significant: %d slower, %d faster; the rest is within measurement noise\n", slower, faster)
	return out.String(), slower
}

// writeTable 逐列计算宽度后输出；颜色码在补齐之后插入，不参与宽度。
func writeTable(out *strings.Builder, rows []caseRow, color bool) {
	// 每个指标列内部对齐 A、B、变化率三段。
	aW := make([]int, len(metricSpecs))
	bW := make([]int, len(metricSpecs))
	dW := make([]int, len(metricSpecs))
	for i := range metricSpecs {
		aW[i], bW[i], dW[i] = 0, 0, len("—")
	}
	for _, r := range rows {
		for i, v := range r.values {
			aW[i] = max(aW[i], displayWidth(v.a))
			bW[i] = max(bW[i], displayWidth(v.b))
			dW[i] = max(dW[i], displayWidth(v.delta))
		}
	}
	colW := make([]int, len(metricSpecs))
	for i, spec := range metricSpecs {
		colW[i] = aW[i] + 7 + bW[i] + dW[i]
		colW[i] = max(colW[i], len(spec.name+" A → B (Δ)"))
	}

	labelW, sizeW := len("case"), len("size")
	for _, r := range rows {
		labelW = max(labelW, displayWidth(r.key.suite+"/"+r.key.name))
		sizeW = max(sizeW, displayWidth(fmt.Sprint(r.key.size)))
	}

	writeCols := func(cells []string, widths []int, paint func(int, string) string) {
		for i, c := range cells {
			if i > 0 {
				out.WriteString("  ")
			}
			pad := strings.Repeat(" ", widths[i]-displayWidth(c))
			s := c + pad
			if i > 0 {
				s = pad + c // 数字列右对齐
			}
			if paint != nil {
				s = paint(i, s)
			}
			out.WriteString(s)
		}
		out.WriteString("\n")
	}

	header := []string{"case", "size"}
	widths := []int{labelW, sizeW}
	for i, spec := range metricSpecs {
		header = append(header, spec.name+" A → B (Δ)")
		widths = append(widths, colW[i])
	}
	writeCols(header, widths, nil)
	sep := make([]string, len(widths))
	for i, w := range widths {
		sep[i] = strings.Repeat("-", w)
	}
	writeCols(sep, widths, nil)

	for _, r := range rows {
		cells := []string{r.key.suite + "/" + r.key.name, fmt.Sprint(r.key.size)}
		for i, v := range r.values {
			cells = append(cells, fmt.Sprintf("%*s → %*s  %*s", aW[i], v.a, bW[i], v.b, dW[i], v.delta))
		}
		writeCols(cells, widths, func(col int, s string) string {
			if !color || col < 2 {
				return s
			}
			v := r.values[col-2]
			if !v.sig {
				return s
			}
			if v.pct > 0 {
				return colorRed + s + colorReset
			}
			return colorGreen + s + colorReset
		})
	}
}

func displayWidth(s string) int {
	return utf8.RuneCountInString(s)
}

func valueCell(ok bool, v float64, ms bool) string {
	if !ok {
		return "—"
	}
	if ms {
		switch {
		case v > 0 && v < 0.001:
			return fmt.Sprintf("%.0f ns", v*1e6)
		case v > 0 && v < 0.1:
			return fmt.Sprintf("%.1f µs", v*1000)
		}
		return fmt.Sprintf("%.3f ms", v)
	}
	return fmt.Sprint(int64(v))
}

func pctCell(p float64) string {
	if math.IsNaN(p) {
		return "—"
	}
	return fmt.Sprintf("%+.1f%%", p)
}

func pctOf(aok bool, a float64, bok bool, b float64) float64 {
	if !aok || !bok || a == 0 {
		return math.NaN()
	}
	return (b - a) / a * 100
}

func envDiff(a, b metrics.Env) string {
	var parts []string
	add := func(name string, av, bv any) {
		if fmt.Sprint(av) != fmt.Sprint(bv) {
			parts = append(parts, fmt.Sprintf("%s %v → %v", name, av, bv))
		}
	}
	add("host", a.Host, b.Host)
	add("CPU", a.CPUModel, b.CPUModel)
	add("numCPU", a.NumCPU, b.NumCPU)
	add("goVersion", a.GoVersion, b.GoVersion)
	add("cpuGovernor", a.CPUGovernor, b.CPUGovernor)
	if math.Abs(a.LoadAvg1-b.LoadAvg1) >= 0.5 {
		parts = append(parts, fmt.Sprintf("load1 %.2f → %.2f (system load differs)", a.LoadAvg1, b.LoadAvg1))
	}
	return strings.Join(parts, "; ")
}
