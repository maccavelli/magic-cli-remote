package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// storeWithLog returns a Store whose warnings land in buf.
//
// The seeded file goes where the store actually reads —
// <dataDir>/sessions/<id>/history.json. Writing one level higher produces an
// empty load that looks identical to a parse failure, which is how MADR 0141's
// own first measurement went wrong.
func storeWithLog(t *testing.T, id string, body []byte) (*Store, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	store.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	if body != nil {
		sdir := filepath.Join(dir, "sessions", id)
		if err := os.MkdirAll(sdir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sdir, "history.json"), body, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(store.historyPath(id)); err != nil {
			t.Fatalf("seeded file is not where the store looks: %v", err)
		}
	}
	return store, &buf
}

// TestColdSessionDoesNotWarn is acceptance 1's first half.
//
// A session with no transcript yet is the normal case. Warning on it would
// train a reader to skip the line, which would cost more than it saves.
func TestColdSessionDoesNotWarn(t *testing.T) {
	store, buf := storeWithLog(t, "cold-1", nil)

	if got := store.LoadHistory("cold-1"); len(got) != 0 {
		t.Fatalf("a cold session returned %d events", len(got))
	}
	if strings.Contains(buf.String(), "WARN") {
		t.Errorf("a session with no history file warned:\n%s", buf.String())
	}
}

// TestUnreadableHistoryWarns covers a file that exists and cannot be read.
//
// The precondition is verified rather than assumed. `os.Chmod(path, 0)` returns
// nil on Windows but only sets the read-only attribute — it does not deny
// reads — and root ignores mode bits everywhere. Both make the file perfectly
// readable, so the test would assert that an unreadable file warns while
// handing the code a readable one.
//
// A cross-platform `go vet` does not catch this: vet compiles, it does not run.
// The only reliable check is to try the read and skip when the platform refused
// to create the condition.
func TestUnreadableHistoryWarns(t *testing.T) {
	store, buf := storeWithLog(t, "unreadable-1", []byte(`{"events":[]}`))
	path := store.historyPath("unreadable-1")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Skipf("cannot change mode here: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	if _, err := os.ReadFile(path); err == nil {
		t.Skip("this platform still reads a mode-000 file (Windows, or running as " +
			"root), so the unreadable case cannot be created here")
	}

	_ = store.LoadHistory("unreadable-1")
	out := buf.String()
	if !strings.Contains(out, "unreadable") || !strings.Contains(out, "unreadable-1") {
		t.Errorf("an unreadable history did not warn with its session id:\n%s", out)
	}
}

// TestUnparseableHistoryWarnsAndNamesTheContainer is the case that cost MADR
// 0141 an hour: a bare JSON array is valid JSON, is accepted by every tool, and
// loads as nothing.
func TestUnparseableHistoryWarnsAndNamesTheContainer(t *testing.T) {
	bare, _ := json.Marshal([]event.Event{
		{Type: event.TypeNotice, Seq: 1, Text: "one"},
		{Type: event.TypeNotice, Seq: 2, Text: "two"},
	})
	store, buf := storeWithLog(t, "bare-1", bare)

	got := store.LoadHistory("bare-1")
	if len(got) != 0 {
		t.Fatalf("a bare array loaded %d events; this test's premise is gone", len(got))
	}
	out := buf.String()
	if !strings.Contains(out, "did not parse") {
		t.Errorf("a bare array did not warn:\n%s", out)
	}
	if !strings.Contains(out, "bare-1") {
		t.Errorf("the warning does not name the session:\n%s", out)
	}
	// The hint is the whole value of the line: "did not parse" alone sends the
	// reader looking for corruption, when the file is well-formed JSON.
	if !strings.Contains(out, "events") {
		t.Errorf("the warning does not say what the container must be:\n%s", out)
	}
}

