package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

type runTimelineRow struct {
	request  app.AgentRunRequest
	stepName string
	stepID   string
	isStep   bool
	current  bool
}

// runTimelineCache keeps the copied run and its flattened rows until the
// run's version changes. AgentRuns.Run copies every request and its tool
// calls, and runView used to do that on every frame.
type runTimelineCache struct {
	id           string
	version      uint64
	run          app.AgentRun
	rows         []runTimelineRow
	totalTokens  int
	totalCost    float64
	costCurrency string
	failed       int
}

func (ed *Editor) runTimeline(snap app.SessionSnapshot) (runTimelineCache, bool) {
	runs := ed.root.agentRuns
	if runs == nil {
		return runTimelineCache{}, false
	}
	id := snap.RunID
	version, ok := runs.RunVersion(id)
	if !ok {
		if group := runs.RunIDForRequest(ed.ID); group != "" {
			id = group
			version, ok = runs.RunVersion(id)
		}
	}
	if !ok {
		return runTimelineCache{}, false
	}
	if c := ed.runCache; c.id == id && c.version == version {
		return c, true
	}
	run, ok := runs.Run(id)
	if !ok {
		return runTimelineCache{}, false
	}
	c := runTimelineCache{id: run.ID, version: run.Version, run: run}
	for _, item := range run.Requests {
		c.totalTokens += item.Usage.TotalTokens
		if est, ok := ed.root.pricing.Estimate(item.Model, item.Usage); ok {
			c.totalCost += est.TotalCost
			c.costCurrency = est.Currency
		}
		if item.Error != "" {
			c.failed++
		}
		current := item.RequestID == ed.ID
		c.rows = append(c.rows, runTimelineRow{request: item, current: current})
		for _, step := range item.ToolCalls {
			c.rows = append(c.rows, runTimelineRow{
				request: item, stepName: step.Name, stepID: step.ID, isStep: true, current: current,
			})
		}
	}
	ed.runCache = c
	return c, true
}

func (ed *Editor) runView(c *ui.Context, snap app.SessionSnapshot) {
	t := c.Theme()
	if ed.root.agentRuns == nil {
		ui.Text(c, "当前没有可用的 run 索引").Padding(12).TextColor(t.TextMuted)
		return
	}
	cache, ok := ed.runTimeline(snap)
	if !ok {
		ui.Text(c, "未识别 run 键。请在请求 Header 使用 X-Thread-Id/X-Run-Id，或在 body 中提供 threadId/conversation_id。").
			Padding(12).TextColor(t.TextMuted)
		return
	}
	run := cache.run
	label := "Run " + app.RunDisplayID(run.ID)
	if run.ThreadID != "" {
		label = "Thread " + run.ThreadID
	} else if strings.HasPrefix(run.ID, "pending:") {
		label = "未分组"
	}
	ui.Row(c).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).Bold().TextColor(t.Text)
		ui.Text(c, fmt.Sprintf("%d 请求", len(run.Requests))).FontSize(11).TextColor(t.TextMuted)
		if cache.totalTokens > 0 {
			ui.Text(c, fmt.Sprintf("Token %d", cache.totalTokens)).FontSize(11).TextColor(t.TextMuted)
		}
		if cache.totalCost > 0 {
			ui.Text(c, "≈ "+app.FormatCost(cache.totalCost, cache.costCurrency)).FontSize(11).TextColor(t.TextMuted)
		}
		if cache.failed > 0 {
			ui.Text(c, fmt.Sprintf("%d 失败", cache.failed)).FontSize(11).TextColor(t.Danger)
		}
	})
	if len(run.Requests) == 0 {
		ui.Text(c, "run 内还没有请求").Padding(12).TextColor(t.TextMuted)
		return
	}
	rows := cache.rows
	ui.List(c, &ed.RunList, len(rows), func(i int) {
		if rows[i].isStep {
			ed.runStepRow(c, rows[i])
			return
		}
		ed.runRow(c, rows[i].request, rows[i].current)
	}).Grow(1).Padding(8, 12).Gap(8)
}

