package app

import "time"

// WSHistoryLimit is the number of sent messages kept per WebSocket request.
const WSHistoryLimit = 100

// WSHistoryEntry is one sent WebSocket text payload.
type WSHistoryEntry struct {
	Text   string
	SentAt int64 // Unix milliseconds
}

// AddWSHistory records a sent payload and keeps only the newest
// WSHistoryLimit entries for the request. Repeating identical text moves it
// to the top instead of adding a duplicate row.
func (s *Store) AddWSHistory(requestID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM ws_history WHERE request_id = ? AND text = ?`, requestID, text); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO ws_history(request_id, text, sent_at) VALUES(?, ?, ?)`,
		requestID, text, time.Now().UnixMilli()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ws_history WHERE request_id = ? AND text NOT IN (
		SELECT text FROM ws_history WHERE request_id = ?
		ORDER BY sent_at DESC, rowid DESC LIMIT ?)`,
		requestID, requestID, WSHistoryLimit); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteWSHistory removes one sent payload.
func (s *Store) DeleteWSHistory(requestID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM ws_history WHERE request_id = ? AND text = ?`, requestID, text)
	return err
}

// ClearWSHistory removes every sent payload of the request.
func (s *Store) ClearWSHistory(requestID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM ws_history WHERE request_id = ?`, requestID)
	return err
}

// LoadWSHistory returns the newest sent payloads first.
func (s *Store) LoadWSHistory(requestID string) ([]WSHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT text, sent_at FROM ws_history
		WHERE request_id = ? ORDER BY sent_at DESC, rowid DESC LIMIT ?`,
		requestID, WSHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WSHistoryEntry
	for rows.Next() {
		var e WSHistoryEntry
		if err := rows.Scan(&e.Text, &e.SentAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
