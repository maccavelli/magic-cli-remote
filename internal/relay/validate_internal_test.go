package relay

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func warnLogger(b *lockedBuf) *slog.Logger {
	return slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// TestRelayRefusalCountIsBounded is row RL7: refusals are counted with AV2's
// shape and cap rule, and a frame logs at most one warning.
func TestRelayRefusalCountIsBounded(t *testing.T) {
	t.Run("[RL7] a key past the cap counts under (overflow), a held key still counts", func(t *testing.T) {
		var r refusalCount
		now := time.Unix(1000, 0)
		for i := range 300 {
			r.record(nil, now, "join", []wire.Violation{{Path: "/payload/p" + strconv.Itoa(i), Rule: "want a string"}})
		}
		if got := r.keys(); got != maxRefusalKeys {
			t.Errorf("[RL7] %d keys held, want the cap %d", got, maxRefusalKeys)
		}
		if got := r.count(overflowKey, ""); got != 300-maxRefusalKeys {
			t.Errorf("[RL7] (overflow) counted %d, want %d", got, 300-maxRefusalKeys)
		}
		r.record(nil, now, "join", []wire.Violation{{Path: "/payload/p0", Rule: "want a string"}})
		if got := r.count("join", "/payload/p0"); got != 2 {
			t.Errorf("[RL7] a held key counted %d, want 2", got)
		}
		if got := r.keys(); got != maxRefusalKeys {
			t.Errorf("[RL7] %d keys held after a held key counted, want %d", got, maxRefusalKeys)
		}
	})

	t.Run("[RL7] an unknown property counts under its parent", func(t *testing.T) {
		var r refusalCount
		now := time.Unix(1000, 0)
		r.record(nil, now, "join", []wire.Violation{{Path: "/payload/aaa", Rule: "unknown property"}})
		r.record(nil, now, "join", []wire.Violation{{Path: "/payload/bbb", Rule: "unknown property"}})
		if got := r.count("join", "/payload"); got != 2 {
			t.Errorf("[RL7] two unknown keys counted %d under their parent, want 2", got)
		}
		if got := r.keys(); got != 1 {
			t.Errorf("[RL7] %d keys held, want 1", got)
		}
	})

	t.Run("[RL7] one warning per frame, at most once a minute per key, cut and valueless", func(t *testing.T) {
		var r refusalCount
		var buf lockedBuf
		log := warnLogger(&buf)
		t0 := time.Unix(1000, 0)
		vs := []wire.Violation{
			{Path: "/payload/host_id", Rule: "want a string"},
			{Path: "/payload/secret", Rule: "want a string"},
			{Path: "/zzz", Rule: "unknown property"},
		}
		r.record(log, t0, "join", vs)
		if n := strings.Count(buf.String(), "level=WARN"); n != 1 {
			t.Fatalf("[RL7] a frame of three violations logged %d warnings, want 1:\n%s", n, buf.String())
		}
		if out := buf.String(); !strings.Contains(out, "/payload/host_id") || !strings.Contains(out, "violations=3") {
			t.Errorf("[RL7] the warning does not name the first violation and the count:\n%s", out)
		}
		r.record(log, t0.Add(10*time.Second), "join", vs[:1])
		if n := strings.Count(buf.String(), "level=WARN"); n != 1 {
			t.Errorf("[RL7] a key that logged a moment ago logged again (%d warnings)", n)
		}
		r.record(log, t0.Add(20*time.Second), "join", vs[:2])
		if n := strings.Count(buf.String(), "level=WARN"); n != 2 || !strings.Contains(buf.String(), "/payload/secret") {
			t.Errorf("[RL7] the first violation whose key had not logged was not the one logged (%d warnings):\n%s", n, buf.String())
		}
		r.record(log, t0.Add(2*time.Minute), "join", vs[:1])
		if n := strings.Count(buf.String(), "level=WARN"); n != 3 {
			t.Errorf("[RL7] a key did not log again after a minute (%d warnings)", n)
		}

		var cutBuf lockedBuf
		r.record(warnLogger(&cutBuf), t0, strings.Repeat("t", 100), []wire.Violation{{Path: "/" + strings.Repeat("p", 400), Rule: "want a string"}})
		out := cutBuf.String()
		if strings.Contains(out, strings.Repeat("t", 65)) || !strings.Contains(out, strings.Repeat("t", 64)+"…") {
			t.Errorf("[RL7] the type is not cut at 64 bytes:\n%s", out)
		}
		if strings.Contains(out, strings.Repeat("p", 256)) || !strings.Contains(out, strings.Repeat("p", 255)+"…") {
			t.Errorf("[RL7] the path is not cut at 256 bytes:\n%s", out)
		}
	})

	t.Run("[RL10] the log names the counted path, not a client's key name", func(t *testing.T) {
		var r refusalCount
		var buf lockedBuf
		const odd = "ODD-key_7f3a"
		r.record(warnLogger(&buf), time.Unix(1000, 0), "join", []wire.Violation{
			{Path: "/payload/" + odd, Rule: ruleUnknownProperty},
		})
		out := buf.String()
		if strings.Contains(out, odd) {
			t.Errorf("[RL10] a client-chosen key name reached the log:\n%s", out)
		}
		if !strings.Contains(out, "path=/payload ") {
			t.Errorf("[RL10] the log does not name the counted parent path:\n%s", out)
		}
	})

	t.Run("[RL7] the server counts a refusal and logs no value", func(t *testing.T) {
		cred, err := ParseAllowFlag("devbox-1:" + "sixteen-chars-min-secret")
		if err != nil {
			t.Fatal(err)
		}
		var buf lockedBuf
		srv := New(Config{ListenAddr: "127.0.0.1:0", Allow: []HostCredential{cred}, Limits: DefaultLimits()}, warnLogger(&buf))
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()
		base := "ws" + strings.TrimPrefix(ts.URL, "http")
		send := func(path, frame string) {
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
			_, _, _ = conn.Read(ctx)
		}
		send("/v1/phone", `{"v":1,"type":"join","payload":{"host_id":"devbox-1","extra":1}}`)
		send("/v1/phone", `{"v":1,"type":"nope","payload":{}}`)
		send("/v1/host", `{"v":1,"type":"register","payload":{"host_id":"devbox-1","secret":"sixteen-chars-min-secret","zz":"value-that-must-not-be-logged"}}`)
		if got := srv.refused.count("join", "/payload"); got != 1 {
			// [RL7,RL2]: the count is fed by the refusal, so RL2's plant (dispatch the
			// frame instead of refusing it) leaves it empty too, by design.
			t.Errorf("[RL7,RL2] join's unknown key counted %d under /payload, want 1", got)
		}
		if got := srv.refused.count(unmappedKey, "/type"); got != 1 {
			t.Errorf("[RL7,RL2] a type outside the enum counted %d under (unmapped), want 1", got)
		}
		if out := buf.String(); strings.Contains(out, "value-that-must-not-be-logged") || strings.Contains(out, "sixteen-chars-min-secret") {
			t.Errorf("[RL7] the relay's log carries a value:\n%s", out)
		}
	})
}

// TestRefusedFrameNeverReachesTheHub is row RL2's last clause: a register that
// fails the schema but would otherwise authenticate leaves no host registered.
func TestRefusedFrameNeverReachesTheHub(t *testing.T) {
	cred, err := ParseAllowFlag("devbox-1:" + "sixteen-chars-min-secret")
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Config{ListenAddr: "127.0.0.1:0", Allow: []HostCredential{cred}, Limits: DefaultLimits()}, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/v1/host", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	frame := `{"v":1,"type":"register","id":"r","payload":{"host_id":"devbox-1","secret":"sixteen-chars-min-secret","bogus":true}}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	_, _, _ = conn.Read(ctx)
	srv.hub.mu.Lock()
	n := len(srv.hub.hosts)
	srv.hub.mu.Unlock()
	if n != 0 {
		t.Errorf("[RL2] %d host(s) registered by a frame that failed validation", n)
	}
}
