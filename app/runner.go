package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"api-z/httpclient"
)

type RunOptions struct {
	Collection string
	Request    string
	EnvName    string
	Timeout    time.Duration
	MaxBody    int64
	Proxy      httpclient.ProxyConfig
	Pricing    PricingConfig
}

type RunReport struct {
	Collection  string             `json:"collection"`
	Environment string             `json:"environment,omitempty"`
	StartedAt   time.Time          `json:"startedAt"`
	DurationMS  int64              `json:"durationMs"`
	Passed      int                `json:"passed"`
	Failed      int                `json:"failed"`
	Skipped     int                `json:"skipped"`
	Cost        float64            `json:"cost,omitempty"`
	Currency    string             `json:"currency,omitempty"`
	Requests    []RunRequestResult `json:"requests"`
}

type RunRequestResult struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Method           string             `json:"method"`
	URL              string             `json:"url"`
	Status           int                `json:"status"`
	DurationMS       int64              `json:"durationMs"`
	Bytes            int64              `json:"bytes"`
	Skipped          bool               `json:"skipped,omitempty"`
	Error            string             `json:"error,omitempty"`
	Assertions       []AssertionResult  `json:"assertions,omitempty"`
	Extractions      []ExtractionResult `json:"extractions,omitempty"`
	Schema           *SchemaValidation  `json:"schema,omitempty"`
	Tools            []string           `json:"tools,omitempty"`
	PromptTokens     int                `json:"promptTokens,omitempty"`
	CompletionTokens int                `json:"completionTokens,omitempty"`
	TotalTokens      int                `json:"totalTokens,omitempty"`
	CachedTokens     int                `json:"cachedTokens,omitempty"`
	ReasoningTokens  int                `json:"reasoningTokens,omitempty"`
	Model            string             `json:"model,omitempty"`
	Cost             float64            `json:"cost,omitempty"`
	Currency         string             `json:"currency,omitempty"`
}

func (r RunReport) OK() bool {
	return r.Failed == 0
}

func RunCollection(ctx context.Context, store *Store, tree Tree, env EnvState, opts RunOptions) (RunReport, error) {
	report := RunReport{StartedAt: time.Now(), Collection: opts.Collection}
	pricing := opts.Pricing
	if opts.Timeout <= 0 {
		opts.Timeout = 120 * time.Second
	}
	if opts.MaxBody <= 0 {
		opts.MaxBody = 32 << 20
	}
	col, err := findRunCollection(tree, opts.Collection)
	if err != nil {
		return report, err
	}
	report.Collection = col.Name
	vars, envName, err := runEnv(env, opts.EnvName)
	if err != nil {
		return report, err
	}
	if vars == nil {
		vars = map[string]string{}
	}
	report.Environment = envName
	requests := collectionRequests(tree, col.ID, opts.Request)
	if len(requests) == 0 {
		return report, errors.New("没有匹配的请求")
	}
	client := httpclient.NewClient()
	if err := client.SetProxyConfig(opts.Proxy); err != nil {
		return report, err
	}
	start := time.Now()
	for _, req := range requests {
		result := RunRequestResult{ID: req.ID, Name: req.Name, Method: req.Method, URL: req.URL}
		if _, ok := MCPRequestInfo(req.MetaJSON); ok || strings.EqualFold(req.Method, "MCP") {
			result.Skipped = true
			result.Error = "MCP 请求暂不支持 CLI runner"
			report.Skipped++
			report.Requests = append(report.Requests, result)
			continue
		}
		spec, err := BuildSpecE(req.Method, req.URL, req.HeadersText, req.ParamsText, req.BodyText,
			tree.EffectiveAuth(req.ID), vars)
		if err != nil {
			result.Error = err.Error()
			report.Failed++
			report.Requests = append(report.Requests, result)
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		collector := &runResponseHandler{maxBody: opts.MaxBody}
		reqStart := time.Now()
		client.Execute(reqCtx, spec, collector)
		cancel()
		result.DurationMS = time.Since(reqStart).Milliseconds()
		result.Status = collector.status
		result.Bytes = collector.bytes
		if collector.err != nil {
			result.Error = collector.err.Error()
		}
		agent := AgentMetrics{}
		if collector.isSSE {
			agent = agentMetricsFromBody(collector.body)
			if agent.Model == "" {
				agent.Model = ModelFromBody(spec.Body)
			}
			result.Tools = agent.Tools
			result.Model = agent.Model
			result.PromptTokens = agent.Usage.PromptTokens
			result.CompletionTokens = agent.Usage.CompletionTokens
			result.TotalTokens = agent.Usage.TotalTokens
			result.CachedTokens = agent.Usage.CachedTokens
			result.ReasoningTokens = agent.Usage.ReasoningTokens
			if est, ok := pricing.Estimate(agent.Model, agent.Usage); ok {
				result.Cost, result.Currency = est.TotalCost, est.Currency
				report.Cost += est.TotalCost
				report.Currency = est.Currency
			}
		}
		result.Assertions = EvaluateAssertionsWithAgent(ParseAssertions(req.MetaJSON), collector.status,
			collector.headers, collector.body, result.DurationMS, agent)
		result.Extractions = EvaluateExtractions(ParseExtractions(req.MetaJSON), collector.status,
			collector.headers, collector.body, result.DurationMS)
		extractionFailed := false
		for _, e := range result.Extractions {
			if e.Found {
				vars[e.Name] = e.Value
			} else if e.Error != "" {
				extractionFailed = true
			}
		}
		schemaFailed := false
		if _, schema := OpenAPIResponseSchema(req.MetaJSON); schema != nil {
			v := ValidateJSONSchema(schema, collector.body)
			result.Schema = &v
			schemaFailed = !v.Pass
		}
		failedAssertion := false
		for _, a := range result.Assertions {
			if !a.Pass || a.Error != "" {
				failedAssertion = true
				break
			}
		}
		if result.Error != "" || failedAssertion || extractionFailed || schemaFailed {
			report.Failed++
		} else {
			report.Passed++
		}
		report.Requests = append(report.Requests, result)
	}
	report.DurationMS = time.Since(start).Milliseconds()
	return report, nil
}

type runResponseHandler struct {
	status  int
	headers []string
	body    string
	bytes   int64
	err     error
	maxBody int64
	isSSE   bool
}

func (h *runResponseHandler) OnHeaders(status int, header http.Header, contentType string, isSSE bool) {
	h.status = status
	h.isSSE = isSSE
	keys := make([]string, 0, len(header))
	for k := range header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range header[k] {
			h.headers = append(h.headers, k+": "+v)
		}
	}
}

