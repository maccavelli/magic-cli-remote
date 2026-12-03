package acpagent

import (
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	acp "github.com/maccavelli/acp-go-sdk2"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// The corpus cases acpagent produces (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// AD58; row S6c). Each drives the real session code with an input built from
// acp-go-sdk2's own types. The capture-driven case runs through a provider's
// Spec, in that provider's package, since acpagent names no provider.
// Coalescing is off (stream_coalesce_ms: 0), so every chunk is its own frame
// and the corpus does not depend on timing.

func corpusSession() *session {
	zero := time.Duration(0)
	return &session{
		localID: "local-1",
		agentID: "agent-1",
		log:     slog.New(slog.DiscardHandler),
		events:  make(chan event.Event, 4096),
		done:    make(chan struct{}),
		cfg:     Config{StreamCoalesce: &zero},
	}
}

func updateJSON(t *testing.T, u acp.SessionUpdate) string {
	t.Helper()
	b, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCorpusMatchesProducers(t *testing.T) {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	roots := map[string]string{cwd: "<cwd>", home: "/home/<user>"}

	inputs := []struct {
		name, source string
		drive        func(t *testing.T, s *session)
	}{
		{"acpagent-thought", "ACP schema SessionUpdate agent_thought_chunk (acp-go-sdk2 SessionUpdateAgentThoughtChunk)",
			func(t *testing.T, s *session) {
				deliver(t, s, `{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Reading the tests first."}}`)
			}},
		{"acpagent-plan", "ACP schema SessionUpdate plan (acp-go-sdk2 Plan, PlanEntry), then an empty plan, which clears it",
			func(t *testing.T, s *session) {
				deliver(t, s, updateJSON(t, acp.SessionUpdate{Plan: &acp.SessionUpdatePlan{Entries: []acp.PlanEntry{
					{Content: "Write the tests", Status: acp.PlanEntryStatusCompleted, Priority: acp.PlanEntryPriorityHigh},
					{Content: "Make them pass", Status: acp.PlanEntryStatusInProgress, Priority: acp.PlanEntryPriorityMedium},
				}}}))
				// An empty plan is a clear: the event carries no entries (protocol-v1.md, plan event).
				deliver(t, s, updateJSON(t, acp.SessionUpdate{Plan: &acp.SessionUpdatePlan{Entries: []acp.PlanEntry{}}}))
			}},
		{"acpagent-identified-plan", "ACP schema 1.35 SessionUpdate plan_update and plan_removed (acp-go-sdk2 SessionPlanUpdate, PlanUpdateContent, SessionUpdatePlanRemoved)",
			func(t *testing.T, s *session) {
				deliver(t, s, planFrame(t, acp.PlanUpdateContent{Items: &acp.PlanUpdateContentItems{PlanId: "p1",
					Entries: []acp.PlanEntry{{Content: "Survey", Status: acp.PlanEntryStatusPending, Priority: acp.PlanEntryPriorityLow}}}}, nil))
				deliver(t, s, planFrame(t, acp.PlanUpdateContent{Markdown: &acp.PlanUpdateContentMarkdown{PlanId: "p2",
					Content: "# Plan\n\n- [ ] one\n"}}, nil))
				deliver(t, s, removedFrame(t, "p1", nil))
			}},
		{"acpagent-agent-notice", "ACP schema SessionUpdate notice (MADR 0188 D1)",
			func(t *testing.T, s *session) {
				deliver(t, s, `{"sessionUpdate":"notice","severity":"warning","title":"Context nearly full","description":"Consider compacting."}`)
			}},
		{"acpagent-capabilities", "ACP initialize AgentCapabilities (acp-go-sdk2 AgentCapabilities, PromptCapabilities)",
			func(t *testing.T, s *session) {
				s.agentCaps = acp.AgentCapabilities{LoadSession: true, PromptCapabilities: acp.PromptCapabilities{Image: true}}
				s.emitCapabilities()
			}},
		{"acpagent-approvals", "ACP session/request_permission (acp-go-sdk2 RequestPermissionRequest, ToolCallUpdate) under auto approval",
			func(t *testing.T, s *session) {
				title := "Run tests"
				s.noteAutoApproval(acp.RequestPermissionRequest{SessionId: "agent-1",
					ToolCall: acp.ToolCallUpdate{ToolCallId: "call-1", Title: &title}})
			}},
		{"acpagent-artifact", "ACP schema tool_call_update with image content blocks (acp-go-sdk2 ToolCallUpdate, ContentBlockImage): inline data, then an https uri and no data (MADR 0254 AD1 to AD4)",
			func(t *testing.T, s *session) {
				deliver(t, s, toolUpdate("call-1", "completed", artTextBlock("Image read successfully"),
					imageBlock(pixel, "image/png", "")))
				deliver(t, s, toolUpdate("call-2", "completed", imageBlock("", "image/png", "https://example.com/shots/chart.png")))
			}},
		{"acpagent-subagents", "acpagent Host sub-agent hook (MADR 0051 Part II), fed a child session",
			func(t *testing.T, s *session) {
				s.noteSubagent("child-1", "explore", "Find the callers", event.SubagentStatusRunning)
				s.noteSubagent("child-1", "explore", "Find the callers", event.SubagentStatusCompleted)
			}},
	}
	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			s := corpusSession()
			in.drive(t, s)
			corpus.Check(t, corpus.Case{Name: in.name, Producer: "acpagent", Provenance: "input", Source: in.source},
				drainAll(s), roots)
		})
	}
}
