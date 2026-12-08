package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-llmprovider-sdk/authcontract"
)

// The golden vectors of the auth contract (0246-MADR D9, rows S55 and S56),
// copied byte for byte by scripts/wiregen.py from the pinned module. The
// drift gate (make wiregen-check-go) holds the copies; these tests hold what
// the Go types do with them.
const (
	contractVectorDir  = "testdata/authcontract"
	contractForwardDir = "testdata/authcontract/forward"
)

// contractVectorType returns a new value of the type a vector's name gives.
func contractVectorType(t *testing.T, name string) any {
	t.Helper()
	switch {
	case strings.HasPrefix(name, "method-"):
		return new(authcontract.Method)
	case strings.HasPrefix(name, "step-"):
		return new(authcontract.Step)
	case strings.HasPrefix(name, "answer-"):
		return new(authcontract.Answer)
	case strings.HasPrefix(name, "failure-"):
		return new(authcontract.Failure)
	case strings.HasPrefix(name, "session-kind-"):
		return new(authcontract.SessionKind)
	}
	t.Fatalf("%s: its name gives no contract type", name)
	return nil
}

// contractVectors returns the sorted names of the .json files in dir and
// fails when there are none, so a missing copy is red, not silently green.
func contractVectors(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatalf("%s holds no vector; run make wiregen", dir)
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
	}
	slices.Sort(names)
	return names
}

func contractDecode(t *testing.T, data []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return v
}

// TestAuthContractVectorsRoundTrip is row S55's Go half: every copied vector
// decodes into the type its name gives and re-encodes to the same compact
// bytes, and answer-confirm-false.json keeps its "confirm":false.
func TestAuthContractVectorsRoundTrip(t *testing.T) {
	names := contractVectors(t, contractVectorDir)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(contractVectorDir, name))
		if err != nil {
			t.Fatal(err)
		}
		var want bytes.Buffer
		if err := json.Compact(&want, data); err != nil {
			t.Errorf("%s: not JSON: %v", name, err)
			continue
		}
		v := contractVectorType(t, name)
		if err := json.Unmarshal(data, v); err != nil {
			t.Errorf("%s: decode into %T: %v", name, v, err)
			continue
		}
		got, err := json.Marshal(v)
		if err != nil {
			t.Errorf("%s: re-encode %T: %v", name, v, err)
			continue
		}
		if !bytes.Equal(got, want.Bytes()) {
			t.Errorf("%s: re-encoded %s, want %s", name, got, want.Bytes())
		}
	}
	if !slices.Contains(names, "answer-confirm-false.json") {
		t.Fatal("answer-confirm-false.json is not among the copied vectors")
	}
	data, err := os.ReadFile(filepath.Join(contractVectorDir, "answer-confirm-false.json"))
	if err != nil {
		t.Fatal(err)
	}
	var a authcontract.Answer
	if err := json.Unmarshal(data, &a); err != nil {
		t.Fatal(err)
	}
	if a.Confirm == nil || *a.Confirm {
		t.Errorf("answer-confirm-false.json: Confirm decoded as %v, want a non-nil false", a.Confirm)
	}
	if b, err := json.Marshal(a); err != nil || !bytes.Contains(b, []byte(`"confirm":false`)) {
		t.Errorf("answer-confirm-false.json: re-encoded %s (%v), want \"confirm\":false kept", b, err)
	}
}

// TestAuthContractForwardVectors is row S56: each forward/ vector, a newer
// producer's output, decodes, keeps its unknown enum value and drops its
// unknown member, and re-encodes to everything else.
func TestAuthContractForwardVectors(t *testing.T) {
	unknownMembers := map[string][]string{"answer-unknown-field.json": {"a_future_member"}}
	unknownValues := map[string]string{ // vector -> the enum value it must keep
		"step-unknown-kind.json":         "a_future_step_kind",
		"method-unknown-completion.json": "a_future_completion",
		"session-kind-unknown.json":      "a_future_session_kind",
	}
	names := contractVectors(t, contractForwardDir)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(contractForwardDir, name))
		if err != nil {
			t.Fatal(err)
		}
		v := contractVectorType(t, name)
		if err := json.Unmarshal(data, v); err != nil {
			t.Errorf("%s: decode into %T: %v", name, v, err)
			continue
		}
		got, err := json.Marshal(v)
		if err != nil {
			t.Errorf("%s: re-encode: %v", name, err)
			continue
		}
		want := contractDecode(t, data)
		if obj, ok := want.(map[string]any); ok {
			for _, member := range unknownMembers[name] {
				if _, ok := obj[member]; !ok {
					t.Errorf("%s: no member %s; the vector is to carry it", name, member)
				}
				delete(obj, member)
			}
		}
		if g := contractDecode(t, got); !reflect.DeepEqual(g, want) {
			t.Errorf("%s: re-encoded %s, want everything but %v kept", name, got, unknownMembers[name])
		}
		if value, ok := unknownValues[name]; ok && !bytes.Contains(got, []byte(value)) {
			t.Errorf("%s: re-encoded %s lost its unknown value %q", name, got, value)
		}
	}
	for name := range unknownValues {
		if !slices.Contains(names, name) {
			t.Errorf("forward/ lacks %s", name)
		}
	}
}
