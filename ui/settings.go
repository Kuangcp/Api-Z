package ui

import (
	"strconv"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"api-z/app"
)

var settingsSections = []string{"主题", "字体", "请求", "片段", "同步", "快捷键", "MCP Server", "成本", "关于"}

func (r *Root) settingsModal(c *ui.Context) {
	if !r.settingsOpen {
		return
	}
	t := c.Theme()
	if r.settingsTab < 0 || r.settingsTab >= len(settingsSections) {
		r.settingsTab = 0
	}
	ui.Modal(c, &r.settingsOpen, func() {
		ui.Row(c).Gap(18).Height(660).Children(func() {
			ui.Column(c).Width(176).Height(660).Padding(10).Gap(3).Radius(10).
				Background(t.Surface).Children(func() {
				ui.Text(c, "设置").FontSize(15).Bold().Padding(4, 4)
				for i, label := range settingsSections {
					i, label := i, label
					selected := r.settingsTab == i
					btn := ui.ButtonBase(c).Label(label).Justify(ui.Start).
						Padding(7, 10).Radius(6)
					if selected {
						btn.Background(t.Accent.Alpha(0.14))
					} else if btn.Hovered() {
						btn.Background(t.SurfaceHover)
					}
					btn.Children(func() {
						color := t.Text
						if selected {
							color = t.Accent
						}
						ui.Text(c, label).FontSize(12.5).TextColor(color)
					})
					if btn.Clicked() {
						r.settingsTab = i
						r.settingsErr = ""
						switch settingsSections[i] {
						case "请求":
							r.reloadCookieDraft()
						case "片段":
							r.reloadSnippets()
						case "成本":
							r.reloadPricingDraft()
						}
					}
				}
			})
			ui.Column(c).Grow(1).Height(660).Children(func() {
				ui.Text(c, settingsSections[r.settingsTab]).FontSize(15).Bold()
				ui.Scroll(c).Height(620).Children(func() {
					switch r.settingsTab {
					case 0:
						r.themeSettings(c, t)
					case 1:
						r.fontSettings(c, t)
					case 2:
						r.requestSettings(c, t)
					case 3:
						r.snippetSettings(c, t)
					case 4:
						r.syncSettings(c, t)
					case 5:
						r.keymapSettings(c, t)
					case 6:
						r.mcpServerSettings(c, t)
					case 7:
						r.pricingSettings(c, t)
					case 8:
						r.aboutSettings(c, t)
					}
				})
			})
		})
		if r.settingsErr != "" {
			ui.Text(c, r.settingsErr).FontSize(12).TextColor(t.Danger)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, app.VersionLabel()).FontSize(11).TextColor(t.TextMuted).Selectable()
			ui.Spacer(c)
			if r.settingsTab == 1 {
				if ui.Button(c, "恢复默认字体与缩放").Clicked() {
					r.resetFontPrefs()
				}
			}
		})
		// The close sits at the modal's top-right corner, clear of the
		// content's padding, as the window's red light does.
		trafficLightButton(c, windowDotClose, windowInkClose, windowGlyphClose, "关闭设置", func() {
			r.recording = ""
			r.settingsOpen = false
		}).Absolute().Top(8).Right(8)
	}).Width(900).Height(760)
}