func (ed *Editor) runRow(c *ui.Context, item app.AgentRunRequest, current bool) {
	t := c.Theme()
	name, method := item.RequestID, ""
	if req, ok := ed.root.tree.Request(item.RequestID); ok {
		name = req.Name
		method = req.Method
	}
	status := "完成"
	color := t.TextMuted
	if item.Running {
		status, color = "运行中", t.Warning
	} else if item.Error != "" {
		status, color = "失败", t.Danger
	} else if item.Status > 0 {
		status = fmt.Sprintf("%d", item.Status)
		switch {
		case item.Status >= 400:
			color = t.Danger
		case item.Status >= 300:
			color = t.Warning
		default:
			color = t.Success
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if current {
			ui.Text(c, "当前").FontSize(10).TextColor(t.Accent).Width(28)
		} else {
			ui.Text(c, "").Width(28)
		}
		if method != "" {
			ui.Text(c, method).FontSize(11).Bold().TextColor(methodColor(c, method)).Width(52)
		} else {
			ui.Text(c, "").Width(52)
		}
		ui.Text(c, clipLine(name, 60)).FontSize(12).Bold().TextColor(t.Text).Grow(1).SingleLine()
		ui.Text(c, status).FontSize(11).TextColor(color).Width(48)
		if item.DurationMS > 0 {
			ui.Text(c, fmt.Sprintf("%dms", item.DurationMS)).FontSize(10.5).TextColor(t.TextMuted).Width(64)
		} else {
			ui.Text(c, "").Width(64)
		}
		if text := usageText(item.Usage); text != "" {
			ui.Text(c, text).FontSize(10.5).TextColor(t.TextMuted).Width(116)
		} else {
			ui.Text(c, "").Width(116)
		}
		if est, ok := ed.root.pricing.Estimate(item.Model, item.Usage); ok {
			ui.Text(c, "≈ "+app.FormatCost(est.TotalCost, est.Currency)).FontSize(10.5).
				TextColor(t.TextMuted).Width(90).Tooltip(costTooltip(est))
		} else {
			ui.Text(c, "").Width(90)
		}
		tools := strings.Join(item.Tools, " -> ")
		if len(item.ToolCalls) > 0 {
			tools = fmt.Sprintf("%d 工具", len(item.ToolCalls))
		}
		if tools != "" {
			ui.Text(c, clipLine(tools, 120)).FontSize(10.5).TextColor(t.TextMuted).Grow(1).SingleLine()
		} else {
			ui.Text(c, "").Grow(1)
		}
		if !current {
			if ui.Button(c, "打开").Clicked() {
				ed.root.openRequest(item.RequestID)
			}
		}
	})
}

func (ed *Editor) runStepRow(c *ui.Context, row runTimelineRow) {
	t := c.Theme()
	name := defaultString(row.stepName, row.stepID)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "").Width(80)
		ui.Text(c, "↳").FontSize(12).TextColor(t.TextMuted).Width(16)
		ui.Text(c, "工具").FontSize(10.5).TextColor(t.TextMuted)
		ui.Text(c, clipLine(name, 60)).FontSize(11.5).Bold().TextColor(t.Text).SingleLine()
		if row.stepID != "" {
			ui.Text(c, clipLine(row.stepID, 40)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		}
		ui.Spacer(c)
		if ui.Button(c, "跳转 "+name).Clicked() {
			if row.stepID != "" {
				ed.root.openRunStep(row.request.RequestID, row.stepID)
			} else {
				ed.root.openRequest(row.request.RequestID)
			}
		}
	})
}

