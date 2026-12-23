package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
	"api-z/httpclient"
)

func (ed *Editor) parseHistorySSE() {
	lines := ed.histLines
	ed.histLineEvent = make([]int, len(lines))
	for i := range ed.histLineEvent {
		ed.histLineEvent[i] = -1
	}
	var parser httpclient.SSEParser
	model := &httpclient.ModelState{}
	model.SetExtractor(app.ModelTextExtractor(ed.root.modelExtractPaths()))
	agui := httpclient.NewAguiState()
	var pending []int
	finish := func(ev httpclient.SSEEvent) {
		idx := len(ed.histEvents)
		ed.histEvents = append(ed.histEvents, ev)
		for _, line := range pending {
			if line >= 0 && line < len(ed.histLineEvent) {
				ed.histLineEvent[line] = idx
			}
		}
		pending = pending[:0]
		model.Apply(ev)
		agui.Apply(ev)
	}
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) != "" {
			pending = append(pending, i)
		}
		if ev, ok := parser.Line(line, time.Now()); ok {
			finish(ev)
		}
	}
	if ev, ok := parser.Flush(time.Now()); ok {
		finish(ev)
	}
	// Keep the compact event view; the HAR file still has the exact bytes.
	compactLines := make([]string, 0, len(ed.histLines))
	compactEvents := make([]int, 0, len(ed.histLineEvent))
	for i, line := range ed.histLines {
		if strings.TrimSpace(strings.TrimSuffix(line, "\r")) == "" {
			continue
		}
		compactLines = append(compactLines, line)
		compactEvents = append(compactEvents, ed.histLineEvent[i])
	}
	ed.histLines = compactLines
	ed.histLineEvent = compactEvents
	if ed.root != nil && ed.root.store != nil {
		if results, err := ed.root.store.ListAgentToolResults(ed.ID); err == nil {
			for _, res := range results {
				agui.ApplyToolResult(res.ToolCallID, res.Result)
			}
		}
	}
	ed.histUsage = agui.Usage()
	if model := agui.Model(); model != "" {
		ed.histModel = model
	}
	ed.histModelLines = strings.Split(model.Text(), "\n")
	ed.histModelMdRows = nil
	ed.histAguiRows = buildAguiRows(agui.Snapshot())
}

// rebuildHistoryModel reapplies the configured extraction path to the parsed
// history events without re-reading the HAR.
func (ed *Editor) rebuildHistoryModel() {
	model := &httpclient.ModelState{}
	model.SetExtractor(app.ModelTextExtractor(ed.root.modelExtractPaths()))
	for _, ev := range ed.histEvents {
		model.Apply(ev)
	}
	ed.histModelLines = strings.Split(model.Text(), "\n")
	ed.histModelMdRows = nil
	ed.histModelList.FollowEnd = true
}

func (ed *Editor) ensureHistEventEditor() {
	if ed.histEventIdx == ed.histSelectedEvent {
		return
	}
	ed.histEventIdx = ed.histSelectedEvent
	ed.histEventEd = nil
	if ed.histSelectedEvent < 0 || ed.histSelectedEvent >= len(ed.histEvents) {
		return
	}
	raw := strings.TrimSpace(ed.histEvents[ed.histSelectedEvent].Data)
	if raw == "" || !json.Valid([]byte(raw)) {
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return
	}
	b := editor.NewBuffer(buf.String())
	b.SetLanguage(editor.LanguageFor("response.json"))
	ed.histEventEd = &editor.State{Buffer: b, ReadOnly: true, Font: ed.root.bodyEditorFont(), GutterDigits: gutterDigits}
}

func (ed *Editor) histEventPanel(c *ui.Context) {
	t := c.Theme()
	if ed.histSelectedEvent < 0 || ed.histSelectedEvent >= len(ed.histEvents) {
		ui.Column(c).Fill()
		return
	}
	ev := ed.histEvents[ed.histSelectedEvent]
	raw := strings.TrimSpace(ev.Data)
	label := "SSE payload"
	if ed.histEventEd != nil {
		label = "JSON payload"
	}
	ui.Column(c).Fill().Padding(6).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf("Event #%d", ed.histSelectedEvent+1)).FontSize(11.5).Bold()
			ui.Spacer(c)
			if iconButtonPlain(c, iconCopy, "复制 payload").Clicked() {
				c.WriteClipboard(raw)
				c.Toast("已复制 payload")
			}
			if iconButtonPlain(c, iconX, "关闭预览").Clicked() {
				ed.histSelectedEvent = -1
				ed.histEventIdx = -1
				ed.histEventEd = nil
			}
		})
		if ed.histEventEd != nil {
			ed.histEventEd.Font = ed.root.bodyEditorFont()
			editor.View(c, ed.histEventEd).Grow(1).FillWidth()
			return
		}
		ui.Text(c, clipLine(raw, 8192)).Font("monospace").FontSize(11)
	})
}

func (ed *Editor) sseEventRow(c *ui.Context, line string, event int, selected bool, pan float32, onClick func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label("SSE 事件行").Justify(ui.Start).Padding(0, 2).Radius(3)
	if selected {
		btn.Background(t.Accent.Alpha(0.18))
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		if ed.ResponseWrap {
			ed.sseLine(c, line)
			return
		}
		panResponseRow(c, pan, func() { ed.sseLine(c, line) })
	})
	if btn.Clicked() {
		onClick()
	}
}
