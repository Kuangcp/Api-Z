package app

import (
	"context"
	"sort"
	"strings"
	"sync"

	"api-z/mcp"
)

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

// MCPService caches one logical MCP connection per collection. Catalog calls
// use mcp-go for version negotiation and session handling; raw request calls
// reuse the negotiated version/session through BuildMCPRequestSpec.
type MCPService struct {
	mu       sync.Mutex
	sessions map[string]mcpSessionEntry
}

func NewMCPService() *MCPService {
	return &MCPService{sessions: map[string]mcpSessionEntry{}}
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
	return MCPSessionInfo{
		Endpoint:        sess.Endpoint(),
		ProtocolVersion: sess.ProtocolVersion(),
		SessionID:       sess.SessionID(),
		ServerInfo:      sess.ServerInfo(),
	}, nil
}

func (s *MCPService) Refresh(ctx context.Context, collectionID string, cfg MCPServerConfig, headers map[string]string) (mcp.Catalog, error) {
	sess, err := s.session(ctx, collectionID, cfg, headers)
	if err != nil {
		return mcp.Catalog{}, err
	}
	return sess.Catalog(ctx)
}

func (s *MCPService) Cached(collectionID string) (MCPSessionInfo, bool) {
	s.mu.Lock()
	entry, ok := s.sessions[collectionID]
	s.mu.Unlock()
	if !ok || entry.session == nil {
		return MCPSessionInfo{}, false
	}
	return MCPSessionInfo{
		Endpoint:        entry.session.Endpoint(),
		ProtocolVersion: entry.session.ProtocolVersion(),
		SessionID:       entry.session.SessionID(),
		ServerInfo:      entry.session.ServerInfo(),
	}, true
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

func (s *MCPService) Drop(collectionID string) {
	s.mu.Lock()
	entry := s.sessions[collectionID]
	delete(s.sessions, collectionID)
	s.mu.Unlock()
	if entry.session != nil {
		_ = entry.session.Close()
	}
}
