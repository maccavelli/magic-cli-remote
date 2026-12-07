package ws

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// The version match (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// P9: AD117, AD124 to AD131). A daemon and a phone are built from one schema, and
// an auth or pair.claim that does not say so is refused before the token is
// checked or a pairing code is spent.

// hostStamp is the rev and hash this daemon holds a phone to.
func hostStamp(opt *protocol.SchemaStamp) protocol.SchemaStamp {
	if opt != nil {
		return *opt
	}
	return protocol.SchemaStamp{Rev: wire.SchemaRev, SchemaSHA256: wire.SchemaSHA256}
}

// peerStamp reads `wire` out of a request's payload on its own, so a wrong
// type inside it cannot fail the whole payload (AD127). ok is false for an
// absent, null, undecodable or invalid `wire`: an invalid one is one whose hash
// is not exactly 64 lower-case hex digits or whose rev is below 1 (AD128). None
// of those leaves a client byte in the stamp.
func peerStamp(payload json.RawMessage) (st protocol.SchemaStamp, ok bool) {
	var outer struct {
		Wire json.RawMessage `json:"wire"`
	}
	if json.Unmarshal(payload, &outer) != nil || len(outer.Wire) == 0 || bytes.Equal(outer.Wire, []byte("null")) {
		return protocol.SchemaStamp{}, false
	}
	if json.Unmarshal(outer.Wire, &st) != nil || st.Rev < 1 || !lowerHex64(st.SchemaSHA256) {
		return protocol.SchemaStamp{}, false
	}
	return st, true
}

func lowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// versionRefusal is the message of a version_mismatch refusal, or "" when the
// phone's hash is the daemon's (AD117, AD125). A phone with no usable `wire`
// reads `none` and is told to update.
func (s *Server) versionRefusal(c *client, payload json.RawMessage) string {
	st, ok := peerStamp(payload)
	if ok && st.SchemaSHA256 == s.schema.SchemaSHA256 {
		return ""
	}
	phone, side := "none", "the phone"
	if ok {
		phone = fmt.Sprintf("%d (%s)", st.Rev, st.SchemaSHA256[:8])
		switch {
		case st.Rev < s.schema.Rev:
		case st.Rev > s.schema.Rev:
			side = "the host"
		default:
			side = "both"
		}
	}
	host := fmt.Sprintf("%d (%s)", s.schema.Rev, s.schema.SchemaSHA256[:min(8, len(s.schema.SchemaSHA256))])
	// One line a minute for each (code, remote host), through the auth limiter
	// (AD133, row VM11). It carries the daemon's own values and, when the
	// phone's wire was valid, its rev and hash prefix; never the bytes of an
	// invalid one.
	s.logAuthRejection(protocol.ErrVersionMismatch, c.remoteAddr, "",
		slog.String("phone_schema", phone), slog.String("host_schema", host))
	return fmt.Sprintf("version mismatch: phone schema rev %s, host rev %s; update %s", phone, host, side)
}

// decodePairClaim decodes a pair.claim payload with `wire` set aside, so a type
// error in any other field is an error whatever the key order, and a wrong type
// inside `wire` is left to versionRefusal, which reads it on its own (AD135,
// row VM12). A payload that is not an object is an error.
func decodePairClaim(raw json.RawMessage) (protocol.PairClaimPayload, error) {
	var p protocol.PairClaimPayload
	if len(raw) == 0 {
		return p, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return p, err
	}
	// Go's struct decode matches a key to its field without regard to case, so
	// "WIRE" and "Wire" are `wire` too (AD137).
	for k := range fields {
		if strings.EqualFold(k, "wire") {
			delete(fields, k)
		}
	}
	rest, err := json.Marshal(fields)
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(rest, &p)
	return p, err
}
