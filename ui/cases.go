package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (ed *Editor) casesPane(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(4, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "保存同一请求的多组参数/Header/Body/Auth；随请求落盘并同步。").
			FontSize(10.5).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, "保存当前为用例").Clicked() {
			name := fmt.Sprintf("用例 %d", len(ed.Cases)+1)
			ed.Cases = append(ed.Cases, ed.captureCase(name))
			ed.Dirty = true
		}
	})
	deleteAt := -1
	ui.Scroll(c).Grow(1).Children(func() {
		for i := range ed.Cases {
			i := i
			item := &ed.Cases[i]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(3, 6).Children(func() {
				ui.TextInput(c, &item.Name).Label("用例名称").Width(180)
				ui.Text(c, item.Method+" "+item.URL).Font("monospace").FontSize(10.5).
					TextColor(t.TextMuted).Grow(1).SingleLine()
				if ui.Button(c, "应用").Clicked() {
					ed.applyCase(*item)
				}
				if ui.Button(c, "覆盖").Clicked() {
					*item = ed.captureCase(item.Name)
					ed.Dirty = true
				}
				if ui.Button(c, "删除").Clicked() {
					deleteAt = i
				}
			})
		}
		if len(ed.Cases) == 0 {
			ui.Text(c, "还没有用例。填写请求后点「保存当前为用例」。").
				Padding(12).TextColor(t.TextMuted)
		}
	})
	if deleteAt >= 0 {
		ed.Cases = append(ed.Cases[:deleteAt], ed.Cases[deleteAt+1:]...)
		ed.Dirty = true
	}
}

func (ed *Editor) captureCase(name string) app.RequestCase {
	ed.syncBody()
	auth := ed.Auth
	return app.RequestCase{
		Name: strings.TrimSpace(name), Method: ed.Method, URL: ed.URL,
		HeadersText: ed.Headers, ParamsText: ed.Params, BodyText: ed.Body,
		Auth: &auth,
	}
}

func (ed *Editor) applyCase(c app.RequestCase) {
	ed.Method = c.Method
	ed.URL = c.URL
	ed.Headers = c.HeadersText
	ed.Params = c.ParamsText
	ed.Body = c.BodyText
	if c.Auth != nil {
		ed.Auth = *c.Auth
	}
	ed.bodyKind = inferBodyKind(ed.Headers)
	ed.bodySchemaMode = false
	ed.bodySchemaFields = nil
	ed.bodySchemaSource = ""
	ed.formKV.Source = ""
	ed.multipartKV.Source = ""
	ed.resetBodyEditor()
	ed.Dirty = true
	ed.root.updateTreeRequestMethod(ed.ID, ed.Method)
}
