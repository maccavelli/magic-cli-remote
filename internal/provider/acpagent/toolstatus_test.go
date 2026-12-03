package acpagent

import (
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// TestToolStatusMapsToTheGuideVocabulary is row TS1
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD60): every
// acp-go-sdk2 ToolCallStatus reaches the phone in the guide's tool_status
// vocabulary (docs/guides/protocol-v1.md, the tool_status table; MADR 0035
// D2), on tool_call and on tool_call_update alike. An empty status stays
// empty, and so does an unknown one, which acp-go-sdk2 decodes to empty.
func TestToolStatusMapsToTheGuideVocabulary(t *testing.T) {
	cases := []struct{ acp, want string }{
		{"pending", "pending"},
		{"in_progress", "running"},
		{"completed", "completed"},
		{"failed", "failed"},
		{"", ""},
		{"future_status", ""},
	}
	for _, tc := range cases {
		status := ""
		if tc.acp != "" {
			status = `,"status":"` + tc.acp + `"`
		}
		for _, kind := range []struct {
			update string
			typ    event.Type
		}{
			{`{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"Run"` + status + `}`, event.TypeToolCall},
			{`{"sessionUpdate":"tool_call_update","toolCallId":"call-1"` + status + `}`, event.TypeToolUpdate},
		} {
			t.Run(string(kind.typ)+"/"+tc.acp, func(t *testing.T) {
				s := corpusSession()
				deliver(t, s, kind.update)
				evs := drainAll(s)
				if len(evs) != 1 || evs[0].Type != kind.typ {
					t.Fatalf("[TS1] events %+v; want one %s", evs, kind.typ)
				}
				if evs[0].Status != tc.want {
					t.Errorf("[TS1] ACP status %q became %q; want %q", tc.acp, evs[0].Status, tc.want)
				}
			})
		}
	}
}
