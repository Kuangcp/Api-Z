package ui

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"api-z/app"
)

var settingsSections = []string{"主题", "字体", "请求", "响应", "片段", "同步", "快捷键", "MCP Server", "成本", "关于"}

// settingsSectionIndex is the sidebar tab index of a settings section.
func settingsSectionIndex(label string) int {
	for i, name := range settingsSections {
		if name == label {
			return i
		}
	}
	return 0
}

func (r *Root) settingsModal(c *ui.Context) {
	if !r.settingsOpen {
		return
	}
	t := c.Theme()
	if r.settingsTab < 0 || r.settingsTab >= len(settingsSections) {
		r.settingsTab = 0
	}
	ui.Modal(c, &r.settingsOpen, func() {
		ui.Row(c).Gap(12).Grow(1).AlignItems(ui.Stretch).ObserveInput(r.handlePointerInput).Children(func() {
			ui.Column(c).Width(176).Padding(10).Gap(3).Radius(10).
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
						case "响应":
							r.loadModelPathDraft()
						case "片段":
							r.reloadSnippets()
						case "成本":
							r.reloadPricingDraft()
						}
					}
				}
				ui.Spacer(c)
				ui.Text(c, app.VersionLabel()).FontSize(11).TextColor(t.TextMuted).
					Selectable().Padding(4, 4)
			})
			ui.Column(c).Grow(1).Children(func() {
				// The right gutter keeps cards clear of the scrollbar, and
				// the inset bar keeps it clear of the close dot.
				ui.Scroll(c).Grow(1).ScrollbarInsets(0, 9, 0, 0).Children(func() {
					ui.Column(c).FillWidth().Padding(0, 16, 0, 0).Children(func() {
						switch settingsSections[r.settingsTab] {
						case "主题":
							r.themeSettings(c, t)
						case "字体":
							r.fontSettings(c, t)
						case "请求":
							r.requestSettings(c, t)
						case "响应":
							r.responseSettings(c, t)
						case "片段":
							r.snippetSettings(c, t)
						case "同步":
							r.syncSettings(c, t)
						case "快捷键":
							r.keymapSettings(c, t)
						case "MCP Server":
							r.mcpServerSettings(c, t)
						case "成本":
							r.pricingSettings(c, t)
						case "关于":
							r.aboutSettings(c, t)
						}
					})
				})
			})
		})
		if r.settingsErr != "" {
			ui.Text(c, r.settingsErr).FontSize(12).TextColor(t.Danger)
		}
		// The close sits at the modal's top-right corner, clear of the
		// content's padding, as the window's red light does.
		trafficLightButton(c, windowDotClose, windowInkClose, windowGlyphClose, "关闭设置", func() {
			r.recording = ""
			r.settingsOpen = false
		}).Absolute().Top(2).Right(4)
	}).Width(940).Height(760).Padding(12)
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
			r.schemeGallery(c, t)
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

		if r.themePrefs.Scheme == "custom" {
			settingsSection(c, t, "自定义配色", func() { r.paletteEditor(c, t) })
		}

		settingsSection(c, t, "强调色", func() {
			base := ui.LightTheme()
			if t.Dark {
				base = ui.DarkTheme()
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				followColor := base.Accent
				if a := schemeAccentFor(r.themePrefs, t.Dark); a != "" {
					followColor = ui.Hex(a)
				}
				follow := ui.ButtonBase(c).Label("方案默认").Tooltip("使用配色方案建议的强调色").Padding(2).Radius(999)
				follow.Children(func() {
					box := ui.Box(c).Size(20, 20).Radius(10).Background(followColor)
					if r.themePrefs.Accent == "" {
						box.Border(2, t.Text)
					}
				})
				if follow.Clicked() {
					r.accentHex = ""
					r.themePrefs.Accent = ""
					r.saveThemePrefs()
				}
				presets := []string{
					"#2563eb", "#4f46e5", "#7c3aed", "#e11d48", "#be185d",
					"#ea580c", "#d97706", "#16a34a", "#0f766e",
				}
				for _, hex := range presets {
					hex := hex
					btn := ui.ButtonBase(c).Label(hex).Tooltip(hex).Padding(4).Radius(999)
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

// schemeGallery shows every scheme as a card painted with its own colors,
// so the choice previews the result before it is applied.
func (r *Root) schemeGallery(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for _, opt := range schemeOptions {
			opt := opt
			preview := r.themePrefs
			preview.Scheme = opt.key
			pal := schemePaletteFor(preview, t.Dark)
			accent := t.Accent
			if a := r.themePrefs.Accent; a != "" && app.ValidHex(a) {
				accent = ui.Hex(a)
			} else if a := schemeAccentFor(preview, t.Dark); a != "" {
				accent = ui.Hex(a)
			}
			selected := r.themePrefs.Scheme == opt.key
			card := ui.ButtonBase(c).Label(opt.label).Tooltip(opt.label).
				Width(118).Height(48).Padding(6, 7).Gap(4).Radius(8).
				Background(ui.Hex(pal.Background)).Border(1, ui.Hex(pal.Border))
			if selected {
				card.Border(2, t.Accent)
			} else if card.Hovered() {
				card.Border(1, ui.Hex(pal.TextMuted))
			}
			if card.Clicked() {
				r.themePrefs.Scheme = opt.key
				r.paletteLoaded = false
				r.saveThemePrefs()
			}
			card.Children(func() {
				ui.Row(c).Gap(4).Children(func() {
					for _, color := range []ui.Color{
						ui.Hex(pal.Surface), ui.Hex(pal.Border), ui.Hex(pal.TextMuted), accent,
					} {
						ui.Box(c).Size(10, 10).Radius(3).Background(color).Border(1, ui.Hex(pal.Border))
					}
				})
				ui.Text(c, opt.label).FontSize(12).TextColor(ui.Hex(pal.Text)).SingleLine()
			})
		}
	})
}

// paletteEditor edits the custom scheme's light and dark colors. Empty
// fields keep the default palette's color.
func (r *Root) paletteEditor(c *ui.Context, t *ui.Theme) {
	if !r.paletteLoaded {
		r.paletteLight, r.paletteDark = r.themePrefs.CustomLight, r.themePrefs.CustomDark
		r.paletteLoaded = true
		r.paletteErr = ""
	}
	fields := []struct {
		label       string
		light, dark *string
	}{
		{"背景", &r.paletteLight.Background, &r.paletteDark.Background},
		{"表面", &r.paletteLight.Surface, &r.paletteDark.Surface},
		{"边框", &r.paletteLight.Border, &r.paletteDark.Border},
		{"文字", &r.paletteLight.Text, &r.paletteDark.Text},
		{"次要文字", &r.paletteLight.TextMuted, &r.paletteDark.TextMuted},
	}
	for _, f := range fields {
		f := f
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.label).Width(64).FontSize(12).TextColor(t.TextMuted)
			if ui.TextInput(c, f.light).Placeholder("浅色 #rrggbb").Label("浅色" + f.label).Grow(1).Changed() {
				r.applyPaletteDrafts()
			}
			if ui.TextInput(c, f.dark).Placeholder("深色 #rrggbb").Label("深色" + f.label).Grow(1).Changed() {
				r.applyPaletteDrafts()
			}
		})
	}
	ui.Text(c, "留空的颜色沿用默认配色；修改立即生效。").
		FontSize(10.5).TextColor(t.TextMuted)
	if r.paletteErr != "" {
		ui.Text(c, r.paletteErr).FontSize(11.5).TextColor(t.Danger)
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "清空自定义").Clicked() {
			r.paletteLight, r.paletteDark = app.ThemePalette{}, app.ThemePalette{}
			r.themePrefs.CustomLight, r.themePrefs.CustomDark = app.ThemePalette{}, app.ThemePalette{}
			r.paletteErr = ""
			r.saveThemePrefs()
		}
	})
}

