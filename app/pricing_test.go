package app

import (
	"testing"

	"api-z/httpclient"
)

func TestPricingNormalizeEstimate(t *testing.T) {
	cfg := NormalizePricing(PricingConfig{
		Currency: "USD",
		Models: []ModelPrice{
			{Model: " gpt-4o ", InputPerMillion: 2.5, OutputPerMillion: 10, CachedInputPerMillion: 1.25},
			{Model: "gpt-4o-mini", InputPerMillion: 0.15, OutputPerMillion: 0.6},
			{Model: "gpt-4o", InputPerMillion: 99, OutputPerMillion: 99},
			{Model: " ", InputPerMillion: 1},
			{Model: "negative", InputPerMillion: -1, OutputPerMillion: -2},
		},
	})
	if len(cfg.Models) != 3 {
		t.Fatalf("models = %#v", cfg.Models)
	}
	price, ok := cfg.PriceFor("gpt-4o-2024-08-06")
	if !ok || price.InputPerMillion != 2.5 {
		t.Fatalf("prefix price = %#v ok=%v", price, ok)
	}
	price, ok = cfg.PriceFor("gpt-4o-mini-2024")
	if !ok || price.InputPerMillion != 0.15 {
		t.Fatalf("longest prefix = %#v ok=%v", price, ok)
	}
	if _, ok := cfg.PriceFor("unknown"); ok {
		t.Fatal("unknown model matched")
	}

	est, ok := cfg.Estimate("gpt-4o-2024-08-06", httpclient.TokenUsage{
		PromptTokens: 1_000_000, CompletionTokens: 500_000, CachedTokens: 400_000,
	})
	if !ok {
		t.Fatal("missing estimate")
	}
	if est.InputCost != 1.5 || est.CachedCost != 0.5 || est.OutputCost != 5 || est.TotalCost != 7 {
		t.Fatalf("estimate = %#v", est)
	}
	if got := FormatCost(est.TotalCost, est.Currency); got != "$7.0000" {
		t.Fatalf("format = %q", got)
	}
	if got := FormatCost(0.0005, "USD"); got != "$0.000500" {
		t.Fatalf("small format = %q", got)
	}
}

func TestPricingStoreAndModelBody(t *testing.T) {
	path := PricingPath(t.TempDir())
	if cfg := LoadPricing(path); len(cfg.Models) != 0 || cfg.Currency != "USD" {
		t.Fatalf("missing file config = %#v", cfg)
	}
	if err := SavePricing(path, PricingConfig{Currency: "cny", Models: []ModelPrice{{Model: "m", InputPerMillion: 1}}}); err != nil {
		t.Fatal(err)
	}
	cfg := LoadPricing(path)
	if cfg.Currency != "cny" || len(cfg.Models) != 1 {
		t.Fatalf("loaded = %#v", cfg)
	}
	if got := FormatCost(1, cfg.Currency); got != "¥1.0000" {
		t.Fatalf("cny format = %q", got)
	}
	if got := ModelFromBody([]byte(`{"model":"gpt-4o","messages":[]}`)); got != "gpt-4o" {
		t.Fatalf("model = %q", got)
	}
	if got := ModelFromBody([]byte(`{"messages":[]}`)); got != "" {
		t.Fatalf("empty model = %q", got)
	}
}
