package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestPricingSettingsSave(t *testing.T) {
	store, paths := collectionTestStore(t)
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.settingsOpen = true
	root.settingsTab = settingsSectionIndex("成本")
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("保存成本设置") || !tt.HasText("模型成本") {
		t.Fatalf("pricing settings = %v", tt.Texts())
	}
	root.pricingCurrency = "USD"
	root.pricingDraft = []pricingRowDraft{{model: "model-x", input: "1", output: "2", cached: "0.5"}}
	root.savePricingDraft()
	if root.pricingErr != "" {
		t.Fatalf("save error = %s", root.pricingErr)
	}
	cfg := app.LoadPricing(root.pricingPath)
	if len(cfg.Models) != 1 || cfg.Models[0].Model != "model-x" || cfg.Models[0].OutputPerMillion != 2 {
		t.Fatalf("saved = %#v", cfg)
	}
}

func TestCostEstimateInToolbarAndHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"model\":\"model-x\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hi\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"model\":\"model-x\",\"choices\":[],\"usage\":{\"prompt_tokens\":1000000,\"completion_tokens\":500000,\"total_tokens\":1500000}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	store, paths := collectionTestStore(t)
	cid, _ := store.CreateCollection("Demo")
	rid, _ := store.CreateRequest(cid, "", "Cost")
	_ = store.SaveRequest(app.Request{ID: rid, Name: "Cost", Method: "GET", URL: srv.URL})
	tree, _ := store.LoadTree()
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	root.pricing = app.PricingConfig{Currency: "USD", Models: []app.ModelPrice{
		{Model: "model-x", InputPerMillion: 1, OutputPerMillion: 2},
	}}
	root.openRequest(rid)
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	root.session(rid).Wait()
	tt.Frame()
	if !tt.HasText("$2.0000") {
		t.Fatalf("live cost missing: %v", tt.Texts())
	}
	if got := app.FormatCost(2, "USD"); got != "$2.0000" {
		t.Fatalf("format = %q", got)
	}

	list, _ := store.ListExchanges(rid, 1)
	if len(list) != 1 {
		t.Fatalf("exchanges = %d", len(list))
	}
	root.activeEditor().openHistory(list[0].HARPath)
	tt.Frame()
	if !tt.HasText("$2.0000") {
		t.Fatalf("history cost missing: %v", tt.Texts())
	}
}