func (r *Root) applyPaletteDrafts() {
	if !validThemePalette(r.paletteLight) || !validThemePalette(r.paletteDark) {
		r.paletteErr = "颜色必须是 #rrggbb 或留空"
		return
	}
	r.paletteErr = ""
	r.themePrefs.CustomLight = app.NormalizeThemePalette(r.paletteLight)
	r.themePrefs.CustomDark = app.NormalizeThemePalette(r.paletteDark)
	r.saveThemePrefs()
}

func validThemePalette(p app.ThemePalette) bool {
	for _, v := range []string{p.Background, p.Surface, p.Border, p.Text, p.TextMuted} {
		if v = strings.TrimSpace(v); v != "" && !app.ValidHex(v) {
			return false
		}
	}
	return true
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
		settingsSection(c, t, "预览", func() {
			ui.Row(c).Gap(8).Padding(12).Radius(8).Background(t.Background).Children(func() {
				ui.PrimaryButton(c, "主按钮")
				ui.Button(c, "次按钮")
				tree := ui.Text(c, "GET  /users/{{id}}").FontSize(r.treeTextSize(12.5))
				if f := r.treeFontFamily(); f != "" {
					tree.Font(f)
				}
				url := ui.Text(c, "https://{{host}}/api/users").FontSize(r.urlTextSize(t.FontSize))
				if f := strings.TrimSpace(r.themePrefs.URLFont); f != "" {
					url.Font(f)
				}
				ui.Text(c, "正文示例").TextColor(t.Text)
			})
		})
		settingsSection(c, t, "界面", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "界面字体").Width(84).TextColor(t.TextMuted)
				fontPicker(c, t, &r.fontInput, "界面字体", "留空使用系统字体", false, func() {
					r.themePrefs.Font = r.fontInput
					r.saveThemePrefs()
				})
			})
			ui.Text(c, "点击选择系统字体，也可以直接输入字体名。").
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
				fontPicker(c, t, &r.treeFontInput, "请求树字体", "留空跟随界面字体", false, func() {
					r.themePrefs.TreeFont = r.treeFontInput
					r.saveThemePrefs()
				})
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
				fontPicker(c, t, &r.bodyFontInput, "Body 字体", "留空使用等宽字体", true, func() {
					r.themePrefs.BodyFont = r.bodyFontInput
					r.saveThemePrefs()
				})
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

		settingsSection(c, t, "URL 输入框", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字体").Width(84).TextColor(t.TextMuted)
				fontPicker(c, t, &r.urlFontInput, "URL 字体", "留空跟随界面字体", false, func() {
					r.themePrefs.URLFont = r.urlFontInput
					r.saveThemePrefs()
				})
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字号").Width(84).TextColor(t.TextMuted)
				if size, changed := fontSizeSelect(c, r.themePrefs.URLFontSize); changed {
					r.themePrefs.URLFontSize = size
					r.saveThemePrefs()
				}
				ui.Text(c, "默认跟随界面字号；只作用于请求区地址栏").FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsSection(c, t, "WebSocket 消息", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字体").Width(84).TextColor(t.TextMuted)
				fontPicker(c, t, &r.wsFontInput, "WebSocket 消息字体", "留空使用等宽字体", true, func() {
					r.themePrefs.WSFont = r.wsFontInput
					r.saveThemePrefs()
				})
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
	})
}

