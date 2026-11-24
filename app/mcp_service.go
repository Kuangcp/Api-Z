package app

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"api-z/mcp"
)

type MCPLogEntry struct {
	At         time.Time
	Direction  string
	Method     string
	RequestID  string
	Payload    []byte
	Error      string
	DurationMS int64
}

type MCPSessionInfo struct {
	Endpoint        string
	ProtocolVersion string
	SessionID       string
	ServerInfo      mcp.ServerInfo
}

type mcpSessionEntry struct {
	session *mcp.Session
	key     string
}

// MCPService caches one logical MCP connection per key (a folder binding or a
// manually configured request). Catalog calls
// use mcp-go for version negotiation and session handling; raw request calls
// reuse the negotiated version/session through BuildMCPRequestSpec.
type MCPService struct {
	mu       sync.Mutex
	sessions map[string]mcpSessionEntry
	logMu    sync.Mutex
	logs     map[string][]mcp.LogEntry
}

func NewMCPService() *MCPService {
	return &MCPService{sessions: map[string]mcpSessionEntry{}, logs: map[string][]mcp.LogEntry{}}
}

func mcpSessionKey(cfg MCPServerConfig, headers map[string]string) string {
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(cfg.Endpoint)
	b.WriteByte(0)
	b.WriteString(cfg.Transport)
	b.WriteByte(0)
	b.WriteString(cfg.Protocol)
	for _, k := range keys {
		b.WriteByte(0)
		b.WriteString(strings.ToLower(k))
		b.WriteByte(':')
		b.WriteString(headers[k])
	}
	return b.String()
}

func (s *MCPService) session(ctx context.Context, collectionID string, cfg MCPServerConfig, headers map[string]string) (*mcp.Session, error) {
	key := mcpSessionKey(cfg, headers)
	s.mu.Lock()
	entry, ok := s.sessions[collectionID]
	s.mu.Unlock()
	if ok && entry.key == key && entry.session != nil {
		return entry.session, nil
	}
	if ok && entry.session != nil {
		_ = entry.session.Close()
	}
	sess, err := mcp.NewSession(ctx, mcp.Config{
		Endpoint:        cfg.Endpoint,
		ProtocolVersion: cfg.Protocol,
		Headers:         headers,
		OnLog:           func(entry mcp.LogEntry) { s.appendLog(collectionID, entry) },
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.sessions[collectionID] = mcpSessionEntry{session: sess, key: key}
	s.mu.Unlock()
	return sess, nil
}

func (s *MCPService) Info(ctx context.Context, collectionID string, cfg MCPServerConfig, headers map[string]string) (MCPSessionInfo, error) {
	sess, err := s.session(ctx, collectionID, cfg, headers)
	if err != nil {
		return MCPSessionInfo{}, err
	}
	return sessionInfo(sess), nil
}

func (s *MCPService) Refresh(ctx context.Context, key string, cfg MCPServerConfig, headers map[string]string) (MCPCatalog, error) {
	sess, err := s.session(ctx, key, cfg, headers)
	if err != nil {
		return MCPCatalog{}, err
	}
	cat, err := sess.Catalog(ctx)
	if err != nil {
		// A broken/expired session must be recreated on the next refresh.
		s.dropIf(key, sess)
		return MCPCatalog{}, err
	}
	return newMCPCatalog(cat), nil
}

func newMCPCatalog(cat mcp.Catalog) MCPCatalog {
	out := MCPCatalog{
		ProtocolVersion: cat.ProtocolVersion,
		ServerInfo:      cat.ServerInfo,
		Capabilities:    cat.Capabilities,
		Items:           make([]MCPItem, 0, len(cat.Items)),
	}
	for _, item := range cat.Items {
		out.Items = append(out.Items, newMCPItem(item))
	}
	return out
}

func (s *MCPService) dropIf(collectionID string, sess *mcp.Session) {
	s.mu.Lock()
	entry, ok := s.sessions[collectionID]
	if ok && entry.session == sess {
		delete(s.sessions, collectionID)
	}
	s.mu.Unlock()
	if ok && entry.session == sess {
		_ = sess.Close()
	}
}

func (s *MCPService) Cached(collectionID string) (MCPSessionInfo, bool) {
	s.mu.Lock()
	entry, ok := s.sessions[collectionID]
	s.mu.Unlock()
	if !ok || entry.session == nil {
		return MCPSessionInfo{}, false
	}
	return sessionInfo(entry.session), true
}

func (s *MCPService) CachedFor(key string, cfg MCPServerConfig, headers map[string]string) (MCPSessionInfo, bool) {
	s.mu.Lock()
	entry, ok := s.sessions[key]
	s.mu.Unlock()
	if !ok || entry.session == nil || entry.key != mcpSessionKey(cfg, headers) {
		return MCPSessionInfo{}, false
	}
	return sessionInfo(entry.session), true
}

func sessionInfo(sess *mcp.Session) MCPSessionInfo {
	return MCPSessionInfo{
		Endpoint:        sess.Endpoint(),
		ProtocolVersion: sess.ProtocolVersion(),
		SessionID:       sess.SessionID(),
		ServerInfo:      sess.ServerInfo(),
	}
}

func (s *MCPService) Close() {
	s.mu.Lock()
	entries := s.sessions
	s.sessions = map[string]mcpSessionEntry{}
	s.mu.Unlock()
	for _, entry := range entries {
		if entry.session != nil {
			_ = entry.session.Close()
		}
	}
}

const maxMCPLogs = 500

func (s *MCPService) appendLog(collectionID string, entry mcp.LogEntry) {
	if collectionID == "" {
		return
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	logs := append(s.logs[collectionID], entry)
	if len(logs) > maxMCPLogs {
		logs = append([]mcp.LogEntry(nil), logs[len(logs)-maxMCPLogs:]...)
	}
	s.logs[collectionID] = logs
}

func (s *MCPService) Logs(collectionID string) []MCPLogEntry {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	raw := s.logs[collectionID]
	out := make([]MCPLogEntry, 0, len(raw))
	for _, e := range raw {
		out = append(out, MCPLogEntry{
			At: e.At, Direction: e.Direction, Method: e.Method, RequestID: e.RequestID,
			Payload: append([]byte(nil), e.Payload...), Error: e.Error, DurationMS: e.DurationMS,
		})
	}
	return out
}

func (s *MCPService) ClearLogs(collectionID string) {
	s.logMu.Lock()
	delete(s.logs, collectionID)
	s.logMu.Unlock()
}

func (s *MCPService) LogRaw(collectionID string, body []byte) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	_ = json.Unmarshal(body, &req)
	id := ""
	if len(req.ID) > 0 {
		id = strings.Trim(string(req.ID), `"`)
	}
	s.appendLog(collectionID, mcp.LogEntry{
		At: time.Now(), Direction: "send", Method: req.Method, RequestID: id,
		Payload: append(json.RawMessage(nil), body...),
	})
}

func (s *MCPService) Drop(collectionID string) {
	s.mu.Lock()
	entry := s.sessions[collectionID]
	delete(s.sessions, collectionID)
	s.mu.Unlock()
	if entry.session != nil {
		_ = entry.session.Close()
	}
}
