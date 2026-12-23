package ui

import (
	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (r *Root) responseSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "SSE", func() {
			ui.Text(c, "Raw 显示原始事件；Model 按 OpenAI Chat/Responses、Anthropic 与下面的提取路径取文本；AGUI 按标准 AG-UI 事件渲染。").
				FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, "提取路径").Width(120).TextColor(t.TextMuted)
				ui.TextInput(c, &r.modelPathInput).
					Placeholder("留空=自动识别；如 $.choices[0].delta.content").
					Label("Model 提取路径").Grow(1)
			})
			ui.Text(c, "支持 $.a.b[0].c；配置对全部请求与历史 Model 视图生效。").
				FontSize(10.5).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "应用").Clicked() {
					r.saveResponseSettings()
				}
			})
		})
		if r.settingsErr != "" {
			ui.Text(c, r.settingsErr).FontSize(11.5).TextColor(t.Danger)
		}
	})
}

func (r *Root) saveResponseSettings() {
	prefs := app.NormalizeResponsePrefs(app.ResponsePrefs{ModelPath: r.modelPathInput})
	if err := app.SaveResponsePrefs(r.responsePrefsPath, prefs); err != nil {
		r.settingsErr = "保存响应设置失败: " + err.Error()
		return
	}
	r.responsePrefs = prefs
	r.modelPathInput = prefs.ModelPath
	for _, sess := range r.sessions {
		sess.SetModelPath(prefs.ModelPath)
	}
	for _, ed := range r.tabs {
		if ed.hist != nil {
			ed.rebuildHistoryModel()
		}
	}
	r.settingsErr = ""
	r.status = "响应设置已应用"
}