// TestHistoryWithNoEventsKeyWarns covers a well-formed object that carries no
// events, which decodes cleanly and yields nothing.
func TestHistoryWithNoEventsKeyWarns(t *testing.T) {
	store, buf := storeWithLog(t, "nokey-1", []byte(`{"session":"nokey-1"}`))

	if got := store.LoadHistory("nokey-1"); len(got) != 0 {
		t.Fatalf("returned %d events", len(got))
	}
	if !strings.Contains(buf.String(), "no events key") {
		t.Errorf("an events-less object did not warn:\n%s", buf.String())
	}
}

// TestAGoodHistoryLoadsQuietly: the happy path must not add log volume to
// every chat open.
func TestAGoodHistoryLoadsQuietly(t *testing.T) {
	body, _ := json.Marshal(historyFile{Events: []event.Event{
		{Type: event.TypeNotice, Seq: 1, Text: "one"},
		{Type: event.TypeNotice, Seq: 2, Text: "two"},
	}})
	store, buf := storeWithLog(t, "good-1", body)

	got := store.LoadHistory("good-1")
	if len(got) != 2 {
		t.Fatalf("loaded %d of 2 events", len(got))
	}
	if strings.Contains(buf.String(), "WARN") {
		t.Errorf("a good history warned:\n%s", buf.String())
	}
}

// TestAV026FilePlanInHistoryStillLoads is MADR 0249 Amendment A, AR5b (AD7a):
// a history saved by v0.26 holds an identified plan of the file shape, which
// v0.27 no longer produces. It loads as stored, without its plan_uri, the
// events around it intact, and is replayed as stored; no migration rewrites it.
func TestAV026FilePlanInHistoryStillLoads(t *testing.T) {
	body := []byte(`{"events":[` +
		`{"type":"notice","seq":1,"text":"before"},` +
		`{"type":"identified_plan","session_id":"s","seq":2,"plan_id":"p3","plan_kind":"file","plan_uri":"file:///home/<user>/PLAN.md"},` +
		`{"type":"notice","seq":3,"text":"after"}]}`)
	store, buf := storeWithLog(t, "v026-1", body)

	got := store.LoadHistory("v026-1")
	if len(got) != 3 {
		t.Fatalf("loaded %d of 3 events: %+v", len(got), got)
	}
	if got[0].Text != "before" || got[2].Text != "after" {
		t.Errorf("the events around the file plan changed: %+v, %+v", got[0], got[2])
	}
	if p := got[1]; p.Type != event.TypeIdentifiedPlan || p.PlanID != "p3" || p.PlanKind != "file" || p.Seq != 2 {
		t.Errorf("the v0.26 file plan loaded as %+v; want it as stored, kind file", p)
	}
	// The only warning is row V5's (0251 D7, AD88): the file's events fail the
	// schema, so it warns once, naming the first failing seq, and keeps them.
	// Nothing drops the transcript.
	out := buf.String()
	if strings.Count(out, "WARN") != 1 ||
		!strings.Contains(out, `msg="history event fails the wire schema; kept" session_id=v026-1 first_seq=1 events=3`) {
		t.Errorf("a v0.26 history warned other than V5's one schema warning:\n%s", out)
	}

	// Row S6i-b (0251 Amendment R): validated on receipt, this history yields
	// exactly its known violations. The open plan_kind accepts file there.
	var doc struct {
		Events []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	var viols []string
	for i, raw := range doc.Events {
		v, err := wire.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, viol := range wire.ValidateEvent(v, wire.Receive) {
			viols = append(viols, fmt.Sprintf("%d %s %s", i, viol.Path, viol.Rule))
		}
	}
	want := []string{
		"0 /session_id missing required property",
		"0 /timestamp missing required property",
		"1 /timestamp missing required property",
		"1 /plan_uri unknown property",
		"2 /session_id missing required property",
		"2 /timestamp missing required property",
	}
	if !slices.Equal(viols, want) {
		t.Errorf("[S6i-b] the v0.26 history's violations on receipt are\n  %s\nwant exactly\n  %s",
			strings.Join(viols, "\n  "), strings.Join(want, "\n  "))
	}
}
