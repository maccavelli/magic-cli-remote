package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// KeyedStateBudgetBytes is the most a session's keyed state may hold before it
// drops previous versions (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// AD12, row X17m). Current versions are never dropped.
const KeyedStateBudgetBytes = 1 << 20

// The ops the state folds. Which types fold, under what key and as which op is
// generated from the schema into fold_gen.go (Keyed, foldKey, foldOp, foldMerge;
// AD2, AD10, AD27); this file is the container that holds the result.
const (
	opRemove  = "remove"
	opReplace = "replace"
	opSet     = "set"
	opUpsert  = "upsert"
	// keyField is the canonical line's and a state entry's `key` member.
	keyField = "key"
	// The envelope members of an event: seq, session_id, timestamp and type.
	seqField       = "seq"
	sessionIDField = "session_id"
	timestampField = "timestamp"
	typeField      = "type"
)

// Slot is one key's entry in the keyed state: the current snapshot (the whole
// event, canonical JSON) and the seq that is its version (AD26), and the one
// previous version, the only possible delta base (AD12).
type Slot struct {
	Type    event.Type
	Key     string
	Seq     uint64
	Snap    []byte
	PrevSeq uint64
	Prev    []byte
}

// State is a session's keyed state: every keyed type's current snapshot, in
// the order each key first appeared, never evicted with the ring (AD10, row
// K8). The zero value is an empty state. It is not safe for concurrent use:
// the session manager holds its lock around it.
type State struct {
	slots []*Slot
	index map[string]*Slot
	asOf  uint64
	size  int
}

func slotID(t event.Type, key string) string { return string(t) + "\x00" + key }

// Apply folds one event into the state: raw is the event's JSON object and seq
// its version. It reports whether the state changed. An event of a type that
// is not keyed, or one at or below the version its key already holds, changes
// nothing (a keyed version never goes down, AD11).
func (s *State) Apply(seq uint64, raw []byte) (bool, error) {
	v, err := Decode(raw)
	if err != nil {
		return false, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return false, errors.New("an event is a JSON object")
	}
	typeName, _ := obj[typeField].(string)
	t := event.Type(typeName)
	if !Keyed(t) {
		return false, nil
	}
	s.Note(seq)
	op := foldOp(t, obj)
	key := foldKey(t, obj)
	id := slotID(t, key)
	held := s.index[id]
	if held != nil && seq <= held.Seq {
		return false, nil
	}
	switch op {
	case opRemove:
		if held == nil {
			return false, nil
		}
		s.drop(held)
		return true, nil
	case opReplace, opSet:
		snap, err := Canonical(obj)
		if err != nil {
			return false, err
		}
		s.put(t, key, seq, snap, held)
		return true, nil
	case opUpsert:
		var base map[string]any
		if held != nil {
			prev, err := Decode(held.Snap)
			if err != nil {
				return false, err
			}
			if base, ok = prev.(map[string]any); !ok {
				return false, errors.New("a held snapshot is a JSON object")
			}
		}
		snap, err := Canonical(foldMerge(base, obj))
		if err != nil {
			return false, err
		}
		s.put(t, key, seq, snap, held)
		return true, nil
	}
	return false, fmt.Errorf("a %s event folds as %q, which the keyed state does not hold", t, op)
}

func (s *State) put(t event.Type, key string, seq uint64, snap []byte, held *Slot) {
	if held == nil {
		if s.index == nil {
			s.index = make(map[string]*Slot)
		}
		held = &Slot{Type: t, Key: key}
		s.index[slotID(t, key)] = held
		s.slots = append(s.slots, held)
	} else {
		s.size -= len(held.Snap) + len(held.Prev)
		held.Prev, held.PrevSeq = held.Snap, held.Seq
		s.size += len(held.Prev)
	}
	held.Seq, held.Snap = seq, snap
	s.size += len(snap)
	s.enforce()
}

func (s *State) drop(sl *Slot) {
	s.size -= len(sl.Snap) + len(sl.Prev)
	delete(s.index, slotID(sl.Type, sl.Key))
	for i, o := range s.slots {
		if o == sl {
			s.slots = append(s.slots[:i], s.slots[i+1:]...)
			break
		}
	}
}

