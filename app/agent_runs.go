package app

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"api-z/httpclient"
)

const (
	maxAgentToolCalls = 1024
	maxAgentRuns      = 64
)

type agentToolCall struct {
	session *Session
}

// AgentRunRequest is one request in a cross-request Agent timeline.
type AgentRunRequest struct {
	RequestID  string
	ExchangeID string
	StartedAt  int64
	Status     int
	DurationMS int64
	Model      string
	Usage      httpclient.TokenUsage
	Tools      []string
	ToolCalls  []httpclient.ToolCallRef
	Running    bool
	Done       bool
	Error      string
}

// AgentRun is the in-memory view of requests sharing one run/thread key.
type AgentRun struct {
	ID       string
	ThreadID string
	Requests []AgentRunRequest
	// Version changes whenever the run's requests do, so a view can cache
	// the copied run and its rows until the next update.
	Version uint64
}

type agentRunState struct {
	id        string
	threadID  string
	requests  map[string]*AgentRunRequest
	updatedAt int64
	version   uint64
}

// AgentRuns links tool calls seen in one response stream to tool results
// carried by a later request body. It only holds pointers until the result is
// matched; full payloads stay in the request spool/HAR.
type AgentRuns struct {
	mu    sync.Mutex
	store *Store
	calls map[string]agentToolCall
	order []string

	runs          map[string]*agentRunState
	requestRun    map[string]string
	requestLocked map[string]bool
	responseRuns  map[string]string
	versionSeq    uint64
}

func NewAgentRuns(store *Store) *AgentRuns {
	return &AgentRuns{
		store:         store,
		calls:         map[string]agentToolCall{},
		runs:          map[string]*agentRunState{},
		requestRun:    map[string]string{},
		requestLocked: map[string]bool{},
		responseRuns:  map[string]string{},
	}
}

// IndexToolCalls records unresolved tool calls from a finished response. The
// caller supplies IDs only, so indexing never copies response text.
func (r *AgentRuns) IndexToolCalls(sess *Session, toolCallIDs []string) {
	if r == nil || sess == nil || len(toolCallIDs) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range toolCallIDs {
		if id == "" {
			continue
		}
		if _, ok := r.calls[id]; !ok {
			r.order = append(r.order, id)
		}
		r.calls[id] = agentToolCall{session: sess}
	}
	for len(r.calls) > maxAgentToolCalls && len(r.order) > 0 {
		id := r.order[0]
		r.order = r.order[1:]
		delete(r.calls, id)
	}
	r.compactLocked()
}

// ApplyToolResults parses a request body, matches tool_call_id/tool_use_id
// values against indexed calls, and attaches the result to the originating
// tool card. The store fallback keeps working after a restart, when the
// in-memory index is empty. It returns the number of results matched.
func (r *AgentRuns) ApplyToolResults(body []byte, sourceRequestID string) int {
	if r == nil {
		return 0
	}
	results := parseToolResults(body)
	if len(results) == 0 {
		return 0
	}
	type match struct {
		session   *Session
		requestID string
		id        string
		text      string
	}
	var matches []match
	for _, res := range results {
		r.mu.Lock()
		ref, ok := r.calls[res.id]
		if ok {
			delete(r.calls, res.id)
		}
		r.mu.Unlock()
		if ok {
			matches = append(matches, match{session: ref.session, requestID: ref.session.ID(), id: res.id, text: res.text})
			continue
		}
		if r.store != nil {
			requestID, found, err := r.store.FindUnresolvedAgentToolCall(res.id)
			if err == nil && found {
				matches = append(matches, match{requestID: requestID, id: res.id, text: res.text})
			}
		}
	}

	matched := 0
	for _, m := range matches {
		matched++
		if m.session != nil {
			m.session.AttachToolResult(m.id, m.text)
		}
		if r.store != nil {
			_ = r.store.SaveAgentToolResult(m.requestID, m.id, sourceRequestID, m.text)
		}
	}
	return matched
}

// BeginRequest registers a request as running in its run/thread. It returns
// the group ID used by the Run view.
func (r *AgentRuns) BeginRequest(requestID string, hint RunHint) string {
	if r == nil || requestID == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removeRequestLocked(requestID)
	group := RunGroupID(hint)
	locked := group != ""
	if group == "" && hint.PreviousResponseID != "" {
		if g := r.responseRuns[hint.PreviousResponseID]; g != "" {
			group, locked = g, true
		}
	}
	if group == "" {
		group = "pending:" + requestID
	}
	state := r.ensureRunLocked(group)
	if hint.ThreadID != "" {
		state.threadID = hint.ThreadID
	}
	now := time.Now().UnixMilli()
	state.requests[requestID] = &AgentRunRequest{RequestID: requestID, StartedAt: now, Running: true}
	state.updatedAt = now
	state.version = r.nextVersionLocked()
	r.requestRun[requestID] = group
	r.requestLocked[requestID] = locked
	r.evictRunsLocked()
	return group
}

