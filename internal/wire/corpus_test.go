package wire_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// The corpus's consumers (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// D6, AD53 to AD59). The producers' own tests write and check the corpus
// (row S6c); these read it.

// exempt is S6t's exemptions: none. AD59 exempted artifact while it had no
// producer; 0254-MADR-restore-or-retire-the-artifact-event.md gave it one
// (acpagent's tool images) and superseded AD59 and row S6x (0251 MADR
// Amendment U).
var exempt = map[string]string{}

// keyed are the keyed types (P5's list); each needs an acpagent or codex
// frame, or the session manager's for remote_commands (AD53, row S6t).
var keyed = []string{"plan", "identified_plan", "session_config", "available_commands", "remote_commands",
	"subagents", "approval_summary", "session_mode", "collaboration_mode"}

type line struct {
	c   corpus.Case
	n   int
	raw []byte
}

func readCorpus(t *testing.T, row string) []line {
	t.Helper()
	dir := filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("[%s] %v", row, err)
	}
	var out []line
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, lines, err := corpus.ReadCase(repoRoot, e.Name())
		if err != nil {
			t.Fatalf("[%s] %v", row, err)
		}
		for i, raw := range lines {
			out = append(out, line{c: c, n: i + 1, raw: raw})
		}
	}
	if len(out) < 100 {
		t.Fatalf("[%s] the corpus holds %d lines: it is not being read", row, len(out))
	}
	return out
}

func eventType(t *testing.T, raw []byte) string {
	t.Helper()
	var h struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return h.Type
}

// TestCorpusAndGoldensValidate is rows S6, S6v and GV1: every corpus line
// validates on Send against the event union, through the generated
// validators.
func TestCorpusAndGoldensValidate(t *testing.T) {
	for _, l := range readCorpus(t, "S6,S6v,GV1") {
		v, err := wire.Decode(l.raw)
		if err != nil {
			t.Errorf("[S6,S6v,GV1] %s:%d: %v", l.c.Name, l.n, err)
			continue
		}
		for _, viol := range wire.ValidateEvent(v, wire.Send) {
			t.Errorf("[S6,S6v,GV1] %s:%d (%s): %s", l.c.Name, l.n, eventType(t, l.raw), viol)
		}
	}
}

// TestCorpusRoundTrip is rows D5 (Go half) and D5c: each line decodes into
// event.Event and encodes back to the same bytes, and no corpus file holds a
// CR, which fails naming the file (AD57).
func TestCorpusRoundTrip(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir), "*", "events.jsonl"))
	if err != nil || len(files) < 20 {
		t.Fatalf("[D5,D5c] %d corpus files: %v", len(files), err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.IndexByte(b, '\r') >= 0 {
			t.Errorf("[D5,D5c] %s holds a CR: re-checkout (the repository keeps LF)", f)
		}
	}
	for _, l := range readCorpus(t, "D5,D5c") {
		var ev event.Event
		if err := json.Unmarshal(l.raw, &ev); err != nil {
			t.Errorf("[D5,D5c] %s:%d: %v", l.c.Name, l.n, err)
			continue
		}
		b, err := json.Marshal(&ev)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, l.raw) {
			t.Errorf("[D5,D5c] %s:%d re-encodes as\n%s\nnot\n%s", l.c.Name, l.n, b, l.raw)
		}
	}
}

// TestRequiredFromCorpus is row S6r (AD55): each variant's required list is
// exactly the fields Go never omits that every corpus frame of its type holds
// (S6r2, AD55 as amended by Amendment S).
func TestRequiredFromCorpus(t *testing.T) {
	present := map[string]map[string]int{}
	count := map[string]int{}
	for _, l := range readCorpus(t, "S6r") {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(l.raw, &m); err != nil {
			t.Fatal(err)
		}
		typ := eventType(t, l.raw)
		count[typ]++
		if present[typ] == nil {
			present[typ] = map[string]int{}
		}
		for k := range m {
			present[typ][k]++
		}
	}
	defs := defsOf(t, loadSchema(t))
	vs := variants(t, defs)
	for typ, v := range vs {
		var got []string
		if req, ok := v["required"].([]any); ok {
			for _, r := range req {
				s, _ := r.(string)
				got = append(got, s)
			}
		}
		sort.Strings(got)
		var want []string
		for k, n := range present[typ] {
			if n == count[typ] && !omittable(defs, v, k) {
				want = append(want, k)
			}
		}
		sort.Strings(want)
		if !slices.Equal(got, want) {
			t.Errorf("[S6r] $defs.%s%s required is %v; want %v, the fields Go never omits that every frame holds",
				variantPrefix, typ, got, want)
		}
	}
}

