package ws

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
)

// TestMaxArtifactFitsOutboundFrame pins 0254-MADR-restore-or-retire-the-artifact-event.md
// row A17: an artifact at the inline bound, with its metadata at their bounds,
// marshalled as the event frame BroadcastEvent sends, fits maxOutboundFrameBytes.
func TestMaxArtifactFitsOutboundFrame(t *testing.T) {
	ev := event.Event{
		Type:            event.TypeArtifact,
		SessionID:       "sess_" + strings.Repeat("s", 64),
		Timestamp:       time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC),
		NativeMessageID: "call_" + strings.Repeat("m", 64),
		NativePartID:    "call_" + strings.Repeat("m", 64) + "#99",
		AgentSessionID:  "ses_" + strings.Repeat("a", 64),
		Artifact: &event.Artifact{
			Filename: strings.Repeat("f", 256),
			MIME:     strings.Repeat("m", 128),
			Bytes:    event.MaxArtifactInlineBytes,
			Data:     base64.StdEncoding.EncodeToString(make([]byte, event.MaxArtifactInlineBytes)),
		},
	}
	env, err := protocol.NewEnvelope(protocol.TypeEvent, "", protocol.EventPayload{Event: ev})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > maxOutboundFrameBytes {
		t.Errorf("[A17] an artifact at the inline bound is a %d-byte frame; the cap is %d", len(b), maxOutboundFrameBytes)
	}
}
