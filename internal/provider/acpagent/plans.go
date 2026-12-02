package acpagent

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	acp "github.com/maccavelli/acp-go-sdk2"
	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpcommon"
)

// Names this package repeats (MADR 0131, P4).
const (
	// planStatusUnknown: the status of a plan entry that names none.
	planStatusUnknown = "unknown"
)

// maxPlanContent caps a Markdown plan's text. The agent chooses its length,
// and the phone shows it collapsed (MADR 0192 D1). The bound is the schema's
// x-mcr-bound, generated into package event (0251 S5b).
const maxPlanContent = event.BoundIdentifiedPlanPlanContent

// onPlanUpdate maps an identified plan (ACP plan_update, stable since schema
// 1.35.0) onto an identified_plan event carrying its ID and shape. A Markdown
// plan's path is decoded and not carried: the plan is shown from its content
// (MADR 0249 Amendment A, AD2a). An unknown shape, the file plan type the
// stable schema dropped among them, is declined by name (MADR 0192 D1; 0249
// AD3).
func (s *session) onPlanUpdate(u *acp.SessionPlanUpdate, now time.Time) {
	ev := event.Event{Type: event.TypeIdentifiedPlan, SessionID: s.localID, Timestamp: now}
	var meta map[string]any
	switch c := u.Plan; {
	case c.Items != nil:
		ev.PlanID, ev.PlanKind, meta = string(c.Items.PlanId), event.PlanKindItems, c.Items.Meta
		ev.Entries = acpcommon.PlanEntries(c.Items.Entries)
	case c.Markdown != nil:
		ev.PlanID, ev.PlanKind, meta = string(c.Markdown.PlanId), event.PlanKindMarkdown, c.Markdown.Meta
		ev.PlanContent, ev.PlanTruncated = capPlanContent(c.Markdown.Content)
	default:
		s.declineUpdate("plan_update." + unknownPlanKind(c.Unknown))
		return
	}
	if len(u.Meta) > 0 || len(meta) > 0 {
		s.declineUpdate("plan_update._meta")
	}
	s.emit(ev)
}

// onPlanRemoved removes the one identified plan it names. It never touches
// the stable plan, which the 2026-07-21 mapping cleared (MADR 0192 D2).
func (s *session) onPlanRemoved(u *acp.SessionUpdatePlanRemoved, now time.Time) {
	if len(u.Meta) > 0 {
		s.declineUpdate("plan_removed._meta")
	}
	s.emit(event.Event{
		Type:        event.TypeIdentifiedPlan,
		SessionID:   s.localID,
		Timestamp:   now,
		PlanID:      string(u.PlanId),
		PlanRemoved: true,
	})
}

// capPlanContent bounds a Markdown plan at maxPlanContent, cutting on a rune
// boundary, and reports whether anything was lost.
func capPlanContent(s string) (string, bool) {
	if len(s) <= maxPlanContent {
		return s, false
	}
	cut := maxPlanContent
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

// unknownPlanKind names an unknown plan shape by its "type", for the decline.
func unknownPlanKind(raw json.RawMessage) string {
	var v struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Type == "" {
		return planStatusUnknown
	}
	return v.Type
}
