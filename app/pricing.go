package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"api-z/httpclient"
)

// ModelPrice is the unit price per one million tokens.
type ModelPrice struct {
	Model                 string  `json:"model"`
	InputPerMillion       float64 `json:"inputPerMillion"`
	OutputPerMillion      float64 `json:"outputPerMillion"`
	CachedInputPerMillion float64 `json:"cachedInputPerMillion,omitempty"`
}

type PricingConfig struct {
	Version  int          `json:"version"`
	Currency string       `json:"currency,omitempty"`
	Models   []ModelPrice `json:"models,omitempty"`
}

type CostEstimate struct {
	Model      string
	Currency   string
	InputCost  float64
	CachedCost float64
	OutputCost float64
	TotalCost  float64
}

func PricingPath(configDir string) string { return filepath.Join(configDir, "pricing.json") }

func LoadPricing(path string) PricingConfig {
	var cfg PricingConfig
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	return NormalizePricing(cfg)
}

func SavePricing(path string, cfg PricingConfig) error {
	return writeJSON(path, NormalizePricing(cfg))
}

func NormalizePricing(cfg PricingConfig) PricingConfig {
	if cfg.Version <= 0 {
		cfg.Version = 1
	}
	cfg.Currency = strings.TrimSpace(cfg.Currency)
	if cfg.Currency == "" {
		cfg.Currency = "USD"
	}
	seen := make(map[string]bool, len(cfg.Models))
	out := make([]ModelPrice, 0, len(cfg.Models))
	for _, price := range cfg.Models {
		price.Model = strings.TrimSpace(price.Model)
		if price.Model == "" {
			continue
		}
		key := strings.ToLower(price.Model)
		if seen[key] {
			continue
		}
		seen[key] = true
		price.InputPerMillion = clampPrice(price.InputPerMillion)
		price.OutputPerMillion = clampPrice(price.OutputPerMillion)
		price.CachedInputPerMillion = clampPrice(price.CachedInputPerMillion)
		out = append(out, price)
	}
	cfg.Models = out
	return cfg
}

func clampPrice(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

// PriceFor resolves an exact model first, then the longest configured prefix.
func (c PricingConfig) PriceFor(model string) (ModelPrice, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return ModelPrice{}, false
	}
	lower := strings.ToLower(model)
	for _, price := range c.Models {
		if strings.ToLower(price.Model) == lower {
			return price, true
		}
	}
	best := ModelPrice{}
	bestLen := -1
	for _, price := range c.Models {
		pm := strings.ToLower(price.Model)
		if len(pm) > bestLen && strings.HasPrefix(lower, pm) {
			best, bestLen = price, len(pm)
		}
	}
	if bestLen < 0 {
		return ModelPrice{}, false
	}
	return best, true
}

// Estimate bills uncached input, cached input and output separately. Prompt
// tokens are normalized to include cached tokens for every provider.
func (c PricingConfig) Estimate(model string, usage httpclient.TokenUsage) (CostEstimate, bool) {
	price, ok := c.PriceFor(model)
	if !ok {
		return CostEstimate{}, false
	}
	if usage.PromptTokens == 0 && usage.CompletionTokens == 0 {
		return CostEstimate{}, false
	}
	cached := usage.CachedTokens
	if cached < 0 {
		cached = 0
	}
	if cached > usage.PromptTokens {
		cached = usage.PromptTokens
	}
	uncached := usage.PromptTokens - cached
	cachedRate := price.CachedInputPerMillion
	if cachedRate <= 0 {
		cachedRate = price.InputPerMillion
	}
	est := CostEstimate{
		Model:      model,
		Currency:   c.Currency,
		InputCost:  float64(uncached) * price.InputPerMillion / 1_000_000,
		CachedCost: float64(cached) * cachedRate / 1_000_000,
		OutputCost: float64(usage.CompletionTokens) * price.OutputPerMillion / 1_000_000,
	}
	est.TotalCost = est.InputCost + est.CachedCost + est.OutputCost
	return est, true
}

func CurrencySymbol(currency string) string {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "", "USD", "$":
		return "$"
	case "CNY", "RMB", "¥":
		return "¥"
	case "EUR", "€":
		return "€"
	default:
		return ""
	}
}

func FormatCost(amount float64, currency string) string {
	symbol := CurrencySymbol(currency)
	prefix := symbol
	if prefix == "" {
		prefix = strings.TrimSpace(currency)
		if prefix != "" {
			prefix += " "
		}
	}
	if amount > 0 && amount < 0.01 {
		return fmt.Sprintf("%s%.6f", prefix, amount)
	}
	return fmt.Sprintf("%s%.4f", prefix, amount)
}

// ModelFromBody extracts the top-level model from a JSON request body.
func ModelFromBody(body []byte) string {
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' || !bytes.Contains(body, []byte(`"model"`)) {
		return ""
	}
	var root map[string]any
	if json.Unmarshal(body, &root) != nil {
		return ""
	}
	return anyString(root["model"])
}
