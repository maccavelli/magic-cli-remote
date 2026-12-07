package wire_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// payloadDir holds one fixture per protocol payload root (0251 MADR AD78, rows
// PL1 to PL3), written by TestPayloadFixtures under -update-corpus.
const payloadDir = "testdata/wire-payloads"

// filler builds a value of a Go type with every field set from its type and
// its schema (0251 AD78, ruled 2026-12-04): a string from the field's key, the
// first listed value of an enum, numbers from a counter (1, 2, 3 in field
// order, amended 2026-12-04, so swapped number fields show), true,
// one-element slices and maps, and non-nil pointers. One hand override, where a value must make
// sense: an event.Event inside a payload is a real `notice` frame, so the
// phone reads it as that variant and not as an unknown type (review I2).
type filler struct {
	defs map[string]any
	errs []string
	n    int
}

// next is the counter's next number.
func (f *filler) next() int {
	f.n++
	return f.n
}

var placeholderTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// zeroTime is how Go writes a zero time.Time.
const zeroTime = "0001-01-01T00:00:00Z"

// resolveNode follows a schema node's $ref within $defs.
func (f *filler) resolveNode(n map[string]any) map[string]any {
	for n != nil {
		ref, ok := n["$ref"].(string)
		if !ok {
			return n
		}
		name, field, hasField := strings.Cut(strings.TrimPrefix(ref, "#/$defs/"), "/properties/")
		def, _ := f.defs[name].(map[string]any)
		if !hasField {
			return def
		}
		props, _ := def["properties"].(map[string]any)
		n, _ = props[field].(map[string]any)
	}
	return nil
}

func (f *filler) fill(v reflect.Value, node map[string]any, key, where string) {
	node = f.resolveNode(node)
	switch {
	case v.Type() == reflect.TypeFor[time.Time]():
		v.Set(reflect.ValueOf(placeholderTime))
		return
	case v.Type() == rawType:
		v.Set(reflect.ValueOf(json.RawMessage(`{"k":"v"}`)))
		return
	case v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8:
		v.SetBytes([]byte("x"))
		return
	}
	switch v.Kind() {
	case reflect.String:
		if enum, ok := node["enum"].([]any); ok && len(enum) > 0 {
			v.SetString(fmt.Sprint(enum[0]))
		} else if node["format"] == "date-time" {
			v.SetString(corpus.Placeholder)
		} else {
			v.SetString(key)
		}
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(f.next()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(f.next()))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(f.next()))
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		f.fill(v.Elem(), node, key, where)
	case reflect.Slice:
		items, _ := node["items"].(map[string]any)
		s := reflect.MakeSlice(v.Type(), 1, 1)
		f.fill(s.Index(0), items, key, where+"[0]")
		v.Set(s)
	case reflect.Map:
		vals, _ := node["additionalProperties"].(map[string]any)
		m := reflect.MakeMapWithSize(v.Type(), 1)
		e := reflect.New(v.Type().Elem()).Elem()
		f.fill(e, vals, key, where+"[k]")
		m.SetMapIndex(reflect.ValueOf("k").Convert(v.Type().Key()), e)
		v.Set(m)
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[event.Event]() {
			v.Set(reflect.ValueOf(event.Event{
				Type: event.TypeNotice, SessionID: "session_id", Timestamp: placeholderTime, Seq: 1, Text: "text",
			}))
			return
		}
		props, _ := node["properties"].(map[string]any)
		for i := range v.NumField() {
			sf := v.Type().Field(i)
			k, ok := jsonKey(sf)
			if !ok {
				continue
			}
			p, _ := props[k].(map[string]any)
			if p == nil {
				f.errs = append(f.errs, where+"."+k+": no schema property")
				continue
			}
			f.fill(v.Field(i), p, k, where+"."+k)
		}
	default:
		f.errs = append(f.errs, fmt.Sprintf("%s: the filler has no value for a %s", where, v.Kind()))
	}
}

type payloadFixture struct {
	def  string
	path string
	b    []byte
	zero bool // the root's zero value, testdata/wire-payloads/zero/ (AD78 as amended)
}

// payloadFixtures builds each protocol payload root and marshals it.
func payloadFixtures(t *testing.T) []payloadFixture {
	t.Helper()
	f := &filler{defs: defsOf(t, loadSchema(t))}
	var out []payloadFixture
	for _, r := range slices.Concat(protocolRoots, relayRoots) {
		rt := reflect.TypeOf(r)
		name := defName(rt)
		if !strings.HasSuffix(name, "Payload") {
			continue
		}
		def, _ := f.defs[name].(map[string]any)
		v := reflect.New(rt).Elem()
		f.fill(v, def, "", name)
		b, err := json.Marshal(v.Interface())
		if err != nil {
			t.Fatalf("[PL1] %s: %v", name, err)
		}
		out = append(out, payloadFixture{name, filepath.Join(repoRoot, payloadDir, name+".json"), append(b, '\n'), false})
		z, err := json.Marshal(reflect.New(rt).Elem().Interface())
		if err != nil {
			t.Fatalf("[PL1] %s zero: %v", name, err)
		}
		out = append(out, payloadFixture{name, filepath.Join(repoRoot, payloadDir, "zero", name+".json"), append(z, '\n'), true})
	}
	for _, e := range f.errs {
		t.Errorf("[PL1] %s", e)
	}
	return out
}

