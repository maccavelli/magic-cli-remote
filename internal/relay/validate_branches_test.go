package relay

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// TestCheckFrameBranches covers the cases the server tests cannot reach: a frame
// that is not JSON, one with no payload, a null payload and a type that is not
// a string, and that every def the maps name exists (rows RL2, RL8).
func TestCheckFrameBranches(t *testing.T) {
	if vs := CheckInbound([]byte("not json")); len(vs) != 1 || !strings.HasPrefix(vs[0].Rule, "not one JSON value") {
		t.Errorf("[RL2] a frame that is not JSON gave %v, want one violation", vs)
	}
	if vs := CheckInbound([]byte(`{"v":1,"type":"join"}`)); len(vs) != 0 {
		t.Errorf("[RL2] a join with no payload gave %v: the handler refuses it by host_id", vs)
	}
	if vs := CheckInbound([]byte(`{"v":1,"type":"join","payload":null}`)); len(vs) != 0 {
		t.Errorf("[RL2] a join with a null payload gave %v", vs)
	}
	vs := CheckInbound([]byte(`{"v":1,"type":5}`))
	if len(vs) != 1 || vs[0].Path != "/type" {
		t.Errorf("[RL2] a type that is not a string gave %v, want one violation at /type", vs)
	}
	for _, defs := range []map[string]string{inboundDefs, sendDefs} {
		for typ, def := range defs {
			if _, err := wire.Validate(def, map[string]any{}, wire.Send); err != nil {
				t.Errorf("[RL2] the def for %s is not in the schema: %v", typ, err)
			}
		}
	}
	if _, err := wire.Validate(envelopeDef, map[string]any{}, wire.Send); err != nil {
		t.Errorf("[RL2] the envelope def is not in the schema: %v", err)
	}
}

// TestCheckSendMarshalError covers CheckSend's marshal-error branch: an
// Envelope whose raw payload is not JSON cannot be marshalled (row RL8).
func TestCheckSendMarshalError(t *testing.T) {
	vs := CheckSend(Envelope{V: 1, Type: TypeJoin, Payload: json.RawMessage("{")})
	if len(vs) != 1 || !strings.HasPrefix(vs[0].Rule, "does not marshal") {
		t.Errorf("[RL8] an envelope that cannot marshal gave %v, want one does-not-marshal violation", vs)
	}
}

// TestRecordAndCutBranches covers record with nothing to count, countPath on a
// path with no parent, and cut at a multi-byte boundary (row RL7).
func TestRecordAndCutBranches(t *testing.T) {
	var r refusalCount
	r.record(nil, time.Unix(1, 0), "join", nil)
	if r.keys() != 0 {
		t.Errorf("[RL7] no violations counted %d keys", r.keys())
	}
	if got := countPath(wire.Violation{Path: "", Rule: ruleUnknownProperty}); got != "" {
		t.Errorf("[RL7] an unknown property at the root counted under %q", got)
	}
	// "é" is two bytes: a cut at 2 would split the second rune and must back off.
	if got := cut("aéé", 2); got != "a…" {
		t.Errorf("[RL7] cut split a rune: %q", got)
	}
	if got := cut("abc", 3); got != "abc" {
		t.Errorf("[RL7] cut changed a string at its limit: %q", got)
	}
}
