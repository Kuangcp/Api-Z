package app

import (
	"context"
	"time"
)

type MCPSendOptions struct {
	Environment string
	Timeout     time.Duration
	MaxBody     int64
}

// SessionResult converts a completed Session into the same shape used by the
// headless MCP path.
func SessionResult(sess *Session, req Request, maxBody int64) RunOneResult {
	snap := sess.Snapshot()
	pricing := LoadPricing(PricingPath(sess.paths.ConfigDir))
	body := sess.CopyText()
	truncated := false
	if maxBody > 0 && int64(len(body)) > maxBody {
		cut := int(maxBody)
		for cut > 0 && body[cut]&0xc0 == 0x80 {
			cut--
		}
		body = body[:cut]
		truncated = true
	}
	out := RunOneResult{
		ID: req.ID, Name: req.Name, Method: req.Method, URL: req.URL,
		Status: snap.Status, StatusText: snap.StatusText, DurationMS: snap.DurationMS,
		Bytes: snap.Bytes, TTFTMS: snap.TTFTMS, Events: snap.Events, IsSSE: snap.IsSSE,
		Headers: snap.Headers, Body: body, BodyTruncated: truncated,
		PromptTokens: snap.Usage.PromptTokens, CompletionTokens: snap.Usage.CompletionTokens,
		TotalTokens: snap.Usage.TotalTokens, CachedTokens: snap.Usage.CachedTokens,
		ReasoningTokens: snap.Usage.ReasoningTokens,
		RunID:           snap.RunID, ThreadID: snap.ThreadID, Model: snap.Model,
		ExchangeID: sess.ExchangeID(), Error: snap.Error,
	}
	if est, ok := pricing.Estimate(snap.Model, snap.Usage); ok {
		out.Cost, out.Currency = est.TotalCost, est.Currency
	}
	return out
}

// MCPSendRequest is implemented by the UI bridge; declared here so the MCP
// server can call it without importing ui.
type MCPSendFunc func(context.Context, string, MCPSendOptions) (RunOneResult, error)
