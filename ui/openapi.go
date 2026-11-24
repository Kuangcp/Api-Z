package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func (r *Root) openOpenAPIDialog() {
	r.openAPIOpen = true
	r.openAPIName = "新集合"
	r.openAPIURL = ""
	r.openAPIMode = 0
	r.openAPIEnvKey = ""
	if keys := r.envKeyOptions(); len(keys) > 0 {
		r.openAPIEnvKey = keys[0]
	}
	r.openAPIBusy = false
	r.openAPIErr = ""
}

func (r *Root) openAPIDialog(c *ui.Context) {
	if !r.openAPIOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.openAPIOpen, func() {
		ui.Text(c, "导入 OpenAPI").FontSize(15).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "集合名称").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.openAPIName).Grow(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "OpenAPI 地址").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.openAPIURL).Placeholder("localhost:8080/v3/api-docs").Grow(1)
		})
		ui.Text(c, "请求 URL 的 root 来源").FontSize(12).TextColor(t.TextMuted)
		ui.Segmented(c, &r.openAPIMode, "主域名（servers / 源地址）", "环境变量").Label("root 来源")
		if r.openAPIMode == 1 {
			keys := r.envKeyOptions()
			if len(keys) == 0 {
				ui.Text(c, "当前没有环境变量，请先在环境管理器中添加。").FontSize(11.5).TextColor(t.Warning)
			} else {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "变量 key").Width(72).TextColor(t.TextMuted)
					ui.Select(c, &r.openAPIEnvKey, keys).Width(220)
					ui.Text(c, "生成 {{"+r.openAPIEnvKey+"}}/path").FontSize(11).TextColor(t.TextMuted)
				})
			}
		}
		ui.Text(c, "未填写协议时默认 http://；一个 OpenAPI 地址对应一个集合，tags 映射为文件夹。").
			FontSize(11).TextColor(t.TextMuted)
		if r.openAPIErr != "" {
			ui.Text(c, r.openAPIErr).FontSize(12).TextColor(t.Danger)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Disabled(r.openAPIBusy).Clicked() {
				r.openAPIOpen = false
			}
			if ui.PrimaryButton(c, "创建").Disabled(r.openAPIBusy || strings.TrimSpace(r.openAPIURL) == "" || strings.TrimSpace(r.openAPIName) == "").Clicked() {
				r.startOpenAPIImport()
			}
		})
	}).Width(700).Height(480)
}

func (r *Root) openAPIRoot() *app.OpenAPIRoot {
	if r.openAPIMode == 1 {
		return &app.OpenAPIRoot{Mode: app.OpenAPIRootEnv, EnvKey: strings.TrimSpace(r.openAPIEnvKey)}
	}
	return &app.OpenAPIRoot{Mode: app.OpenAPIRootBaseURL}
}

func (r *Root) startOpenAPIImport() {
	name := strings.TrimSpace(r.openAPIName)
	if name == "" {
		name = "新集合"
	}
	source := app.NormalizeOpenAPIURL(r.openAPIURL)
	root := r.openAPIRoot()
	if root.Mode == app.OpenAPIRootEnv && root.EnvKey == "" {
		r.openAPIErr = "请选择环境变量 key"
		return
	}
	r.openAPIBusy = true
	r.openAPIErr = ""
	win := r.win
	if win == nil {
		r.openAPIBusy = false
		return
	}
	app.SafeGo("ui", func() {
		body, err := app.FetchOpenAPI(context.Background(), source)
		var id string
		var stats app.OpenAPIMergeStats
		if err == nil {
			id, stats, err = r.importOpenAPIText(string(body), source, name, root)
		}
		win.Update(func() {
			if err != nil {
				r.openAPIBusy = false
				r.openAPIErr = "导入失败: " + err.Error()
				return
			}
			r.openAPIBusy = false
			r.openAPIOpen = false
			r.expanded["c:"+id] = true
			r.reloadTree()
			r.activateCollection(id)
			r.status = fmt.Sprintf("已导入 OpenAPI：%d 个接口 / %d 个文件夹", stats.Added, stats.Folders)
			r.err = ""
		})
	})
}

