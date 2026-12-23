package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (r *Root) responseSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "SSE", func() {
			ui.Text(c, "Raw 显示原始事件；Model 按 OpenAI Chat/Responses、Anthropic 与下面的提取路径取文本；AGUI 按标准 AG-UI 事件渲染。").
				FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, "提取路径按顺序拼接同一事件命中的文本；全部留空=自动识别。眼睛图标显示/隐藏备注。").
				FontSize(10.5).TextColor(t.TextMuted)
			deleteAt := -1
			toggleAt := -1
			for i := range r.modelPathDraft {
				i := i
				entry := &r.modelPathDraft[i]
				nameShown := r.modelNameShown[i]
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					if nameShown {
						ui.TextInput(c, &entry.Name).
							Placeholder("备注（可选）").
							Label(fmt.Sprintf("Model 提取路径备注 %d", i+1)).Width(140)
					}
					ui.TextInput(c, &entry.Path).
						Placeholder("如 $.choices[0].delta.content").
						Label(fmt.Sprintf("Model 提取路径 %d", i+1)).Grow(1)
					icon := iconEye
					label := fmt.Sprintf("隐藏备注 %d", i+1)
					if !nameShown {
						icon = iconEyeOff
						label = fmt.Sprintf("显示备注 %d", i+1)
					}
					if iconButtonPlain(c, icon, label).Clicked() {
						toggleAt = i
					}
					if iconButtonPlain(c, iconX, fmt.Sprintf("删除路径 %d", i+1)).Clicked() {
						deleteAt = i
					}
				})
			}
			if toggleAt >= 0 {
				r.modelNameShown[toggleAt] = !r.modelNameShown[toggleAt]
			}
			if deleteAt >= 0 {
				r.modelPathDraft = append(r.modelPathDraft[:deleteAt], r.modelPathDraft[deleteAt+1:]...)
				r.modelNameShown = append(r.modelNameShown[:deleteAt], r.modelNameShown[deleteAt+1:]...)
				if len(r.modelPathDraft) == 0 {
					r.modelPathDraft = []app.ResponseModelPath{{}}
					r.modelNameShown = []bool{true}
				}
			}
			ui.Text(c, "支持 $.a.b[0].c；配置对全部请求与历史 Model 视图生效。").
				FontSize(10.5).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "添加路径").Clicked() {
					r.modelPathDraft = append(r.modelPathDraft, app.ResponseModelPath{})
					r.modelNameShown = append(r.modelNameShown, true)
				}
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
	prefs := app.NormalizeResponsePrefs(app.ResponsePrefs{ModelPaths: r.modelPathDraft})
	if err := app.SaveResponsePrefs(r.responsePrefsPath, prefs); err != nil {
		r.settingsErr = "保存响应设置失败: " + err.Error()
		return
	}
	r.responsePrefs = prefs
	r.loadModelPathDraft()
	for _, sess := range r.sessions {
		sess.SetModelPaths(prefs.Paths())
	}
	for _, ed := range r.tabs {
		if ed.hist != nil {
			ed.rebuildHistoryModel()
		}
	}
	r.settingsErr = ""
	r.status = "响应设置已应用"
}

// loadModelPathDraft copies the saved paths into the settings draft, keeping
// one empty row so there is always somewhere to type.
func (r *Root) loadModelPathDraft() {
	r.modelPathDraft = append([]app.ResponseModelPath(nil), r.responsePrefs.ModelPaths...)
	r.modelNameShown = make([]bool, len(r.modelPathDraft))
	for i := range r.modelNameShown {
		r.modelNameShown[i] = true
	}
	if len(r.modelPathDraft) == 0 {
		r.modelPathDraft = []app.ResponseModelPath{{}}
		r.modelNameShown = []bool{true}
	}
}
