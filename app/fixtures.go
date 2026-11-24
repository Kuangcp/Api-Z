package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-z/httpclient"
)

// Fixture is a recorded response stream that can be replayed without the
// original server. SSE events keep their relative timing so Agent runs can be
// reproduced deterministically.
type Fixture struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	RequestID   string         `json:"requestId,omitempty"`
	SavedAt     int64          `json:"savedAt"`
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText,omitempty"`
	Headers     []string       `json:"headers,omitempty"`
	ContentType string         `json:"contentType,omitempty"`
	IsSSE       bool           `json:"isSse"`
	Events      []FixtureEvent `json:"events,omitempty"`
	Body        string         `json:"body,omitempty"`
}

type FixtureEvent struct {
	AtMS  int64  `json:"atMs"`
	Event string `json:"event,omitempty"`
	Data  string `json:"data"`
	ID    string `json:"id,omitempty"`
	Retry int    `json:"retry,omitempty"`
}

// BuildFixture snapshots a completed session. Only timing and response
// metadata are copied; the raw spool/HAR remains the original source.
func BuildFixture(requestID, name string, sess *Session) Fixture {
	snap := sess.Snapshot()
	events := sess.SSEEvents()
	now := time.Now()
	if name == "" {
		name = requestID
	}
	fx := Fixture{
		ID:          fixtureID(requestID, now),
		Name:        fmt.Sprintf("%s %s", name, now.Format("01-02 15:04")),
		RequestID:   requestID,
		SavedAt:     now.UnixMilli(),
		Status:      snap.Status,
		StatusText:  snap.StatusText,
		Headers:     append([]string(nil), snap.Headers...),
		ContentType: snap.ContentType,
		IsSSE:       snap.IsSSE,
	}
	if len(events) == 0 {
		fx.Body = sess.CopyText()
		return fx
	}
	base := events[0].At
	for _, ev := range events {
		at := int64(0)
		if !ev.At.IsZero() && !base.IsZero() {
			at = ev.At.Sub(base).Milliseconds()
			if at < 0 {
				at = 0
			}
		}
		fx.Events = append(fx.Events, FixtureEvent{
			AtMS: at, Event: ev.Event, Data: ev.Data, ID: ev.ID, Retry: ev.Retry,
		})
	}
	return fx
}

func fixtureID(requestID string, now time.Time) string {
	base := strings.TrimSpace(requestID)
	if base == "" {
		base = "fixture"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "fixture"
	}
	if len(id) > 40 {
		id = id[:40]
	}
	return fmt.Sprintf("%s-%d", id, now.UnixMilli())
}

func SaveFixture(paths Paths, fx Fixture) error {
	if fx.ID == "" {
		fx.ID = fixtureID(fx.RequestID, time.Now())
	}
	if err := os.MkdirAll(paths.Fixtures, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fx, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(paths.Fixtures, fx.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func ListFixtures(paths Paths) ([]Fixture, error) {
	entries, err := os.ReadDir(paths.Fixtures)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Fixture
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(paths.Fixtures, entry.Name()))
		if err != nil {
			continue
		}
		var fx Fixture
		if json.Unmarshal(data, &fx) != nil {
			continue
		}
		if fx.ID == "" {
			fx.ID = strings.TrimSuffix(entry.Name(), ".json")
		}
		out = append(out, fx)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SavedAt > out[j].SavedAt })
	return out, nil
}

func LoadFixture(paths Paths, id string) (Fixture, error) {
	data, err := os.ReadFile(filepath.Join(paths.Fixtures, id+".json"))
	if err != nil {
		return Fixture{}, err
	}
	var fx Fixture
	if err := json.Unmarshal(data, &fx); err != nil {
		return Fixture{}, err
	}
	return fx, nil
}

// Replay sends the recorded response to h without touching the network. Event
// delays are relative to the first event; cancellation is checked before each
// write so replay can be stopped like a real request.
func (f Fixture) Replay(ctx context.Context, h httpclient.Handler) {
	header := http.Header{}
	for _, line := range f.Headers {
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
	}
	h.OnHeaders(f.Status, header, f.ContentType, f.IsSSE)
	if len(f.Events) == 0 {
		if f.Body != "" {
			h.OnChunk([]byte(f.Body))
		}
		h.OnDone(nil)
		return
	}
	start := time.Now()
	for _, ev := range f.Events {
		if err := ctx.Err(); err != nil {
			h.OnDone(err)
			return
		}
		if ev.AtMS > 0 {
			wait := time.Duration(ev.AtMS)*time.Millisecond - time.Since(start)
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					h.OnDone(ctx.Err())
					return
				case <-timer.C:
				}
			}
		}
		h.OnChunk([]byte(encodeFixtureEvent(ev)))
	}
	h.OnDone(nil)
}

func encodeFixtureEvent(ev FixtureEvent) string {
	var b strings.Builder
	if ev.Event != "" {
		b.WriteString("event: ")
		b.WriteString(ev.Event)
		b.WriteByte('\n')
	}
	for _, line := range strings.Split(ev.Data, "\n") {
		b.WriteString("data: ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if ev.ID != "" {
		b.WriteString("id: ")
		b.WriteString(ev.ID)
		b.WriteByte('\n')
	}
	if ev.Retry > 0 {
		b.WriteString("retry: ")
		b.WriteString(fmt.Sprintf("%d", ev.Retry))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	return b.String()
}
