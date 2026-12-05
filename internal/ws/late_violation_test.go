package ws_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
	"github.com/maccavelli/magic-cli-remote/internal/ws"
)

// lateChildEnv selects the child's case in
// TestLateViolationFailsTheRunThroughServer.
const lateChildEnv = "WS_TB3_CHILD"

// TestLateViolationFailsTheRunThroughServer is row TB3 (AD90) on the two
// edges that recover panics: the WebSocket read loop (net/http's recover) and
// a dispatchAsync handler (the server's own). A violation charged to a test
// that has ended still prints its test and violation and exits the test
// binary with status 1. Each case runs in a child process, because the exit
// ends the process; a child that gets past the violation returns and passes,
// which fails this test.
func TestLateViolationFailsTheRunThroughServer(t *testing.T) {
	const name = "TestLateViolationFailsTheRunThroughServer"
	switch os.Getenv(lateChildEnv) {
	case "read-loop":
		var w *authWS
		t.Run("A", func(t *testing.T) { w, _ = startAuthServer(t, []int{1, 2}) })
		// A has ended; the read loop checks this frame and charges A. The
		// violation is in the payload, not the envelope, so this row does not
		// lean on EN1's check.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		frame := `{"v":2,"type":"session.list","id":"l1","payload":{"stray":1}}`
		if err := w.conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
			t.Fatal(err)
		}
		// The reply, or a connection the recover closed, means the run went
		// on. Pushed frames (provider status) may come first.
		for {
			_, data, err := w.conn.Read(ctx)
			if err != nil || strings.Contains(string(data), `"type":"session.list_result"`) {
				return
			}
		}
	case "dispatch-async":
		var srv *ws.Server
		t.Run("A", func(t *testing.T) {
			wiretest.Track(t)
			reg := provider.NewRegistry()
			srv = ws.New(ws.Options{Sessions: session.NewManager(reg, nil, nil, nil), Registry: reg, Version: "test"})
		})
		reported := make(chan struct{})
		if err := srv.ReportFromAsyncHandlerForTest("plan",
			[]wire.Violation{{Path: "/plan_kind", Rule: "not one of the enum"}}, reported); err != nil {
			t.Fatal(err)
		}
		// Report returning, or the recover ending the handler, means the run
		// went on.
		select {
		case <-reported:
		case <-time.After(5 * time.Second):
		}
		return
	}
	for mode, want := range map[string]string{
		"read-loop":      "wire: inbound session.list violation /payload/stray: unknown property raised after " + name + "/A ended",
		"dispatch-async": "wire: outbound plan violation /plan_kind: not one of the enum raised after " + name + "/A ended",
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^"+name+"$", "-test.count=1")
		cmd.Env = append(os.Environ(), lateChildEnv+"="+mode)
		out, err := cmd.CombinedOutput()
		t.Run(mode, func(t *testing.T) { wiretest.WantViolationExit(t, "TB3", out, err, want) })
	}
}
