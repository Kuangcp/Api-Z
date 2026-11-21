package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

var proxyModes = []string{httpclient.ProxyModeSystem, httpclient.ProxyModeOff, httpclient.ProxyModeManual}

func (r *Root) applyProxyFields() {
	r.proxyMode = 0
	for i, mode := range proxyModes {
		if r.proxy.Mode == mode {
			r.proxyMode = i
		}
	}
	r.proxyURL = r.proxy.URL
	r.proxyNoProxy = r.proxy.NoProxy
}

func (r *Root) proxySettings(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "网络代理").FontSize(13).Bold()
	ui.Text(c, "默认跟随 HTTP_PROXY / HTTPS_PROXY / NO_PROXY；修改后对下一次发送生效。").
		FontSize(11).TextColor(t.TextMuted)
	ui.Segmented(c, &r.proxyMode, "跟随系统", "直连", "手动").Label("代理模式")
	if r.proxyMode == 2 {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "代理地址").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.proxyURL).Placeholder("http://127.0.0.1:7890").Label("代理地址").Grow(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "不走代理").Width(72).TextColor(t.TextMuted)
			ui.TextInput(c, &r.proxyNoProxy).Placeholder("localhost, .internal, 127.0.0.1").
				Label("不走代理").Grow(1)
		})
		ui.Text(c, "支持 http:// 与 https:// 代理；SOCKS 暂不支持。").
			FontSize(10.5).TextColor(t.TextMuted)
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.PrimaryButton(c, "保存代理").Clicked() {
			r.saveProxySettings()
		}
		if ui.Button(c, "重新载入").Clicked() {
			r.proxy = app.LoadProxyPrefs(r.proxyPath)
			_ = r.client.SetProxyConfig(r.proxy)
			r.applyProxyFields()
			r.settingsErr = ""
		}
	})
}

func (r *Root) saveProxySettings() {
	if r.proxyMode < 0 || r.proxyMode >= len(proxyModes) {
		r.proxyMode = 0
	}
	cfg := httpclient.ProxyConfig{
		Mode:    proxyModes[r.proxyMode],
		URL:     strings.TrimSpace(r.proxyURL),
		NoProxy: strings.TrimSpace(r.proxyNoProxy),
	}
	if err := r.client.SetProxyConfig(cfg); err != nil {
		r.settingsErr = "代理设置无效: " + err.Error()
		return
	}
	if err := app.SaveProxyPrefs(r.proxyPath, cfg); err != nil {
		r.settingsErr = "保存代理设置失败: " + err.Error()
		return
	}
	r.proxy = httpclient.NormalizeProxyConfig(cfg)
	r.applyProxyFields()
	r.settingsErr = ""
	r.status = fmt.Sprintf("代理已保存：%s", proxyModeLabel(cfg.Mode))
}

func proxyModeLabel(mode string) string {
	switch mode {
	case httpclient.ProxyModeOff:
		return "直连"
	case httpclient.ProxyModeManual:
		return "手动"
	default:
		return "跟随系统"
	}
}