// FinishRequest updates the timeline after a response completes and resolves
// the final grouping key from the provider response (threadId/runId).
func (r *AgentRuns) FinishRequest(requestID string, hint RunHint, status int, durationMS int64,
	metrics AgentMetrics, exchangeID, errMsg string) (string, string) {
	if r == nil || requestID == "" {
		return RunGroupID(hint), hint.ThreadID
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UnixMilli()
	current := r.requestRun[requestID]
	locked := r.requestLocked[requestID]
	final := current
	if hint.ThreadID != "" {
		final = "thread:" + cleanRunID(hint.ThreadID)
	} else if !locked && hint.RunID != "" {
		final = "run:" + cleanRunID(hint.RunID)
	}
	if final == "" {
		final = "pending:" + requestID
	}
	if strings.HasPrefix(final, "pending:") && hint.ThreadID == "" && hint.RunID == "" && !locked {
		r.removeRequestLocked(requestID)
		return "", hint.ThreadID
	}

	var ref AgentRunRequest
	if state := r.runs[current]; state != nil {
		if item := state.requests[requestID]; item != nil {
			ref = *item
		}
	}
	if ref.RequestID == "" {
		ref = AgentRunRequest{RequestID: requestID, StartedAt: now}
	}
	if current != final {
		r.removeRequestLocked(requestID)
	}
	state := r.ensureRunLocked(final)
	if hint.ThreadID != "" {
		state.threadID = hint.ThreadID
	} else if state.threadID == "" && strings.HasPrefix(final, "thread:") {
		state.threadID = RunDisplayID(final)
	}
	ref.ExchangeID = exchangeID
	ref.Status = status
	ref.DurationMS = durationMS
	ref.Model = metrics.Model
	ref.Usage = metrics.Usage
	ref.Tools = append([]string(nil), metrics.Tools...)
	ref.ToolCalls = append([]httpclient.ToolCallRef(nil), metrics.ToolCalls...)
	ref.Running = false
	ref.Done = true
	ref.Error = errMsg
	state.requests[requestID] = &ref
	state.updatedAt = now
	state.version = r.nextVersionLocked()
	r.requestRun[requestID] = final
	r.requestLocked[requestID] = true
	if hint.RunID != "" {
		r.responseRuns[cleanRunID(hint.RunID)] = final
	}
	r.evictRunsLocked()
	return final, state.threadID
}

func (r *AgentRuns) Run(runID string) (AgentRun, bool) {
	if r == nil || runID == "" {
		return AgentRun{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.runs[runID]
	if state == nil {
		return AgentRun{}, false
	}
	return buildAgentRun(state), true
}

func (r *AgentRuns) RunVersion(runID string) (uint64, bool) {
	if r == nil || runID == "" {
		return 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.runs[runID]
	if state == nil {
		return 0, false
	}
	return state.version, true
}

func (r *AgentRuns) RunForRequest(requestID string) (AgentRun, bool) {
	if r == nil || requestID == "" {
		return AgentRun{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	group := r.requestRun[requestID]
	state := r.runs[group]
	if state == nil {
		return AgentRun{}, false
	}
	return buildAgentRun(state), true
}

func (r *AgentRuns) RunIDForRequest(requestID string) string {
	if r == nil || requestID == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requestRun[requestID]
}

func (r *AgentRuns) ensureRunLocked(id string) *agentRunState {
	if state := r.runs[id]; state != nil {
		return state
	}
	state := &agentRunState{id: id, requests: map[string]*AgentRunRequest{}, version: r.nextVersionLocked()}
	r.runs[id] = state
	return state
}

func (r *AgentRuns) nextVersionLocked() uint64 {
	r.versionSeq++
	return r.versionSeq
}

func (r *AgentRuns) removeRequestLocked(requestID string) {
	group := r.requestRun[requestID]
	if group != "" {
		if state := r.runs[group]; state != nil {
			delete(state.requests, requestID)
			state.version = r.nextVersionLocked()
			if len(state.requests) == 0 {
				delete(r.runs, group)
			}
		}
	}
	delete(r.requestRun, requestID)
	delete(r.requestLocked, requestID)
}

func (r *AgentRuns) evictRunsLocked() {
	for len(r.runs) > maxAgentRuns {
		var oldestID string
		var oldest int64
		for id, state := range r.runs {
			if oldestID == "" || state.updatedAt < oldest {
				oldestID, oldest = id, state.updatedAt
			}
		}
		if oldestID == "" {
			return
		}
		delete(r.runs, oldestID)
		for requestID, group := range r.requestRun {
			if group == oldestID {
				delete(r.requestRun, requestID)
				delete(r.requestLocked, requestID)
			}
		}
		for responseID, group := range r.responseRuns {
			if group == oldestID {
				delete(r.responseRuns, responseID)
			}
		}
	}
}

func buildAgentRun(state *agentRunState) AgentRun {
	out := AgentRun{ID: state.id, ThreadID: state.threadID, Version: state.version}
	if out.ThreadID == "" && strings.HasPrefix(state.id, "thread:") {
		out.ThreadID = RunDisplayID(state.id)
	}
	for _, item := range state.requests {
		req := *item
		req.Tools = append([]string(nil), item.Tools...)
		req.ToolCalls = append([]httpclient.ToolCallRef(nil), item.ToolCalls...)
		out.Requests = append(out.Requests, req)
	}
	sort.SliceStable(out.Requests, func(i, j int) bool {
		if out.Requests[i].StartedAt != out.Requests[j].StartedAt {
			return out.Requests[i].StartedAt < out.Requests[j].StartedAt
		}
		return out.Requests[i].RequestID < out.Requests[j].RequestID
	})
	return out
}

func (r *AgentRuns) compactLocked() {
	if len(r.order) <= maxAgentToolCalls*2 {
		return
	}
	kept := r.order[:0]
	seen := make(map[string]bool, len(r.calls))
	for _, id := range r.order {
		if seen[id] {
			continue
		}
		if _, ok := r.calls[id]; !ok {
			continue
		}
		seen[id] = true
		kept = append(kept, id)
	}
	r.order = kept
}

type toolResult struct {
	id   string
	text string
}

// parseToolResults recognizes the common request shapes used to return tool
// output: OpenAI Chat role=tool, OpenAI Responses function_call_output, and
// Anthropic tool_result content blocks.
func parseToolResults(body []byte) []toolResult {
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		return nil
	}
	// Avoid decoding ordinary request bodies; all supported result shapes
	// contain "tool" or the Responses function_call_output marker.
	if !bytes.Contains(body, []byte("tool")) && !bytes.Contains(body, []byte("function_call_output")) {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var out []toolResult
	if messages, ok := root["messages"].([]any); ok {
		for _, raw := range messages {
			msg, _ := raw.(map[string]any)
			if msg == nil {
				continue
			}
			if strValue(msg["role"]) == "tool" {
				id := firstNonEmpty(strValue(msg["tool_call_id"]), strValue(msg["toolCallId"]), strValue(msg["call_id"]))
				if id != "" {
					out = append(out, toolResult{id: id, text: resultContentText(msg["content"])})
				}
				continue
			}
			appendContentToolResults(&out, msg["content"])
		}
	}
	if input, ok := root["input"].([]any); ok {
		for _, raw := range input {
			item, _ := raw.(map[string]any)
			if item == nil {
				continue
			}
			switch strValue(item["type"]) {
			case "function_call_output", "tool_result", "tool-result":
				id := firstNonEmpty(strValue(item["call_id"]), strValue(item["tool_call_id"]), strValue(item["tool_use_id"]))
				if id != "" {
					text := resultContentText(item["output"])
					if text == "" {
						text = resultContentText(item["content"])
					}
					out = append(out, toolResult{id: id, text: text})
				}
			}
		}
	}
	return out
}

func appendContentToolResults(out *[]toolResult, content any) {
	parts, ok := content.([]any)
	if !ok {
		return
	}
	for _, raw := range parts {
		part, _ := raw.(map[string]any)
		if part == nil {
			continue
		}
		switch strValue(part["type"]) {
		case "tool_result", "tool-result":
			id := firstNonEmpty(strValue(part["tool_use_id"]), strValue(part["tool_call_id"]), strValue(part["toolCallId"]))
			if id == "" {
				continue
			}
			text := resultContentText(part["content"])
			if text == "" {
				text = strValue(part["text"])
			}
			*out = append(*out, toolResult{id: id, text: text})
		}
	}
}

func resultContentText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case []any:
		var b strings.Builder
		for _, raw := range x {
			part, _ := raw.(map[string]any)
			if part == nil {
				continue
			}
			if text := strValue(part["text"]); text != "" {
				b.WriteString(text)
				continue
			}
			if content, ok := part["content"]; ok {
				b.WriteString(resultContentText(content))
			}
		}
		if b.Len() > 0 {
			return b.String()
		}
		data, _ := json.Marshal(x)
		return string(data)
	case map[string]any:
		if text := strValue(x["text"]); text != "" {
			return text
		}
		data, _ := json.Marshal(x)
		return string(data)
	default:
		data, _ := json.Marshal(x)
		return string(data)
	}
}

func strValue(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