// enforce drops previous versions, oldest key first, while the state is over
// budget. A current version is never dropped (row X17m).
func (s *State) enforce() {
	for _, sl := range s.slots {
		if s.size <= KeyedStateBudgetBytes {
			return
		}
		if sl.Prev != nil {
			s.size -= len(sl.Prev)
			sl.Prev, sl.PrevSeq = nil, 0
		}
	}
}

// Note records that the session reached seq, whether or not the event at seq
// was keyed: it is the state's as_of_seq.
func (s *State) Note(seq uint64) {
	if seq > s.asOf {
		s.asOf = seq
	}
}

// AsOf is the highest seq the state has seen.
func (s *State) AsOf() uint64 {
	if s == nil {
		return 0
	}
	return s.asOf
}

// Len is the number of keys the state holds.
func (s *State) Len() int {
	if s == nil {
		return 0
	}
	return len(s.slots)
}

// Size is the bytes the state holds, current and previous snapshots together.
func (s *State) Size() int {
	if s == nil {
		return 0
	}
	return s.size
}

// Slots returns the state's entries in first-appearance order. The slots are
// copies; the snapshot bytes are shared and never changed in place.
func (s *State) Slots() []Slot {
	if s == nil {
		return nil
	}
	out := make([]Slot, len(s.slots))
	for i, sl := range s.slots {
		out[i] = *sl
	}
	return out
}

// Get returns the slot for a type and key.
func (s *State) Get(t event.Type, key string) (Slot, bool) {
	if s == nil {
		return Slot{}, false
	}
	sl, ok := s.index[slotID(t, key)]
	if !ok {
		return Slot{}, false
	}
	return *sl, true
}

// Clone returns an independent copy, for a snapshot taken under the session's
// lock and used after it is released.
func (s *State) Clone() *State {
	if s == nil {
		return &State{}
	}
	c := &State{asOf: s.asOf, size: s.size, slots: make([]*Slot, len(s.slots)), index: make(map[string]*Slot, len(s.slots))}
	for i, sl := range s.slots {
		cp := *sl
		c.slots[i] = &cp
		c.index[slotID(cp.Type, cp.Key)] = &cp
	}
	return c
}

