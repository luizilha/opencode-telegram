package opencode

import (
	"encoding/json"
	"strings"
	"testing"
)

func decodeEventForTest(t *testing.T, raw string) opencodeEvent {
	t.Helper()
	var event opencodeEvent
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestProcessEventTextAndToolDiff(t *testing.T) {
	result := Result{OK: true}
	var finalText strings.Builder
	var events []Event
	emit := func(event Event) { events = append(events, event) }

	processEvent(decodeEventForTest(t, `{"type":"text","sessionID":"s1","part":{"type":"text","id":"p1","text":"Olá"}}`), &result, &finalText, emit)
	processEvent(decodeEventForTest(t, `{"type":"text","sessionID":"s1","part":{"type":"text","id":"p2","text":"mundo"}}`), &result, &finalText, emit)
	if result.SessionID != "s1" || finalText.String() != "Olá\n\nmundo" {
		t.Fatalf("result=%+v text=%q", result, finalText.String())
	}
	if len(events) != 2 || events[0].Kind != "text" || events[0].PartID != "p1" {
		t.Fatalf("text events = %+v", events)
	}

	rawTool := `{"type":"tool_use","sessionID":"s1","part":{"type":"tool","tool":"edit","state":{"metadata":{"metadata":{"files":[{"file":"a.go","patch":"@@","additions":2,"deletions":1}]}}}}}`
	processEvent(decodeEventForTest(t, rawTool), &result, &finalText, emit)
	if len(events) != 4 {
		t.Fatalf("events after tool = %d, want 4", len(events))
	}
	diff := events[2]
	if diff.Kind != "diff" || len(diff.Files) != 1 || diff.Files[0].File != "a.go" || *diff.Files[0].Additions != 2 {
		t.Errorf("diff event = %+v", diff)
	}
	if events[3].Kind != "tool" || events[3].Tool != "edit" {
		t.Errorf("tool event = %+v", events[3])
	}
}

func TestProcessEventLegacyText(t *testing.T) {
	result := Result{}
	var finalText strings.Builder
	processEvent(decodeEventForTest(t, `{"type":"text","text":"resposta"}`), &result, &finalText, func(Event) {
		t.Error("legacy text should not emit a bubble event")
	})
	if finalText.String() != "resposta" {
		t.Errorf("final text = %q", finalText.String())
	}
}
