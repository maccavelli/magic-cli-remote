// Package corpus writes and checks the wire corpus, testdata/wire-corpus/
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, D6, AD53,
// AD58). Each producer's tests drive the real producer, scrub what it emitted
// and call Check: with -update-corpus the case is rewritten, otherwise the
// committed bytes must equal the fresh ones. It is for tests only.
package corpus

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

var update = flag.Bool("update-corpus", false, "rewrite testdata/wire-corpus/ from the producers (0251 AD53)")

// Updating reports whether the test binary runs with -update-corpus, for the
// fixture sets outside this package that the flag also rewrites (0251 AD78).
func Updating() bool { return *update }

// Dir is the corpus directory, relative to the repository root.
const Dir = "testdata/wire-corpus"

// Placeholder is the time every scrubbed timestamp becomes.
const Placeholder = "2026-01-01T00:00:00Z"

// Case describes one corpus case: who produced it and from what.
type Case struct {
	// Name is the case's directory under Dir.
	Name string `json:"-"`
	// Producer is the package that made the frames: acpagent, codex,
	// httpagent or session.
	Producer string `json:"producer"`
	// Provenance is "capture" (a recorded wire capture drove the producer)
	// or "input" (a test-written input did, AD58).
	Provenance string `json:"provenance"`
	// Source is the capture's path, or the protocol source the input is
	// built from (an ACP spec section or SDK type, a codex app-server type).
	Source string `json:"source"`
}

// RepoRoot finds the repository root: the nearest directory above the
// working directory that holds go.mod.
func RepoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("corpus: no go.mod above the working directory")
		}
		dir = parent
	}
}

// Check scrubs events (Scrub, with roots) and writes them as c's
// events.jsonl, with c as case.json, under -update-corpus; otherwise it fails
// unless the committed files equal the fresh bytes (row S6c).
func Check(t testing.TB, c Case, events []event.Event, roots map[string]string) {
	t.Helper()
	if len(events) == 0 {
		t.Fatalf("[S6c] %s: the producer emitted nothing", c.Name)
	}
	lines, err := Lines(Scrub(events, roots))
	if err != nil {
		t.Fatalf("[S6c] %s: %v", c.Name, err)
	}
	meta, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	meta = append(meta, '\n')
	dir := filepath.Join(RepoRoot(t), filepath.FromSlash(Dir), c.Name)
	files := map[string][]byte{"events.jsonl": lines, "case.json": meta}
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, b := range files {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for _, name := range []string{"case.json", "events.jsonl"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("[S6c] %s/%s: %v; run the producer's tests with -update-corpus", c.Name, name, err)
			continue
		}
		if !bytes.Equal(got, files[name]) {
			t.Errorf("[S6c] %s/%s differs from what the producer makes now; run its tests with -update-corpus",
				c.Name, name)
		}
	}
}

