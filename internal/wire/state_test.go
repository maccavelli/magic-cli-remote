package wire_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// Rows A1a, K2, S8 and X17m of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD1, AD10,
// AD12, AD26, AD27): the keyed state and its fold.

type foldVectors struct {
	Note  string `json:"note"`
	Cases []struct {
		Name   string   `json:"name"`
		Events []string `json:"events"`
		Doc    string   `json:"doc"`
	} `json:"cases"`
}

// TestFoldVectors is row K2 for the fold the generator emits: every shared
// vector folds to its state document byte for byte, and apps/mobile's
// wire_fold_vectors_test.dart reads the same file. The first-upsert case fixes
// the rule that null, an empty list and an empty object are absent even with
// nothing held (0251 AD2, row S4b). Under -update-corpus the docs are rewritten.
func TestFoldVectors(t *testing.T) {
	path := filepath.Join(repoRoot, "testdata", "wire-fold-vectors.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v foldVectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) < 8 {
		t.Fatalf("[FG2,K2] %d vectors: the file is not being read", len(v.Cases))
	}
	for i := range v.Cases {
		c := &v.Cases[i]
		lines := make([][]byte, len(c.Events))
		for j, e := range c.Events {
			lines[j] = []byte(e)
		}
		s, err := wire.FoldLines(lines)
		if err != nil {
			t.Errorf("[FG2,K2,S8] %s: %v", c.Name, err)
			continue
		}
		if corpus.Updating() {
			c.Doc = string(s.Doc())
			continue
		}
		if got := string(s.Doc()); got != c.Doc {
			t.Errorf("[FG2,FG3,FG4,K2,S8] %s\n got %s\nwant %s", c.Name, got, c.Doc)
		}
	}
	if corpus.Updating() {
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(v); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fold(t *testing.T, row string, lines ...string) *wire.State {
	t.Helper()
	raw := make([][]byte, len(lines))
	for i, l := range lines {
		raw[i] = []byte(l)
	}
	s, err := wire.FoldLines(raw)
	if err != nil {
		t.Fatalf("[%s] %v", row, err)
	}
	return s
}

// TestCanonicalLineShape is row A1a: a keyed type's line carries its key and no
// `ver`, its version being its seq; the envelope comes first; a type with no key
// path has no `key`.
func TestCanonicalLineShape(t *testing.T) {
	line, err := wire.CanonicalLine([]byte(
		`{"type":"identified_plan","plan_id":"p1","timestamp":"2026-01-01T00:00:00Z","session_id":"s","seq":7,"plan_kind":"items"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"seq":7,"session_id":"s","timestamp":"2026-01-01T00:00:00Z","type":"identified_plan","key":"p1","plan_id":"p1","plan_kind":"items"}`
	if got := string(line); got != want {
		t.Errorf("[A1a] canonical line\n got %s\nwant %s", got, want)
	}
	if bytes.Contains(line, []byte(`"ver"`)) || bytes.ContainsAny(line, "\n ") {
		t.Errorf("[A1a] the line carries a ver, or is not one compact line: %s", line)
	}
	plan, err := wire.CanonicalLine([]byte(`{"type":"plan","session_id":"s","seq":2,"timestamp":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plan, []byte(`"key"`)) {
		t.Errorf("[A1a] plan has no key path, so no key: %s", plan)
	}
	chunk, err := wire.CanonicalLine([]byte(`{"type":"assistant_message_chunk","session_id":"s","seq":3,"timestamp":"t","text":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(chunk, []byte(`"key"`)) {
		t.Errorf("[A1a] a type that is not keyed carries no key: %s", chunk)
	}
	// A version is a seq: folding two snapshots of one key gives the second's seq,
	// not a counter from 1.
	s := fold(t, "A1a",
		`{"type":"identified_plan","session_id":"s","plan_id":"p1","entries":[]}`,
		`{"type":"assistant_message_chunk","session_id":"s","text":"x"}`,
		`{"type":"identified_plan","session_id":"s","plan_id":"p1","plan_kind":"items"}`)
	sl, ok := s.Get(event.TypeIdentifiedPlan, "p1")
	if !ok || sl.Seq != 3 || sl.PrevSeq != 1 {
		t.Errorf("[A1a] p1 is at seq %d with previous %d, want the events' own seqs 3 and 1 (found=%v)", sl.Seq, sl.PrevSeq, ok)
	}
}

// TestKeyedFoldHandlesEveryOp is the probe behind two guards that no event can
// reach today: Apply's refusal of an op the state does not hold, and the
// session's log for an event that will not encode. Every keyed type's op and
// every conditional op is one Apply handles, and no keyed type is a codex_*
// type, the only ones whose payload can refuse to encode (event/codex.go,
// CodexPayload.MarshalJSON).
func TestKeyedFoldHandlesEveryOp(t *testing.T) {
	handled := map[string]bool{"remove": true, "replace": true, "set": true, "upsert": true}
	for _, typ := range event.Types() {
		if !wire.Keyed(typ) {
			continue
		}
		op, _ := event.OpOf(typ)
		if !handled[op] {
			t.Errorf("[K2] %s: op %q is not folded by the state", typ, op)
		}
		for _, w := range event.OpWhenOf(typ) {
			if !handled[w.Op] {
				t.Errorf("[S8] %s: x-mcr-op-when %s -> %q is not folded by the state", typ, w.Field, w.Op)
			}
		}
		if strings.HasPrefix(string(typ), "codex_") {
			t.Errorf("[K2] %s is keyed, and a codex payload can fail to encode", typ)
		}
	}
}

// TestKeyedPathsAreFields guards KeyOf: a keyed type's key path is one field
// name, which is all the fold reads.
func TestKeyedPathsAreFields(t *testing.T) {
	n := 0
	for _, typ := range event.Types() {
		if !wire.Keyed(typ) {
			continue
		}
		n++
		if _, key := event.OpOf(typ); strings.ContainsAny(key, ".[]") {
			t.Errorf("[K2] %s: key path %q is not a plain field name", typ, key)
		}
	}
	if n < 8 {
		t.Errorf("[K2] only %d types are keyed; the nine of P5 and the singletons were expected", n)
	}
}

// TestOpWhenFolds is row S8: identified_plan with plan_removed folds as remove,
// and session_config has no conditional op.
func TestOpWhenFolds(t *testing.T) {
	whens := event.OpWhenOf(event.TypeIdentifiedPlan)
	if len(whens) != 1 || whens[0] != (event.OpWhen{Field: "plan_removed", Op: "remove"}) {
		t.Fatalf("[S8] identified_plan's x-mcr-op-when is %v, want plan_removed to remove", whens)
	}
	if got := event.OpWhenOf(event.TypeSessionConfig); got != nil {
		t.Errorf("[S8] session_config has no x-mcr-op-when (AD107), got %v", got)
	}
	s := fold(t, "S8",
		`{"type":"identified_plan","session_id":"s","plan_id":"a","plan_kind":"markdown","plan_content":"x"}`,
		`{"type":"identified_plan","session_id":"s","plan_id":"b","plan_kind":"markdown","plan_content":"y"}`,
		`{"type":"identified_plan","session_id":"s","plan_id":"a","plan_removed":true}`,
		`{"type":"identified_plan","session_id":"s","plan_id":"zz","plan_removed":true}`)
	if _, ok := s.Get(event.TypeIdentifiedPlan, "a"); ok {
		t.Errorf("[S8] a removed plan is still in the state: %v", s)
	}
	if _, ok := s.Get(event.TypeIdentifiedPlan, "b"); !ok || s.Len() != 1 {
		t.Errorf("[S8] the other plan must stay, and a removal of an unknown plan changes nothing: %v", s)
	}
	// plan_removed false folds as the type's own op.
	s = fold(t, "S8",
		`{"type":"identified_plan","session_id":"s","plan_id":"a","plan_kind":"markdown","plan_removed":false}`)
	if s.Len() != 1 {
		t.Errorf("[S8] plan_removed false is a replace: %v", s)
	}
}

// TestUpsertKeepsWhatIsAbsent is the merge of session_mode (row S4b): an event
// with no list keeps the list, one with no current id keeps the id.
func TestUpsertKeepsWhatIsAbsent(t *testing.T) {
	s := fold(t, "K2",
		`{"type":"session_mode","session_id":"s","modes":[{"id":"a","name":"A"}],"current_mode_id":"a"}`,
		`{"type":"session_mode","session_id":"s","current_mode_id":"b"}`)
	sl, ok := s.Get(event.TypeMode, "")
	if !ok {
		t.Fatalf("[K2] no session_mode slot: %v", s)
	}
	want := `{"current_mode_id":"b","modes":[{"id":"a","name":"A"}],"session_id":"s","type":"session_mode"}`
	if string(sl.Snap) != want {
		t.Errorf("[K2] merged session_mode\n got %s\nwant %s", sl.Snap, want)
	}
}

// TestCorpusFold is row K2 for Go: every case's events.jsonl folds to its
// state.json, byte for byte. The Dart test reads the same files. Under
// -update-corpus the files are rewritten.
func TestCorpusFold(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir)))
	if err != nil {
		t.Fatal(err)
	}
	cases := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cases++
		_, lines, err := corpus.ReadCase(repoRoot, e.Name())
		if err != nil {
			t.Fatalf("[K2] %v", err)
		}
		s, err := wire.FoldLines(lines)
		if err != nil {
			t.Errorf("[K2,S8] %s: %v", e.Name(), err)
			continue
		}
		want := append(s.Doc(), '\n')
		path := filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir), e.Name(), "state.json")
		if corpus.Updating() {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("[K2] %s has no state.json: %v (run with -update-corpus)", e.Name(), err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("[FG3,K2,S8] %s: state.json differs from the fold of events.jsonl\n got %s\nwant %s", e.Name(), got, want)
		}
	}
	if cases < 20 {
		t.Errorf("[K2] the corpus holds %d cases: it is not being read", cases)
	}
}

// TestKeyedStateMemoryBound is row X17m: past the budget the previous versions
// go first, and a current version is never dropped.
func TestKeyedStateMemoryBound(t *testing.T) {
	big := strings.Repeat("x", 200<<10)
	line := func(id string) string {
		return `{"type":"identified_plan","session_id":"s","plan_id":"` + id + `","plan_kind":"markdown","plan_content":"` + big + `"}`
	}
	s := &wire.State{}
	apply := func(seq uint64, id string) {
		t.Helper()
		if _, err := s.Apply(seq, []byte(line(id))); err != nil {
			t.Fatal(err)
		}
	}
	// Two snapshots of one key: the previous version is kept while it fits.
	apply(1, "a")
	apply(2, "a")
	if sl, _ := s.Get(event.TypeIdentifiedPlan, "a"); sl.PrevSeq != 1 || sl.Prev == nil {
		t.Fatalf("[X17m] under the budget the previous version stays: %+v", sl.PrevSeq)
	}
	// Four more keys, each updated once: 5 currents and 5 previous versions would
	// be about 2 MiB.
	for i, id := range []string{"b", "c", "d", "e"} {
		apply(uint64(3+2*i), id)
		apply(uint64(4+2*i), id)
	}
	if s.Size() > wire.KeyedStateBudgetBytes {
		t.Errorf("[X17m] the state holds %d bytes, over the %d budget, while previous versions remain", s.Size(), wire.KeyedStateBudgetBytes)
	}
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		sl, ok := s.Get(event.TypeIdentifiedPlan, id)
		if !ok || sl.Snap == nil {
			t.Errorf("[X17m] the current version of %s was dropped", id)
		}
	}
	if sl, _ := s.Get(event.TypeIdentifiedPlan, "a"); sl.Prev != nil {
		t.Errorf("[X17m] the oldest key's previous version should have gone first")
	}
	// Currents alone past the budget are all kept.
	for i := range 6 {
		apply(uint64(100+i), "k"+strconv.Itoa(i))
	}
	for i := range 6 {
		if _, ok := s.Get(event.TypeIdentifiedPlan, "k"+strconv.Itoa(i)); !ok {
			t.Errorf("[X17m] current version k%d was dropped to fit the budget", i)
		}
	}
}

// TestVersionNeverGoesDown is AD11's rule at the fold: an event at or below the
// seq its key holds changes nothing.
func TestVersionNeverGoesDown(t *testing.T) {
	s := &wire.State{}
	apply := func(seq uint64, content string) bool {
		t.Helper()
		changed, err := s.Apply(seq, []byte(`{"type":"identified_plan","session_id":"s","plan_id":"p","plan_kind":"markdown","plan_content":"`+content+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	if !apply(5, "new") {
		t.Fatal("[K2] the first event must apply")
	}
	if apply(4, "older") || apply(5, "same") {
		t.Errorf("[K2] an event at or below the held seq changed the state: %v", s)
	}
	if sl, _ := s.Get(event.TypeIdentifiedPlan, "p"); !strings.Contains(string(sl.Snap), `"new"`) || sl.Seq != 5 {
		t.Errorf("[K2] the held snapshot was replaced by an older one: %s at %d", sl.Snap, sl.Seq)
	}
}

// TestUpsertTreatsEmptyAsAbsent: an empty list and a null keep what is held.
func TestUpsertTreatsEmptyAsAbsent(t *testing.T) {
	s := fold(t, "FG2,K2",
		`{"type":"collaboration_mode","session_id":"s","collaboration_modes":[{"id":"a","name":"A"}],"current_collaboration_mode_id":"a"}`,
		`{"type":"collaboration_mode","session_id":"s","collaboration_modes":[],"current_collaboration_mode_id":null,"meta":{}}`)
	sl, _ := s.Get(event.TypeCollaboration, "")
	for _, want := range []string{`"collaboration_modes":[{"id":"a","name":"A"}]`, `"current_collaboration_mode_id":"a"`} {
		if !strings.Contains(string(sl.Snap), want) {
			t.Errorf("[FG2,FG4,K2] an empty or null field replaced what was held; missing %s in %s", want, sl.Snap)
		}
	}
	if strings.Contains(string(sl.Snap), `"meta"`) {
		t.Errorf("[FG2,FG4,K2] an empty object was merged in: %s", sl.Snap)
	}
}

// TestFoldRefusals covers what Apply, CanonicalLine, Canonical and StateFromDoc
// refuse.
func TestFoldRefusals(t *testing.T) {
	s := &wire.State{}
	for name, raw := range map[string]string{"not JSON": `{`, "not an object": `[1]`} {
		if _, err := s.Apply(1, []byte(raw)); err == nil {
			t.Errorf("[K2] Apply accepted %s", name)
		}
		if _, err := wire.CanonicalLine([]byte(raw)); err == nil {
			t.Errorf("[A1a] CanonicalLine accepted %s", name)
		}
	}
	if changed, err := s.Apply(1, []byte(`{"type":"notice","session_id":"s"}`)); changed || err != nil {
		t.Errorf("[K2] a type that is not keyed must be ignored: changed=%v err=%v", changed, err)
	}
	if _, err := wire.Canonical(3); err == nil {
		t.Error("[K2] Canonical accepted a Go int, which Decode never produces")
	}
	if _, err := wire.Canonical(json.Number("0x1")); err == nil {
		t.Error("[K2] Canonical accepted a number that is not JSON")
	}
	good := `{"type":"plan","session_id":"s"}`
	for name, doc := range map[string]string{
		"not JSON":           `{`,
		"not an object":      `[]`,
		"as_of_seq":          `{"as_of_seq":"x","entries":[]}`,
		"entry not object":   `{"as_of_seq":1,"entries":[1]}`,
		"seq not a number":   `{"as_of_seq":1,"entries":[{"type":"plan","seq":"x","event":` + good + `}]}`,
		"event not object":   `{"as_of_seq":1,"entries":[{"type":"plan","seq":1,"event":3}]}`,
		"event type differs": `{"as_of_seq":1,"entries":[{"type":"subagents","seq":1,"event":` + good + `}]}`,
		"a key twice": `{"as_of_seq":2,"entries":[{"type":"plan","seq":1,"event":` + good +
			`},{"type":"plan","seq":2,"event":` + good + `}]}`,
	} {
		if _, err := wire.StateFromDoc([]byte(doc)); err == nil {
			t.Errorf("[K7a] StateFromDoc accepted %s", name)
		}
	}
}

// TestSnapsAreObjects is the probe behind Apply's "a held snapshot is a JSON
// object" refusal: every snapshot the fold of the whole corpus holds decodes to
// an object, so that branch is the guard of an invariant, not a path.
func TestSnapsAreObjects(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir)))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		_, lines, err := corpus.ReadCase(repoRoot, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		s, err := wire.FoldLines(lines)
		if err != nil {
			t.Fatal(err)
		}
		for _, sl := range s.Slots() {
			n++
			v, err := wire.Decode(sl.Snap)
			if _, ok := v.(map[string]any); err != nil || !ok {
				t.Errorf("[K2] %s/%s: snapshot is not a JSON object: %s", e.Name(), sl.Type, sl.Snap)
			}
		}
	}
	if n < 10 {
		t.Errorf("[K2] the corpus folded to only %d slots", n)
	}
}

// TestStateDocRoundTrips is the persistence half of row K7a: a state written
// as a document reads back to the same document.
func TestStateDocRoundTrips(t *testing.T) {
	s := fold(t, "K7a",
		`{"type":"identified_plan","session_id":"s","plan_id":"a","plan_kind":"markdown","plan_content":"x"}`,
		`{"type":"plan","session_id":"s","entries":[{"content":"c","status":"pending","priority":"low"}]}`,
		`{"type":"session_mode","session_id":"s","current_mode_id":"m"}`)
	doc := s.Doc()
	back, err := wire.StateFromDoc(doc)
	if err != nil {
		t.Fatalf("[K7a] %v", err)
	}
	if !bytes.Equal(back.Doc(), doc) {
		t.Errorf("[K7a] the document changed on a round trip\n got %s\nwant %s", back.Doc(), doc)
	}
	if _, err := wire.StateFromDoc([]byte(`{"as_of_seq":1,"entries":[{"type":"assistant_message_chunk","seq":1,"event":{}}]}`)); err == nil {
		t.Errorf("[K7a] a document holding a type that is not keyed must be refused")
	}
}
