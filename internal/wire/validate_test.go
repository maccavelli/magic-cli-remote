package wire_test

import (
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

func decode(t *testing.T, s string) any {
	t.Helper()
	v, err := wire.Decode([]byte(s))
	if err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return v
}

func onlyViolation(t *testing.T, row string, got []wire.Violation, path, rule string) {
	t.Helper()
	if len(got) != 1 || got[0].Path != path || !strings.Contains(got[0].Rule, rule) {
		t.Errorf("[%s] violations %v; want exactly one at %s containing %q", row, got, path, rule)
	}
}

// Valid frames, with every field the corpus makes required (AD55).
const (
	validTool = `{"type":"tool_call","session_id":"s","agent_session_id":"a","timestamp":"2026-01-01T00:00:00Z",` +
		`"tool_id":"t1","tool_name":"bash","tool_kind":"execute","status":"pending"}`
	validPlan = `{"type":"identified_plan","session_id":"s","agent_session_id":"a","timestamp":"2026-01-01T00:00:00Z",` +
		`"plan_id":"p1","plan_kind":"markdown","plan_content":"x"}`
)

// mutate decodes a valid frame and applies change to it.
func mutate(t *testing.T, frame string, change func(m map[string]any)) any {
	t.Helper()
	v := decode(t, frame)
	change(v.(map[string]any))
	return v
}

// TestValidatorRejects is row GV2 (MADR AD52): a frame that breaks the schema
// in exactly one way yields exactly one violation naming the JSON path.
func TestValidatorRejects(t *testing.T) {
	for _, base := range []string{validTool, validPlan} {
		if got := wire.ValidateEvent(decode(t, base), wire.Send); len(got) != 0 {
			t.Fatalf("[GV2] the base frame is not valid: %v\n%s", got, base)
		}
	}
	events := []struct {
		name, base, path, rule string
		change                 func(m map[string]any)
	}{
		{"unknown property", validTool, "/bogus", "unknown property", func(m map[string]any) { m["bogus"] = "1" }},
		{"wrong type", validTool, "/session_id", "want a string", func(m map[string]any) { m["session_id"] = true }},
		{"missing required", validTool, "/session_id", "missing required", func(m map[string]any) { delete(m, "session_id") }},
		{"date-time", validTool, "/timestamp", "RFC 3339", func(m map[string]any) { m["timestamp"] = "yesterday" }},
		{"bound", validPlan, "/plan_content", "bound", func(m map[string]any) { m["plan_content"] = strings.Repeat("a", 32769) }},
	}
	for _, tc := range events {
		t.Run(tc.name, func(t *testing.T) {
			onlyViolation(t, "GV2", wire.ValidateEvent(mutate(t, tc.base, tc.change), wire.Send), tc.path, tc.rule)
		})
	}
	defs := []struct{ name, def, frame, path, rule string }{
		{"closed enum", "protocol.ErrorPayload", `{"message":"m","code":"no_such_code"}`, "/code", "enum"},
		{"base64", "provider.TerminalOutput", `{"terminal_id":"t","sequence":1,"stream":"stdout","data":"%%%"}`, "/data", "base64"},
	}
	for _, tc := range defs {
		t.Run(tc.name, func(t *testing.T) {
			got, err := wire.Validate(tc.def, decode(t, tc.frame), wire.Send)
			if err != nil {
				t.Fatalf("[GV2] %v", err)
			}
			onlyViolation(t, "GV2", got, tc.path, tc.rule)
		})
	}
}

// TestValidatorDirections is row GV3 (MADR D7, AD52, AD111): an agent-relayed
// enum's unlisted value fails on Send and passes on Receive; an unknown event
// type and a plan_kind outside its list fail in both directions.
func TestValidatorDirections(t *testing.T) {
	cases := []struct {
		name string
		v    any
		path string
		recv bool // a Receive violation is expected too
	}{
		{"open enum", mutate(t, validTool, func(m map[string]any) { m["status"] = "weird" }), "/status", false},
		{"unknown type", decode(t, `{"type":"future_event","session_id":"s"}`), "/type", true},
		{"plan_kind outside its list", mutate(t, validPlan, func(m map[string]any) { m["plan_kind"] = "file" }), "/plan_kind", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			onlyViolation(t, "GV3", wire.ValidateEvent(tc.v, wire.Send), tc.path, "")
			got := wire.ValidateEvent(tc.v, wire.Receive)
			if tc.recv {
				onlyViolation(t, "GV3", got, tc.path, "")
			} else if len(got) != 0 {
				t.Errorf("[GV3] on Receive: %v; want none", got)
			}
		})
	}
}