func (r *Root) themeSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "外观", func() {
			ui.Text(c, "外观模式").FontSize(12).TextColor(t.TextMuted)
			if ui.Segmented(c, &r.themePrefs.Mode, "跟随系统", "浅色", "深色").
				Label("外观模式").Changed() {
				r.saveThemePrefs()
			}
			ui.Text(c, "配色方案").FontSize(12).TextColor(t.TextMuted)
			labels := make([]string, 0, len(schemeOptions))
			for _, opt := range schemeOptions {
				labels = append(labels, opt.label)
			}
			scheme := schemeIndex(r.themePrefs.Scheme)
			if ui.Segmented(c, &scheme, labels...).Label("配色方案").Changed() {
				r.themePrefs.Scheme = schemeOptions[scheme].key
				r.saveThemePrefs()
			}
			ui.Text(c, "圆角").FontSize(12).TextColor(t.TextMuted)
			radiusValues := []int{0, 4, 6, 8, 12}
			radiusLabels := []string{"默认", "4", "6", "8", "12"}
			radius := 0
			for i, v := range radiusValues {
				if v == r.themePrefs.Radius {
					radius = i
				}
			}
			if ui.Segmented(c, &radius, radiusLabels...).Label("圆角").Changed() {
				r.themePrefs.Radius = radiusValues[radius]
				r.saveThemePrefs()
			}
		})

		settingsSection(c, t, "强调色", func() {
			presets := []string{"#4f8cff", "#22c55e", "#a855f7", "#f59e0b", "#ef4444", "#06b6d4"}
			ui.Row(c).Gap(8).Children(func() {
				for _, hex := range presets {
					hex := hex
					btn := ui.ButtonBase(c).Label(hex).Padding(4).Radius(999)
					btn.Children(func() {
						box := ui.Box(c).Size(20, 20).Radius(10).Background(ui.Hex(hex))
						if r.accentHex == hex {
							box.Border(2, t.Text)
						}
					})
					if btn.Clicked() {
						r.accentHex = hex
						r.saveThemePrefs()
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "自定义").Width(64).TextColor(t.TextMuted)
				if ui.TextInput(c, &r.accentHex).Placeholder("#rrggbb").Width(160).Changed() {
					r.saveThemePrefs()
				}
				if ui.Button(c, "恢复默认").Clicked() {
					r.resetTheme()
				}
			})
		})

		settingsSection(c, t, "渲染", func() {
			gpu := !r.themePrefs.SoftwareRender
			if ui.Checkbox(c, &gpu, "启用 GPU 渲染").Changed() {
				r.themePrefs.SoftwareRender = !gpu
				r.saveThemePrefs()
			}
			ui.Text(c, "关闭后使用 CPU 光栅化，重启 Api-Z 生效；可规避部分 Linux/X11 驱动的黑屏闪烁。").
				FontSize(11).TextColor(t.TextMuted)
		})

		settingsSection(c, t, "预览", func() {
			ui.Row(c).Gap(8).Padding(12).Radius(8).Background(t.Background).Children(func() {
				ui.PrimaryButton(c, "主按钮")
				ui.Button(c, "次按钮")
				ui.Text(c, "文本示例").TextColor(t.Text)
			})
		})
	})
}

// settingsSection groups a page's controls in a card: a title with the
// accent bar, and the controls spaced out below it.
func settingsSection(c *ui.Context, t *ui.Theme, title string, body func()) {
	ui.Column(c).Padding(10, 12).Radius(8).Gap(8).
		Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(3).Height(15).Radius(1.5).Background(t.Accent)
			ui.Text(c, title).FontSize(13).Bold().TextColor(t.Text)
		})
		ui.Column(c).PaddingStart(11).Gap(6).Children(body)
	})
}

