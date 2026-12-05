package ws_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// rawRequest writes frame as it stands and returns the first reply that is
// not a pushed event or status.
func rawRequest(t *testing.T, w *authWS, frame string) protocol.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	for {
		got := readEnv(ctx, t, w.conn)
		if got.Type != protocol.TypeEvent && got.Type != protocol.TypeProviderAuthStatus {
			return got
		}
	}
}

// expectBadFrames marks a test that sends invalid requests on purpose (AD80):
// its violations do not fail it, and it fails if it raised none, so it keeps
// checking that its input is invalid. Call it after the test is tracked.
func expectBadFrames(t *testing.T) {
	t.Helper()
	wire.ExpectViolations(t)
	t.Cleanup(func() {
		if len(wire.Violations(t)) == 0 {
			t.Error("[TB1] a test that sends invalid frames on purpose raised no schema violation")
		}
	})
}

// chargedSince returns the inbound violations charged to t after the first n.
func chargedSince(t *testing.T, n int) []wire.Recorded {
	t.Helper()
	var out []wire.Recorded
	for _, r := range wire.Violations(t)[n:] {
		if r.Edge == wire.Inbound {
			out = append(out, r)
		}
	}
	return out
}

// TestInboundRequestValidation is rows AV1, RV1's skip rule and EN1 (AD6,
// AD85, AD88): dispatch checks each request's envelope and its payload in the
// Receive direction, counts and charges what fails, and dispatches the frame
// exactly as before.
func TestInboundRequestValidation(t *testing.T) {
	wiretest.Track(t)
	wire.ExpectViolations(t)
	w, _ := startAuthServer(t, []int{1, 2})
	defer w.close()

	// countType and countPath are the key the violation counts under, by
	// shape (AD89): an unknown key under its parent. A type with no request
	// def, counted under wire.UnmappedType, has only envelope violations, so
	// TestCountsPerEdgeTypeAndPath (internal/wire) checks that bucket apart
	// from EN1.
	for _, tc := range []struct {
		row, name, frame, wantReply string
		wantPath, wantRule, typ     string
		countType, countPath        string
	}{
		{
			row: "AV1", name: "an invalid payload is dispatched unchanged",
			frame:     `{"v":2,"type":"session.list","id":"l1","payload":{"stray":1}}`,
			wantReply: protocol.TypeSessionListResult, typ: protocol.TypeSessionList,
			wantPath: "/payload/stray", wantRule: "unknown property",
			countType: protocol.TypeSessionList, countPath: "/payload",
		},
		{
			row: "AV1", name: "a payload the handler refuses is refused as before",
			frame:     `{"v":2,"type":"session.history","id":"h1","payload":{"session_id":7}}`,
			wantReply: protocol.TypeError, typ: protocol.TypeSessionHistory,
			wantPath: "/payload/session_id", wantRule: "want a string",
			countType: protocol.TypeSessionHistory, countPath: "/payload/session_id",
		},
		{
			// An envelope field of the wrong type, which encoding/json lets
			// through as the zero value; not an unknown key, so the count's
			// shape stays AV1's (AD89).
			row: "EN1", name: "an envelope field the schema refuses",
			frame:     `{"v":2,"type":"ping","id":"p1","token":null}`,
			wantReply: protocol.TypePong, typ: protocol.TypePing,
			wantPath: "/token", wantRule: "want a string",
			countType: protocol.TypePing, countPath: "/token",
		},
		{
			row: "RV1", name: "an absent payload is not checked",
			frame:     `{"v":2,"type":"session.list","id":"l2"}`,
			wantReply: protocol.TypeSessionListResult,
		},
		{
			row: "RV1", name: "a null payload is not checked",
			frame:     `{"v":2,"type":"session.list","id":"l3","payload":null}`,
			wantReply: protocol.TypeSessionListResult,
		},
		{
			row: "RV1", name: "an empty object validates",
			frame:     `{"v":2,"type":"session.list","id":"l4","payload":{}}`,
			wantReply: protocol.TypeSessionListResult,
		},
	} {
		before := len(wire.Violations(t))
		var count int64
		if tc.wantPath != "" {
			count = wire.Count(wire.Inbound, tc.countType, tc.countPath)
		}
		reply := rawRequest(t, w, tc.frame)
		if reply.Type != tc.wantReply {
			t.Errorf("[%s] %s: reply %s, want %s (dispatch must not change)", tc.row, tc.name, reply.Type, tc.wantReply)
		}
		got := chargedSince(t, before)
		if tc.wantPath == "" {
			if len(got) != 0 {
				t.Errorf("[%s] %s: charged %v, want nothing", tc.row, tc.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Type != tc.typ || got[0].Path != tc.wantPath ||
			!strings.Contains(got[0].Rule, tc.wantRule) {
			t.Errorf("[%s] %s: charged %v, want one %s %s %q", tc.row, tc.name, got, tc.typ, tc.wantPath, tc.wantRule)
		}
		if d := wire.Count(wire.Inbound, tc.countType, tc.countPath) - count; d != 1 {
			t.Errorf("[%s] %s: the count under %s %q rose by %d, want 1", tc.row, tc.name, tc.countType, tc.countPath, d)
		}
	}
}
