package relay_test

import (
	"reflect"
	"testing"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/relay"
)

// TestTunnelClaimNeedsDialToken is row CX4's relay half (0251 AD113): a tunnel
// is claimed by its dial token only. TunnelPayload has no Secret, and a tunnel
// frame that carries one is refused as bad_payload (an unknown property, RL2),
// with the secret named nowhere in the answer.
func TestTunnelClaimNeedsDialToken(t *testing.T) {
	if _, has := reflect.TypeFor[relay.TunnelPayload]().FieldByName("Secret"); has {
		t.Error("[CX4] relay.TunnelPayload has a Secret field; a tunnel is claimed by its dial token only")
	}
	t.Run("[CX4] a tunnel frame carrying secret is refused", func(t *testing.T) {
		_, base := newValidatingRelay(t)
		frame := `{"v":1,"type":"tunnel","id":"t","payload":{"session_id":"s1","host_id":"devbox-1",` +
			`"token":"tok","secret":"` + validateSecret + `"}}`
		env, ep, code, reason := refusal(t, base, "/v1/tunnel", frame)
		const want = "invalid tunnel payload: /payload/secret: unknown property"
		if env.Type != relay.TypeError || ep.Code != "bad_payload" || ep.Message != want {
			t.Errorf("[CX4] got %s %q %q, want error bad_payload %q", env.Type, ep.Code, ep.Message, want)
		}
		if code != websocket.StatusPolicyViolation || reason != "bad_payload" {
			t.Errorf("[CX4] closed with %d %q, want 1008 bad_payload", code, reason)
		}
	})
}
