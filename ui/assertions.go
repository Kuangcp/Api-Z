package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

type assertionOption struct {
	value string
	label string
}

var assertionSources = []assertionOption{
	{"status", "状态码"},
	{"header", "Header"},
	{"body", "Body"},
	{"jsonpath", "JSONPath"},
	{"duration", "耗时"},
}

var assertionOps = []assertionOption{
	{"eq", "等于"},
	{"ne", "不等于"},
	{"contains", "包含"},
	{"not_contains", "不包含"},
	{"exists", "存在"},
	{"matches", "正则匹配"},
	{"gt", "大于"},
	{"lt", "小于"},
}

func assertionLabel(options []assertionOption, value string) string {
	for _, o := range options {
		if o.value == value {
			return o.label
		}
	}
	return value
}

func assertionValue(options []assertionOption, label string) string {
	for _, o := range options {
		if o.label == label {
			return o.value
		}
	}
	return label
}

func (ed *Editor) assertionsPane(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "响应返回后自动校验；状态码/Header/Body/JSONPath/耗时。").
		FontSize(10.5).TextColor(t.TextMuted).Padding(2, 2)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "启用").FontSize(10.5).TextColor(t.TextMuted).Width(34)
		ui.Text(c, "来源").FontSize(10.5).TextColor(t.TextMuted).Width(90)
		ui.Text(c, "Path / Key").FontSize(10.5).TextColor(t.TextMuted).Width(150)
		ui.Text(c, "操作").FontSize(10.5).TextColor(t.TextMuted).Width(100)
		ui.Text(c, "期望值").FontSize(10.5).TextColor(t.TextMuted).Grow(1)
		ui.Box(c).Width(28)
	})
	deleteAt := -1
	ui.Scroll(c).Grow(1).Children(func() {
		for i := range ed.Assertions {
			i := i
			a := &ed.Assertions[i]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				enabled := ui.Checkbox(c, &a.Enabled, "").Label("启用断言")
				sourceLabel := assertionLabel(assertionSources, a.Source)
				source := ui.Select(c, &sourceLabel, assertionOptionLabels(assertionSources)).
					Label("断言来源").Width(90)
				path := ui.TextInput(c, &a.Path).Placeholder(assertionPathPlaceholder(a.Source)).Width(150)
				opLabel := assertionLabel(assertionOps, a.Op)
				op := ui.Select(c, &opLabel, assertionOptionLabels(assertionOps)).
					Label("断言操作").Width(100)
				value := ui.TextInput(c, &a.Value).Placeholder("期望值").Grow(1)
				del := iconButtonPlain(c, iconX, "删除断言")
				if enabled.Changed() || source.Changed() || op.Changed() || path.Changed() || value.Changed() {
					a.Source = assertionValue(assertionSources, sourceLabel)
					a.Op = assertionValue(assertionOps, opLabel)
					ed.assertionSource = ""
					ed.Dirty = true
				}
				if del.Clicked() {
					deleteAt = i
				}
			})
			if a.Source == "jsonpath" && a.Path != "" {
				ui.Text(c, "JSONPath 支持 $、$.a.b、$['a']、数组 [0]").
					FontSize(10).TextColor(t.TextMuted).PaddingStart(250)
			}
		}
		if len(ed.Assertions) == 0 {
			ui.Text(c, "还没有断言").FontSize(12).TextColor(t.TextMuted).Padding(8)
		}
		ui.Row(c).Children(func() {
			if ui.Button(c, "添加断言").Clicked() {
				ed.Assertions = append(ed.Assertions, app.Assertion{Enabled: true, Source: "status", Op: "eq", Value: "200"})
				ed.assertionSource = ""
				ed.Dirty = true
			}
		})
	})
	if deleteAt >= 0 && deleteAt < len(ed.Assertions) {
		ed.Assertions = append(ed.Assertions[:deleteAt], ed.Assertions[deleteAt+1:]...)
		ed.assertionSource = ""
		ed.Dirty = true
	}
}

func assertionOptionLabels(options []assertionOption) []string {
	out := make([]string, 0, len(options))
	for _, o := range options {
		out = append(out, o.label)
	}
	return out
}

func assertionPathPlaceholder(source string) string {
	switch source {
	case "header":
		return "Content-Type"
	case "jsonpath":
		return "$.data.id"
	default:
		return ""
	}
}

func (ed *Editor) updateAssertionResults(sess *app.Session, snap app.SessionSnapshot) {
	if !snap.Done || len(ed.Assertions) == 0 {
		return
	}
	if ed.assertionSource == snap.SpoolPath {
		return
	}
	ed.assertionSource = snap.SpoolPath
	ed.AssertionResults = app.EvaluateAssertions(ed.Assertions, snap.Status, snap.Headers,
		sess.CopyText(), snap.DurationMS)
}

func (ed *Editor) assertionResultsView(c *ui.Context) {
	t := c.Theme()
	if len(ed.Assertions) == 0 {
		ui.Text(c, "当前请求还没有断言，可在请求区「断言」页添加。").
			Padding(12).TextColor(t.TextMuted)
		return
	}
	if len(ed.AssertionResults) == 0 {
		ui.Text(c, "等待响应后评估断言…").Padding(12).TextColor(t.TextMuted)
		return
	}
	passed := 0
	for _, r := range ed.AssertionResults {
		if r.Pass {
			passed++
		}
	}
	ui.Row(c).Padding(6, 8).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("%d / %d 通过", passed, len(ed.AssertionResults))).
			FontSize(12).Bold().TextColor(assertionResultColor(t, passed == len(ed.AssertionResults)))
	})
	ui.Scroll(c).Grow(1).Children(func() {
		for _, r := range ed.AssertionResults {
			ui.Column(c).Gap(1).Padding(2, 4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, assertionResultMark(r)).Font("monospace").FontSize(12).
						Bold().TextColor(assertionResultColor(t, r.Pass))
					ui.Text(c, assertionSourceLabel(r.Source)).FontSize(11.5).Width(90)
					if r.Path != "" {
						ui.Text(c, r.Path).Font("monospace").FontSize(11).Width(180)
					}
					ui.Text(c, assertionLabel(assertionOps, r.Op)+" "+r.Value).
						FontSize(11).TextColor(t.TextMuted).Grow(1)
				})
				if r.Error != "" {
					ui.Text(c, "错误: "+r.Error).FontSize(10.5).TextColor(t.Danger).PaddingStart(20)
				} else if !r.Pass {
					ui.Text(c, "实际: "+clipLine(r.Actual, 300)).Font("monospace").FontSize(10.5).
						TextColor(t.TextMuted).PaddingStart(20).SingleLine()
				}
			})
		}
	})
}

func assertionSourceLabel(source string) string {
	return assertionLabel(assertionSources, source)
}

func assertionResultMark(r app.AssertionResult) string {
	if r.Error != "" {
		return "!"
	}
	if r.Pass {
		return "✓"
	}
	return "✗"
}

func assertionResultColor(t *ui.Theme, pass bool) ui.Color {
	if pass {
		return t.Success
	}
	return t.Danger
}

func (ed *Editor) assertionsAllPass() bool {
	for _, r := range ed.AssertionResults {
		if !r.Pass || r.Error != "" {
			return false
		}
	}
	return len(ed.AssertionResults) > 0
}

func (ed *Editor) assertionSummary() string {
	if len(ed.AssertionResults) == 0 {
		return ""
	}
	passed := 0
	for _, r := range ed.AssertionResults {
		if r.Pass {
			passed++
		}
	}
	return fmt.Sprintf("断言 %d/%d", passed, len(ed.AssertionResults))
}

var _ = strings.TrimSpace
