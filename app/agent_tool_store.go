package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"api-z/httpclient"
)

// AgentToolResult is one persisted cross-request tool result. Full text lives
// here because the originating HAR only contains the response stream, not the
// later request body that carried the tool output.
type AgentToolResult struct {
	ToolCallID      string
	SourceRequestID string
	Result          string
	CreatedAt       int64
}

// SaveAgentToolCalls records unresolved calls from a finished response so a
// later request can still attach results after a restart. Existing rows keep
// their result, so re-indexing never clears a resolved call.
func (s *Store) SaveAgentToolCalls(requestID string, toolCallIDs []string) error {
	if len(toolCallIDs) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM requests WHERE id = ?`, requestID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UnixMilli()
	for _, id := range toolCallIDs {
		if id == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO agent_tool_calls(request_id, tool_call_id, created_at)
			VALUES(?, ?, ?) ON CONFLICT(request_id, tool_call_id) DO NOTHING`, requestID, id, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SaveAgentToolResult(requestID, toolCallID, sourceRequestID, result string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	_, err := s.db.Exec(`INSERT INTO agent_tool_calls(request_id, tool_call_id, result,
		source_request_id, created_at, resolved_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(request_id, tool_call_id) DO UPDATE SET result = excluded.result,
			source_request_id = excluded.source_request_id, resolved_at = excluded.resolved_at`,
		requestID, toolCallID, result, sourceRequestID, now, now)
	return err
}

// FindUnresolvedAgentToolCall returns the request that still owns an
// unresolved call. It is the fallback when the in-memory index was lost (for
// example after an app restart).
func (s *Store) FindUnresolvedAgentToolCall(toolCallID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var requestID string
	err := s.db.QueryRow(`SELECT request_id FROM agent_tool_calls
		WHERE tool_call_id = ? AND result = '' ORDER BY created_at DESC LIMIT 1`, toolCallID).Scan(&requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return requestID, true, nil
}

func (s *Store) ListAgentToolResults(requestID string) ([]AgentToolResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT tool_call_id, source_request_id, result, created_at
		FROM agent_tool_calls WHERE request_id = ? AND result <> '' ORDER BY created_at`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentToolResult
	for rows.Next() {
		var item AgentToolResult
		if err := rows.Scan(&item.ToolCallID, &item.SourceRequestID, &item.Result, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type AgentRunStep struct {
	ExchangeID string
	RequestID  string
	ToolCallID string
	Name       string
	Seq        int
}

func (s *Store) SaveAgentRunSteps(exchangeID, requestID string, steps []httpclient.ToolCallRef) error {
	if len(steps) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM requests WHERE id = ?`, requestID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM agent_run_steps WHERE exchange_id = ?`, exchangeID); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for i, step := range steps {
		if _, err := tx.Exec(`INSERT INTO agent_run_steps(exchange_id, request_id, tool_call_id,
			tool_name, seq, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
			exchangeID, requestID, step.ID, step.Name, i, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListRunSteps returns steps grouped by exchange for one run.
func (s *Store) ListRunSteps(runID string) (map[string][]AgentRunStep, error) {
	out := map[string][]AgentRunStep{}
	if strings.TrimSpace(runID) == "" {
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT s.exchange_id, s.request_id, s.tool_call_id, s.tool_name, s.seq
		FROM agent_run_steps s JOIN exchanges e ON e.id = s.exchange_id
		WHERE e.run_id = ? ORDER BY e.saved_at, s.seq`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var step AgentRunStep
		if err := rows.Scan(&step.ExchangeID, &step.RequestID, &step.ToolCallID, &step.Name, &step.Seq); err != nil {
			return nil, err
		}
		out[step.ExchangeID] = append(out[step.ExchangeID], step)
	}
	return out, rows.Err()
}
