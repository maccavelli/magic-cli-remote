package acpagent

// The artifact producer (0254-MADR-restore-or-retire-the-artifact-event.md,
// option A; rows A1 to A16 and A18). An image block in an ACP tool call's
// content, as an agent sends a tool's image (the shape the MADR's recorded
// frame has: a completed tool_call_update with a text block, then the image),
// becomes an artifact event after the tool event.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// pixel is a real 1x1 PNG, base64, as a tool would send it.
const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR42mP4//8/AAX+Av4zEpUUAAAAAElFTkSuQmCC"

// imageBlock is a tool content image block with data, MIME and an optional uri.
func imageBlock(data, mime, uri string) string {
	b := `{"type":"content","content":{"type":"image","mimeType":` + artQuote(mime) + `,"data":` + artQuote(data)
	if uri != "" {
		b += `,"uri":` + artQuote(uri)
	}
	return b + `}}`
}

func artTextBlock(text string) string {
	return `{"type":"content","content":{"type":"text","text":` + artQuote(text) + `}}`
}

func artQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// toolUpdate is a tool_call_update with status and content blocks.
func toolUpdate(id, status string, blocks ...string) string {
	return `{"sessionUpdate":"tool_call_update","toolCallId":` + artQuote(id) + `,"status":` + artQuote(status) +
		`,"content":[` + strings.Join(blocks, ",") + `]}`
}

// artifacts returns the artifact events s emitted, and every event's type in
// order.
func artifacts(s *session) ([]event.Event, []event.Type) {
	var arts []event.Event
	var order []event.Type
	for _, ev := range drainEvents(s) {
		order = append(order, ev.Type)
		if ev.Type == event.TypeArtifact {
			arts = append(arts, ev)
		}
	}
	return arts, order
}

func decodedLen(t *testing.T, data string) int {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatalf("artifact data is not base64: %v", err)
	}
	return len(b)
}

func TestToolImageBecomesArtifact(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-1", "completed", artTextBlock("Image read successfully"), imageBlock(pixel, "image/png", "")))
	arts, order := artifacts(s)
	if len(arts) != 1 {
		t.Fatalf("[A1] %d artifact event(s), want 1; events %v", len(arts), order)
	}
	if order[0] != event.TypeToolUpdate || order[len(order)-1] != event.TypeArtifact {
		t.Errorf("[A1] events %v, want the tool update first and the artifact after it", order)
	}
	a := arts[0]
	if a.SessionID != "local-1" || a.NativeMessageID != "call-1" || a.NativePartID != "call-1#0" {
		t.Errorf("[A1] identity session=%q message=%q part=%q, want local-1, call-1, call-1#0", a.SessionID, a.NativeMessageID, a.NativePartID)
	}
	if a.Artifact == nil || a.Artifact.MIME != "image/png" || a.Artifact.Data != pixel || a.Artifact.Truncated ||
		a.Artifact.Bytes != int64(decodedLen(t, pixel)) || a.Artifact.URL != "" {
		t.Errorf("[A1] artifact %+v, want the PNG inline with its size", a.Artifact)
	}
}

func TestToolCallImageBecomesArtifact(t *testing.T) {
	s := corpusSession()
	deliver(t, s, `{"sessionUpdate":"tool_call","toolCallId":"call-2","title":"read","kind":"read","status":"completed","content":[`+
		imageBlock(pixel, "image/png", "")+`]}`)
	arts, order := artifacts(s)
	if len(arts) != 1 || arts[0].NativePartID != "call-2#0" || order[0] != event.TypeToolCall {
		t.Errorf("[A2] events %v, artifacts %+v; want the tool call, then its image as an artifact", order, arts)
	}
}

func TestResentToolImageKeepsIdentity(t *testing.T) {
	s := corpusSession()
	u := toolUpdate("call-3", "completed", imageBlock(pixel, "image/png", ""))
	deliver(t, s, u)
	deliver(t, s, u)
	arts, _ := artifacts(s)
	if len(arts) != 2 || arts[0].NativeMessageID != arts[1].NativeMessageID || arts[0].NativePartID != arts[1].NativePartID {
		t.Errorf("[A3] artifacts %+v, want two with one identity", arts)
	}
}

func TestTwoToolImagesAreTwoArtifacts(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-4", "completed", imageBlock(pixel, "image/png", ""), artTextBlock("between"),
		imageBlock(pixel, "image/gif", "")))
	arts, _ := artifacts(s)
	if len(arts) != 2 || arts[0].NativePartID != "call-4#0" || arts[1].NativePartID != "call-4#1" ||
		arts[0].Artifact.MIME != "image/png" || arts[1].Artifact.MIME != "image/gif" {
		t.Errorf("[A4] artifacts %+v, want #0 png and #1 gif, numbered among the images", arts)
	}
}