func (h *runResponseHandler) OnChunk(p []byte) {
	h.bytes += int64(len(p))
	if int64(len(h.body)) < h.maxBody {
		remaining := h.maxBody - int64(len(h.body))
		if int64(len(p)) > remaining {
			h.body += string(p[:remaining])
		} else {
			h.body += string(p)
		}
	}
}

func (h *runResponseHandler) OnDone(err error) {
	h.err = err
}

func agentMetricsFromBody(body string) AgentMetrics {
	agui := httpclient.NewAguiState()
	var parser httpclient.SSEParser
	at := time.Now()
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if ev, ok := parser.Line(line, at); ok {
			agui.Apply(ev)
		}
	}
	if ev, ok := parser.Flush(at); ok {
		agui.Apply(ev)
	}
	agui.Finish()
	metrics := AgentMetrics{Model: agui.Model(), Tools: agui.ToolSequence(), Usage: agui.Usage()}
	if agui.HasAgentOutput() {
		metrics.Status = agui.RunStatus()
	}
	return metrics
}

func findRunCollection(tree Tree, key string) (Collection, error) {
	key = strings.TrimSpace(key)
	for _, c := range tree.Collections {
		if c.ID == key {
			return c, nil
		}
	}
	for _, c := range tree.Collections {
		if strings.EqualFold(c.Name, key) {
			return c, nil
		}
	}
	return Collection{}, fmt.Errorf("集合不存在: %s", key)
}

func collectionRequests(tree Tree, collectionID, key string) []Request {
	key = strings.TrimSpace(key)
	var out []Request
	for _, r := range tree.Requests {
		if r.CollectionID != collectionID {
			continue
		}
		if key != "" && r.ID != key && !strings.EqualFold(r.Name, key) {
			continue
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func runEnv(env EnvState, name string) (map[string]string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		if active := env.Active(); active != nil {
			return env.Map(), active.Name, nil
		}
		return nil, "", nil
	}
	for _, e := range env.Environments {
		if strings.EqualFold(e.Name, name) || e.ID == name {
			m := map[string]string{}
			for _, v := range e.Variables {
				m[v.Key] = v.Value
			}
			return m, e.Name, nil
		}
	}
	return nil, "", fmt.Errorf("环境不存在: %s", name)
}
