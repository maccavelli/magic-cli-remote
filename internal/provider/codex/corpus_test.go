package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// The corpus cases codex produces (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// AD53, AD58; row S6c). Each drives the real session code: the 0.167.0 wire
// capture's notifications through the provider's router, or an input built
// from the codex app-server v2 protocol's own message shapes. Coalescing is
// off, so the corpus does not depend on timing.

const codexCapture = "testdata/wire/0.167.0/frames.jsonl"

func corpusSession(t *testing.T) (*session, *permFramer) {
	t.Helper()
	s, f := permSession(t)
	zero := time.Duration(0)
	s.cfg = Config{StreamCoalesce: &zero}
	s.events = make(chan event.Event, 4096)
	s.pendingQuestions = make(map[string]pendingQuestion)
	return s, f
}

func TestCorpusMatchesProducers(t *testing.T) {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	roots := map[string]string{cwd: "<cwd>", home: "/home/<user>"}

	t.Run("capture", func(t *testing.T) {
		f, err := os.Open(codexCapture)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		s, _ := corpusSession(t)
		p := &Provider{log: silentLogger(), sessions: map[string]*session{}}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
		var frames []struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		for sc.Scan() {
			var fr struct {
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(sc.Bytes(), &fr); err != nil {
				t.Fatal(err)
			}
			if fr.Method == "" {
				continue
			}
			var ids struct {
				ThreadID string `json:"threadId"`
			}
			_ = json.Unmarshal(fr.Params, &ids)
			if ids.ThreadID != "" {
				p.sessions[ids.ThreadID] = s
			}
			frames = append(frames, fr)
		}
		for _, fr := range frames {
			p.routeNotification(fr.Method, fr.Params)
		}
		corpus.Check(t, corpus.Case{Name: "codex-0.167.0", Producer: "codex", Provenance: "capture",
			Source: "internal/provider/codex/" + codexCapture}, drainEvents(s), roots)
	})

	inputs := []struct {
		name, source string
		drive        func(t *testing.T, s *session)
	}{
		{"codex-plan", "codex app-server v2 TurnPlanUpdatedNotification (turn/plan/updated)",
			func(t *testing.T, s *session) {
				s.handleNotification("turn/plan/updated", json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","explanation":null,
					"plan":[{"step":"first step","status":"completed"},{"step":"second step","status":"inProgress"},{"step":"third step","status":"pending"}]}`))
			}},
		{"codex-permission", "codex app-server v2 CommandExecutionRequestApprovalParams (item/commandExecution/requestApproval) and its decision",
			func(t *testing.T, s *session) {
				s.handleApprovalRequest("item/commandExecution/requestApproval", json.RawMessage(`7`),
					json.RawMessage(`{"kind":"command","threadId":"thread-1","turnId":"turn-1","itemId":"item-1",
					"startedAtMs":1767225600000,"environmentId":null,"command":"ls -la"}`))
				evs := drainEvents(s)
				for _, ev := range evs {
					s.events <- ev
				}
				if err := s.RespondPermission(context.Background(), firstPermissionID(t, evs), "accept", false, "dev-1"); err != nil {
					t.Fatal(err)
				}
			}},
		{"codex-question", "codex app-server v2 ToolRequestUserInputParams (item/tool/requestUserInput) and its answer",
			func(t *testing.T, s *session) {
				s.handleUserInputRequest("item/tool/requestUserInput", json.RawMessage(`42`), json.RawMessage(`{
					"threadId":"thread-1","turnId":"turn-1","itemId":"item-1","isBlocking":true,
					"questions":[{"id":"one","header":"One","question":"Pick","options":[{"label":"A","description":"first"}]}]}`))
				evs := drainEvents(s)
				for _, ev := range evs {
					s.events <- ev
				}
				if len(evs) == 0 {
					t.Fatal("no question_request")
				}
				if err := s.RespondQuestion(context.Background(), evs[0].QuestionID, map[string][]string{"one": {"A"}}, false); err != nil {
					t.Fatal(err)
				}
			}},
		{"codex-goal", "codex app-server v2 ThreadGoalUpdatedNotification (thread/goal/updated), with its ThreadGoal (thread.rs) whole",
			func(t *testing.T, s *session) {
				s.handleNotification(methodGoalUpdated, json.RawMessage(`{"threadId":"thread-1","turnId":null,
					"goal":{"threadId":"thread-1","objective":"Ship the schema","status":"active","tokenBudget":100000,
					"tokensUsed":2500,"timeUsedSeconds":90,"createdAt":1767225600,"updatedAt":1767225690}}`))
			}},
		{"codex-collaboration", "codex app-server v2 collaborationMode/list (CollaborationModeListResponse, CollaborationModeMask)",
			func(t *testing.T, s *session) {
				s.collabSupported = true
				s.collabCatalog = collaborationCatalog{modes: []collaborationModeMask{{Name: "Plan", Mode: "plan"}, {Name: "Default", Mode: "default"}}}
				s.collabMode = "default"
				s.emitCollaboration(true)
			}},
		{"codex-capabilities", "codex app-server v2 thread/start; the capabilities codex offers (MADR 0035 D4)",
			func(t *testing.T, s *session) { s.emitCapabilities() }},
		{"codex-subagents", "codex app-server v2 ThreadItem subAgentActivity (item/started)",
			func(t *testing.T, s *session) {
				s.noteSubagentItem("subAgentActivity", json.RawMessage(`{"id":"i","type":"subAgentActivity","kind":"started",
					"agentThreadId":"t9","agentPath":"explore.md"}`))
			}},
		{"codex-approvals", "codex app-server v2 command approval under an approve-all policy (auto mode, MADR 0051 Part I)",
			func(t *testing.T, s *session) {
				s.noteAutoApproval("bash", "go test ./...")
				s.finishApprovals()
			}},
		{"codex-items", "codex app-server v2 ThreadItem commandExecution (item/started, item/commandExecution/outputDelta, item/commandExecution/terminalInteraction, item/completed)",
			func(t *testing.T, s *session) {
				s.handleNotification("item/started", json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","item":{"type":"commandExecution","id":"item-1","command":"go test ./...","cwd":"/workspace","status":"inProgress","commandActions":[]}}`))
				s.handleNotification("item/commandExecution/outputDelta", json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1","delta":"ok"}`))
				s.handleNotification("item/commandExecution/terminalInteraction", json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1","processId":"proc-1","stdin":"y\n"}`))
				s.handleNotification("item/completed", json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","completedAtMs":1,"item":{"type":"commandExecution","id":"item-1","command":"go test ./...","cwd":"/workspace","status":"completed","commandActions":[],"exitCode":0,"aggregatedOutput":"ok"}}`))
			}},
		{"codex-activity", "codex app-server v2 notifications item/reasoning/summaryTextDelta, item/mcpToolCall/progress, model/rerouted, model/verification",
			func(t *testing.T, s *session) {
				s.handleNotification("item/reasoning/summaryTextDelta", json.RawMessage(`{"threadId":"thread-1","turnId":"t","itemId":"r","summaryIndex":0,"delta":"Readable reason"}`))
				s.handleNotification("item/mcpToolCall/progress", json.RawMessage(`{"threadId":"thread-1","turnId":"t","itemId":"m","message":"Downloaded 2/4"}`))
				s.handleNotification("model/rerouted", json.RawMessage(`{"threadId":"thread-1","turnId":"t","fromModel":"a","toModel":"b","reason":"highRiskCyberActivity"}`))
				s.handleNotification("model/verification", json.RawMessage(`{"threadId":"thread-1","turnId":"t","verifications":["trustedAccessForCyber"]}`))
			}},
		{"codex-warnings", "codex app-server v2 WarningNotification (warning), and a ThreadItem of a type codex adds later that fails (item/completed)",
			func(t *testing.T, s *session) {
				p := New(Config{})
				p.sessions[s.localID] = s
				p.handleProviderNotification("warning", json.RawMessage(`{"threadId":"thread-1","message":"ordinary warning"}`))
				s.handleNotification("item/completed", json.RawMessage(`{"threadId":"thread-1","turnId":"t","completedAtMs":1,"item":{"type":"futureAction","id":"u2","status":"failed"}}`))
			}},
		{"codex-rate-limit", "codex app-server v2 AccountRateLimitsUpdatedNotification (account/rateLimits/updated)",
			func(t *testing.T, s *session) {
				p := &Provider{log: silentLogger(), sessions: map[string]*session{"thread-1": s}}
				p.routeNotification("account/rateLimits/updated", json.RawMessage(`{"rateLimits":{"primary":{"usedPercent":100,"windowDurationMins":60,"resetsAt":1}}}`))
			}},
	}
	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			s, _ := corpusSession(t)
			in.drive(t, s)
			corpus.Check(t, corpus.Case{Name: in.name, Producer: "codex", Provenance: "input", Source: in.source},
				drainEvents(s), roots)
		})
	}
}