func TestToolImageInlineBound(t *testing.T) {
	at := base64.StdEncoding.EncodeToString(make([]byte, event.MaxArtifactInlineBytes))
	over := base64.StdEncoding.EncodeToString(make([]byte, event.MaxArtifactInlineBytes+1))
	s := corpusSession()
	deliver(t, s, toolUpdate("call-5", "completed", imageBlock(at, "image/png", ""), imageBlock(over, "image/png", "")))
	arts, _ := artifacts(s)
	if len(arts) != 2 {
		t.Fatalf("[A5] %d artifacts, want 2", len(arts))
	}
	if a := arts[0].Artifact; a.Truncated || a.Bytes != event.MaxArtifactInlineBytes || a.Data == "" {
		t.Errorf("[A5] at the bound: truncated=%v bytes=%d, want carried", a.Truncated, a.Bytes)
	}
	if a := arts[1].Artifact; !a.Truncated || a.Bytes != 0 || a.Data != "" {
		t.Errorf("[A5] over the bound: truncated=%v bytes=%d data=%d, want withheld", a.Truncated, a.Bytes, len(a.Data))
	}
}

func TestMalformedToolImageIsTruncated(t *testing.T) {
	for name, data := range map[string]string{
		"not base64":    "not*base64!",
		"non-canonical": "iVBORw0K====",
		"url-safe":      strings.ReplaceAll(strings.ReplaceAll(pixel, "+", "-"), "/", "_") + "-_",
		"empty":         "",
		"data URI":      "data:image/png;base64," + pixel,
	} {
		s := corpusSession()
		deliver(t, s, toolUpdate("call-6", "completed", imageBlock(data, "image/png", "")))
		arts, _ := artifacts(s)
		if len(arts) != 1 || !arts[0].Artifact.Truncated || arts[0].Artifact.Data != "" || arts[0].Artifact.MIME != "image/png" {
			t.Errorf("[A6] %s: artifacts %+v, want one, truncated, its metadata kept", name, arts)
		}
	}
}

func TestToolImageHTTPSURIForwarded(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-7", "completed", imageBlock("", "image/png", "https://example.com/shots/a.png")))
	arts, _ := artifacts(s)
	if len(arts) != 1 || arts[0].Artifact.URL != "https://example.com/shots/a.png" || arts[0].Artifact.Truncated ||
		arts[0].Artifact.Filename != "a.png" {
		t.Errorf("[A7] artifacts %+v, want the https url forwarded, named a.png", arts)
	}
}

