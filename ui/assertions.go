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

var extractionSources = []assertionOption{
	{"status", "状态码"},
	{"header", "Header"},
	{"body", "Body"},
	{"jsonpath", "JSONPath"},
	{"duration", "耗时"},
}

var assertionSources = append(append([]assertionOption{}, extractionSources...),
	assertionOption{"tool_sequence", "工具序列"},
	assertionOption{"tool_count", "工具数"},
	assertionOption{"tokens", "Token"},
	assertionOption{"run_status", "运行状态"},
)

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
	ui.Text(c, "响应返回后自动校验；状态码/Header/Body/JSONPath/耗时/工具序列/Token。").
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
	deleteExtractionAt := -1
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
		ui.Box(c).Height(1).Margin(8, 0).Background(t.Border)
		ui.Text(c, "变量提取").FontSize(13).Bold()
		ui.Text(c, "提取值写入本次运行变量，后续请求可用 {{name}} 引用（CLI runner 按请求顺序生效）。").
			FontSize(10.5).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "启用").FontSize(10.5).TextColor(t.TextMuted).Width(34)
			ui.Text(c, "来源").FontSize(10.5).TextColor(t.TextMuted).Width(90)
			ui.Text(c, "Path / Key").FontSize(10.5).TextColor(t.TextMuted).Width(150)
			ui.Text(c, "变量名").FontSize(10.5).TextColor(t.TextMuted).Grow(1)
			ui.Box(c).Width(28)
		})
		for i := range ed.Extractions {
			i := i
			ex := &ed.Extractions[i]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				enabled := ui.Checkbox(c, &ex.Enabled, "").Label("启用提取")
				sourceLabel := assertionLabel(extractionSources, ex.Source)
				source := ui.Select(c, &sourceLabel, assertionOptionLabels(extractionSources)).
					Label("提取来源").Width(90)
				path := ui.TextInput(c, &ex.Path).Placeholder(assertionPathPlaceholder(ex.Source)).Width(150)
				name := ui.TextInput(c, &ex.Name).Placeholder("token").Grow(1)
				del := iconButtonPlain(c, iconX, "删除提取")
				if enabled.Changed() || source.Changed() || path.Changed() || name.Changed() {
					ex.Source = assertionValue(extractionSources, sourceLabel)
					ed.assertionSource = ""
					ed.Dirty = true
				}
				if del.Clicked() {
					deleteExtractionAt = i
				}
			})
		}
		if len(ed.Extractions) == 0 {
			ui.Text(c, "还没有变量提取").FontSize(12).TextColor(t.TextMuted).Padding(8)
		}
		ui.Row(c).Children(func() {
			if ui.Button(c, "添加提取").Clicked() {
				ed.Extractions = append(ed.Extractions, app.Extraction{Enabled: true, Source: "jsonpath", Name: "value"})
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
	if deleteExtractionAt >= 0 && deleteExtractionAt < len(ed.Extractions) {
		ed.Extractions = append(ed.Extractions[:deleteExtractionAt], ed.Extractions[deleteExtractionAt+1:]...)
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
	case "tokens":
		return "total / prompt / completion"
	case "tool_count":
		return "1"
	case "run_status":
		return "finished / error / interrupted"
	default:
		return ""
	}
}

func (ed *Editor) updateAssertionResults(sess *app.Session, snap app.SessionSnapshot) {
	_, responseSchema := app.OpenAPIResponseSchema(ed.MetaJSON)
	if !snap.Done || (len(ed.Assertions) == 0 && len(ed.Extractions) == 0 && responseSchema == nil) {
		return
	}
	if ed.assertionSource == snap.SpoolPath {
		return
	}
	ed.assertionSource = snap.SpoolPath
	body := sess.CopyText()
	ed.AssertionResults = app.EvaluateAssertionsWithAgent(ed.Assertions, snap.Status,
		snap.Headers, body, snap.DurationMS, sess.AgentMetrics())
	ed.ExtractionResults = app.EvaluateExtractions(ed.Extractions, snap.Status, snap.Headers, body, snap.DurationMS)
	if responseSchema != nil {
		ed.SchemaResult = app.ValidateJSONSchema(responseSchema, body)
	} else {
		ed.SchemaResult = app.SchemaValidation{}
	}
}

func (ed *Editor) hasResponseSchema() bool {
	_, schema := app.OpenAPIResponseSchema(ed.MetaJSON)
	return schema != nil
}

func (ed *Editor) assertionResultsView(c *ui.Context) {
	t := c.Theme()
	if len(ed.Assertions) == 0 && len(ed.Extractions) == 0 && !ed.hasResponseSchema() {
		ui.Text(c, "当前请求还没有断言、变量提取或 OpenAPI 响应 schema。").
			Padding(12).TextColor(t.TextMuted)
		return
	}
	if len(ed.AssertionResults) == 0 && len(ed.ExtractionResults) == 0 && !ed.SchemaResult.Checked {
		ui.Text(c, "等待响应后评估断言、变量提取与 schema…").Padding(12).TextColor(t.TextMuted)
		return
	}
	passed := 0
	for _, r := range ed.AssertionResults {
		if r.Pass && r.Error == "" {
			passed++
		}
	}
	ui.Row(c).Padding(6, 8).Gap(8).Children(func() {
		if len(ed.AssertionResults) > 0 {
			ui.Text(c, fmt.Sprintf("断言 %d / %d 通过", passed, len(ed.AssertionResults))).
				FontSize(12).Bold().TextColor(assertionResultColor(t, passed == len(ed.AssertionResults)))
		}
		if ed.SchemaResult.Checked {
			label := "Schema ✓"
			color := t.Success
			if !ed.SchemaResult.Pass {
				label = fmt.Sprintf("Schema ✗ %d 项", len(ed.SchemaResult.Issues))
				color = t.Danger
			}
			ui.Text(c, label).FontSize(11).TextColor(color)
		}
		if len(ed.ExtractionResults) > 0 {
			failed := 0
			for _, r := range ed.ExtractionResults {
				if !r.Found || r.Error != "" {
					failed++
				}
			}
			ui.Text(c, fmt.Sprintf("提取 %d / %d 成功", len(ed.ExtractionResults)-failed, len(ed.ExtractionResults))).
				FontSize(11).TextColor(assertionResultColor(t, failed == 0))
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		if ed.SchemaResult.Checked && !ed.SchemaResult.Pass {
			for _, issue := range ed.SchemaResult.Issues {
				ui.Row(c).Gap(8).Padding(2, 4).Children(func() {
					ui.Text(c, "✗").Font("monospace").FontSize(12).Bold().TextColor(t.Danger)
					ui.Text(c, issue.Path).Font("monospace").FontSize(11).Width(180)
					ui.Text(c, issue.Message).FontSize(11).TextColor(t.TextMuted).Grow(1)
				})
			}
		}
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
				if r.Snippet != "" && (r.Error != "" || !r.Pass) {
					ui.Text(c, "片段: "+r.Snippet).Font("monospace").FontSize(10.5).
						TextColor(t.TextMuted).PaddingStart(20)
				}
			})
		}
		if len(ed.ExtractionResults) > 0 {
			ui.Text(c, "变量提取结果").FontSize(11.5).Bold().TextColor(t.TextMuted)
			for _, r := range ed.ExtractionResults {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(2, 4).Children(func() {
					mark := "✓"
					color := t.Success
					if !r.Found || r.Error != "" {
						mark, color = "✗", t.Danger
					}
					ui.Text(c, mark).Font("monospace").FontSize(12).Bold().TextColor(color)
					ui.Text(c, assertionSourceLabel(r.Source)).FontSize(11.5).Width(90)
					ui.Text(c, r.Path).Font("monospace").FontSize(11).Width(180)
					ui.Text(c, "{{"+r.Name+"}} = "+clipLine(r.Value, 200)).
						Font("monospace").FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
				})
			}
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
	if ed.SchemaResult.Checked && !ed.SchemaResult.Pass {
		return false
	}
	for _, r := range ed.AssertionResults {
		if !r.Pass || r.Error != "" {
			return false
		}
	}
	return len(ed.AssertionResults) > 0
}

func (ed *Editor) assertionSummary() string {
	var parts []string
	if len(ed.AssertionResults) > 0 {
		passed := 0
		for _, r := range ed.AssertionResults {
			if r.Pass {
				passed++
			}
		}
		parts = append(parts, fmt.Sprintf("断言 %d/%d", passed, len(ed.AssertionResults)))
	}
	if ed.SchemaResult.Checked {
		if ed.SchemaResult.Pass {
			parts = append(parts, "Schema ✓")
		} else {
			parts = append(parts, fmt.Sprintf("Schema ✗ %d", len(ed.SchemaResult.Issues)))
		}
	}
	return strings.Join(parts, " · ")
}

var _ = strings.TrimSpace
