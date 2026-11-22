package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (r *Root) reloadSnippets() {
	snippets, err := app.LoadSnippets(r.snippetDir)
	if err != nil {
		r.snippetErr = "读取 Snippets 失败: " + err.Error()
		return
	}
	r.snippetErr = ""
	r.snippets = snippets
}

func (r *Root) beginSnippetDraft(payload, tag string) {
	tags := []string{}
	if tag != "" {
		tags = append(tags, tag)
	}
	r.snippetDraft = app.Snippet{Payload: payload, Tags: tags}
	r.snippetDraftTags = strings.Join(tags, ", ")
	r.snippetMsg = ""
}

func (r *Root) editSnippetDraft(s app.Snippet) {
	r.snippetDraft = s
	r.snippetDraftTags = strings.Join(s.Tags, ", ")
	r.snippetMsg = ""
}

func (r *Root) saveSnippetDraft() {
	if r.snippetErr != "" {
		return
	}
	name := strings.TrimSpace(r.snippetDraft.Name)
	if name == "" {
		r.snippetMsg = "名称不能为空"
		return
	}
	now := time.Now().UnixMilli()
	s := r.snippetDraft
	s.Name = name
	s.Tags = app.NormalizeSnippetTags(strings.FieldsFunc(r.snippetDraftTags, func(r rune) bool {
		return r == ',' || r == ';' || r == ' '
	}))
	if s.ID == "" {
		s.ID = app.NewSnippetID()
		s.CreatedAt = now
	}
	s.UpdatedAt = now
	found := false
	for i := range r.snippets {
		if r.snippets[i].ID == s.ID {
			r.snippets[i] = s
			found = true
			break
		}
	}
	if !found {
		r.snippets = append(r.snippets, s)
	}
	if err := app.SaveSnippets(r.snippetDir, r.snippets); err != nil {
		r.snippetMsg = "保存 Snippets 失败: " + err.Error()
		return
	}
	r.snippetDraft = s
	r.snippetDraftTags = strings.Join(s.Tags, ", ")
	r.snippetMsg = "已保存片段「" + s.Name + "」"
}

func (r *Root) deleteSnippet(id string) {
	if r.snippetErr != "" {
		return
	}
	var kept []app.Snippet
	for _, s := range r.snippets {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	r.snippets = kept
	if err := app.SaveSnippets(r.snippetDir, r.snippets); err != nil {
		r.snippetMsg = "保存 Snippets 失败: " + err.Error()
		return
	}
	r.snippetMsg = "已删除片段"
	r.beginSnippetDraft("", "")
}

func (r *Root) snippetManager(c *ui.Context) {
	if !r.snippetManagerOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.snippetManagerOpen, func() {
		r.snippetManagerBody(c, 560, 330)
		if r.snippetErr != "" {
			ui.Text(c, r.snippetErr).FontSize(11.5).TextColor(t.Danger)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Clicked() {
				r.snippetManagerOpen = false
			}
		})
	}).Width(860).Height(660)
}

func (r *Root) snippetManagerBody(c *ui.Context, height, listWidth float32) {
	t := c.Theme()
	ui.Row(c).Gap(14).Height(height).Children(func() {
		ui.Column(c).Width(listWidth).Height(height).Gap(6).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Snippets").FontSize(14).Bold()
				ui.Spacer(c)
				if ui.Button(c, "新建").Clicked() {
					r.beginSnippetDraft("", "ws")
				}
			})
			if ui.TextInput(c, &r.snippetQuery).Placeholder("搜索名称 / payload").Label("搜索 Snippets").Changed() {
			}
			filtered := app.FilterSnippets(r.snippets, r.snippetQuery, nil)
			ui.Scroll(c).Grow(1).Children(func() {
				for i := range filtered {
					s := filtered[i]
					btn := ui.ButtonBase(c).Label(s.Name).Justify(ui.Start).Padding(6, 8).Radius(5)
					if s.ID == r.snippetDraft.ID {
						btn.Background(t.Accent.Alpha(0.14))
					}
					btn.Children(func() {
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, s.Name).FontSize(12).TextColor(t.Text).SingleLine()
							ui.Text(c, snippetTagsText(s.Tags)).FontSize(10).TextColor(t.TextMuted).SingleLine()
						})
					})
					if btn.Clicked() {
						r.editSnippetDraft(s)
					}
				}
				if len(filtered) == 0 {
					ui.Text(c, "没有匹配的片段。").FontSize(11).TextColor(t.TextMuted)
				}
			})
		})
		ui.Box(c).Width(1).Height(height).Background(t.Border)
		ui.Column(c).Grow(1).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "名称").Width(64).TextColor(t.TextMuted)
				ui.TextInput(c, &r.snippetDraft.Name).Grow(1)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "标签").Width(64).TextColor(t.TextMuted)
				ui.TextInput(c, &r.snippetDraftTags).Placeholder("ws, auth").Grow(1)
			})
			ui.Text(c, "多个标签用逗号/空格分隔；用于快速筛选。").
				FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, "Payload").FontSize(11).TextColor(t.TextMuted)
			ui.TextArea(c, &r.snippetDraft.Payload).Font("monospace").Grow(1)
			if r.snippetMsg != "" {
				ui.Text(c, r.snippetMsg).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "保存片段").Disabled(r.snippetErr != "").Clicked() {
					r.saveSnippetDraft()
				}
				if ui.Button(c, "删除").Disabled(r.snippetDraft.ID == "").Clicked() {
					r.deleteSnippet(r.snippetDraft.ID)
				}
			})
		})
	})
	if r.snippetErr != "" {
		ui.Text(c, r.snippetErr).FontSize(11.5).TextColor(t.Danger)
	}
}

