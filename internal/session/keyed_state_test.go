package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// Rows K7a, K8, SD1 and CL1 of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD10, AD118):
// the keyed state per session, saved beside the transcript.

func planEvent(session, id, content string) event.Event {
	return event.Event{
		Type: event.TypeIdentifiedPlan, SessionID: session, Timestamp: time.Unix(1788000000, 0).UTC(),
		PlanID: id, PlanKind: "markdown", PlanContent: content,
	}
}

// stateHolds reports whether st has a slot of type typ and key.
func stateHolds(st *wire.State, typ event.Type, key string) (wire.Slot, bool) {
	return st.Get(typ, key)
}

// planFixture starts a manager over a store with a scripted session and sends
// one plan through it. It returns once the daemon has delivered the plan.
func planFixture(t *testing.T, dir, id string) (*Manager, *scriptedProvider, *Store, chan event.Event) {
	t.Helper()
	wiretest.Track(t)
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	sp := &scriptedProvider{}
	reg.Register(sp)
	plans := make(chan event.Event, 16)
	mgr := NewManager(reg, store, nil, func(ev event.Event) {
		if ev.Type == event.TypeIdentifiedPlan {
			plans <- ev
		}
	})
	t.Cleanup(func() { mgr.CloseAll(context.Background()) })
	if _, err := mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: id, Name: "n"}, "dev"); err != nil {
		t.Fatal(err)
	}
	return mgr, sp, store, plans
}

// TestStateSurvivesEviction is row K8: once the ring has evicted every event of
// a key, the keyed state still holds its snapshot and seq.
func TestStateSurvivesEviction(t *testing.T) {
	e := &entry{}
	plan := planEvent("s1", "p1", "# keep me")
	e.appendHistoryLocked(&plan)
	planSeq := plan.Seq
	// 48 MiB of progress-class tool output pushes a 32 MiB ring past its budget;
	// the plan, older than all of it, is evicted with the rest of its class.
	for range 48 {
		ev := event.Event{Type: event.TypeToolUpdate, SessionID: "s1", ToolID: "x", Status: "running",
			Text: strings.Repeat("o", 1<<20)}
		e.appendHistoryLocked(&ev)
	}
	for i := range e.history {
		if e.history[i].Type == event.TypeIdentifiedPlan {
			t.Fatalf("[K8] the ring still holds the plan at seq %d: the flood did not evict it, so the test proves nothing", e.history[i].Seq)
		}
	}
	sl, ok := stateHolds(&e.keyed, event.TypeIdentifiedPlan, "p1")
	if !ok || sl.Seq != planSeq {
		t.Fatalf("[K8] the keyed state lost the evicted plan: found=%v seq=%d, want seq %d", ok, sl.Seq, planSeq)
	}
	if !strings.Contains(string(sl.Snap), "# keep me") {
		t.Errorf("[K8] the snapshot is not the plan's: %s", sl.Snap)
	}
}

