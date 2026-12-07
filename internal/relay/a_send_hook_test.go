package relay_test

// The send hook exits the test binary on an invalid frame (0251 P8a, row RL8),
// and the test that is running when it does is the one charged. Go runs the
// package's internal tests (package relay) before these external ones, so
// another test may be running first when a bad frame is sent. TestJoinPlaneSendsAreChecked
// sends every frame type the relay sends in one place, so it fails by itself
// whenever no earlier test has sent that frame type.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/relay"
)

// TestJoinPlaneSendsAreChecked is row RL8: a full register, join, dial and
// tunnel run, then a refusal. Every frame the relay and the host send in it
// passes through WriteEnvelope's check, which stops the run on an invalid one.
func TestJoinPlaneSendsAreChecked(t *testing.T) {
	const hostID = "devbox-1"
	const secret = "sixteen-chars-min-secret"
	cred, err := relay.ParseAllowFlag(hostID + ":" + secret)
	if err != nil {
		t.Fatal(err)
	}
	srv := relay.New(relay.Config{ListenAddr: "127.0.0.1:0", Allow: []relay.HostCredential{cred}, Limits: relay.DefaultLimits()}, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	base := "ws" + strings.TrimPrefix(ts.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	host, _, err := websocket.Dial(ctx, base+"/v1/host", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close(websocket.StatusNormalClosure, "") }()
	reg, _ := relay.NewEnvelope(relay.TypeRegister, "1", relay.RegisterPayload{HostID: hostID, Secret: secret})
	if err := relay.WriteEnvelope(ctx, host, reg); err != nil {
		t.Fatal(err)
	}
	if env, err := relay.ReadEnvelope(ctx, host); err != nil || env.Type != relay.TypeRegisterOK {
		t.Fatalf("register: %+v %v", env, err)
	}

	phone, _, err := websocket.Dial(ctx, base+"/v1/phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = phone.Close(websocket.StatusNormalClosure, "") }()
	join, _ := relay.NewEnvelope(relay.TypeJoin, "2", relay.JoinPayload{HostID: hostID})
	if err := relay.WriteEnvelope(ctx, phone, join); err != nil {
		t.Fatal(err)
	}

	dial, err := relay.ReadEnvelope(ctx, host)
	if err != nil || dial.Type != relay.TypeDial {
		t.Fatalf("dial: %+v %v", dial, err)
	}
	var sess relay.SessionPayload
	if err := relay.DecodePayload(dial, &sess); err != nil {
		t.Fatal(err)
	}
	tun, _, err := websocket.Dial(ctx, base+"/v1/tunnel", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tun.Close(websocket.StatusNormalClosure, "") }()
	tenv, _ := relay.NewEnvelope(relay.TypeTunnel, "t", relay.TunnelPayload{SessionID: sess.SessionID, HostID: hostID, Token: sess.TunnelToken})
	if err := relay.WriteEnvelope(ctx, tun, tenv); err != nil {
		t.Fatal(err)
	}
	if env, err := relay.ReadEnvelope(ctx, tun); err != nil || env.Type != relay.TypeTunnelOK {
		t.Fatalf("tunnel_ok: %+v %v", env, err)
	}
	if env, err := relay.ReadEnvelope(ctx, phone); err != nil || env.Type != relay.TypeJoinOK {
		t.Fatalf("join_ok: %+v %v", env, err)
	}

	// A refusal: an error envelope the relay sends.
	bad, _, err := websocket.Dial(ctx, base+"/v1/phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bad.Close(websocket.StatusNormalClosure, "") }()
	if err := bad.Write(ctx, websocket.MessageText, []byte(`{"v":1,"type":"join","payload":{"host_id":"nobody-here"}}`)); err != nil {
		t.Fatal(err)
	}
	if env, err := relay.ReadEnvelope(ctx, bad); err != nil || env.Type != relay.TypeError {
		t.Fatalf("refusal: %+v %v", env, err)
	}
}

// TestSendHookChecksEveryFrameType is row RL8's pure half: CheckSend accepts
// the frames the join plane sends, for each type, and names a broken one.
func TestSendHookChecksEveryFrameType(t *testing.T) {
	ok := []struct {
		typ     string
		payload any
	}{
		{relay.TypeRegister, relay.RegisterPayload{HostID: "h", Secret: "s"}},
		{relay.TypeRegisterOK, relay.SessionPayload{HostID: "h"}},
		{relay.TypeRegisterError, relay.ErrorPayload{Code: "unauthorized", Message: "m"}},
		{relay.TypeJoin, relay.JoinPayload{HostID: "h"}},
		{relay.TypeJoinOK, relay.SessionPayload{SessionID: "s"}},
		{relay.TypeJoinError, relay.ErrorPayload{Message: "m"}},
		{relay.TypeDial, relay.SessionPayload{SessionID: "s", TunnelToken: "t"}},
		{relay.TypeTunnel, relay.TunnelPayload{SessionID: "s", HostID: "h", Token: "t"}},
		{relay.TypeTunnelOK, relay.SessionPayload{SessionID: "s", HostID: "h"}},
		{relay.TypeTunnelError, relay.ErrorPayload{Message: "m"}},
		{relay.TypeError, relay.ErrorPayload{Code: "bad_payload", Message: "m", RetryAfterMS: 5000}},
	}
	for _, c := range ok {
		env, err := relay.NewEnvelope(c.typ, "id", c.payload)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range relay.CheckSend(env) {
			t.Errorf("[RL8] a valid %s frame violates the schema: %s", c.typ, v)
		}
	}
	env, _ := relay.NewEnvelope(relay.TypeJoinOK, "id", map[string]any{"session_id": "s", "probe": 1})
	vs := relay.CheckSend(env)
	if len(vs) != 1 || vs[0].Path != "/payload/probe" {
		t.Errorf("[RL8] a join_ok with an unknown key gave %v, want one violation at /payload/probe", vs)
	}
}

const sendHookChildEnv = "RELAY_SEND_HOOK_CHILD"

// TestSendHookExitsOnInvalidFrame is row RL8's enforcement: a child test
// binary writes an invalid frame and must exit with status 1, naming the
// frame; with ExpectInvalidSends it must not.
func TestSendHookExitsOnInvalidFrame(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		wantExit bool
	}{{"strict", true}, {"opted-out", false}} {
		t.Run(tc.mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestSendHookChild$", "-test.count=1")
			cmd.Env = append(os.Environ(), sendHookChildEnv+"="+tc.mode)
			out, err := cmd.CombinedOutput()
			exited := err != nil
			if exited != tc.wantExit {
				t.Fatalf("[RL8] mode %s: exit error %v, want exit=%v\n%s", tc.mode, err, tc.wantExit, out)
			}
			if tc.wantExit && !strings.Contains(string(out), "join_ok") {
				t.Errorf("[RL8] the exit does not name the frame:\n%s", out)
			}
		})
	}
}

// TestSendHookChild is the child binary's test: it does nothing unless the
// parent sets its mode.
func TestSendHookChild(t *testing.T) {
	mode := os.Getenv(sendHookChildEnv)
	if mode == "" {
		t.Skip("run only by TestSendHookExitsOnInvalidFrame")
	}
	if mode == "opted-out" {
		relay.ExpectInvalidSends(t)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
		env, _ := relay.NewEnvelope(relay.TypeJoinOK, "id", map[string]any{"session_id": "s", "probe": 1})
		_ = relay.WriteEnvelope(r.Context(), conn, env)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var env relay.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
}
