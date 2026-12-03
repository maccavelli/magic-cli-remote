package acpagent

import (
	acp "github.com/maccavelli/acp-go-sdk2"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// toolStatus maps ACP's ToolCallStatus to the daemon's tool_status vocabulary
// (docs/guides/protocol-v1.md, the tool_status table; MADR 0035 D2;
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD60). ACP's
// in_progress is the daemon's running, which the phone's spinner keys on. An
// empty status stays empty, so an update without one keeps the card's state;
// acp-go-sdk2 already decodes a status it does not know to empty.
func toolStatus(s acp.ToolCallStatus) string {
	switch s {
	case acp.ToolCallStatusPending:
		return event.ToolStatusPending
	case acp.ToolCallStatusInProgress:
		return event.ToolStatusRunning
	case acp.ToolCallStatusCompleted:
		return event.ToolStatusCompleted
	case acp.ToolCallStatusFailed:
		return event.ToolStatusFailed
	default:
		return ""
	}
}