func TestToolImageUnsafeURIIsTruncated(t *testing.T) {
	for name, uri := range map[string]string{
		"file":     "file:///Users/alice/private/shot.png",
		"http":     "http://example.com/shot.png",
		"data":     "data:image/png;base64," + pixel,
		"userinfo": "https://user:pass@example.com/shot.png",
		"too long": "https://example.com/" + strings.Repeat("a", 2048) + ".png",
		"no host":  "https:///shot.png",
		// 1000 two-byte runes are 2,018 bytes in and 6,018 once re-encoded.
		"too long encoded":  "https://e.com/" + strings.Repeat("é", 1000),
		"windows file path": "file:///C:%5CUsers%5Calice%5Cshot.png",
		"bare windows path": `C:\Users\alice\shot.png`,
	} {
		s := corpusSession()
		deliver(t, s, toolUpdate("call-8", "completed", imageBlock("", "image/png", uri)))
		arts, _ := artifacts(s)
		if len(arts) != 1 || !arts[0].Artifact.Truncated || arts[0].Artifact.URL != "" {
			t.Errorf("[A8] %s: artifacts %+v, want truncated with no url", name, arts)
			continue
		}
		if name == "file" && arts[0].Artifact.Filename != "shot.png" {
			t.Errorf("[A8] file: filename %q, want the base name only", arts[0].Artifact.Filename)
		}
		if strings.ContainsAny(arts[0].Artifact.Filename, `/\`) || strings.Contains(arts[0].Artifact.Filename, "Users") {
			t.Errorf("[A8] %s: filename %q carries a directory", name, arts[0].Artifact.Filename)
		}
	}
}

// TestArtifactURLBoundIsOnWhatIsForwarded pins A7 and A8 at the bound: the
// 2,048 bytes count the URL as forwarded, once re-encoded.
func TestArtifactURLBoundIsOnWhatIsForwarded(t *testing.T) {
	base := "https://example.com/"
	at := base + strings.Repeat("a", maxArtifactURLBytes-len(base))
	over := at + "a"
	for _, c := range []struct {
		uri, row string
		kept     bool
	}{{at, "A7", true}, {over, "A8", false}} {
		s := corpusSession()
		deliver(t, s, toolUpdate("call-8b", "completed", imageBlock("", "image/png", c.uri)))
		arts, _ := artifacts(s)
		if len(arts) != 1 || (arts[0].Artifact.URL != "") != c.kept {
			t.Errorf("[%s] a %d-byte url: artifacts %+v, want forwarded=%v", c.row, len(c.uri), arts, c.kept)
		}
	}
}

// TestArtifactFilenameIsPlainText pins A4's metadata: a filename that a URI
// percent-encodes with a directory, a control or a bidi override reaches the
// phone as plain text, the base name alone.
func TestArtifactFilenameIsPlainText(t *testing.T) {
	for uri, want := range map[string]string{
		"https://example.com/a%0Ab.png":       "ab.png",
		"https://example.com/x%E2%80%AEc.png": "xc.png",
		"file:///home/alice/":                 "",
	} {
		s := corpusSession()
		deliver(t, s, toolUpdate("call-8c", "completed", imageBlock(pixel, "image/png", uri)))
		arts, _ := artifacts(s)
		if len(arts) != 1 || arts[0].Artifact.Filename != want {
			t.Errorf("[A11] %s: filename %+v, want %q", uri, arts, want)
		}
	}
}

func TestToolImageDataWinsOverURI(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-9", "completed", imageBlock(pixel, "image/png", "https://example.com/a.png")))
	arts, _ := artifacts(s)
	if len(arts) != 1 || arts[0].Artifact.Data != pixel || arts[0].Artifact.URL != "" {
		t.Errorf("[A9] artifacts %+v, want the data and no url", arts)
	}
}

func TestToolImageMIMEIsCarriedAsGiven(t *testing.T) {
	for _, mime := range []string{"", "application/pdf", " image/webp "} {
		s := corpusSession()
		deliver(t, s, toolUpdate("call-10", "completed", imageBlock(pixel, mime, "")))
		arts, _ := artifacts(s)
		if len(arts) != 1 || arts[0].Artifact.MIME != strings.TrimSpace(mime) || arts[0].Artifact.Data != pixel {
			t.Errorf("[A10] mime %q: artifacts %+v, want it carried as given", mime, arts)
		}
	}
}

func TestArtifactMetadataIsClipped(t *testing.T) {
	// The odd-length prefixes put each byte limit inside a two-byte rune.
	mime := "image/x" + strings.Repeat("é", 100)
	name := "a" + strings.Repeat("ü", 200) + ".png"
	s := corpusSession()
	deliver(t, s, toolUpdate("call-11", "completed", imageBlock(pixel, mime, "https://example.com/"+name)))
	arts, _ := artifacts(s)
	if len(arts) != 1 {
		t.Fatalf("[A11] %d artifacts", len(arts))
	}
	a := arts[0].Artifact
	if len(a.MIME) > 128 || len(a.Filename) > 256 || !strings.HasPrefix(mime, a.MIME) || !strings.HasPrefix(name, a.Filename) ||
		!utf8Valid(a.MIME) || !utf8Valid(a.Filename) {
		t.Errorf("[A11] mime %d bytes, filename %d bytes; want at most 128 and 256, cut on a rune boundary", len(a.MIME), len(a.Filename))
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "�") == s }

func TestFailedToolImageBecomesArtifact(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-12", "failed", imageBlock(pixel, "image/png", ""), artTextBlock("it failed")))
	arts, _ := artifacts(s)
	if len(arts) != 1 || arts[0].Artifact.Data != pixel {
		t.Errorf("[A12] artifacts %+v, want the failed tool's image", arts)
	}
}

func TestToolTextKeepsImagePlaceholder(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-13", "completed", artTextBlock("Image read successfully"), imageBlock(pixel, "image/png", "")))
	updates := 0
	for _, ev := range drainEvents(s) {
		if ev.Type != event.TypeToolUpdate {
			continue
		}
		updates++
		if !strings.Contains(ev.Text, "[image]") {
			t.Errorf("[A13] tool text %q, want the [image] placeholder kept", ev.Text)
		}
	}
	if updates != 1 {
		t.Errorf("[A13] %d tool update(s), want 1", updates)
	}
}

func TestReplayedToolImageMatchesLiveIdentity(t *testing.T) {
	live := corpusSession()
	u := toolUpdate("call-14", "completed", imageBlock(pixel, "image/png", ""))
	deliver(t, live, u)
	liveArts, _ := artifacts(live)
	replay := corpusSession()
	replay.loading = true
	deliver(t, replay, u)
	replayArts, _ := artifacts(replay)
	if len(liveArts) != 1 || len(replayArts) != 1 || liveArts[0].NativePartID != replayArts[0].NativePartID ||
		liveArts[0].NativeMessageID != replayArts[0].NativeMessageID || !replayArts[0].Replay || liveArts[0].Replay {
		t.Errorf("[A14] live %+v, replay %+v; want one identity, the replay marked", liveArts, replayArts)
	}
}

func TestOnlyToolImagesBecomeArtifacts(t *testing.T) {
	for name, u := range map[string]string{
		"audio in a tool": toolUpdate("call-15", "completed", `{"type":"content","content":{"type":"audio","mimeType":"audio/wav","data":"AAAA"}}`),
		"resource in a tool": toolUpdate("call-15", "completed",
			`{"type":"content","content":{"type":"resource","resource":{"uri":"file:///a.txt","text":"hi"}}}`),
		"resource link in a tool": toolUpdate("call-15", "completed",
			`{"type":"content","content":{"type":"resource_link","uri":"https://example.com/a.png","name":"a.png"}}`),
		"image in a message":               `{"sessionUpdate":"agent_message_chunk","content":{"type":"image","mimeType":"image/png","data":"` + pixel + `"}}`,
		"image in a thought":               `{"sessionUpdate":"agent_thought_chunk","content":{"type":"image","mimeType":"image/png","data":"` + pixel + `"}}`,
		"image in a replayed user message": `{"sessionUpdate":"user_message_chunk","messageId":"msg-1","content":{"type":"image","mimeType":"image/png","data":"` + pixel + `"}}`,
	} {
		s := corpusSession()
		// A user chunk is read only while the session loads (replayUserChunk).
		s.loading = strings.Contains(name, "user")
		deliver(t, s, u)
		s.flushReplayedUser()
		if arts, order := artifacts(s); len(arts) != 0 {
			t.Errorf("[A15] %s made %d artifact(s): %v", name, len(arts), order)
		}
	}
}

func TestArtifactEventMatchesSchema(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("call-16", "completed", imageBlock(pixel, "image/png", "https://example.com/a.png")))
	deliver(t, s, toolUpdate("call-16b", "completed", imageBlock("", "image/png", "file:///x/a.png")))
	arts, _ := artifacts(s)
	if len(arts) != 2 {
		t.Fatalf("[A16] %d artifacts", len(arts))
	}
	for _, a := range arts {
		if a.ToolID != "" {
			t.Errorf("[A16] an artifact carries tool_id %q, which variant.artifact does not allow", a.ToolID)
		}
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		v, err := wire.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := wire.ValidateEvent(v, wire.Send); len(got) != 0 {
			t.Errorf("[A16] the artifact frame is not valid: %v\n%s", got, b)
		}
	}
}

// lockedBuffer is a goroutine-safe log sink.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestToolImageWithoutIDMakesNoArtifact pins row A30: a tool call with no id
// gives an artifact no identity the phone can replace, so none is emitted; the
// tool card still says [image].
func TestToolImageWithoutIDMakesNoArtifact(t *testing.T) {
	s := corpusSession()
	deliver(t, s, toolUpdate("", "completed", imageBlock(pixel, "image/png", "")))
	arts, order := artifacts(s)
	if len(arts) != 0 {
		t.Errorf("[A30] a tool call with no id made %d artifact(s): %v", len(arts), order)
	}
	if len(order) != 1 || order[0] != event.TypeToolUpdate {
		t.Errorf("[A30] events %v, want the tool update alone", order)
	}
}

func TestArtifactPayloadNeverLogged(t *testing.T) {
	logs := &lockedBuffer{}
	s := corpusSession()
	s.log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	deliver(t, s, toolUpdate("call-17", "completed", imageBlock(pixel, "image/png", "")))
	if arts, _ := artifacts(s); len(arts) != 1 {
		t.Fatalf("[A18] %d artifacts", len(arts))
	}
	if strings.Contains(logs.String(), pixel) || strings.Contains(logs.String(), pixel[:24]) {
		t.Errorf("[A18] a log record holds the image's base64")
	}
}
