package relay_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/relay"
)

// The join plane's frames are checked against the schema's relay.* defs before
// they are dispatched (0251 P8a, rows RL2 and RL4; MADR AD47, AD119, AD120).

const (
	validateHostID = "devbox-1"
	validateSecret = "sixteen-chars-min-secret"
)

func newValidatingRelay(t *testing.T) (*relay.Server, string) {
	t.Helper()
	cred, err := relay.ParseAllowFlag(validateHostID + ":" + validateSecret)
	if err != nil {
		t.Fatal(err)
	}
	srv := relay.New(relay.Config{
		ListenAddr: "127.0.0.1:0",
		Allow:      []relay.HostCredential{cred},
		Limits:     relay.DefaultLimits(),
	}, nil)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, "ws" + strings.TrimPrefix(ts.URL, "http")
}

// refusal sends one raw first frame to path and returns the error envelope the
// relay answers with and how it then closes the connection.
func refusal(t *testing.T, base, path, frame string) (relay.Envelope, relay.ErrorPayload, websocket.StatusCode, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("no answer to %s: %v", frame, err)
	}
	var env relay.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	var ep relay.ErrorPayload
	_ = relay.DecodePayload(env, &ep)
	_, _, err = conn.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		t.Fatalf("after %s the connection did not close with a status: %v", frame, err)
	}
	return env, ep, ce.Code, ce.Reason
}

// TestRelayRefusesInvalidJoinPlaneFrames is row RL2: one case per failure kind.
func TestRelayRefusesInvalidJoinPlaneFrames(t *testing.T) {
	cases := []struct {
		name, path, frame, want string
	}{
		{"an unknown key in join", "/v1/phone",
			`{"v":1,"type":"join","id":"j","payload":{"host_id":"devbox-1","extra":1}}`,
			"invalid join payload: /payload/extra: unknown property"},
		{"a wrong type in join", "/v1/phone",
			`{"v":1,"type":"join","id":"j","payload":{"host_id":5}}`,
			"invalid join payload: /payload/host_id: want a string"},
		{"a missing host_id in join", "/v1/phone",
			`{"v":1,"type":"join","id":"j","payload":{}}`,
			"invalid join payload: /payload/host_id: missing required property"},
		{"an unknown envelope key", "/v1/phone",
			`{"v":1,"type":"join","id":"j","zzz":1,"payload":{"host_id":"devbox-1"}}`,
			"invalid join payload: /zzz: unknown property"},
		{"a type outside the closed enum", "/v1/phone",
			`{"v":1,"type":"nope","id":"j","payload":{"host_id":"devbox-1"}}`,
			"invalid nope payload: /type: not one of the enum"},
		{"an unknown key in register", "/v1/host",
			`{"v":1,"type":"register","id":"r","payload":{"host_id":"devbox-1","secret":"` + validateSecret + `","bogus":true}}`,
			"invalid register payload: /payload/bogus: unknown property"},
		{"a missing host_id in tunnel", "/v1/tunnel",
			`{"v":1,"type":"tunnel","id":"t","payload":{"session_id":"s1","token":"tok"}}`,
			"invalid tunnel payload: /payload/host_id: missing required property"},
		{"a wrong type in tunnel", "/v1/tunnel",
			`{"v":1,"type":"tunnel","id":"t","payload":{"session_id":"s1","host_id":"devbox-1","token":3}}`,
			"invalid tunnel payload: /payload/token: want a string"},
	}
	for _, tc := range cases {
		t.Run("[RL2] "+tc.name, func(t *testing.T) {
			_, base := newValidatingRelay(t)
			env, ep, code, reason := refusal(t, base, tc.path, tc.frame)
			if env.Type != relay.TypeError || ep.Code != "bad_payload" || ep.Message != tc.want {
				t.Errorf("[RL2] got %s %q %q, want error bad_payload %q", env.Type, ep.Code, ep.Message, tc.want)
			}
			if code != websocket.StatusPolicyViolation || reason != "bad_payload" {
				t.Errorf("[RL2] closed with %d %q, want 1008 bad_payload", code, reason)
			}
		})
	}

	t.Run("[RL2] a register refusal never carries the secret or any value", func(t *testing.T) {
		_, base := newValidatingRelay(t)
		for _, frame := range []string{
			`{"v":1,"type":"register","id":"r","payload":{"host_id":"devbox-1","secret":12345678901234567,"bogus":"` + validateSecret + `"}}`,
			`{"v":1,"type":"register","id":"r","payload":{"host_id":"devbox-1","secret":"` + validateSecret + `","bogus":"` + validateSecret + `"}}`,
		} {
			_, ep, _, _ := refusal(t, base, "/v1/host", frame)
			if strings.Contains(ep.Message, validateSecret) || strings.Contains(ep.Message, "12345678901234567") {
				t.Errorf("[RL2] the refusal message carries a value: %q", ep.Message)
			}
			if !strings.HasPrefix(ep.Message, "invalid register payload: /payload/") {
				t.Errorf("[RL2] the refusal does not name the type and the field: %q", ep.Message)
			}
		}
	})
}

// TestRelayAcceptsTodaysJoinPlaneFrames is row RL4: the frames the current
// phone (join) and host (register, tunnel) send validate, so a failure means
// the schema or the sender is wrong. The goldens carry placeholders for the
// secret and the tunnel token.
func TestRelayAcceptsTodaysJoinPlaneFrames(t *testing.T) {
	goldens := []struct {
		file, typ string
		build     func() (relay.Envelope, error)
	}{
		{"join.json", relay.TypeJoin, nil}, // the phone builds it by hand; relay_join_parity_test.dart pins its bytes
		{"register.json", relay.TypeRegister, func() (relay.Envelope, error) {
			return relay.NewEnvelope(relay.TypeRegister, "1", relay.RegisterPayload{HostID: "HOST_ID", Secret: "SECRET"})
		}},
		{"tunnel.json", relay.TypeTunnel, func() (relay.Envelope, error) {
			return relay.NewEnvelope(relay.TypeTunnel, "t", relay.TunnelPayload{SessionID: "SESSION_ID", HostID: "HOST_ID", Token: "TUNNEL_TOKEN"})
		}},
	}
	for _, g := range goldens {
		b, err := os.ReadFile(filepath.Join("testdata", g.file))
		if err != nil {
			t.Fatalf("[RL4] %v", err)
		}
		frame := strings.TrimRight(string(b), "\n")
		for _, v := range relay.CheckInbound([]byte(frame)) {
			t.Errorf("[RL4] %s violates the schema: %s", g.file, v)
		}
		if g.build == nil {
			continue
		}
		env, err := g.build()
		if err != nil {
			t.Fatal(err)
		}
		built, _ := json.Marshal(env)
		if string(built) != frame {
			t.Errorf("[RL4] the sender builds %s, the golden %s holds %s", built, g.file, frame)
		}
	}
}
