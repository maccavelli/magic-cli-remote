package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// The join plane's frames are checked against the schema's relay.* defs
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, P8a: AD47,
// AD119, AD120). The relay refuses an inbound frame that fails; in a test
// binary every frame the relay or the host sends is checked too.

const envelopeDef = "relay.Envelope"

// The defs several frame types share.
const (
	defSession = "relay.SessionPayload"
	defError   = "relay.ErrorPayload"
)

// inboundDefs maps each frame a peer sends the relay to the def its payload is
// checked against. Other types have only their envelope checked.
var inboundDefs = map[string]string{
	TypeRegister: "relay.RegisterPayload",
	TypeJoin:     "relay.JoinPayload",
	TypeTunnel:   "relay.TunnelPayload",
}

// sendDefs is inboundDefs plus the frames the relay sends back.
var sendDefs = map[string]string{
	TypeRegister:      "relay.RegisterPayload",
	TypeRegisterOK:    defSession,
	TypeRegisterError: defError,
	TypeJoin:          "relay.JoinPayload",
	TypeJoinOK:        defSession,
	TypeJoinError:     defError,
	TypeDial:          defSession,
	TypeTunnel:        "relay.TunnelPayload",
	TypeTunnelOK:      defSession,
	TypeTunnelError:   defError,
	TypeError:         defError,
}

// checkFrame validates one frame's text: the envelope, then its payload against
// the def defs maps its type to. Payload paths start at /payload, so they read
// as paths in the frame. It returns the frame's type when it is a string.
func checkFrame(frame []byte, defs map[string]string, dir wire.Direction) (string, []wire.Violation) {
	v, err := wire.Decode(frame)
	if err != nil {
		return "", []wire.Violation{{Path: "", Rule: "not one JSON value: " + err.Error()}}
	}
	out, err := wire.Validate(envelopeDef, v, dir)
	if err != nil {
		return "", []wire.Violation{{Path: "", Rule: err.Error()}}
	}
	m, _ := v.(map[string]any)
	typ, _ := m["type"].(string)
	def, ok := defs[typ]
	payload := m["payload"]
	if !ok || payload == nil {
		return typ, out
	}
	pv, err := wire.Validate(def, payload, dir)
	if err != nil {
		return typ, append(out, wire.Violation{Path: "/payload", Rule: err.Error()})
	}
	for _, p := range pv {
		out = append(out, wire.Violation{Path: "/payload" + p.Path, Rule: p.Rule})
	}
	return typ, out
}

// CheckInbound validates a frame a peer sent the relay (register, join or
// tunnel), as the relay does before it dispatches the frame (row RL2).
func CheckInbound(frame []byte) []wire.Violation {
	_, vs := checkFrame(frame, inboundDefs, wire.Receive)
	return vs
}

// CheckSend validates a frame about to be sent, in the Send direction (row
// RL8).
func CheckSend(env Envelope) []wire.Violation {
	b, err := json.Marshal(env)
	if err != nil {
		return []wire.Violation{{Path: "", Rule: "does not marshal: " + err.Error()}}
	}
	_, vs := checkFrame(b, sendDefs, wire.Send)
	return vs
}

// refusalMessage is the message of a refusal (AD120, case 5): the first
// violation's type, path and rule, and never a value.
func refusalMessage(typ string, v wire.Violation) string {
	return fmt.Sprintf("invalid %s payload: %s: %s", cut(typ, logTypeBytes), cut(v.Path, logPathBytes), v.Rule)
}

// invalidSendsAllowed is how many running tests opted out of the send check.
var invalidSendsAllowed atomic.Int32

// ExpectInvalidSends marks tb as a test that sends an invalid join-plane frame
// on purpose, so the send check does not stop the run (row RL8). It lasts until
// tb ends.
func ExpectInvalidSends(tb testing.TB) {
	tb.Helper()
	invalidSendsAllowed.Add(1)
	tb.Cleanup(func() { invalidSendsAllowed.Add(-1) })
}

