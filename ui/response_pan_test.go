package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShiftWheelPan(t *testing.T) {
	var x float32
	if shiftWheelPan(ui.InputEvent{Kind: ui.InputScroll, DY: 30}, &x) {
		t.Fatal("plain wheel consumed")
	}
	if x != 0 {
		t.Fatalf("plain wheel moved to %v", x)
	}
	if !shiftWheelPan(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: 30}, &x) {
		t.Fatal("shift wheel not consumed")
	}
	if x != 90 {
		t.Fatalf("x = %v, want 90", x)
	}
	shiftWheelPan(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: 1e6}, &x)
	if x != respPanWidth-400 {
		t.Fatalf("x not clamped at end: %v", x)
	}
	shiftWheelPan(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Shift, DY: -1e6}, &x)
	if x != 0 {
		t.Fatalf("x not clamped at start: %v", x)
	}
}