func (r *Root) fontSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "界面", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "界面字体").Width(84).TextColor(t.TextMuted)
				if ui.TextInput(c, &r.fontInput).
					Placeholder("留空使用系统字体，如 Noto Sans CJK SC").
					Label("界面字体").Grow(1).Changed() {
					r.themePrefs.Font = r.fontInput
					r.saveThemePrefs()
				}
			})
			ui.Text(c, "字体名需与系统已安装字体一致。").
				FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "界面缩放").Width(84).TextColor(t.TextMuted)
				idx := themeScaleIndex(r.themePrefs.Scale)
				before := idx
				ui.Segmented(c, &idx, "90%", "100%", "110%", "125%").Label("界面缩放")
				if idx != before {
					r.themePrefs.Scale = themeScaleSteps[idx]
					r.saveThemePrefs()
				}
			})
			ui.Text(c, "缩放同时放大字体、图标与控件，立即生效。").
				FontSize(11).TextColor(t.TextMuted)
		})

		settingsSection(c, t, "左侧请求树", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字体").Width(84).TextColor(t.TextMuted)
				if ui.TextInput(c, &r.treeFontInput).
					Placeholder("留空跟随界面字体").
					Label("请求树字体").Grow(1).Changed() {
					r.themePrefs.TreeFont = r.treeFontInput
					r.saveThemePrefs()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字号").Width(84).TextColor(t.TextMuted)
				if size, changed := fontSizeSelect(c, r.themePrefs.TreeFontSize); changed {
					r.themePrefs.TreeFontSize = size
					r.saveThemePrefs()
				}
				ui.Text(c, "默认 12.5；请求方法徽标会小 3px").FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsSection(c, t, "请求 / 响应 Body", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字体").Width(84).TextColor(t.TextMuted)
				if ui.TextInput(c, &r.bodyFontInput).
					Placeholder("留空使用等宽字体").
					Label("Body 字体").Grow(1).Changed() {
					r.themePrefs.BodyFont = r.bodyFontInput
					r.saveThemePrefs()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字号").Width(84).TextColor(t.TextMuted)
				if size, changed := fontSizeSelect(c, r.themePrefs.BodyFontSize); changed {
					r.themePrefs.BodyFontSize = size
					r.saveThemePrefs()
				}
				ui.Text(c, "默认 13；应用到请求 Body、Raw/Model 与 JSON 视图").FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsSection(c, t, "WebSocket 消息", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字体").Width(84).TextColor(t.TextMuted)
				if ui.TextInput(c, &r.wsFontInput).
					Placeholder("留空使用等宽字体").
					Label("WebSocket 消息字体").Grow(1).Changed() {
					r.themePrefs.WSFont = r.wsFontInput
					r.saveThemePrefs()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字号").Width(84).TextColor(t.TextMuted)
				if size, changed := fontSizeSelect(c, r.themePrefs.WSFontSize); changed {
					r.themePrefs.WSFontSize = size
					r.saveThemePrefs()
				}
				ui.Text(c, "默认 13；应用到消息时间、类型与内容").FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsSection(c, t, "预览", func() {
			ui.Row(c).Gap(8).Padding(12).Radius(8).Background(t.Background).Children(func() {
				ui.PrimaryButton(c, "主按钮")
				ui.Button(c, "次按钮")
				tree := ui.Text(c, "GET  /users/{{id}}").FontSize(r.treeTextSize(12.5))
				if f := r.treeFontFamily(); f != "" {
					tree.Font(f)
				}
				ui.Text(c, "正文示例").TextColor(t.Text)
			})
		})
	})
}

func (r *Root) resetFontPrefs() {
	r.fontInput = ""
	r.treeFontInput = ""
	r.bodyFontInput = ""
	r.wsFontInput = ""
	r.themePrefs.Font = ""
	r.themePrefs.Scale = app.DefaultThemeScale
	r.themePrefs.TreeFont = ""
	r.themePrefs.TreeFontSize = 0
	r.themePrefs.BodyFont = ""
	r.themePrefs.BodyFontSize = 0
	r.themePrefs.WSFont = ""
	r.themePrefs.WSFontSize = 0
	r.saveThemePrefs()
}

var fontSizeOptions = []int{0, 10, 11, 12, 13, 14, 16, 18, 20}

func fontSizeSelect(c *ui.Context, current int) (int, bool) {
	options := append([]int(nil), fontSizeOptions...)
	found := false
	for _, v := range options {
		if v == current {
			found = true
			break
		}
	}
	if !found {
		options = append(options, current)
	}
	labels := make([]string, 0, len(options))
	for i, v := range options {
		if i == 0 {
			labels = append(labels, "默认")
		} else {
			labels = append(labels, strconv.Itoa(v))
		}
	}
	cur := "默认"
	if current > 0 {
		cur = strconv.Itoa(current)
	}
	if !ui.Select(c, &cur, labels).Label("字号").Width(100).Changed() {
		return current, false
	}
	if cur == "默认" {
		return 0, true
	}
	n, err := strconv.Atoi(cur)
	if err != nil {
		return 0, true
	}
	return n, true
}

func (r *Root) keymapSettings(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "点击「录制」后按下组合键；Esc 取消。冲突的旧绑定会被移除。").
		FontSize(11.5).TextColor(t.TextMuted)
	ui.Column(c).Children(func() {
		for _, a := range keyActions {
			a := a
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(2, 0).Children(func() {
				ui.Text(c, a.Label).Width(190)
				if r.recording == a.ID {
					ui.Text(c, "按下快捷键…").FontSize(11.5).TextColor(t.Accent).Grow(1)
				} else {
					ui.Text(c, r.keymap[a.ID]).Font("monospace").FontSize(11.5).Width(150)
					ui.Spacer(c)
				}
				if r.recording == a.ID {
					if ui.Button(c, "取消").Clicked() {
						r.recording = ""
						r.recordMsg = "已取消"
					}
				} else if ui.Button(c, "录制").Clicked() {
					r.recording = a.ID
					r.recordMsg = ""
				}
				if ui.Button(c, "默认").Clicked() {
					r.keymap[a.ID] = a.Default
					r.saveKeymap()
					r.recordMsg = "已恢复 " + a.Label
				}
			})
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, "全部恢复默认").Clicked() {
			r.keymap = defaultKeymap()
			r.saveKeymap()
			r.recordMsg = "已恢复全部默认"
		}
		if r.recordMsg != "" {
			ui.Text(c, r.recordMsg).FontSize(11.5).TextColor(t.TextMuted)
		}
	})
}

// aboutSettings 显示版本、安装方式与手动检查更新的入口。自动检查由
// mygo 的 updater 插件在后台完成，这里只负责用户主动触发。
func (r *Root) aboutSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "版本", func() {
			ui.Text(c, app.VersionLabel()).FontSize(13).Selectable()
		})
		settingsSection(c, t, "更新", func() {
			ui.Text(c, "通过安装包装好的 Api-Z 会每天在后台检查签名更新；发现新版本时弹出更新窗口。").
				FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "Linux 安装：下载 api-z-<版本>-linux-amd64.tar.gz，解压后执行 sh install.sh；"+
				"它会装到 ~/.local/api-z.app，并可从应用菜单启动。").
				FontSize(12).TextColor(t.TextMuted)
			if ui.Button(c, "检查更新").Clicked() {
				updater.CheckForUpdates()
			}
		})
	})
}
