package wire_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// invalidDir holds row DV2's invalid frames (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD82):
// one file per rule, each naming its def, its direction and the violations it must give.
const invalidDir = "testdata/wire-invalid"

// invalidFrame is one file of invalidDir.
type invalidFrame struct {
	Def        string          `json:"def"`
	Direction  string          `json:"direction"`
	Frame      json.RawMessage `json:"frame"`
	Violations []struct {
		Path string `json:"path"`
		Rule string `json:"rule"`
	} `json:"violations"`
}

// ruleKinds is every rule internal/wire/validate.go words, by its fixed prefix. Each must be shown by at least one
// file of invalidDir, so the Dart half is compared on every rule.
var ruleKinds = []string{
	"want an object", "want an array", "want a string", "want an integer", "want a number", "want a boolean",
	`want "`, "not one of the enum", "longer than its bound of ", "not an RFC 3339 date-time", "not base64",
	"missing required property", "unknown property", "unknown event type",
}

func readInvalidFrames(t *testing.T) map[string]invalidFrame {
	t.Helper()
	dir := filepath.Join(repoRoot, filepath.FromSlash(invalidDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("[DV2] %v", err)
	}
	out := map[string]invalidFrame{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			t.Errorf("[DV2] %s/%s: not a .json frame file", invalidDir, e.Name())
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("[DV2] %v", err)
		}
		var f invalidFrame
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			t.Errorf("[DV2] %s: %v", e.Name(), err)
			continue
		}
		out[e.Name()] = f
	}
	if len(out) < len(ruleKinds) {
		t.Fatalf("[DV2] %s holds %d frames, fewer than the %d rules: it is not being read", invalidDir, len(out),
			len(ruleKinds))
	}
	return out
}

func direction(t *testing.T, name, d string) wire.Direction {
	t.Helper()
	switch d {
	case "send":
		return wire.Send
	case "receive":
		return wire.Receive
	}
	t.Fatalf("[DV2] %s: direction %q is neither send nor receive", name, d)
	return wire.Send
}

// TestInvalidFramesViolate is row DV2's Go half. Each frame of testdata/wire-invalid/ gives exactly the violations
// its file lists, in order; every corpus line and every payload fixture gives none on send. The Dart half,
// apps/mobile/test/wire_validation_parity_test.dart, holds the Dart validators to the same files and the same
// expectations, so the two languages agree path for path and rule for rule.
func TestInvalidFramesViolate(t *testing.T) {
	shown := map[string]bool{}
	for name, f := range readInvalidFrames(t) {
		v, err := wire.Decode(f.Frame)
		if err != nil {
			t.Errorf("[DV2] %s: %v", name, err)
			continue
		}
		got, err := wire.Validate(f.Def, v, direction(t, name, f.Direction))
		if err != nil {
			t.Errorf("[DV2] %s: %v", name, err)
			continue
		}
		want := make([]wire.Violation, 0, len(f.Violations))
		for _, w := range f.Violations {
			want = append(want, wire.Violation{Path: w.Path, Rule: w.Rule})
			for _, k := range ruleKinds {
				if strings.HasPrefix(w.Rule, k) {
					shown[k] = true
				}
			}
		}
		if !slices.Equal(got, want) {
			// A Receive-direction file also holds GV3's direction rows (an unknown event type and a plan_kind
			// outside its list fail on receipt; an agent-relayed enum's unlisted value does not).
			row := "DV2"
			if f.Direction == "receive" {
				row = "DV2,GV3"
			}
			t.Errorf("[%s] %s (%s, %s): violations %v; the file lists %v", row, name, f.Def, f.Direction, got, want)
		}
	}
	for _, k := range ruleKinds {
		if !shown[k] {
			t.Errorf("[DV2] no frame in %s shows the rule %q", invalidDir, k)
		}
	}
	for _, l := range readCorpus(t, "DV2") {
		v, err := wire.Decode(l.raw)
		if err != nil {
			t.Errorf("[DV2] %s:%d: %v", l.c.Name, l.n, err)
			continue
		}
		if got := wire.ValidateEvent(v, wire.Send); len(got) != 0 {
			t.Errorf("[DV2] %s:%d: %v", l.c.Name, l.n, got)
		}
	}
	for _, sub := range []string{payloadDir, payloadDir + "/zero"} {
		dir := filepath.Join(repoRoot, filepath.FromSlash(sub))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("[DV2] %v", err)
		}
		n := 0
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatalf("[DV2] %v", err)
			}
			v, err := wire.Decode(b)
			if err != nil {
				t.Errorf("[DV2] %s/%s: %v", sub, e.Name(), err)
				continue
			}
			got, err := wire.Validate(strings.TrimSuffix(e.Name(), ".json"), v, wire.Send)
			if err != nil || len(got) != 0 {
				t.Errorf("[DV2] %s/%s: %v %v", sub, e.Name(), got, err)
			}
			n++
		}
		if n < 80 {
			t.Errorf("[DV2] %s holds %d fixtures: it is not being read", sub, n)
		}
	}
}
