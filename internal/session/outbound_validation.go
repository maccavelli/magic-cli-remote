package session

import (
	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// checkOutbound validates an event the manager is about to send
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD6, rows V2a
// and V3). In a test binary a violation is charged to the test that built the
// manager; in a debug build it is logged at error and counted; a release build
// does not validate. The event is sent either way.
func (m *Manager) checkOutbound(ev event.Event) {
	wire.ReportOutbound(m.violationsTo, m.log, string(ev.Type), ev)
}
