package opencode_test

// The pin and the recording it cites agree (0255-MADR-re-pin-opencode-to-2.4.4.md,
// AD5; rows P9, P10, P14), as codex's and grok's version tests hold theirs: a
// pin without its recording is a claim that nothing changed.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent/acptest"
	"github.com/maccavelli/magic-cli-remote/internal/provider/opencode"
)

// pinRecording is the recording KnownGoodVersion names.
func pinRecording() string {
	return filepath.Join("testdata", "wire", opencode.KnownGoodVersion, "frames.jsonl")
}

// recordedResult returns the first result in frames that keep accepts.
func recordedResult(t *testing.T, row string, frames []recordingFrame, what string, keep func(json.RawMessage) bool) string {
	t.Helper()
	for _, m := range frames {
		if m.Method == "" && len(m.Result) > 0 && keep(m.Result) {
			return string(m.Result)
		}
	}
	t.Fatalf("[%s] the recording holds no %s answer", row, what)
	return ""
}

func isInitialize(r json.RawMessage) bool { return bytes.Contains(r, []byte(`"agentInfo"`)) }

func isSessionNew(r json.RawMessage) bool {
	return bytes.Contains(r, []byte(`"sessionId"`)) && bytes.Contains(r, []byte(`"configOptions"`))
}

func TestKnownGoodVersionHasFixture(t *testing.T) {
	frames, err := readRecording(pinRecording())
	if err != nil {
		t.Fatalf("[P9] KnownGoodVersion is %q but its recording is unreadable: %v", opencode.KnownGoodVersion, err)
	}
	var init struct {
		AgentInfo struct {
			Version string `json:"version"`
		} `json:"agentInfo"`
	}
	if err := json.Unmarshal([]byte(recordedResult(t, "P9", frames, "initialize", isInitialize)), &init); err != nil {
		t.Fatalf("[P9] %v", err)
	}
	if init.AgentInfo.Version != opencode.KnownGoodVersion {
		t.Errorf("[P9] the recording's initialize names %q but KnownGoodVersion is %q: the pin cites another engine",
			init.AgentInfo.Version, opencode.KnownGoodVersion)
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(pinRecording()), "meta.json"))
	if err != nil {
		t.Fatalf("[P10] %v", err)
	}
	var meta struct {
		Provider string `json:"provider"`
		Version  string `json:"version"`
		Source   string `json:"source"`
		Frames   int    `json:"frames"`
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		t.Fatalf("[P10] meta.json: %v", err)
	}
	if meta.Provider != "opencode" || meta.Version != opencode.KnownGoodVersion || meta.Frames != len(frames) ||
		!strings.Contains(meta.Source, "capture_opencode_test.go") {
		t.Errorf("[P10] meta = %+v with %d frames on disk; want opencode %s, the count, and the capture test as its source",
			meta, len(frames), opencode.KnownGoodVersion)
	}
}

// logBuffer is a goroutine-safe log sink.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func TestEngineVersionAtThePinLogsInfo(t *testing.T) {
	// The pin and its recording disagreeing is P9's case too: this test reads
	// the recording the pin names (0255 PLAN, the P9/P14 overlap).
	frames, err := readRecording(pinRecording())
	if err != nil {
		t.Fatalf("[P14,P9] the pin's recording: %v", err)
	}
	logs := &logBuffer{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	var sess struct {
		SessionID string `json:"sessionId"`
	}
	sessionNew := recordedResult(t, "P14", frames, "session/new", isSessionNew)
	if err := json.Unmarshal([]byte(sessionNew), &sess); err != nil || sess.SessionID == "" {
		t.Fatalf("[P14] session/new answer: %v", err)
	}
	acptest.Start(t, opencode.NewACPWithLogger(acpagent.Config{}, log), acptest.Options{
		SessionID: "agent-1",
		Replies: map[string]string{
			"initialize":  recordedResult(t, "P14", frames, "initialize", isInitialize),
			"session/new": strings.Replace(sessionNew, sess.SessionID, "agent-1", 1),
		},
	})
	got := logs.String()
	if strings.Contains(got, "engine version differs from known-good pin") {
		t.Errorf("[P14,P9] the recording's engine is not the Spec's pin: %s", got)
	}
	if !strings.Contains(got, `msg="engine version"`) {
		t.Errorf("[P14] no engine version info line: %s", got)
	}
}
