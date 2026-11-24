package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-z/app"
)

func runCLI(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data-dir", "", "api-z 数据目录")
	configDir := fs.String("config-dir", "", "api-z 配置目录")
	collection := fs.String("collection", "", "集合名称或 ID（必填）")
	request := fs.String("request", "", "只运行指定请求名称或 ID")
	envName := fs.String("env", "", "环境名称；默认当前环境")
	jsonPath := fs.String("json", "", "保存 JSON 报告到文件")
	junitPath := fs.String("junit", "", "保存 JUnit XML 报告到文件")
	timeout := fs.Duration("timeout", 120*time.Second, "单请求超时")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*collection) == "" {
		fmt.Fprintln(os.Stderr, "run: --collection 必填")
		fs.Usage()
		return 2
	}
	paths, err := app.DefaultPaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *dataDir != "" || *configDir != "" {
		if *dataDir == "" {
			*dataDir = paths.DataDir
		}
		if *configDir == "" {
			*configDir = paths.ConfigDir
		}
		paths = app.PathsAt(*dataDir, *configDir)
	}
	if err := paths.Ensure(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	store, err := app.OpenStore(paths.DBPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer store.Close()
	tree, err := store.LoadTree()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	env, _ := store.LoadEnvironments()
	report, err := app.RunCollection(context.Background(), store, tree, env, app.RunOptions{
		Collection: *collection, Request: *request, EnvName: *envName, Timeout: *timeout,
		Proxy:   app.LoadProxyPrefs(app.ProxyPrefsPath(paths.ConfigDir)),
		Pricing: app.LoadPricing(app.PricingPath(paths.ConfigDir)),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		return 2
	}
	printRunReport(report)
	if *jsonPath != "" {
		if err := writeJSONReport(*jsonPath, report); err != nil {
			fmt.Fprintln(os.Stderr, "write json:", err)
			return 2
		}
	}
	if *junitPath != "" {
		if err := writeJUnitReport(*junitPath, report); err != nil {
			fmt.Fprintln(os.Stderr, "write junit:", err)
			return 2
		}
	}
	if !report.OK() {
		return 1
	}
	return 0
}

func printRunReport(report app.RunReport) {
	fmt.Printf("Collection: %s", report.Collection)
	if report.Environment != "" {
		fmt.Printf("  Environment: %s", report.Environment)
	}
	fmt.Printf("  %dms", report.DurationMS)
	if report.Cost > 0 {
		fmt.Printf("  cost=%s", app.FormatCost(report.Cost, report.Currency))
	}
	fmt.Println()
	for _, r := range report.Requests {
		mark := "PASS"
		if r.Skipped {
			mark = "SKIP"
		} else if r.Error != "" || !checksPassed(r) {
			mark = "FAIL"
		}
		fmt.Printf("[%s] %s %s  status=%d  %dms", mark, r.Method, r.Name, r.Status, r.DurationMS)
		if r.Error != "" {
			fmt.Printf("  error=%s", r.Error)
		}
		if len(r.Assertions) > 0 {
			passed := 0
			for _, a := range r.Assertions {
				if a.Pass && a.Error == "" {
					passed++
				}
			}
			fmt.Printf("  assertions=%d/%d", passed, len(r.Assertions))
		}
		if r.TotalTokens > 0 {
			fmt.Printf("  tokens=%d", r.TotalTokens)
		}
		if len(r.Tools) > 0 {
			fmt.Printf("  tools=%s", strings.Join(r.Tools, " -> "))
		}
		if r.Cost > 0 {
			fmt.Printf("  cost=%s", app.FormatCost(r.Cost, r.Currency))
		}
		fmt.Println()
		for _, a := range r.Assertions {
			if a.Pass && a.Error == "" {
				continue
			}
			msg := a.Error
			if msg == "" {
				msg = "expected " + a.Value + ", actual " + a.Actual
			}
			fmt.Printf("       - assertion %s %s: %s\n", a.Source, a.Path, msg)
		}
		for _, e := range r.Extractions {
			if e.Found {
				continue
			}
			msg := e.Error
			if msg == "" {
				msg = "未找到提取值"
			}
			fmt.Printf("       - extract %s %s: %s\n", e.Source, e.Path, msg)
		}
	}
	fmt.Printf("Result: %d passed, %d failed, %d skipped\n", report.Passed, report.Failed, report.Skipped)
}

func checksPassed(r app.RunRequestResult) bool {
	if r.Schema != nil && !r.Schema.Pass {
		return false
	}
	for _, a := range r.Assertions {
		if !a.Pass || a.Error != "" {
			return false
		}
	}
	for _, e := range r.Extractions {
		if !e.Found || e.Error != "" {
			return false
		}
	}
	return true
}

func writeJSONReport(path string, report app.RunReport) error {
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

type junitTestsuite struct {
	XMLName  xml.Name        `xml:"testsuite"`
	Name     string          `xml:"name,attr"`
	Tests    int             `xml:"tests,attr"`
	Failures int             `xml:"failures,attr"`
	Skipped  int             `xml:"skipped,attr"`
	Time     string          `xml:"time,attr"`
	Cases    []junitTestcase `xml:"testcase"`
}

type junitTestcase struct {
	Name    string        `xml:"name,attr"`
	Class   string        `xml:"classname,attr"`
	Time    string        `xml:"time,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
	Skipped *struct{}     `xml:"skipped,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func runFailureDetail(r app.RunRequestResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "status=%d duration=%dms url=%s\n", r.Status, r.DurationMS, r.URL)
	if r.Error != "" {
		b.WriteString("error: " + r.Error + "\n")
	}
	if len(r.Tools) > 0 {
		fmt.Fprintf(&b, "tools: %s\n", strings.Join(r.Tools, " -> "))
	}
	if r.TotalTokens > 0 {
		fmt.Fprintf(&b, "tokens: %d\n", r.TotalTokens)
	}
	if r.Cost > 0 {
		fmt.Fprintf(&b, "cost: %s\n", app.FormatCost(r.Cost, r.Currency))
	}
	for _, a := range r.Assertions {
		if a.Pass && a.Error == "" {
			continue
		}
		msg := a.Error
		if msg == "" {
			msg = "expected " + a.Value + ", actual " + a.Actual
		}
		fmt.Fprintf(&b, "assertion %s %s %s: %s\n", a.Source, a.Path, a.Op, msg)
		if a.Snippet != "" {
			fmt.Fprintf(&b, "  snippet: %s\n", a.Snippet)
		}
	}
	for _, e := range r.Extractions {
		if e.Found && e.Error == "" {
			continue
		}
		fmt.Fprintf(&b, "extract %s %s -> %s: %s\n", e.Source, e.Path, e.Name, e.Error)
	}
	if r.Schema != nil && !r.Schema.Pass {
		for _, issue := range r.Schema.Issues {
			fmt.Fprintf(&b, "schema %s: %s\n", issue.Path, issue.Message)
		}
	}
	return strings.TrimSpace(b.String())
}

func writeJUnitReport(path string, report app.RunReport) error {
	suite := junitTestsuite{
		Name: report.Collection, Tests: len(report.Requests), Failures: report.Failed,
		Skipped: report.Skipped, Time: fmt.Sprintf("%.3f", float64(report.DurationMS)/1000),
	}
	for _, r := range report.Requests {
		tc := junitTestcase{
			Name: r.Name, Class: report.Collection,
			Time: fmt.Sprintf("%.3f", float64(r.DurationMS)/1000),
		}
		if r.Skipped {
			tc.Skipped = &struct{}{}
		} else if r.Error != "" || !checksPassed(r) {
			msg := r.Error
			if msg == "" {
				msg = "assertions or extractions failed"
			}
			tc.Failure = &junitFailure{Message: msg, Body: runFailureDetail(r)}
		}
		suite.Cases = append(suite.Cases, tc)
	}
	b, err := xml.MarshalIndent(suite, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
