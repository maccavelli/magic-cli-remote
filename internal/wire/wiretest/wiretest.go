// Package wiretest tracks the test that builds a wire edge, so a schema
// violation the edge raises fails that test
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD80, AD84).
package wiretest

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// WantViolationExit checks a child test binary's run for row TB3 (AD90) or
// TB2 (AD93), tagging each failure with row: it exited with status 1, not a
// panic's 2 and not a pass, and its output holds want, which names the
// violation and the ended test or wiretest.Track.
func WantViolationExit(t testing.TB, row string, out []byte, err error, want string) {
	t.Helper()
	var exit *exec.ExitError
	switch {
	case err == nil:
		t.Errorf("[%s] the run passed with a violation no live tracked test could be charged with:\n%s", row, out)
		return
	case !errors.As(err, &exit):
		t.Errorf("[%s] the child did not run: %v", row, err)
		return
	case exit.ExitCode() != 1:
		t.Errorf("[%s] the child exited with status %d, want 1:\n%s", row, exit.ExitCode(), out)
	}
	if !strings.Contains(string(out), want) {
		t.Errorf("[%s] the failure does not name the violation and its cause; want %q in:\n%s", row, want, out)
	}
}

// Track makes t the tracked test. Call it before building a ws.Server or a
// session.Manager: the edge keeps t, and every violation it raises is charged
// to t, whenever and on whichever goroutine it is raised. At cleanup t fails,
// naming each violation, unless it called wire.ExpectViolations(t). Calling
// Track again for the tracked test changes nothing, so a helper and its test
// may both call it.
func Track(t testing.TB) {
	t.Helper()
	tr, fresh := wire.Begin(t)
	if !fresh {
		return
	}
	t.Cleanup(func() {
		got, expected := tr.Finish()
		if expected {
			return
		}
		for _, r := range got {
			t.Errorf("wire schema violation charged to this test (AD80): %s", r)
		}
	})
}
