// Package wire validates frames against schema/mcremote-wire.schema.json
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD4, AD52).
// The per-definition checkers are generated into validate_gen.go by
// scripts/wiregen.py; this file holds the rules they call.
package wire

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Direction is the side a frame is checked on (MADR D7). On Send, an open
// enum must still hold a listed value and an unknown event type fails; on
// Receive, both are accepted, because a newer peer may send them.
type Direction int

const (
	// Send checks a frame this side produced.
	Send Direction = iota
	// Receive checks a frame a peer sent.
	Receive
)

// Violation is one way a frame breaks the schema: the JSON pointer of the
// value and the rule it breaks.
type Violation struct {
	Path string
	Rule string
}

func (v Violation) String() string { return v.Path + ": " + v.Rule }

type checker struct {
	dir Direction
	out []Violation
}

// Decode reads one JSON value with numbers kept as json.Number, the form the
// checkers expect, and refuses trailing data.
func Decode(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data after the JSON value")
	}
	return v, nil
}

// ValidateEvent checks one event (a decoded JSON object) against the event
// union, in direction d.
func ValidateEvent(v any, d Direction) []Violation {
	c := &checker{dir: d}
	c.d_event("", v)
	return c.out
}

// Validate checks v against the $defs entry def, in direction d.
func Validate(def string, v any, d Direction) ([]Violation, error) {
	fn, ok := defCheckers[def]
	if !ok {
		return nil, fmt.Errorf("wire: no schema definition %q", def)
	}
	c := &checker{dir: d}
	fn(c, "", v)
	return c.out, nil
}

// RequestDef returns the $defs entry a request envelope type's payload is
// checked against: x-mcr-request, generated into requestDefs (MADR AD81 and
// AD85, row RV1). The payloadless request types map to request.Empty.
func RequestDef(typ string) (string, bool) {
	d, ok := requestDefs[typ]
	return d, ok
}

// ResponseDef returns the $defs entry the daemon sends as the payload of an
// envelope type: x-mcr-response, generated into responseDefs (MADR AD86, row
// RS1).
func ResponseDef(typ string) (string, bool) {
	d, ok := responseDefs[typ]
	return d, ok
}

// RequestTypes returns every request envelope type the schema maps, sorted.
func RequestTypes() []string { return slices.Sorted(maps.Keys(requestDefs)) }

// ResponseTypes returns every envelope type the schema maps to a payload the
// daemon sends, sorted.
func ResponseTypes() []string { return slices.Sorted(maps.Keys(responseDefs)) }

func (c *checker) fail(path, rule string) {
	c.out = append(c.out, Violation{Path: path, Rule: rule})
}

// at extends a JSON pointer by one key, escaped as RFC 6901 requires.
func (c *checker) at(p, k string) string {
	return p + "/" + strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

func (c *checker) index(p string, i int) string { return p + "/" + strconv.Itoa(i) }

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (c *checker) object(p string, v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		c.fail(p, "want an object")
	}
	return m, ok
}

func (c *checker) array(p string, v any) ([]any, bool) {
	a, ok := v.([]any)
	if !ok {
		c.fail(p, "want an array")
	}
	return a, ok
}

func (c *checker) str(p string, v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		c.fail(p, "want a string")
	}
	return s, ok
}

func (c *checker) integer(p string, v any) {
	switch n := v.(type) {
	case json.Number:
		if strings.ContainsAny(string(n), ".eE") {
			c.fail(p, "want an integer")
		}
	case float64:
		if n != float64(int64(n)) {
			c.fail(p, "want an integer")
		}
	default:
		c.fail(p, "want an integer")
	}
}

func (c *checker) number(p string, v any) {
	switch v.(type) {
	case json.Number, float64:
	default:
		c.fail(p, "want a number")
	}
}

func (c *checker) boolean(p string, v any) {
	if _, ok := v.(bool); !ok {
		c.fail(p, "want a boolean")
	}
}

func (c *checker) constant(p string, v any, want string) {
	if s, ok := v.(string); !ok || s != want {
		c.fail(p, "want "+strconv.Quote(want))
	}
}

func (c *checker) enum(p, s string, open bool, values ...string) {
	if slices.Contains(values, s) || (open && c.dir == Receive) {
		return
	}
	c.fail(p, "not one of the enum")
}

func (c *checker) bound(p, s string, n int) {
	if len(s) > n {
		c.fail(p, "longer than its bound of "+strconv.Itoa(n)+" bytes")
	}
}

func (c *checker) dateTime(p, s string) {
	if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
		c.fail(p, "not an RFC 3339 date-time")
	}
}

func (c *checker) base64(p, s string) {
	if _, err := base64.StdEncoding.DecodeString(s); err != nil {
		c.fail(p, "not base64")
	}
}

func (c *checker) required(p string, m map[string]any, keys ...string) {
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			c.fail(c.at(p, k), "missing required property")
		}
	}
}

func (c *checker) unknown(p, k string) {
	c.fail(c.at(p, k), ruleUnknownProperty)
}

// unknownType reports an event type the union does not hold: a failure on
// Send, accepted on Receive (the union is open, MADR D7).
func (c *checker) unknownType(p, t string) {
	if c.dir == Send {
		c.fail(c.at(p, "type"), "unknown event type "+strconv.Quote(t))
	}
}

// either accepts the value when any alternative shape (x-mcr-legacy) passes;
// otherwise it reports the first shape's violations.
func (c *checker) either(_ string, _ any, alts ...func(*checker)) {
	var first []Violation
	for i, alt := range alts {
		sub := &checker{dir: c.dir}
		alt(sub)
		if len(sub.out) == 0 {
			return
		}
		if i == 0 {
			first = sub.out
		}
	}
	c.out = append(c.out, first...)
}
