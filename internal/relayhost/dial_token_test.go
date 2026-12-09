package relayhost

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/relay"
)

// syncBuf is a log sink the host's goroutines and the test share.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestHostRefusesDialWithoutToken is row CX4's host half (0251 AD113): a dial
// that carries no tunnel_token is not answered with a tunnel, and the host logs
// once, naming the missing token. The registration secret is never offered on
// /v1/tunnel.
func TestHostRefusesDialWithoutToken(t *testing.T) {
	var tunnelHits atomic.Int32
	s3 := make(chan struct{}) // closed when /v1/tunnel is first reached: that is the dial s3, which carries a token
	var s3Once sync.Once
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/host", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close(websocket.StatusNormalClosure, "") }()
		ctx := r.Context()
		if _, err := relay.ReadEnvelope(ctx, c); err != nil {
			return
		}
		ok, _ := relay.NewEnvelope(relay.TypeRegisterOK, "1", nil)
		if err := relay.WriteEnvelope(ctx, c, ok); err != nil {
			return
		}
		// The host reads dials in order: s1 and s2 carry no token; s3 carries one, so the host
		// opens its tunnel only after it has handled s1 and s2.
		for _, p := range []relay.SessionPayload{
			{SessionID: "s1", HostID: "h1"},
			{SessionID: "s2", HostID: "h1"},
			{SessionID: "s3", HostID: "h1", TunnelToken: "tok-3"},
		} {
			dial, _ := relay.NewEnvelope(relay.TypeDial, "d-"+p.SessionID, p)
			if err := relay.WriteEnvelope(ctx, c, dial); err != nil {
				return
			}
		}
		<-ctx.Done()
	})
	mux.HandleFunc("/v1/tunnel", func(w http.ResponseWriter, r *http.Request) {
		tunnelHits.Add(1)
		s3Once.Do(func() { close(s3) })
		if c, err := websocket.Accept(w, r, nil); err == nil {
			_ = c.Close(websocket.StatusNormalClosure, "")
		}
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	var logs syncBuf
	c := New(Config{URL: ts.URL, HostID: "h1", Secret: "0123456789abcdef", LocalAddr: "127.0.0.1:1"},
		slog.New(slog.NewTextHandler(&logs, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	backoff := time.Second
	done := make(chan error, 1)
	go func() { done <- c.session(ctx, &backoff) }()

	// The first /v1/tunnel is the host's answer to s3, so s1 and s2 have been handled by then.
	select {
	case <-s3:
	case <-time.After(5 * time.Second):
		t.Fatal("[CX4] the host never opened a tunnel for the dial that carries a token")
	}
	cancel()
	<-done
	c.tunnels.Wait()

	if n := tunnelHits.Load(); n != 1 {
		t.Errorf("[CX4] /v1/tunnel was reached %d times for three dials, only one of which carries a tunnel_token, want 1", n)
	}
	out := logs.String()
	if n := strings.Count(out, "tunnel_token"); n != 1 {
		t.Errorf("[CX4] the host logged the missing token %d times for two dials without one, want once:\n%s", n, out)
	}
	if strings.Contains(out, "0123456789abcdef") {
		t.Errorf("[CX4] the log holds the registration secret:\n%s", out)
	}
}
