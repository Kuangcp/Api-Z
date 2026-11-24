package ui

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

func (r *Root) reloadCookieDraft() {
	r.cookieDraft = r.client.SnapshotCookies()
	sort.SliceStable(r.cookieDraft, func(i, j int) bool {
		a, b := r.cookieDraft[i], r.cookieDraft[j]
		if a.URL != b.URL {
			return a.URL < b.URL
		}
		return a.Name < b.Name
	})
	r.cookieDirty = false
}

func (r *Root) cookieSettings(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "Cookie 管理").FontSize(13).Bold()
	ui.Text(c, "请求 Auth 选择 Cookie 时才自动收发会话 Cookie；按 URL 归属，应用关闭时保存。修改后点「保存 Cookie」生效。").
		FontSize(11).TextColor(t.TextMuted)
	if !r.cookieDirty {
		r.reloadCookieDraft()
	}
	if len(r.cookieDraft) == 0 {
		ui.Text(c, "当前没有 Cookie。").FontSize(11.5).TextColor(t.TextMuted)
	} else {
		ui.Row(c).Gap(6).Children(func() {
			ui.Text(c, "URL").FontSize(10.5).TextColor(t.TextMuted).Width(260)
			ui.Text(c, "Name").FontSize(10.5).TextColor(t.TextMuted).Width(120)
			ui.Text(c, "Value").FontSize(10.5).TextColor(t.TextMuted).Grow(1)
			ui.Box(c).Width(44)
		})
	}
	deleteAt := -1
	for i := range r.cookieDraft {
		i := i
		rec := &r.cookieDraft[i]
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if ui.TextInput(c, &rec.URL).Label("Cookie URL").Width(260).Changed() {
				r.cookieDirty = true
			}
			if ui.TextInput(c, &rec.Name).Label("Cookie 名称").Width(120).Changed() {
				r.cookieDirty = true
			}
			if ui.TextInput(c, &rec.Value).Label("Cookie 值").Grow(1).Changed() {
				r.cookieDirty = true
			}
			if ui.Button(c, "删除").Clicked() {
				deleteAt = i
			}
		})
	}
	if deleteAt >= 0 {
		r.cookieDraft = append(r.cookieDraft[:deleteAt], r.cookieDraft[deleteAt+1:]...)
		r.cookieDirty = true
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "新增 Cookie").Clicked() {
			r.cookieDraft = append(r.cookieDraft, httpclient.CookieRecord{URL: "https://", Path: "/"})
			r.cookieDirty = true
		}
		if ui.PrimaryButton(c, "保存 Cookie").Clicked() {
			r.saveCookieDraft()
		}
		if ui.Button(c, "重新载入").Clicked() {
			r.reloadCookieDraft()
			r.settingsErr = ""
		}
		if ui.Button(c, "清除 Cookie").Clicked() {
			r.client.ClearCookies()
			if err := app.SaveCookies(r.cookiePath, nil); err != nil {
				r.settingsErr = "清除 Cookie 失败: " + err.Error()
			} else {
				r.cookieDraft = nil
				r.cookieDirty = false
				r.settingsErr = ""
				r.status = "已清除 Cookie"
			}
		}
	})
	if r.cookieDirty {
		ui.Text(c, "有未保存的 Cookie 修改。").FontSize(11).TextColor(t.Warning)
	}
}

func (r *Root) saveCookieDraft() {
	for i := range r.cookieDraft {
		rec := &r.cookieDraft[i]
		rec.URL = strings.TrimSpace(rec.URL)
		rec.Name = strings.TrimSpace(rec.Name)
		if rec.Name == "" {
			r.settingsErr = fmt.Sprintf("第 %d 行 Cookie 名称不能为空", i+1)
			return
		}
		u, err := url.Parse(rec.URL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			r.settingsErr = fmt.Sprintf("第 %d 行 Cookie URL 无效", i+1)
			return
		}
		if rec.Path == "" {
			rec.Path = "/"
		}
	}
	cookies := append([]httpclient.CookieRecord(nil), r.cookieDraft...)
	r.client.ReplaceCookies(cookies)
	if err := app.SaveCookies(r.cookiePath, cookies); err != nil {
		r.settingsErr = "保存 Cookie 失败: " + err.Error()
		return
	}
	r.cookieDraft = cookies
	r.cookieDirty = false
	r.settingsErr = ""
	r.status = fmt.Sprintf("已保存 %d 个 Cookie", len(cookies))
}