// omittable reports whether Go may leave key out of a frame of variant v: the
// property, or what it refs into event.Event, carries x-mcr-omit (AD55 as
// amended by Amendment S, row S6r2).
func omittable(defs map[string]any, v map[string]any, key string) bool {
	props, _ := v["properties"].(map[string]any)
	prop, _ := props[key].(map[string]any)
	for prop != nil {
		if _, ok := prop["x-mcr-omit"]; ok {
			return true
		}
		ref, _ := prop["$ref"].(string)
		name, field, ok := strings.Cut(strings.TrimPrefix(ref, "#/$defs/"), "/properties/")
		if !ok {
			return false
		}
		def, _ := defs[name].(map[string]any)
		dprops, _ := def["properties"].(map[string]any)
		prop, _ = dprops[field].(map[string]any)
	}
	return false
}

// TestCorpusProvenance is row S6p (AD58): every case says what drove it, and
// an input case names its protocol source.
func TestCorpusProvenance(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range readCorpus(t, "S6p") {
		if seen[l.c.Name] {
			continue
		}
		seen[l.c.Name] = true
		switch l.c.Provenance {
		case "capture", "input":
		default:
			t.Errorf("[S6p] %s: provenance %q, want capture or input", l.c.Name, l.c.Provenance)
		}
		if strings.TrimSpace(l.c.Source) == "" {
			t.Errorf("[S6p] %s: no source", l.c.Name)
		}
		if l.c.Producer == "" {
			t.Errorf("[S6p] %s: no producer", l.c.Name)
		}
	}
}

// TestCorpusCoversEveryType is rows S6t and S6x (AD58, AD59): every event
// type but the named exemptions has a frame, and each keyed type has one from
// acpagent or codex (the session manager for remote_commands).
func TestCorpusCoversEveryType(t *testing.T) {
	producers := map[string]map[string]bool{}
	for _, l := range readCorpus(t, "S6t,S6x") {
		typ := eventType(t, l.raw)
		if producers[typ] == nil {
			producers[typ] = map[string]bool{}
		}
		producers[typ][l.c.Producer] = true
	}
	if len(exempt) != 0 {
		t.Errorf("[S6t,S6x,A19] %d exemptions; 0254 MADR row A19 allows none", len(exempt))
	}
	for _, typ := range event.Types() {
		reason, isExempt := exempt[string(typ)]
		if isExempt {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("[S6t,S6x] %s is exempt without a reason", typ)
			}
			continue
		}
		if len(producers[string(typ)]) == 0 {
			t.Errorf("[S6t,S6x] no corpus frame of %s", typ)
		}
	}
	for _, typ := range keyed {
		ps := producers[typ]
		if typ == "remote_commands" {
			if !ps["session"] {
				t.Errorf("[S6t,S6x] remote_commands has no session-manager frame")
			}
			continue
		}
		if !ps["acpagent"] && !ps["codex"] {
			t.Errorf("[S6t,S6x] keyed type %s has no acpagent or codex frame", typ)
		}
	}
}

// TestCorpusScrubbed is row S6s (AD53): no corpus file holds a real id, path
// or time, and the fields the scrub owns hold its placeholders.
func TestCorpusScrubbed(t *testing.T) {
	dir := filepath.Join(repoRoot, filepath.FromSlash(corpus.Dir))
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*"))
	if err != nil || len(matches) < 20 {
		t.Fatalf("[S6s] %d corpus files: %v", len(matches), err)
	}
	for _, f := range matches {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(b))
		for _, leak := range corpus.Leaks([]byte(text)) {
			t.Errorf("[S6s] %s: %s", f, leak)
		}
	}
	for _, l := range readCorpus(t, "S6s") {
		var m map[string]any
		if err := json.Unmarshal(l.raw, &m); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"session_id": "<session>", "timestamp": corpus.Placeholder} {
			if got, ok := m[key].(string); ok && got != want {
				t.Errorf("[S6s] %s:%d: %s is %q, not the placeholder %q", l.c.Name, l.n, key, got, want)
			}
		}
	}
}
