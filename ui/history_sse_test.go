package ui

import "testing"

func TestHistorySSECompactsBlankLines(t *testing.T) {
	ed := &Editor{histLines: []string{
		`data: {"type":"RUN_STARTED"}`,
		"",
		`data: {"type":"TEXT_MESSAGE_CONTENT","delta":"hi"}`,
		"",
	}}
	ed.parseHistorySSE()
	if len(ed.histLines) != 2 || ed.histLines[0] == "" || ed.histLines[1] == "" {
		t.Fatalf("history lines = %#v", ed.histLines)
	}
	if len(ed.histLineEvent) != 2 || ed.histLineEvent[0] != 0 || ed.histLineEvent[1] != 1 {
		t.Fatalf("event mapping = %#v", ed.histLineEvent)
	}
	if len(ed.histEvents) != 2 {
		t.Fatalf("events = %d", len(ed.histEvents))
	}
}
