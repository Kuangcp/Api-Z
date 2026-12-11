package app

import (
	"testing"
	"time"
)

func TestNotifyIntervalSwitchesThrottle(t *testing.T) {
	s := NewSession("req", testPaths(t), nil, nil)
	if got := s.NotifyInterval(); got != NotifyIntervalActive {
		t.Fatalf("default interval = %s, want %s", got, NotifyIntervalActive)
	}
	calls := 0
	s.SetNotify(func() { calls++ })
	s.mu.Lock()
	s.lastNotify = time.Now().Add(-100 * time.Millisecond)
	s.mu.Unlock()

	s.SetNotifyInterval(NotifyIntervalBackground)
	s.maybeNotify()
	if calls != 0 {
		t.Fatalf("background interval notified %d times after 100ms", calls)
	}
	s.SetNotifyInterval(NotifyIntervalActive)
	s.maybeNotify()
	if calls != 1 {
		t.Fatalf("active interval notified %d times, want 1", calls)
	}
	s.SetNotifyInterval(0)
	if got := s.NotifyInterval(); got != NotifyIntervalActive {
		t.Fatalf("zero interval = %s, want %s", got, NotifyIntervalActive)
	}
}

func TestWSSessionNotifyInterval(t *testing.T) {
	s := NewWSSession("req", testPaths(t), nil)
	if got := s.NotifyInterval(); got != NotifyIntervalActive {
		t.Fatalf("default WS interval = %s", got)
	}
	s.SetNotifyInterval(NotifyIntervalBackground)
	if got := s.NotifyInterval(); got != NotifyIntervalBackground {
		t.Fatalf("WS interval = %s, want %s", got, NotifyIntervalBackground)
	}
	s.SetNotifyInterval(-1)
	if got := s.NotifyInterval(); got != NotifyIntervalActive {
		t.Fatalf("negative WS interval = %s, want %s", got, NotifyIntervalActive)
	}
}
