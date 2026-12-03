package corpus

import (
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// TestScrubPlaceholders is row S6s's scrub case
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD53): each
// kind of real value becomes its placeholder, deterministically, and Leaks
// finds none in the result.
func TestScrubPlaceholders(t *testing.T) {
	evs := []event.Event{
		{Type: event.TypeToolCall, SessionID: "sess-real", AgentSessionID: "agent-real",
			Timestamp: time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC), ToolID: "call_abc",
			Text: "/work/proj/main.go /Users/alice/x /var/folders/xy/T/f 0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b at 2025-03-04T05:06:07Z"},
		{Type: event.TypeToolUpdate, SessionID: "sess-real", ToolID: "call_abc",
			Text: `C:\Users\alice\file 0F1E2D3C-4B5A-6978-8A9B-0C1D2E3F4A5B`},
		{Type: event.TypeToolUpdate, SessionID: "sess-real", ToolID: "call_def"},
	}
	out := Scrub(evs, map[string]string{"/work/proj": "<cwd>"})
	b, err := Lines(out)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(b))
	for _, want := range []string{
		`"session_id":"<session>"`, `"agent_session_id":"<agent-session>"`, `"timestamp":"` + Placeholder + `"`,
		`"tool_id":"<tool_id-1>"`, `"tool_id":"<tool_id-2>"`, "<cwd>/main.go", "/home/<user>/x", "<tmp>",
		"<uuid-1> at " + Placeholder, `C:\\Users\\<user>\\file <uuid-1>`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("[S6s] scrubbed output lacks %q:\n%s", want, text)
		}
	}
	if leaks := Leaks([]byte(text)); len(leaks) != 0 {
		t.Errorf("[S6s] the scrub left %v", leaks)
	}
	if again, _ := Lines(Scrub(evs, map[string]string{"/work/proj": "<cwd>"})); string(again) != string(b) {
		t.Error("[S6s] the scrub is not deterministic")
	}
}
