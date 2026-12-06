package ws

import (
	"context"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// WaitSweeps waits for every release sweep a revocation has started so far;
// they run after DisconnectDevices returns (MADR 0256 D12).
func (s *Server) WaitSweeps() { s.sweeps.Wait() }

// SetOpenReleasesNamingForTest replaces the release sweep a revocation starts
// and returns a func that restores it (MADR 0256 DR41).
func SetOpenReleasesNamingForTest(f func(*session.Manager, []string) int) func() {
	prev := openReleasesNaming
	openReleasesNaming = f
	return func() { openReleasesNaming = prev }
}

// SetSweepDrainTimeoutForTest shortens how long CloseClients waits for a
// release sweep and returns a func that restores it (MADR 0256 DR42).
func SetSweepDrainTimeoutForTest(d time.Duration) func() {
	prev := sweepDrainTimeout
	sweepDrainTimeout = d
	return func() { sweepDrainTimeout = prev }
}

// AuthErrCode exposes the provider-auth error mapping to the external test
// package (MADR 0083 D5).
var (
	AuthErrCode         = authErrCode
	UpstreamAuthPayload = upstreamAuthPayload
)

// SeedIdemCompleted marks (deviceID, requestID) as finished in the
// idempotency ledger with no captured response frame — the state a handler
// leaves when it succeeds without writing anything. A later request reusing
// that id then takes dispatchAsync's empty-replay path (MADR 0095 D6).
func (s *Server) SeedIdemCompleted(deviceID, requestID string) {
	s.idem.complete(deviceID, requestID, nil)
}

// SetCancelBoundForTest shortens how long session.cancel may hold the read
// loop (MADR 0201 D10) and returns a func that restores it.
func SetCancelBoundForTest(d time.Duration) func() {
	prev := cancelBound
	cancelBound = d
	return func() { cancelBound = prev }
}

// ReportFromAsyncHandlerForTest runs one dispatchAsync op whose handler
// reports vs as outbound violations of typ, charged to the test that built s,
// on dispatchAsync's goroutine and under its recover
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD90, row
// TB3). reported is closed once Report returns.
func (s *Server) ReportFromAsyncHandlerForTest(typ string, vs []wire.Violation, reported chan<- struct{}) error {
	env := protocol.Envelope{V: protocol.V1, Type: protocol.TypeSessionList}
	return s.dispatchAsync(context.Background(), &client{}, env,
		func(context.Context, *client, protocol.Envelope, string) error {
			wire.Report(s.violationsTo, s.log, wire.Outbound, typ, vs)
			close(reported)
			return nil
		})
}