// fontPicker edits a font family with a searchable list of the system's
// families, while typing any other name stays possible.
func fontPicker(c *ui.Context, t *ui.Theme, value *string, label, placeholder string, monoFirst bool, save func()) {
	cb := ui.ComboboxBase(c, value)
	ui.Row(c).Gap(4).Grow(1).AlignItems(ui.Center).Children(func() {
		cb.Input.Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius).
			Background(t.Surface).Border(1, t.Border).
			Placeholder(placeholder).Label(label).Grow(1)
		arrow := ui.ButtonBase(c).Label("选择系统字体").Tooltip("选择系统字体").
			Width(24).Height(24).Justify(ui.Center).AlignItems(ui.Center)
		if arrow.Clicked() {
			cb.SetOpen(!cb.Open())
			cb.Input.Focus()
		}
		arrow.Children(func() {
			ui.Icon(c, iconChevronDown).FontSize(14).TextColor(t.TextMuted)
		})
	})
	cb.Popup(func(panel ui.Element) {
		options := fontOptions(*value, cb.Filtering(), monoFirst)
		panel.Padding(4).Background(t.Surface).Border(1, t.Border).Radius(8)
		ui.Scroll(c).Height(240).Children(func() {
			for _, f := range options {
				f := f
				item := cb.Item(f.Name).Padding(4, 6).Radius(4).FillWidth()
				if item.Highlighted() {
					item.Background(t.Accent.Alpha(0.14))
				}
				item.Children(func() {
					ui.Text(c, f.Name).FontSize(12).SingleLine().Grow(1)
					if f.Monospaced {
						ui.Text(c, "等宽").FontSize(10).TextColor(t.TextMuted)
					}
				})
			}
		})
	})
	if name, ok := cb.Chosen(); ok {
		*value = name
		save()
	} else if cb.Input.Changed() {
		save()
	}
}

var (
	systemFontsOnce sync.Once
	systemFonts     []ui.FontFamily
)

func systemFontFamilies() []ui.FontFamily {
	systemFontsOnce.Do(func() { systemFonts = ui.FontFamilies() })
	return systemFonts
}

// fontOptions filters the system families by query and keeps the list
// short; monospaced families come first where a code font fits.
func fontOptions(query string, filtering, monoFirst bool) []ui.FontFamily {
	all := systemFontFamilies()
	out := make([]ui.FontFamily, 0, len(all))
	q := strings.ToLower(strings.TrimSpace(query))
	if filtering {
		for _, f := range all {
			if q == "" || strings.Contains(strings.ToLower(f.Name), q) {
				out = append(out, f)
			}
		}
	} else {
		out = append(out, all...)
	}
	if monoFirst {
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].Monospaced && !out[j].Monospaced
		})
	}
	const limit = 80
	if len(out) > limit {
		out = out[:limit]
	}
	return out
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
	ui.Text(c, "点击「录制」后按下组合键或鼠标中键；Esc 取消。冲突的旧绑定会被移除。").
		FontSize(11.5).TextColor(t.TextMuted)
	ui.Column(c).Children(func() {
		for _, a := range keyActions {
			a := a
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(2, 0).Children(func() {
				ui.Text(c, a.Label).Width(190)
				if r.recording == a.ID {
					ui.Text(c, "按下快捷键…").FontSize(11.5).TextColor(t.Accent).Grow(1)
				} else {
					ui.Text(c, chordLabel(r.keymap[a.ID])).Font("monospace").FontSize(11.5).Width(150)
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
