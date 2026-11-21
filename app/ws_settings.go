package app

import (
	"encoding/json"
	"strings"
)

type WSHeartbeat struct {
	Enabled    bool   `json:"enabled"`
	IntervalMS int    `json:"intervalMs"`
	Payload    string `json:"payload"`
}

type WSSettings struct {
	Subprotocols   string      `json:"subprotocols,omitempty"`
	Compression    bool        `json:"compression,omitempty"`
	Origin         string      `json:"origin,omitempty"`
	HandshakeMS    int         `json:"handshakeTimeoutMs"`
	ReadLimitBytes int64       `json:"readLimitBytes"`
	PingIntervalMS int         `json:"pingIntervalMs"`
	Heartbeat      WSHeartbeat `json:"heartbeat"`
}

func DefaultWSSettings() WSSettings {
	return WSSettings{
		HandshakeMS:    15000,
		ReadLimitBytes: 16 << 20,
		PingIntervalMS: 30000,
		Heartbeat:      WSHeartbeat{IntervalMS: 30000},
	}
}

func ParseWSSettings(metaJSON string) WSSettings {
	out := DefaultWSSettings()
	var meta struct {
		WS *WSSettings `json:"ws"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta) != nil || meta.WS == nil {
		return out
	}
	ws := *meta.WS
	if ws.HandshakeMS > 0 {
		out.HandshakeMS = ws.HandshakeMS
	}
	if ws.ReadLimitBytes > 0 {
		out.ReadLimitBytes = ws.ReadLimitBytes
	}
	if ws.PingIntervalMS > 0 {
		out.PingIntervalMS = ws.PingIntervalMS
	}
	if ws.Heartbeat.IntervalMS > 0 {
		out.Heartbeat.IntervalMS = ws.Heartbeat.IntervalMS
	}
	out.Subprotocols = ws.Subprotocols
	out.Compression = ws.Compression
	out.Origin = ws.Origin
	out.Heartbeat.Enabled = ws.Heartbeat.Enabled
	out.Heartbeat.Payload = ws.Heartbeat.Payload
	return out
}

func MergeWSSettings(metaJSON string, ws WSSettings) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	raw, _ := json.Marshal(ws)
	meta["ws"] = raw
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

func WSSubprotocols(raw string) []string {
	var out []string
	for _, part := range strings.Split(strings.ReplaceAll(raw, " ", ","), ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
