package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

func TestClearRequestHistoryFromMenu(t *testing.T) {
	store, paths := collectionTestStore(t)
	cid, err := store.CreateCollection("Demo")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := store.CreateRequest(cid, "", "Echo")
	if err != nil {
		t.Fatal(err)
	}
	harPath := filepath.Join(t.TempDir(), "saved.har")
	if err := os.WriteFile(harPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.AddExchange(app.Exchange{ID: "ex-1", RequestID: rid, SavedAt: time.Now().UnixMilli(),
		Status: 200, HARPath: harPath}); err != nil {
		t.Fatal(err)
	}
	tree, err := store.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	root := NewRoot(paths, store, tree, app.EnvState{Version: 1})
	tt := ui.NewTester(root.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("GET Echo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Cancel keeps both the row and the HAR file.
	if err := tt.Click("历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("清空历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("清空历史确认") || !tt.HasText("此操作不可撤销") {
		t.Fatalf("clear confirmation missing: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if list, _ := store.ListExchanges(rid, 10); len(list) != 1 {
		t.Fatalf("cancel removed history: %d", len(list))
	}
	if _, err := os.Stat(harPath); err != nil {
		t.Fatalf("cancel removed HAR: %v", err)
	}

	// Confirming clears every exchange and its HAR file.
	if err := tt.Click("历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("清空历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("清空"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if list, err := store.ListExchanges(rid, 10); err != nil || len(list) != 0 {
		t.Fatalf("history after clear = %d, err = %v", len(list), err)
	}
	if _, err := os.Stat(harPath); !os.IsNotExist(err) {
		t.Fatalf("HAR after clear: %v", err)
	}
	if !tt.HasText("已清空") {
		t.Fatalf("status not shown: %v", tt.Texts())
	}
}