// enforceSend stops the test binary on an invalid frame sent in a test, as
// wire's own edges do (AD84, AD93): a panic would be swallowed by net/http's
// recover on the serving goroutine.
func enforceSend(env Envelope) {
	if !testing.Testing() || invalidSendsAllowed.Load() > 0 {
		return
	}
	if vs := CheckSend(env); len(vs) > 0 {
		fmt.Fprintf(os.Stderr, "relay: a %s frame breaks the schema on send: %s; fix the sender, or call "+
			"relay.ExpectInvalidSends(t) in a test that sends it on purpose (0251 RL8)\nFAIL\n", env.Type, vs[0])
		os.Exit(1)
	}
}

const (
	maxRefusalKeys = 256
	overflowKey    = "(overflow)"
	unmappedKey    = "(unmapped)"
	logTypeBytes   = 64
	logPathBytes   = 256
	logEvery       = time.Minute

	ruleUnknownProperty = "unknown property"
)

type refusalKey struct{ typ, path string }

// refusalCount counts refused frames by type and path with the daemon's
// shape and cap (AV2, AD89, AD119): an unknown property counts under its
// parent, at most maxRefusalKeys keys are held, and a violation whose key is
// new after that counts under overflowKey. The zero value is ready.
type refusalCount struct {
	mu     sync.Mutex
	n      map[refusalKey]int64
	logged map[refusalKey]time.Time
	held   int
}

// countPath is the path a violation counts under.
func countPath(v wire.Violation) string {
	if v.Rule == ruleUnknownProperty {
		if i := strings.LastIndexByte(v.Path, '/'); i >= 0 {
			return v.Path[:i]
		}
	}
	return v.Path
}

// record counts vs, raised by one frame of typ, and logs at most one warning
// for the frame: its first violation whose key has not logged in the last
// minute. The warning names the type, the path and the rule and how many
// violations the frame held; no value is ever logged.
func (r *refusalCount) record(log *slog.Logger, now time.Time, typ string, vs []wire.Violation) {
	if len(vs) == 0 {
		return
	}
	var first *wire.Violation
	r.mu.Lock()
	if r.n == nil {
		r.n = map[refusalKey]int64{}
		r.logged = map[refusalKey]time.Time{}
	}
	for i, v := range vs {
		k := refusalKey{typ, countPath(v)}
		if _, held := r.n[k]; !held {
			if r.held >= maxRefusalKeys {
				k = refusalKey{typ: overflowKey}
			} else {
				r.held++
			}
		}
		r.n[k]++
		if first != nil {
			continue
		}
		if last, ok := r.logged[k]; !ok || now.Sub(last) >= logEvery {
			r.logged[k] = now
			first = &vs[i]
		}
	}
	r.mu.Unlock()
	if first == nil {
		return
	}
	if log == nil {
		log = slog.Default()
	}
	log.Warn("join-plane frame refused by the schema check",
		slog.String("type", cut(typ, logTypeBytes)),
		// The counted path, not the violation's: an unknown property counts under
		// its parent, so no client-chosen key name reaches the log (AD134).
		slog.String("path", cut(countPath(*first), logPathBytes)),
		slog.String("rule", first.Rule),
		slog.Int("violations", len(vs)),
	)
}

// count is how many violations were counted for typ at path.
func (r *refusalCount) count(typ, path string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n[refusalKey{typ, path}]
}

// keys is how many keys are held besides overflowKey.
func (r *refusalCount) keys() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.held
}

// cut returns s, or its first n bytes and "…" when it is longer, never
// splitting a rune.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// refuseInvalid checks the first frame a peer sent on a join-plane endpoint,
// and when it breaks the schema counts it, answers `error` bad_payload naming
// the type and the first violation's path and rule, closes 1008 and reports
// true: the frame never reaches the handler or the hub (rows RL2, RL7).
func (s *Server) refuseInvalid(ctx context.Context, conn *websocket.Conn, env Envelope, raw []byte) bool {
	typ, vs := checkFrame(raw, inboundDefs, wire.Receive)
	if len(vs) == 0 {
		return false
	}
	if _, known := inboundDefs[typ]; !known {
		typ = unmappedKey
	}
	s.refused.record(s.log, time.Now(), typ, vs)
	msg := refusalMessage(env.Type, vs[0])
	_ = writeErr(ctx, conn, env.ID, "bad_payload", msg)
	_ = conn.Close(websocket.StatusPolicyViolation, "bad_payload")
	return true
}