func (ed *Editor) histRunView(c *ui.Context) {
	t := c.Theme()
	resp := ed.hist
	if resp == nil {
		return
	}
	label := "Run " + app.RunDisplayID(ed.histRunID)
	if resp.ThreadID != "" {
		label = "Thread " + resp.ThreadID
	}
	ui.Row(c).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).Bold()
		ui.Text(c, fmt.Sprintf("%d 请求", len(ed.histRunRows))).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, "历史步骤可跳转到对应响应的 AGUI 工具卡片；Token 以响应为准。").
			FontSize(10.5).TextColor(t.TextMuted)
	})
	if len(ed.histRunRows) == 0 {
		ui.Text(c, "该 run 还没有其他历史响应").Padding(12).TextColor(t.TextMuted)
		return
	}
	type histRow struct {
		ex      app.Exchange
		step    app.AgentRunStep
		isStep  bool
		current bool
	}
	var rows []histRow
	for _, ex := range ed.histRunRows {
		current := ex.HARPath == resp.HARPath
		rows = append(rows, histRow{ex: ex, current: current})
		for _, step := range ed.histRunSteps[ex.ID] {
			rows = append(rows, histRow{ex: ex, step: step, isStep: true, current: current})
		}
	}
	ui.List(c, &ed.histRunList, len(rows), func(i int) {
		row := rows[i]
		if row.isStep {
			ed.histRunStepRow(c, row.ex, row.step)
			return
		}
		ex := row.ex
		name, method := ex.RequestID, ""
		if req, ok := ed.root.tree.Request(ex.RequestID); ok {
			name, method = req.Name, req.Method
		}
		status := "完成"
		color := t.TextMuted
		if ex.Status >= 400 {
			status, color = fmt.Sprintf("%d", ex.Status), t.Danger
		} else if ex.Status > 0 {
			status, color = fmt.Sprintf("%d", ex.Status), t.Success
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if row.current {
				ui.Text(c, "当前").FontSize(10).TextColor(t.Accent).Width(28)
			} else {
				ui.Text(c, "").Width(28)
			}
			if method != "" {
				ui.Text(c, method).FontSize(11).Bold().TextColor(methodColor(c, method)).Width(52)
			} else {
				ui.Text(c, "").Width(52)
			}
			ui.Text(c, clipLine(name, 60)).FontSize(12).Bold().Grow(1).SingleLine()
			ui.Text(c, status).FontSize(11).TextColor(color).Width(48)
			ui.Text(c, time.UnixMilli(ex.SavedAt).Format("01-02 15:04:05")).FontSize(10.5).
				TextColor(t.TextMuted).Width(110)
			ui.Text(c, fmt.Sprintf("%dms", ex.DurationMS)).FontSize(10.5).TextColor(t.TextMuted).Width(64)
			ui.Text(c, app.FormatBytes(ex.SizeBytes)).FontSize(10.5).TextColor(t.TextMuted).Width(76)
			if row.current {
				ui.Text(c, "当前").FontSize(10).TextColor(t.TextMuted)
			} else if ui.Button(c, "打开历史").Clicked() {
				ed.root.openHistoryFor(ex.RequestID, ex.HARPath)
			}
		})
	}).Grow(1).Padding(8, 12).Gap(8)
}

func (ed *Editor) histRunStepRow(c *ui.Context, ex app.Exchange, step app.AgentRunStep) {
	t := c.Theme()
	name := defaultString(step.Name, step.ToolCallID)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "").Width(80)
		ui.Text(c, "↳").FontSize(12).TextColor(t.TextMuted).Width(16)
		ui.Text(c, "工具").FontSize(10.5).TextColor(t.TextMuted)
		ui.Text(c, clipLine(name, 60)).FontSize(11.5).Bold().TextColor(t.Text).SingleLine()
		if step.ToolCallID != "" {
			ui.Text(c, clipLine(step.ToolCallID, 40)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		}
		ui.Spacer(c)
		if ui.Button(c, "跳转 "+name).Clicked() {
			if step.ToolCallID != "" {
				ed.root.openHistoryStep(ex.RequestID, ex.HARPath, step.ToolCallID)
			} else {
				ed.root.openHistoryFor(ex.RequestID, ex.HARPath)
			}
		}
	})
}