// Lines encodes events one per line, as encoding/json writes event.Event.
func Lines(events []event.Event) ([]byte, error) {
	var buf bytes.Buffer
	for i := range events {
		b, err := json.Marshal(&events[i])
		if err != nil {
			return nil, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

var (
	uuidRE    = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	homeRE    = regexp.MustCompile(`/(?:Users|home)/[^/\s"<>]+`)
	tmpRE     = regexp.MustCompile(`(?:/private)?/(?:var/folders|tmp)/[^\s"<>]*`)
	winHomeRE = regexp.MustCompile(`[A-Za-z]:\\\\?Users\\\\?[^\\\s"<>]+`)
	timeRE    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`)
)

// idFields are the event fields that carry an id: each distinct value
// becomes <field>-<n>, numbered in order of first appearance.
var idFields = map[string]bool{
	"tool_id": true, "permission_id": true, "question_id": true, "plan_id": true,
	"approval_group_id": true, "compaction_id": true, "native_message_id": true,
	"native_part_id": true, "device_id": true, "terminal_id": true,
}

// fixedFields become one fixed placeholder whatever they held.
var fixedFields = map[string]string{
	"session_id": "<session>", "agent_session_id": "<agent-session>",
	"timestamp": Placeholder, "retry_at": Placeholder, "time": Placeholder,
}

type scrubber struct {
	roots []root
	ids   map[string]map[string]string
	uuids map[string]string
}

type root struct{ path, placeholder string }

// Scrub replaces every id, path and time the producers emitted with a
// deterministic placeholder (AD53, row S6s): ids by field, numbered in order
// of first appearance; roots (a session's cwd, the home directory) by their
// placeholder; any other home, temporary path or UUID by a generic one; every
// timestamp by Placeholder.
func Scrub(events []event.Event, roots map[string]string) []event.Event {
	s := &scrubber{ids: map[string]map[string]string{}, uuids: map[string]string{}}
	for p, ph := range roots {
		if p == "" {
			continue
		}
		// A root is matched as given, cleaned for this OS, and with forward
		// slashes, so a Windows path and its slash form both scrub.
		seen := map[string]bool{}
		for _, form := range []string{p, filepath.Clean(p), filepath.ToSlash(filepath.Clean(p))} {
			if !seen[form] {
				seen[form] = true
				s.roots = append(s.roots, root{form, ph})
			}
		}
	}
	sort.Slice(s.roots, func(i, j int) bool { return len(s.roots[i].path) > len(s.roots[j].path) })
	out := make([]event.Event, 0, len(events))
	for i := range events {
		b, err := json.Marshal(&events[i])
		if err != nil {
			panic(err)
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			panic(err)
		}
		b, err = json.Marshal(s.walk("", v))
		if err != nil {
			panic(err)
		}
		var ev event.Event
		if err := json.Unmarshal(b, &ev); err != nil {
			panic(err)
		}
		out = append(out, ev)
	}
	return out
}

func (s *scrubber) walk(key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			x[k] = s.walk(k, x[k])
		}
		return x
	case []any:
		for i := range x {
			x[i] = s.walk(key, x[i])
		}
		return x
	case string:
		return s.str(key, x)
	default:
		return v
	}
}

func (s *scrubber) str(key, v string) string {
	if v == "" {
		return v
	}
	if ph, ok := fixedFields[key]; ok {
		return ph
	}
	if idFields[key] {
		m := s.ids[key]
		if m == nil {
			m = map[string]string{}
			s.ids[key] = m
		}
		if ph, ok := m[v]; ok {
			return ph
		}
		ph := "<" + key + "-" + strconv.Itoa(len(m)+1) + ">"
		m[v] = ph
		return ph
	}
	for _, r := range s.roots {
		v = strings.ReplaceAll(v, r.path, r.placeholder)
	}
	v = uuidRE.ReplaceAllStringFunc(v, func(u string) string {
		if ph, ok := s.uuids[strings.ToLower(u)]; ok {
			return ph
		}
		ph := "<uuid-" + strconv.Itoa(len(s.uuids)+1) + ">"
		s.uuids[strings.ToLower(u)] = ph
		return ph
	})
	v = tmpRE.ReplaceAllString(v, "<tmp>")
	v = homeRE.ReplaceAllStringFunc(v, func(h string) string {
		if strings.HasSuffix(h, "/<user>") {
			return h
		}
		return "/home/<user>"
	})
	v = winHomeRE.ReplaceAllString(v, `C:\Users\<user>`)
	return timeRE.ReplaceAllString(v, Placeholder)
}

// Leaks returns every real-looking id, path or time left in b (row S6s).
func Leaks(b []byte) []string {
	var out []string
	text := string(b)
	for _, m := range uuidRE.FindAllString(text, -1) {
		out = append(out, "uuid "+m)
	}
	for _, m := range homeRE.FindAllString(text, -1) {
		if !strings.HasSuffix(m, "/<user>") {
			out = append(out, "home path "+m)
		}
	}
	for _, m := range tmpRE.FindAllString(text, -1) {
		out = append(out, "temporary path "+m)
	}
	for _, m := range winHomeRE.FindAllString(text, -1) {
		if !strings.Contains(m, "<user>") {
			out = append(out, "windows home "+m)
		}
	}
	for _, m := range timeRE.FindAllString(text, -1) {
		if m != Placeholder {
			out = append(out, "time "+m)
		}
	}
	return out
}

// ReadCase reads one committed case: its metadata and its lines.
func ReadCase(root, name string) (Case, [][]byte, error) {
	dir := filepath.Join(root, filepath.FromSlash(Dir), name)
	var c Case
	meta, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		return c, nil, err
	}
	if err := json.Unmarshal(meta, &c); err != nil {
		return c, nil, fmt.Errorf("%s/case.json: %w", name, err)
	}
	c.Name = name
	raw, err := os.ReadFile(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		return c, nil, err
	}
	var lines [][]byte
	for line := range bytes.SplitSeq(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
		lines = append(lines, line)
	}
	return c, lines, nil
}
