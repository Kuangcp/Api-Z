package ui

import "testing"

func TestResponseClipLen(t *testing.T) {
	cases := []struct {
		name       string
		pane, pan  float32
		max, want0 int
	}{
		{"pane", 900, 0, 4096, 134},
		{"pan reveals more", 900, 1400, 4096, 334},
		{"capped", 900, 40000, 4096, 4096},
		{"narrow floor", 200, 0, 4096, 128},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := responseClipLen(tc.pane, tc.pan, tc.max); got != tc.want0 {
				t.Fatalf("clip = %d, want %d", got, tc.want0)
			}
		})
	}
}
