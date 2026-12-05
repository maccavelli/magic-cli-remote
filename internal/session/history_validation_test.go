package session

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// historyLine marshals ev and, when extra is set, adds a key the schema does
// not hold: encoding/json ignores it, the validator does not.
func historyLine(t *testing.T, ev event.Event, extra bool) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if !extra {
		return b
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["not_in_the_schema"] = true
	b, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestLoadHistoryKeepsInvalidEventAndWarns is row V5 (D7, AD88, AD91):
// history.json events are checked in the Receive direction; an event that
// fails is kept, and the file warns once per daemon run, naming the first
// failing seq.
func TestLoadHistoryKeepsInvalidEventAndWarns(t *testing.T) {
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	ev := func(seq uint64) event.Event {
		return event.Event{Type: event.TypeNotice, SessionID: "v5-1", Timestamp: at, Seq: seq, Text: "n"}
	}
	body, err := json.Marshal(map[string][]json.RawMessage{"events": {
		historyLine(t, ev(1), false),
		historyLine(t, ev(2), true),
		historyLine(t, ev(3), true),
	}})
	if err != nil {
		t.Fatal(err)
	}
	store, buf := storeWithLog(t, "v5-1", body)

	got := store.LoadHistory("v5-1")
	if len(got) != 3 {
		t.Fatalf("[V5] loaded %d events, want all 3: an invalid event was dropped", len(got))
	}
	out := buf.String()
	if n := strings.Count(out, "history event fails the wire schema"); n != 1 {
		t.Fatalf("[V5] %d schema warnings, want one per file:\n%s", n, out)
	}
	for _, want := range []string{"session_id=v5-1", "first_seq=2", "events=2", "/not_in_the_schema"} {
		if !strings.Contains(out, want) {
			t.Errorf("[V5] the warning lacks %q:\n%s", want, out)
		}
	}

	// Once per file per daemon run (AD91): a second load from the same store
	// keeps every event and does not warn; a new store, as a new daemon run
	// opens, warns again.
	buf.Reset()
	if got := store.LoadHistory("v5-1"); len(got) != 3 {
		t.Fatalf("[V5] the second load kept %d events, want all 3", len(got))
	}
	if n := strings.Count(buf.String(), "history event fails the wire schema"); n != 0 {
		t.Errorf("[V5] the second load in one daemon run warned %d times, want 0:\n%s", n, buf.String())
	}
	again, err := OpenStore(filepath.Dir(store.root))
	if err != nil {
		t.Fatal(err)
	}
	var next bytes.Buffer
	again.log = slog.New(slog.NewTextHandler(&next, nil))
	if got := again.LoadHistory("v5-1"); len(got) != 3 {
		t.Fatalf("[V5] a new store kept %d events, want all 3", len(got))
	}
	if n := strings.Count(next.String(), "history event fails the wire schema"); n != 1 {
		t.Errorf("[V5] a new store warned %d times, want 1:\n%s", n, next.String())
	}

	clean, err := json.Marshal(map[string][]json.RawMessage{"events": {historyLine(t, ev(1), false)}})
	if err != nil {
		t.Fatal(err)
	}
	store, buf = storeWithLog(t, "v5-2", clean)
	if got := store.LoadHistory("v5-2"); len(got) != 1 || strings.Contains(buf.String(), "wire schema") {
		t.Errorf("[V5] a valid file loaded %d events and warned:\n%s", len(got), buf.String())
	}
}