// TestPayloadFixtures is row PL1: every protocol payload root has a fixture
// equal to what Go marshals now, and each validates on send.
func TestPayloadFixtures(t *testing.T) {
	fixtures := payloadFixtures(t)
	if len(fixtures) != 2*89 {
		t.Errorf("[PL1] %d payload fixtures; the record counts 89 roots (84 protocol, 5 relay), each filled and zero", len(fixtures))
	}
	want := map[string]bool{}
	for _, fx := range fixtures {
		rel, _ := filepath.Rel(filepath.Join(repoRoot, payloadDir), fx.path)
		want[filepath.ToSlash(rel)] = true
		if corpus.Updating() {
			if err := os.MkdirAll(filepath.Dir(fx.path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fx.path, fx.b, 0o644); err != nil {
				t.Fatal(err)
			}
		} else if got, err := os.ReadFile(fx.path); err != nil {
			t.Errorf("[PL1] %s: %v; run go test ./internal/wire/ -run TestPayloadFixtures -update-corpus", fx.def, err)
		} else if !bytes.Equal(got, fx.b) {
			t.Errorf("[PL1] %s.json differs from what Go marshals now; rerun with -update-corpus", fx.def)
		}
		if fx.zero {
			continue // a zero value can hold an empty enum; only the filled set validates on send
		}
		var decoded any
		if err := json.Unmarshal(fx.b, &decoded); err != nil {
			t.Fatalf("[PL1] %s: %v", fx.def, err)
		}
		violations, err := wire.Validate(fx.def, decoded, wire.Send)
		if err != nil {
			t.Errorf("[PL1] %s: %v", fx.def, err)
		}
		for _, v := range violations {
			t.Errorf("[PL1] %s violates the schema on send: %s", fx.def, v)
		}
	}
	files, _ := filepath.Glob(filepath.Join(repoRoot, payloadDir, "*.json"))
	zeros, _ := filepath.Glob(filepath.Join(repoRoot, payloadDir, "zero", "*.json"))
	for _, f := range append(files, zeros...) {
		rel, _ := filepath.Rel(filepath.Join(repoRoot, payloadDir), f)
		if !want[filepath.ToSlash(rel)] {
			t.Errorf("[PL1] %s names no payload root", rel)
		}
	}
}

// TestPayloadFixturesScrubbed is row PL2: no payload fixture holds a home
// path, a temporary path, a real id or a real time.
func TestPayloadFixturesScrubbed(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot, payloadDir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("[PL2] no payload fixtures: %v", err)
	}
	zeros, _ := filepath.Glob(filepath.Join(repoRoot, payloadDir, "zero", "*.json"))
	files = append(files, zeros...)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(b))
		for _, leak := range corpus.Leaks([]byte(text)) {
			if leak == "time "+zeroTime {
				continue // Go's zero time.Time, in the zero set: no real time
			}
			t.Errorf("[PL2] %s: %s", filepath.Base(f), leak)
		}
	}
}

// TestPayloadFixturesSetEveryField is row PL3: walked with its def, each
// fixture holds every property of every object, none null, so the filler
// leaves no field untested.
func TestPayloadFixturesSetEveryField(t *testing.T) {
	f := &filler{defs: defsOf(t, loadSchema(t))}
	for _, fx := range payloadFixtures(t) {
		if fx.zero {
			continue // the zero set holds nulls and empties on purpose
		}
		var decoded any
		if err := json.Unmarshal(fx.b, &decoded); err != nil {
			t.Fatal(err)
		}
		def, _ := f.defs[fx.def].(map[string]any)
		for _, miss := range f.unset(def, decoded, fx.def) {
			t.Errorf("[PL3] %s", miss)
		}
	}
}

// unset lists the schema properties v leaves out or null, walking objects,
// arrays and maps.
func (f *filler) unset(node map[string]any, v any, where string) []string {
	node = f.resolveNode(node)
	if node == nil || node["x-mcr-raw"] == true {
		return nil
	}
	// An event inside a payload is a real variant, not every field of
	// event.Event; the wire corpus checks events (S6), so PL3 skips them.
	if ev, ok := f.defs["event.Event"].(map[string]any); ok && reflect.ValueOf(node).Pointer() == reflect.ValueOf(ev).Pointer() {
		return nil
	}
	if v == nil {
		return []string{where + " is null"}
	}
	var out []string
	switch x := v.(type) {
	case map[string]any:
		if props, ok := node["properties"].(map[string]any); ok {
			for _, k := range slices.Sorted(func(yield func(string) bool) {
				for k := range props {
					if !yield(k) {
						return
					}
				}
			}) {
				val, present := x[k]
				if !present {
					out = append(out, where+"."+k+" is unset")
					continue
				}
				p, _ := props[k].(map[string]any)
				out = append(out, f.unset(p, val, where+"."+k)...)
			}
		} else if vals, ok := node["additionalProperties"].(map[string]any); ok {
			if len(x) == 0 {
				out = append(out, where+" is an empty map")
			}
			for k, val := range x {
				out = append(out, f.unset(vals, val, where+"["+k+"]")...)
			}
		}
	case []any:
		if len(x) == 0 {
			out = append(out, where+" is an empty list")
		}
		items, _ := node["items"].(map[string]any)
		for i, e := range x {
			out = append(out, f.unset(items, e, fmt.Sprintf("%s[%d]", where, i))...)
		}
	}
	return out
}
