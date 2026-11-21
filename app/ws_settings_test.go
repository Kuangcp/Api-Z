package app

import (
	"strings"
	"testing"
)

func TestWSSettingsRoundTrip(t *testing.T) {
	ws := DefaultWSSettings()
	ws.Subprotocols = "chat, json"
	ws.Compression = true
	ws.Heartbeat = WSHeartbeat{Enabled: true, IntervalMS: 1000, Payload: `{"ping":1}`}
	meta := MergeWSSettings(`{"auth":{"type":"bearer"}}`, ws)
	if !strings.Contains(meta, `"auth"`) {
		t.Fatalf("meta lost auth: %s", meta)
	}
	got := ParseWSSettings(meta)
	if got.Subprotocols != "chat, json" || !got.Compression || !got.Heartbeat.Enabled || got.Heartbeat.Payload != `{"ping":1}` {
		t.Fatalf("settings = %#v", got)
	}
	if parts := WSSubprotocols(got.Subprotocols); len(parts) != 2 || parts[0] != "chat" || parts[1] != "json" {
		t.Fatalf("subprotocols = %#v", parts)
	}
}