// importOpenAPIText parses and stores a document without network access, for
// tests and the dialog goroutine.
func (r *Root) importOpenAPIText(text, sourceURL, name string, root *app.OpenAPIRoot) (string, app.OpenAPIMergeStats, error) {
	collectionID, err := r.store.CreateCollection(name)
	if err != nil {
		return "", app.OpenAPIMergeStats{}, err
	}
	parsed, err := app.ParseOpenAPI(text, sourceURL, name, collectionID, root)
	if err != nil {
		_ = r.store.DeleteCollection(collectionID)
		return "", app.OpenAPIMergeStats{}, err
	}
	stats, err := r.store.MergeOpenAPICollection(collectionID, parsed.Portable)
	if err != nil {
		_ = r.store.DeleteCollection(collectionID)
		return "", app.OpenAPIMergeStats{}, err
	}
	return collectionID, stats, nil
}

func (r *Root) refreshOpenAPICollection(collectionID string) (app.OpenAPIMergeStats, error) {
	return r.store.RefreshOpenAPICollection(context.Background(), collectionID)
}

func (r *Root) refreshOpenAPIAsync(collectionID string) {
	// Save dirty editors first so the merge sees the user's latest edits and
	// their autosaves cannot race the refresh with an older snapshot.
	if err := r.saveDirtyEditors(); err != nil {
		msg := "刷新前保存请求失败: " + err.Error()
		r.err = msg
		r.toastMsg = msg
		return
	}
	win := r.win
	if win == nil {
		stats, err := r.refreshOpenAPICollection(collectionID)
		r.afterOpenAPIRefresh(collectionID, stats, err)
		return
	}
	app.SafeGo("ui", func() {
		stats, err := r.refreshOpenAPICollection(collectionID)
		win.Update(func() { r.afterOpenAPIRefresh(collectionID, stats, err) })
	})
}

func (r *Root) saveDirtyEditors() error {
	for _, ed := range r.tabs {
		if !ed.Dirty {
			continue
		}
		if err := ed.saveNow(); err != nil {
			return fmt.Errorf("%s: %w", ed.Name, err)
		}
	}
	return nil
}

func (r *Root) afterOpenAPIRefresh(collectionID string, stats app.OpenAPIMergeStats, err error) {
	if err != nil {
		msg := "OpenAPI 刷新失败: " + err.Error()
		r.err = msg
		r.toastMsg = msg
		return
	}
	selected := r.selected
	r.expanded["c:"+collectionID] = true
	r.reloadTree()
	r.activateCollection(collectionID)
	if r.treeSelectionInCollection(selected, collectionID) {
		r.selected = selected
	}
	r.syncEditorsAfterOpenAPIRefresh(collectionID)
	msg := fmt.Sprintf("OpenAPI 已刷新：新增 %d / 更新 %d 个接口", stats.Added, stats.Updated)
	r.status = msg
	r.toastMsg = msg
	r.err = ""
}

func (r *Root) treeSelectionInCollection(selected, collectionID string) bool {
	switch {
	case selected == "c:"+collectionID:
		return true
	case strings.HasPrefix(selected, "f:"):
		folder, ok := r.folderByID(strings.TrimPrefix(selected, "f:"))
		return ok && folder.CollectionID == collectionID
	case selected != "":
		req, ok := r.tree.Request(selected)
		return ok && req.CollectionID == collectionID
	}
	return false
}

// syncEditorsAfterOpenAPIRefresh keeps open request tabs consistent with the
// merged rows. Dirty tabs keep their editable fields but adopt the new
// server-owned OpenAPI metadata so the next autosave cannot roll it back.
func (r *Root) syncEditorsAfterOpenAPIRefresh(collectionID string) {
	for _, ed := range r.tabs {
		req, ok := r.tree.Request(ed.ID)
		if !ok || req.CollectionID != collectionID {
			continue
		}
		if ed.Dirty {
			ed.MetaJSON = app.MergeOpenAPIRequestMeta(ed.MetaJSON, req.MetaJSON)
			ed.Auth = app.ParseAuth(ed.MetaJSON)
			continue
		}
		ed.Name = req.Name
		ed.Method = req.Method
		ed.MetaJSON = req.MetaJSON
		ed.Auth = app.ParseAuth(req.MetaJSON)
	}
}
