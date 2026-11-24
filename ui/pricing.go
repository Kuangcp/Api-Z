package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/httpclient"
)

type pricingRowDraft struct {
	model  string
	input  string
	output string
	cached string
}

func (r *Root) reloadPricingDraft() {
	currency := r.pricing.Currency
	if currency == "" {
		currency = "USD"
	}
	r.pricingCurrency = currency
	r.pricingErr = ""
	r.pricingDraft = make([]pricingRowDraft, 0, len(r.pricing.Models))
	for _, price := range r.pricing.Models {
		r.pricingDraft = append(r.pricingDraft, pricingRowDraft{
			model:  price.Model,
			input:  pricingValue(price.InputPerMillion),
			output: pricingValue(price.OutputPerMillion),
			cached: pricingValue(price.CachedInputPerMillion),
		})
	}
}

func pricingValue(v float64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (r *Root) pricingSettings(c *ui.Context, t *ui.Theme) {
	if r.pricingDraft == nil {
		r.reloadPricingDraft()
	}
	ui.Text(c, "模型成本").FontSize(14).Bold()
	ui.Text(c, "按每 100 万 token 单价估算；模型匹配先精确、再最长前缀（如 gpt-4o 会匹配 gpt-4o-mini，建议分别配置精确名）。缓存单价留空时按输入单价计算。").
		FontSize(10.5).TextColor(t.TextMuted)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "货币").FontSize(12).TextColor(t.TextMuted)
		ui.TextInput(c, &r.pricingCurrency).Placeholder("USD").Width(100)
		ui.Text(c, "显示为 $ / ¥；其他符号使用原文").FontSize(10.5).TextColor(t.TextMuted)
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "模型").FontSize(10.5).TextColor(t.TextMuted).Width(220)
		ui.Text(c, "输入 / 1M").FontSize(10.5).TextColor(t.TextMuted).Width(110)
		ui.Text(c, "输出 / 1M").FontSize(10.5).TextColor(t.TextMuted).Width(110)
		ui.Text(c, "缓存输入 / 1M").FontSize(10.5).TextColor(t.TextMuted).Width(120)
		ui.Box(c).Width(28)
	})
	deleteAt := -1
	ui.Scroll(c).Height(460).Grow(1).Children(func() {
		for i := range r.pricingDraft {
			i := i
			row := &r.pricingDraft[i]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &row.model).Placeholder("gpt-4o / claude-3-5-sonnet").Width(220)
				ui.TextInput(c, &row.input).Placeholder("0").Width(110)
				ui.TextInput(c, &row.output).Placeholder("0").Width(110)
				ui.TextInput(c, &row.cached).Placeholder("同输入").Width(120)
				if iconButtonPlain(c, iconX, "删除价格").Clicked() {
					deleteAt = i
				}
			})
		}
		if len(r.pricingDraft) == 0 {
			ui.Text(c, "还没有模型价格").FontSize(12).TextColor(t.TextMuted).Padding(8)
		}
		ui.Row(c).Children(func() {
			if ui.Button(c, "添加模型").Clicked() {
				r.pricingDraft = append(r.pricingDraft, pricingRowDraft{})
			}
		})
	})
	if deleteAt >= 0 {
		r.pricingDraft = append(r.pricingDraft[:deleteAt], r.pricingDraft[deleteAt+1:]...)
	}
	if r.pricingErr != "" {
		ui.Text(c, r.pricingErr).FontSize(11).TextColor(t.Danger)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.PrimaryButton(c, "保存成本设置").Clicked() {
			r.savePricingDraft()
		}
		ui.Text(c, "保存后立即用于实时响应、历史、Run 视图与 CLI 报告。").
			FontSize(10.5).TextColor(t.TextMuted)
	})
}

func (r *Root) savePricingDraft() {
	cfg := app.PricingConfig{Version: 1, Currency: strings.TrimSpace(r.pricingCurrency)}
	for i, row := range r.pricingDraft {
		model := strings.TrimSpace(row.model)
		input, err := parsePriceValue(row.input)
		if err != nil {
			r.pricingErr = fmt.Sprintf("第 %d 行输入单价: %s", i+1, err)
			return
		}
		output, err := parsePriceValue(row.output)
		if err != nil {
			r.pricingErr = fmt.Sprintf("第 %d 行输出单价: %s", i+1, err)
			return
		}
		cached, err := parsePriceValue(row.cached)
		if err != nil {
			r.pricingErr = fmt.Sprintf("第 %d 行缓存单价: %s", i+1, err)
			return
		}
		if model == "" {
			if input == 0 && output == 0 && cached == 0 {
				continue
			}
			r.pricingErr = fmt.Sprintf("第 %d 行缺少模型名", i+1)
			return
		}
		cfg.Models = append(cfg.Models, app.ModelPrice{
			Model:                 model,
			InputPerMillion:       input,
			OutputPerMillion:      output,
			CachedInputPerMillion: cached,
		})
	}
	cfg = app.NormalizePricing(cfg)
	if err := app.SavePricing(r.pricingPath, cfg); err != nil {
		r.pricingErr = "保存成本设置失败: " + err.Error()
		return
	}
	r.pricing = cfg
	r.pricingErr = ""
	r.status = "已保存成本设置"
	r.reloadPricingDraft()
}

func parsePriceValue(value string) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("不是有效数字")
	}
	if n < 0 {
		return 0, fmt.Errorf("不能为负数")
	}
	return n, nil
}

func (ed *Editor) estimateCost(model string, usage httpclient.TokenUsage) (app.CostEstimate, bool) {
	if ed.root == nil {
		return app.CostEstimate{}, false
	}
	return ed.root.pricing.Estimate(model, usage)
}

func costTooltip(est app.CostEstimate) string {
	return fmt.Sprintf("模型 %s · 输入 %s · 缓存 %s · 输出 %s（估算）",
		est.Model,
		app.FormatCost(est.InputCost, est.Currency),
		app.FormatCost(est.CachedCost, est.Currency),
		app.FormatCost(est.OutputCost, est.Currency))
}