// TestHistoryFileCarriesKeyedState is row K7a: history.json holds the events,
// the keyed state and the schema stamp, and a new manager reads the state back.
func TestHistoryFileCarriesKeyedState(t *testing.T) {
	dir := t.TempDir()
	mgr, sp, _, plans := planFixture(t, dir, "k7a")
	sp.last.events <- planEvent("k7a", "p1", "# one")
	<-plans
	mgr.FlushHistory()

	raw, err := os.ReadFile(filepath.Join(dir, "sessions", "k7a", "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"events", "state", "schema_rev", "schema_sha256"} {
		if _, ok := file[key]; !ok {
			t.Errorf("[K7a] history.json has no %q", key)
		}
	}
	var sha string
	_ = json.Unmarshal(file["schema_sha256"], &sha)
	if sha != wire.SchemaSHA256 {
		t.Errorf("[K7a] schema_sha256 is %q, want the daemon's %q", sha, wire.SchemaSHA256)
	}
	var rev int
	_ = json.Unmarshal(file["schema_rev"], &rev)
	if rev != wire.SchemaRev {
		t.Errorf("[K7a] schema_rev is %d, want %d", rev, wire.SchemaRev)
	}
	st, err := wire.StateFromDoc(file["state"])
	if err != nil {
		t.Fatalf("[K7a] %v", err)
	}
	if sl, ok := stateHolds(st, event.TypeIdentifiedPlan, "p1"); !ok || sl.Seq == 0 {
		t.Errorf("[K7a] the saved state lacks the plan: %s", file["state"])
	}

	// A new manager over the same store reads it back for a session that is not live.
	reg := provider.NewRegistry()
	reg.Register(&scriptedProvider{})
	mgr2 := NewManager(reg, mgr.store, nil, nil)
	if sl, ok := stateHolds(mgr2.KeyedState("k7a"), event.TypeIdentifiedPlan, "p1"); !ok || sl.Seq == 0 {
		t.Errorf("[K7a] a new manager does not read the saved state: found=%v", ok)
	}
}

// TestHistoryOfAnotherSchemaSetAside is row SD1: a history.json with another
// stamp, or none, is renamed aside and never read again; one warning names both
// stamps; the session starts empty and its seq continues past the record's.
func TestHistoryOfAnotherSchemaSetAside(t *testing.T) {
	cases := []struct {
		name, stamp, aside string
	}{
		{"other stamp", `,"schema_rev":1,"schema_sha256":"0123456789abcdef0123456789abcdef"`, "history.1-01234567.json.bak"},
		{"no stamp", ``, "history.unstamped.json.bak"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"events":[{"type":"identified_plan","session_id":"sd1","seq":10,"plan_id":"old","plan_kind":"markdown"}],` +
				`"state":{"as_of_seq":10,"entries":[]}` + tc.stamp + `}`)
			store, buf := storeWithLog(t, "sd1", body)
			if got, st := store.LoadHistoryState("sd1"); len(got) != 0 || st.Len() != 0 {
				t.Fatalf("[SD1] a file of another schema was read: %d events, %v", len(got), st)
			}
			if _, err := os.Stat(store.historyPath("sd1")); !os.IsNotExist(err) {
				t.Errorf("[SD1] history.json is still there after the load (err %v)", err)
			}
			if data, err := os.ReadFile(filepath.Join(filepath.Dir(store.historyPath("sd1")), tc.aside)); err != nil || string(data) != string(body) {
				t.Errorf("[SD1] %s does not hold the old file: err=%v", tc.aside, err)
			}
			if n := strings.Count(buf.String(), "WARN"); n != 1 {
				t.Errorf("[SD1] %d warnings, want one:\n%s", n, buf.String())
			}
			if out := buf.String(); !strings.Contains(out, wire.SchemaSHA256) || !strings.Contains(out, "file_stamp") {
				t.Errorf("[SD1] the warning must name the file's stamp and the daemon's:\n%s", out)
			}
			// Never read again, never warned about again.
			buf.Reset()
			if got := store.LoadHistory("sd1"); len(got) != 0 || buf.Len() != 0 {
				t.Errorf("[SD1] second load: %d events, log %q", len(got), buf.String())
			}
		})
	}
}

// TestSetAsideSessionContinuesPastLastSeq is row SD1's seq clause: a new session
// over a set-aside file numbers its events above the record's last_seq.
func TestSetAsideSessionContinuesPastLastSeq(t *testing.T) {
	wiretest.Track(t)
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(Record{ID: "sd1b", Provider: provider.IDFake, Name: "n", CreatedAt: time.Now().UTC(), Status: "idle", LastSeq: 40}); err != nil {
		t.Fatal(err)
	}
	old := `{"events":[{"type":"notice","session_id":"sd1b","seq":10,"text":"old"}]}`
	if err := os.WriteFile(store.historyPath("sd1b"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	sp := &scriptedProvider{}
	reg.Register(sp)
	plans := make(chan event.Event, 4)
	mgr := NewManager(reg, store, nil, func(ev event.Event) {
		if ev.Type == event.TypeIdentifiedPlan {
			plans <- ev
		}
	})
	t.Cleanup(func() { mgr.CloseAll(context.Background()) })
	if _, err := mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: "sd1b", Name: "n"}, "dev"); err != nil {
		t.Fatal(err)
	}
	for _, ev := range mgr.History("sd1b") {
		if ev.Text == "old" {
			t.Fatalf("[SD1] the set-aside transcript came back: %+v", ev)
		}
	}
	sp.last.events <- planEvent("sd1b", "p", "x")
	if got := <-plans; got.Seq <= 40 {
		t.Errorf("[SD1] the first event after the set-aside has seq %d, want above the record's last_seq 40", got.Seq)
	}
}

// TestClearEmptiesKeyedState is row CL1: /clear empties the keyed state with
// the history, and the next keyed events carry seqs above every earlier one.
func TestClearEmptiesKeyedState(t *testing.T) {
	dir := t.TempDir()
	mgr, sp, store, plans := planFixture(t, dir, "cl1")
	sp.last.events <- planEvent("cl1", "p1", "# before the clear")
	before := <-plans
	mgr.FlushHistory()
	if _, ok := stateHolds(mgr.KeyedState("cl1"), event.TypeIdentifiedPlan, "p1"); !ok {
		t.Fatal("[CL1] the plan did not reach the keyed state, so the test proves nothing")
	}
	if err := mgr.relaunch(context.Background(), "cl1", provider.IDFake, "", "n", "", "", "dev", true); err != nil {
		t.Fatal(err)
	}
	after := mgr.KeyedState("cl1")
	if _, ok := stateHolds(after, event.TypeIdentifiedPlan, "p1"); ok {
		t.Errorf("[CL1] the keyed state kept the plan across /clear: %v", after)
	}
	for _, sl := range after.Slots() {
		if sl.Seq <= before.Seq {
			t.Errorf("[CL1] %s holds seq %d, not above the cleared plan's %d", sl.Type, sl.Seq, before.Seq)
		}
	}
	if _, st := store.LoadHistoryState("cl1"); st != nil {
		if _, ok := stateHolds(st, event.TypeIdentifiedPlan, "p1"); ok {
			t.Errorf("[CL1] the saved history.json still holds the plan's state")
		}
	}
	sp.last.events <- planEvent("cl1", "p2", "# after")
	if next := <-plans; next.Seq <= before.Seq {
		t.Errorf("[CL1] the next keyed event has seq %d, want above %d", next.Seq, before.Seq)
	}
}

// TestSetAsideFailureLeavesTheFileAlone is row SD4, SD1's failure
// branch (0251 AD118, ruling I2): when the rename aside fails, the transcript
// still starts empty, the warning says the file stays, a save attempt writes
// nothing over it, and the next load tries again.
func TestSetAsideFailureLeavesTheFileAlone(t *testing.T) {
	old := []byte(`{"events":[{"type":"notice","seq":1,"text":"keep me"}]}`)
	store, buf := storeWithLog(t, "sd1c", old)
	fail := true
	store.rename = func(from, to string) error {
		if fail {
			return errors.New("injected rename failure")
		}
		return os.Rename(from, to)
	}
	if got := store.LoadHistory("sd1c"); len(got) != 0 {
		t.Fatalf("[SD1,SD4] a file of another schema was read: %+v", got)
	}
	if out := buf.String(); !strings.Contains(out, "rename aside failed") || !strings.Contains(out, "not overwritten") {
		t.Errorf("[SD1,SD4] the failed rename was not reported:\n%s", out)
	}
	dir := filepath.Dir(store.historyPath("sd1c"))
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("[SD1,SD4] the failed attempt left %d files, want only history.json (no empty reservation)", len(entries))
	}
	// A save attempt writes nothing over the file.
	if err := store.SaveHistory("sd1c", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil); err == nil {
		t.Error("[SD1,SD4] SaveHistory wrote over a file of another schema that could not be set aside")
	}
	if got, err := os.ReadFile(store.historyPath("sd1c")); err != nil || string(got) != string(old) {
		t.Errorf("[SD1,SD4] the original was changed: err=%v %s", err, got)
	}
	// The next load tries again, and once it succeeds saving works.
	fail = false
	buf.Reset()
	if got := store.LoadHistory("sd1c"); len(got) != 0 {
		t.Fatalf("[SD1,SD4] retry read the file: %+v", got)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "history.unstamped.json.bak")); err != nil || string(data) != string(old) {
		t.Errorf("[SD1,SD4] the retry did not set the original aside: err=%v", err)
	}
	if err := store.SaveHistory("sd1c", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil); err != nil {
		t.Errorf("[SD1,SD4] saving after a successful set-aside failed: %v", err)
	}
}

// TestRollbackCycleKeepsBothBackups is row SD1's name rule (0251 AD118, ruling
// I2): a daemon of one schema, then another, then the first, then the second
// again sets aside four files and overwrites none of them.
func TestRollbackCycleKeepsBothBackups(t *testing.T) {
	dir := t.TempDir()
	open := func(rev int, sha string) *Store {
		t.Helper()
		st, err := OpenStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		st.rev, st.sha = rev, sha
		var buf bytes.Buffer
		st.log = slog.New(slog.NewTextHandler(&buf, nil))
		return st
	}
	a := open(1, "aaaaaaaa00000000")
	b := open(2, "bbbbbbbb00000000")
	events := func(text string) []event.Event { return []event.Event{{Type: event.TypeNotice, Seq: 1, Text: text}} }
	sdir := filepath.Join(dir, "sessions", "cyc")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(sdir, name))
		if err != nil {
			t.Fatalf("[SD1,SD3,SD7] %v", err)
		}
		return string(data)
	}
	// A writes, B loads (sets A aside), B writes, A loads (sets B aside), A
	// writes, B loads (A again), B writes, A loads (B again).
	steps := []struct {
		writer, reader *Store
		text           string
	}{{a, b, "a1"}, {b, a, "b1"}, {a, b, "a2"}, {b, a, "b2"}}
	for _, st := range steps {
		if err := st.writer.SaveHistory("cyc", events(st.text), nil); err != nil {
			t.Fatal(err)
		}
		if got := st.reader.LoadHistory("cyc"); len(got) != 0 {
			t.Fatalf("[SD1,SD3,SD7] %s's file was read by the other schema", st.text)
		}
	}
	for name, text := range map[string]string{
		"history.1-aaaaaaaa.json.bak":   "a1",
		"history.1-aaaaaaaa.1.json.bak": "a2",
		"history.2-bbbbbbbb.json.bak":   "b1",
		"history.2-bbbbbbbb.1.json.bak": "b2",
	} {
		if got := read(name); !strings.Contains(got, `"`+text+`"`) {
			t.Errorf("[SD1,SD3,SD7] %s does not hold %s's file: %s", name, text, got)
		}
	}
}

// TestBackupClaimFailureLeavesTheFileAlone is row SD5, SD4's other failure
// (0251 AD145): when the backup name cannot be claimed for a reason other than
// being taken, nothing is renamed, the file stays, the warning says so, a save
// writes nothing over it, and the next load tries again.
func TestBackupClaimFailureLeavesTheFileAlone(t *testing.T) {
	old := []byte(`{"events":[{"type":"notice","seq":1,"text":"keep me"}]}`)
	store, buf := storeWithLog(t, "sd5", old)
	failing := true
	store.claim = func(path string) (*os.File, error) {
		if failing {
			return nil, errors.New("injected claim failure")
		}
		return claimFile(path)
	}
	store.rename = func(from, to string) error {
		if failing {
			t.Errorf("[SD5] renamed %s to %s though the claim failed", from, to)
		}
		return os.Rename(from, to)
	}
	if got := store.LoadHistory("sd5"); len(got) != 0 {
		t.Fatalf("[SD1,SD5] a file of another schema was read: %+v", got)
	}
	if out := buf.String(); !strings.Contains(out, "injected claim failure") || !strings.Contains(out, "not overwritten") {
		t.Errorf("[SD5] the failed claim was not reported:\n%s", out)
	}
	dir := filepath.Dir(store.historyPath("sd5"))
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("[SD5] the failed claim left %d files, want only history.json", len(entries))
	}
	if err := store.SaveHistory("sd5", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil); err == nil {
		t.Fatal("[SD4,SD5] SaveHistory wrote over a file of another schema that could not be set aside")
	}
	if got, err := os.ReadFile(store.historyPath("sd5")); err != nil || string(got) != string(old) {
		t.Errorf("[SD4,SD5] the original was changed: err=%v %s", err, got)
	}
	failing = false
	if got := store.LoadHistory("sd5"); len(got) != 0 {
		t.Fatalf("[SD5] retry read the file: %+v", got)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "history.unstamped.json.bak")); err != nil || string(data) != string(old) {
		t.Errorf("[SD5] the retry did not set the original aside: err=%v", err)
	}
	if err := store.SaveHistory("sd5", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil); err != nil {
		t.Errorf("[SD5] saving after a successful set-aside failed: %v", err)
	}
}

// TestEmptyBackupNameIsReused is row SD7 (0251 AD147): a 0-byte backup, left by
// a crash between the claim and the rename, is renamed over and its name used;
// one with content is never replaced, and the file takes the next free name.
func TestEmptyBackupNameIsReused(t *testing.T) {
	old := []byte(`{"events":[{"type":"notice","seq":1,"text":"keep me"}]}`)
	store, _ := storeWithLog(t, "sd7", old)
	dir := filepath.Dir(store.historyPath("sd7"))
	bak := filepath.Join(dir, "history.unstamped.json.bak")
	if err := os.WriteFile(bak, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := store.LoadHistory("sd7"); len(got) != 0 {
		t.Fatalf("[SD1,SD7] a file of another schema was read: %+v", got)
	}
	if data, err := os.ReadFile(bak); err != nil || string(data) != string(old) {
		t.Errorf("[SD7] the empty backup name was not reused: err=%v %q", err, data)
	}
	if _, err := os.Stat(filepath.Join(dir, "history.unstamped.1.json.bak")); err == nil {
		t.Error("[SD7] the file skipped an empty backup name")
	}
	// Now the name holds content: the next file must not replace it.
	next := []byte(`{"events":[{"type":"notice","seq":2,"text":"second"}]}`)
	if err := os.WriteFile(store.historyPath("sd7"), next, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = store.LoadHistory("sd7")
	if data, _ := os.ReadFile(bak); string(data) != string(old) {
		t.Errorf("[SD3,SD7] a backup with content was replaced: %q", data)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "history.unstamped.1.json.bak")); err != nil || string(data) != string(next) {
		t.Errorf("[SD3,SD7] the second file did not take the next free name: err=%v %q", err, data)
	}
}

// TestEmptyBackupRenameFailureKeepsTheFile is rows SD4 and SD7 together (0251
// AD147: "a failed rename is returned, the stale path of SD4"): when the rename
// over a 0-byte backup fails, nothing is set aside, history.json keeps its
// bytes, a save writes nothing over it, the empty backup stays empty, and once
// the rename works the next load renames into that same name.
func TestEmptyBackupRenameFailureKeepsTheFile(t *testing.T) {
	old := []byte(`{"events":[{"type":"notice","seq":1,"text":"keep me"}]}`)
	store, _ := storeWithLog(t, "sd7f", old)
	dir := filepath.Dir(store.historyPath("sd7f"))
	bak := filepath.Join(dir, "history.unstamped.json.bak")
	if err := os.WriteFile(bak, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	failing := true
	store.rename = func(from, to string) error {
		if failing {
			return errors.New("injected rename failure")
		}
		return os.Rename(from, to)
	}
	if got := store.LoadHistory("sd7f"); len(got) != 0 {
		t.Fatalf("[SD1,SD4,SD7] a file of another schema was read: %+v", got)
	}
	if err := store.SaveHistory("sd7f", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil); err == nil {
		t.Error("[SD4,SD7] SaveHistory wrote over a file whose empty backup could not be renamed over")
	}
	if got, err := os.ReadFile(store.historyPath("sd7f")); err != nil || string(got) != string(old) {
		t.Errorf("[SD4,SD7] history.json was written over or lost: err=%v %q", err, got)
	}
	if fi, err := os.Stat(bak); err != nil || fi.Size() != 0 {
		t.Errorf("[SD4,SD7] the empty backup changed: err=%v", err)
	}
	failing = false
	if got := store.LoadHistory("sd7f"); len(got) != 0 {
		t.Fatalf("[SD7] retry read the file: %+v", got)
	}
	if data, err := os.ReadFile(bak); err != nil || string(data) != string(old) {
		t.Errorf("[SD7] the retry did not rename into the same name: err=%v %q", err, data)
	}
	if _, err := os.Stat(filepath.Join(dir, "history.unstamped.1.json.bak")); err == nil {
		t.Error("[SD7] the retry made a .1 name")
	}
}

// TestStaleClearsWhenTheFileIsGone is row SD6: a session marked stale because
// its history.json could not be set aside is no longer stale once that file is
// gone (moved or removed by hand), and saving works.
func TestStaleClearsWhenTheFileIsGone(t *testing.T) {
	old := []byte(`{"events":[{"type":"notice","seq":1,"text":"keep me"}]}`)
	store, _ := storeWithLog(t, "sd6", old)
	store.rename = func(string, string) error { return errors.New("injected rename failure") }
	_ = store.LoadHistory("sd6")
	save := func() error {
		return store.SaveHistory("sd6", []event.Event{{Type: event.TypeNotice, Seq: 9, Text: "new"}}, nil)
	}
	if err := save(); err == nil {
		t.Fatal("[SD1,SD4,SD6] the session is not marked stale after a failed set-aside")
	}
	if err := os.Remove(store.historyPath("sd6")); err != nil {
		t.Fatal(err)
	}
	if got := store.LoadHistory("sd6"); len(got) != 0 {
		t.Fatalf("[SD6] a file that is gone loaded %+v", got)
	}
	if err := save(); err != nil {
		t.Errorf("[SD6] the session is still stale after its file is gone: %v", err)
	}
}

// TestStoredKeyedFoldErrorIsLogged is row K8f, K8e's twin for a session that is
// not live: an event the keyed state cannot encode is still saved and sent, the
// state is as it was, and the error is logged (a NaN stands for it, as in
// TestKeyedFoldErrorIsReturned).
func TestStoredKeyedFoldErrorIsLogged(t *testing.T) {
	wiretest.Track(t)
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(Record{ID: "stored2", Provider: provider.IDFake, Name: "n", CreatedAt: time.Now().UTC(), Status: "idle", LastSeq: 7}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	reg := provider.NewRegistry()
	reg.Register(&scriptedProvider{})
	mgr := NewManager(reg, store, slog.New(slog.NewTextHandler(&buf, nil)), nil)
	good := event.Event{Type: event.TypeUsage, SessionID: "stored2", Usage: &event.Usage{Input: 1}}
	if !mgr.emitStoredEvent("stored2", good) {
		t.Fatal("the good event was not taken by the stored path")
	}
	if strings.Contains(buf.String(), "keyed state not updated") {
		t.Fatalf("[K8f] a good event was reported as a fold error:\n%s", buf.String())
	}
	nan := math.NaN()
	bad := event.Event{Type: event.TypeUsage, SessionID: "stored2", Usage: &event.Usage{CostUSD: &nan}}
	if !mgr.emitStoredEvent("stored2", bad) {
		t.Fatal("the bad event was not taken by the stored path")
	}
	if out := buf.String(); !strings.Contains(out, "keyed state not updated") || !strings.Contains(out, "stored2") {
		t.Errorf("[K8f] the fold error was not logged:\n%s", out)
	}
	if sl, ok := stateHolds(mgr.KeyedState("stored2"), event.TypeUsage, ""); !ok || sl.Seq != 8 {
		t.Errorf("[K7a,K8f] the failed save must write nothing over the earlier state, which holds the good event at seq 8: found=%v seq=%d", ok, sl.Seq)
	}
}

// TestFoldKeyedErrorLeavesTheSlots is rows K8e and K8f at the one fold both paths
// call (0251 AD144): a state holding a good usage_update, then an event the
// state cannot encode (a NaN cost). foldKeyed returns the error and every slot
// (type, key, seq, snapshot bytes) is as before.
func TestFoldKeyedErrorLeavesTheSlots(t *testing.T) {
	var state wire.State
	good := event.Event{Type: event.TypeUsage, SessionID: "s", Seq: 3, Usage: &event.Usage{Input: 1}}
	if err := foldKeyed(&state, &good); err != nil {
		t.Fatalf("[K8e,K8f] the good event failed: %v", err)
	}
	before := state.Slots()
	if len(before) != 1 {
		t.Fatalf("[K8e,K8f] %d slots after the good event, want 1", len(before))
	}
	nan := math.NaN()
	bad := event.Event{Type: event.TypeUsage, SessionID: "s", Seq: 4, Usage: &event.Usage{CostUSD: &nan}}
	err := foldKeyed(&state, &bad)
	if err == nil || !strings.Contains(err.Error(), "keyed state not updated") {
		t.Fatalf("[K8e,K8f] error = %v", err)
	}
	after := state.Slots()
	if len(after) != len(before) {
		t.Fatalf("[K8e,K8f] %d slots after the error, want %d", len(after), len(before))
	}
	for i := range before {
		b, a := before[i], after[i]
		if a.Type != b.Type || a.Key != b.Key || a.Seq != b.Seq || !bytes.Equal(a.Snap, b.Snap) {
			t.Errorf("[K8e,K8f] slot %d changed by a failed fold: %s/%s@%d %q, was %s/%s@%d %q",
				i, a.Type, a.Key, a.Seq, a.Snap, b.Type, b.Key, b.Seq, b.Snap)
		}
	}
}

// TestKeyedFoldErrorIsReturned: an event the keyed state cannot encode is in the
// ring, leaves the state as it was, and its error comes back for the caller to
// log. No producer can send one today (usage_update's cost is finite: acpagent
// refuses NaN and infinity at convert.go sessionCost, grok's is an integer tick
// count over a constant, and nothing sets Usage.CostUSD), so a NaN stands for it.
func TestKeyedFoldErrorIsReturned(t *testing.T) {
	e := &entry{}
	good := event.Event{Type: event.TypeUsage, SessionID: "s", Usage: &event.Usage{Input: 1}}
	if err := e.appendHistoryLocked(&good); err != nil {
		t.Fatal(err)
	}
	nan := math.NaN()
	bad := event.Event{Type: event.TypeUsage, SessionID: "s", Usage: &event.Usage{CostUSD: &nan}}
	err := e.appendHistoryLocked(&bad)
	if err == nil || !strings.Contains(err.Error(), "keyed state not updated") {
		t.Fatalf("[K8e] error = %v", err)
	}
	if len(e.history) != 2 || e.keyed.Len() != 1 {
		t.Errorf("[K8e] the event must stay in the ring and the state as it was: %d events, %v", len(e.history), &e.keyed)
	}
	if sl, _ := stateHolds(&e.keyed, event.TypeUsage, ""); sl.Seq != good.Seq {
		t.Errorf("[K8e] the state holds seq %d, want the good event's %d", sl.Seq, good.Seq)
	}
}

// TestUnreadableStateKeepsTheEvents: a stamped file whose `state` does not parse
// loads its events, with no state and one warning; the state is not rebuilt
// from the events (0251 AD109).
func TestUnreadableStateKeepsTheEvents(t *testing.T) {
	body := []byte(`{"events":[{"type":"identified_plan","seq":3,"session_id":"s","plan_id":"p","plan_kind":"markdown"}],` +
		`"state":{"as_of_seq":"x"},` + stampFields)
	store, buf := storeWithLog(t, "bad-state", body)
	events, st := store.LoadHistoryState("bad-state")
	if len(events) != 1 || st.Len() != 0 {
		t.Errorf("[K7a] %d events and %v: want the event kept and no state", len(events), st)
	}
	if !strings.Contains(buf.String(), "keyed state dropped") {
		t.Errorf("[K7a] no warning:\n%s", buf.String())
	}
}

// TestStoredEventFoldsIntoSavedState: a keyed event for a session that is not
// live is applied to the state saved with its transcript.
func TestStoredEventFoldsIntoSavedState(t *testing.T) {
	wiretest.Track(t)
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(Record{ID: "stored", Provider: provider.IDFake, Name: "n", CreatedAt: time.Now().UTC(), Status: "idle", LastSeq: 7}); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(&scriptedProvider{})
	mgr := NewManager(reg, store, nil, nil)
	if !mgr.emitStoredEvent("stored", planEvent("stored", "p9", "# stored")) {
		t.Fatal("the event was not taken by the stored path")
	}
	sl, ok := stateHolds(mgr.KeyedState("stored"), event.TypeIdentifiedPlan, "p9")
	if !ok || sl.Seq != 8 {
		t.Errorf("[K7a] the saved state lacks the stored event at seq 8: found=%v seq=%d", ok, sl.Seq)
	}
}

// TestKeyedStateWithoutAStoreIsEmpty: an unknown session, with no store, has an
// empty state.
func TestKeyedStateWithoutAStoreIsEmpty(t *testing.T) {
	wiretest.Track(t)
	mgr := NewManager(provider.NewRegistry(), nil, nil, nil)
	if st := mgr.KeyedState("nope"); st == nil || st.Len() != 0 {
		t.Errorf("[K8] want an empty state, got %v", st)
	}
}

// TestEmptyStateIsNotSaved is row CL1's file half: a session with no keyed
// state saves no `state` key.
func TestEmptyStateIsNotSaved(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHistory("e1", []event.Event{{Type: event.TypeNotice, Seq: 1, Text: "x"}}, &wire.State{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.historyPath("e1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"state"`) {
		t.Errorf("[CL1] an empty keyed state was saved: %s", raw)
	}
}
