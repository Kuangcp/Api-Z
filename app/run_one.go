package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"api-z/httpclient"
)

type RunOneOptions struct {
	Environment string
	Timeout     time.Duration
	MaxBody     int64
	Proxy       httpclient.ProxyConfig
}

type RunOneResult struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Method           string   `json:"method"`
	URL              string   `json:"url"`
	Status           int      `json:"status"`
	StatusText       string   `json:"statusText,omitempty"`
	DurationMS       int64    `json:"durationMs"`
	Bytes            int64    `json:"bytes"`
	TTFTMS           int64    `json:"ttftMs,omitempty"`
	Events           int      `json:"events,omitempty"`
	IsSSE            bool     `json:"isSSE,omitempty"`
	Headers          []string `json:"headers,omitempty"`
	Body             string   `json:"body,omitempty"`
	BodyTruncated    bool     `json:"bodyTruncated,omitempty"`
	PromptTokens     int      `json:"promptTokens,omitempty"`
	CompletionTokens int      `json:"completionTokens,omitempty"`
	TotalTokens      int      `json:"totalTokens,omitempty"`
	CachedTokens     int      `json:"cachedTokens,omitempty"`
	ReasoningTokens  int      `json:"reasoningTokens,omitempty"`
	RunID            string   `json:"runId,omitempty"`
	ThreadID         string   `json:"threadId,omitempty"`
	Model            string   `json:"model,omitempty"`
	Cost             float64  `json:"cost,omitempty"`
	Currency         string   `json:"currency,omitempty"`
	ExchangeID       string   `json:"exchangeId,omitempty"`
	Error            string   `json:"error,omitempty"`
}

// RunOne executes a stored request headlessly and waits for completion. It is
// used by the MCP server; the normal UI send path remains Session-backed.
func RunOne(ctx context.Context, store *Store, tree Tree, env EnvState, paths Paths, requestID string, opts RunOneOptions) (RunOneResult, error) {
	req, ok := tree.Request(requestID)
	if !ok {
		return RunOneResult{}, errors.New("请求不存在")
	}
	if _, ok := MCPRequestInfo(req.MetaJSON); ok || strings.EqualFold(req.Method, "MCP") {
		return RunOneResult{}, errors.New("MCP 请求暂不支持 MCP Server 发送")
	}
	if strings.EqualFold(req.Method, "WS") {
		return RunOneResult{}, errors.New("WebSocket 请求暂不支持 MCP Server 发送")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 120 * time.Second
	}
	if opts.MaxBody <= 0 {
		opts.MaxBody = 1 << 20
	}
	vars, envName, err := runEnv(env, opts.Environment)
	if err != nil {
		return RunOneResult{}, err
	}
	_ = envName
	spec, err := BuildSpecE(req.Method, req.URL, req.HeadersText, req.ParamsText, req.BodyText,
		tree.EffectiveAuth(req.ID), vars)
	if err != nil {
		return RunOneResult{}, err
	}
	spec.RequestTimeout = opts.Timeout
	spec.ReadTimeout = opts.Timeout
	spec.ModelPaths = LoadResponsePrefs(ResponsePrefsPath(paths.ConfigDir)).ModelPaths
	client := httpclient.NewClient()
	if err := client.SetProxyConfig(opts.Proxy); err != nil {
		return RunOneResult{}, err
	}
	if runs := NewAgentRuns(store); runs != nil {
		runs.ApplyToolResults(spec.Body, req.ID)
	}
	pricing := LoadPricing(PricingPath(paths.ConfigDir))
	sess := NewSession(req.ID, paths, store, client)
	sess.SetRunHint(MergeRunHints(RunHintFromMeta(req.MetaJSON), RunHintFromSpec(spec)))
	sess.Start(spec)
	done := make(chan struct{})
	go func() { sess.Wait(); close(done) }()
	select {
	case <-ctx.Done():
		sess.Cancel()
		<-done
	case <-done:
	}
	snap := sess.Snapshot()
	body := sess.CopyText()
	truncated := false
	if int64(len(body)) > opts.MaxBody {
		cut := int(opts.MaxBody)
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
	if ctx.Err() != nil {
		return out, fmt.Errorf("请求被取消或超时: %w", ctx.Err())
	}
	if snap.Error != "" {
		return out, errors.New(snap.Error)
	}
	return out, nil
}