// Doc is the state document: canonical JSON, entries in first-appearance
// order, each with its type, its key when the type has one, its seq and its
// snapshot. It is what history.json stores as `state` and what a corpus case's
// state.json holds (rows K2, K7a). Previous versions are not in it.
func (s *State) Doc() []byte {
	var b bytes.Buffer
	b.WriteString(`{"as_of_seq":`)
	b.WriteString(strconv.FormatUint(s.AsOf(), 10))
	b.WriteString(`,"entries":[`)
	for i, sl := range s.Slots() {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"event":`)
		b.Write(sl.Snap)
		if sl.Key != "" {
			b.WriteString(`,"key":`)
			writeString(&b, sl.Key)
		}
		b.WriteString(`,"seq":`)
		b.WriteString(strconv.FormatUint(sl.Seq, 10))
		b.WriteString(`,"type":`)
		writeString(&b, string(sl.Type))
		b.WriteByte('}')
	}
	b.WriteString(`]}`)
	return b.Bytes()
}

// StateFromDoc reads a state document written by Doc. It holds no previous
// versions.
func StateFromDoc(doc []byte) (*State, error) {
	v, err := Decode(doc)
	if err != nil {
		return nil, err
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("a state document is a JSON object")
	}
	s := &State{}
	asOf, err := seqOf(top["as_of_seq"])
	if err != nil {
		return nil, fmt.Errorf("as_of_seq: %w", err)
	}
	s.asOf = asOf
	entries, _ := top["entries"].([]any)
	for i, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entries/%d is not an object", i)
		}
		typ, _ := m[typeField].(string)
		key, _ := m[keyField].(string)
		seq, err := seqOf(m[seqField])
		if err != nil {
			return nil, fmt.Errorf("entries/%d/seq: %w", i, err)
		}
		snapObj, ok := m["event"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entries/%d/event is not an object", i)
		}
		if got, _ := snapObj[typeField].(string); got != typ {
			return nil, fmt.Errorf("entries/%d: the event's type is %q, the entry's %q", i, got, typ)
		}
		snap, err := Canonical(snapObj)
		if err != nil {
			return nil, fmt.Errorf("entries/%d/event: %w", i, err)
		}
		if !Keyed(event.Type(typ)) {
			return nil, fmt.Errorf("entries/%d: %q is not a keyed type", i, typ)
		}
		id := slotID(event.Type(typ), key)
		if _, dup := s.index[id]; dup {
			return nil, fmt.Errorf("entries/%d: %q key %q appears twice", i, typ, key)
		}
		if s.index == nil {
			s.index = make(map[string]*Slot)
		}
		sl := &Slot{Type: event.Type(typ), Key: key, Seq: seq, Snap: snap}
		s.index[id] = sl
		s.slots = append(s.slots, sl)
		s.size += len(snap)
	}
	return s, nil
}

func seqOf(v any) (uint64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, errors.New("not a number")
	}
	return strconv.ParseUint(n.String(), 10, 64)
}

// FoldLines folds the events of one corpus case: line i is seq i+1, since a
// corpus line carries no seq (D6, row K2).
func FoldLines(lines [][]byte) (*State, error) {
	s := &State{}
	for i, line := range lines {
		if _, err := s.Apply(uint64(i+1), line); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		s.Note(uint64(i + 1))
	}
	return s, nil
}

// canonicalHead is the envelope, in the order a canonical line writes it, then
// the key.
var canonicalHead = []string{seqField, sessionIDField, timestampField, typeField, keyField}

// CanonicalLine is one event as one canonical JSON line: the envelope (seq,
// session_id, timestamp, type), then `key` for a keyed type that has one, then
// every other field with its keys sorted. A keyed type's version is its seq:
// the line has no `ver` (AD1, AD26, row A1a).
func CanonicalLine(raw []byte) ([]byte, error) {
	v, err := Decode(raw)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("an event is a JSON object")
	}
	typeName, _ := obj[typeField].(string)
	t := event.Type(typeName)
	rest := make(map[string]any, len(obj)+1)
	for k, f := range obj {
		rest[k] = f
	}
	if Keyed(t) {
		if key := foldKey(t, obj); key != "" {
			rest[keyField] = key
		}
	}
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	emit := func(k string) error {
		f, ok := rest[k]
		if !ok {
			return nil
		}
		delete(rest, k)
		if !first {
			b.WriteByte(',')
		}
		first = false
		writeString(&b, k)
		b.WriteByte(':')
		return writeCanonical(&b, f)
	}
	for _, k := range canonicalHead {
		if err := emit(k); err != nil {
			return nil, err
		}
	}
	keys := make([]string, 0, len(rest))
	for k := range rest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := emit(k); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Canonical encodes a decoded JSON value (from Decode) in the one form both
// the daemon and the phone produce for hashing and for state documents: keys
// sorted, no insignificant whitespace, numbers as their text, and in a string
// only `"`, `\` and U+0000 to U+001F escaped (U+2028 and U+2029 and the
// HTML characters raw); invalid UTF-8 becomes U+FFFD (AD13).
func Canonical(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeCanonical(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeCanonical(b *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		writeString(b, x)
	case json.Number:
		if _, err := strconv.ParseFloat(x.String(), 64); err != nil {
			return fmt.Errorf("%q is not a JSON number", x.String())
		}
		b.WriteString(x.String())
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, k)
			b.WriteByte(':')
			if err := writeCanonical(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("a %T is not a decoded JSON value", v)
	}
	return nil
}

const hexDigits = "0123456789abcdef"

func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		i += w
		switch {
		case r == utf8.RuneError && w == 1:
			b.WriteString("\uFFFD")
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			b.WriteString(`\u00`)
			b.WriteByte(hexDigits[r>>4])
			b.WriteByte(hexDigits[r&15])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// String describes the state for a failing test.
func (s *State) String() string {
	var parts []string
	for _, sl := range s.Slots() {
		parts = append(parts, fmt.Sprintf("%s/%s@%d", sl.Type, sl.Key, sl.Seq))
	}
	return "keyed state [" + strings.Join(parts, " ") + "]"
}
