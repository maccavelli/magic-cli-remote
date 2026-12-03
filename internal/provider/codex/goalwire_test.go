package codex

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// TestGoalReadsUpstreamThreadGoal is rows CG1 and CG2
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD61). The
// ThreadGoal is codex's own (app-server-protocol v2 thread.rs ThreadGoal):
// tokensUsed becomes token_usage, and a null tokenBudget sends no
// token_budget.
func TestGoalReadsUpstreamThreadGoal(t *testing.T) {
	goal := func(budget string) json.RawMessage {
		return json.RawMessage(`{"threadId":"thread-1","turnId":null,"goal":{"threadId":"thread-1","objective":"Ship the schema",` +
			`"status":"active","tokenBudget":` + budget + `,"tokensUsed":2500,"timeUsedSeconds":90,` +
			`"createdAt":1767225600,"updatedAt":1767225690}}`)
	}
	emitted := func(t *testing.T, params json.RawMessage) event.Event {
		t.Helper()
		s := p4Session()
		s.handleNotification(methodGoalUpdated, params)
		evs := drainEvents(s)
		if len(evs) != 1 || evs[0].Type != event.TypeGoal || evs[0].Goal == nil {
			t.Fatalf("events %+v; want one session_goal with a goal", evs)
		}
		return evs[0]
	}

	ev := emitted(t, goal("100000"))
	if ev.Goal.TokenUsage != 2500 || ev.Goal.TokenBudget != 100000 || ev.Goal.Objective != "Ship the schema" {
		t.Errorf("[CG1] goal %+v; want tokensUsed 2500 as token_usage, budget 100000", *ev.Goal)
	}

	ev = emitted(t, goal("null"))
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "token_budget") || ev.Goal.TokenUsage != 2500 {
		t.Errorf("[CG2] a null tokenBudget gave %s; want no token_budget and the usage kept", b)
	}
}
