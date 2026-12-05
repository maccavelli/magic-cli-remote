package session

import (
	"fmt"
	"log/slog"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// keepInvalidHistory checks each event of a history.json body against the
// event union, in the Receive direction: the daemon is reading the file, and
// an open value it does not know is kept (D3)
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, D7, AD88, row
// V5). It returns events unchanged: data is never dropped for shape alone. A
// file with a failing event warns once per daemon run (AD91), naming the first
// failing seq, how many fail, and the first violation; once it has warned, a
// later load of it is not checked. The caller holds s.mu.
func (s *Store) keepInvalidHistory(id string, body []byte, events []event.Event) []event.Event {
	if _, warned := s.historyWarned[id]; warned {
		return events
	}
	v, _ := wire.Decode(body) // json.Unmarshal accepted body, so this does too
	file, _ := v.(map[string]any)
	raw, _ := file["events"].([]any)
	failing := 0
	var firstSeq any
	var first wire.Violation
	for _, e := range raw {
		vs := wire.ValidateEvent(e, wire.Receive)
		if len(vs) == 0 {
			continue
		}
		if failing == 0 {
			m, _ := e.(map[string]any) // each event decoded into event.Event, so it is an object
			firstSeq, first = m["seq"], vs[0]
		}
		failing++
	}
	if failing == 0 {
		return events
	}
	if s.historyWarned == nil {
		s.historyWarned = map[string]struct{}{}
	}
	s.historyWarned[id] = struct{}{}
	s.log.Warn("history event fails the wire schema; kept",
		slog.String("session_id", id),
		slog.String("first_seq", fmt.Sprint(firstSeq)),
		slog.Int("events", failing),
		slog.String("violation", first.String()),
	)
	return events
}