func (r *Root) snippetSettings(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "全局片段：WS 发送栏可直接取用，Git 同步会包含片段索引与条目。").
		FontSize(11).TextColor(t.TextMuted)
	r.snippetManagerBody(c, 560, 300)
}

func (ed *Editor) wsSnippetPicker(c *ui.Context, anchor ui.Element) {
	r := ed.root
	t := c.Theme()
	ui.Popover(c, anchor, &ed.wsSnippetOpen, func() {
		ui.Column(c).Width(380).Height(420).Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Snippets").FontSize(12).Bold()
				ui.Spacer(c)
				if ui.Button(c, "管理…").Clicked() {
					ed.wsSnippetOpen = false
					r.snippetManagerOpen = true
					r.beginSnippetDraft(ed.wsInput, "ws")
				}
			})
			ui.TextInput(c, &ed.wsSnippetQuery).Placeholder("搜索名称 / payload")
			counts := app.SnippetTagCounts(r.snippets)
			tags := make([]string, 0, len(counts))
			for tag := range counts {
				tags = append(tags, tag)
			}
			sort.Slice(tags, func(i, j int) bool {
				if counts[tags[i]] != counts[tags[j]] {
					return counts[tags[i]] > counts[tags[j]]
				}
				return tags[i] < tags[j]
			})
			ui.Row(c).Gap(4).Children(func() {
				if ui.Button(c, "全部").Clicked() {
					ed.wsSnippetTags = nil
				}
				for _, tag := range tags {
					selected := containsTag(ed.wsSnippetTags, tag)
					label := fmt.Sprintf("#%s %d", tag, counts[tag])
					btn := ui.ButtonBase(c).Label(label).Padding(2, 6).Radius(4)
					if selected {
						btn.Background(t.Accent.Alpha(0.16))
					}
					btn.Children(func() {
						color := t.TextMuted
						if selected {
							color = t.Accent
						}
						ui.Text(c, label).FontSize(10).TextColor(color)
					})
					if btn.Clicked() {
						ed.wsSnippetTags = toggleTag(ed.wsSnippetTags, tag)
					}
				}
			})
			filtered := app.FilterSnippets(r.snippets, ed.wsSnippetQuery, ed.wsSnippetTags)
			ui.Scroll(c).Grow(1).Children(func() {
				for i := range filtered {
					s := filtered[i]
					btn := ui.ButtonBase(c).Label(s.Name).Justify(ui.Start).Padding(5, 7).Radius(4)
					btn.Children(func() {
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, s.Name).FontSize(11.5).TextColor(t.Text).SingleLine()
							ui.Text(c, snippetTagsText(s.Tags)+" · "+clipLine(strings.ReplaceAll(s.Payload, "\n", " "), 90)).
								FontSize(9.5).TextColor(t.TextMuted).SingleLine()
						})
					})
					if btn.Clicked() {
						if btn.ClickModifiers()&ui.Shift != 0 && ed.wsInput != "" {
							ed.wsInput += s.Payload
						} else {
							ed.wsInput = s.Payload
						}
						ed.wsSnippetOpen = false
					}
				}
				if len(filtered) == 0 {
					ui.Text(c, "没有匹配的片段。").FontSize(11).TextColor(t.TextMuted)
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, "保存当前为片段").Clicked() {
					ed.wsSnippetOpen = false
					r.snippetManagerOpen = true
					r.beginSnippetDraft(ed.wsInput, "ws")
				}
				if r.snippetErr != "" {
					ui.Text(c, r.snippetErr).FontSize(10).TextColor(t.Danger).SingleLine()
				}
			})
		})
	})
}

func snippetTagsText(tags []string) string {
	if len(tags) == 0 {
		return "无标签"
	}
	return "#" + strings.Join(tags, " #")
}

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}

func toggleTag(tags []string, tag string) []string {
	for i, t := range tags {
		if t == tag {
			return append(tags[:i], tags[i+1:]...)
		}
	}
	return append(tags, tag)
}
