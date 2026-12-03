package acpagent

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	acp "github.com/maccavelli/acp-go-sdk2"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// An image block in an ACP tool call's content becomes an artifact event
// (0254-MADR-restore-or-retire-the-artifact-event.md, option A, AD1 to AD8).
// It is how an agent sends a tool's image, a read file or an MCP server's
// screenshot, in a tool_call or tool_call_update (the MADR cites the agent's
// source and recording). The checks are ported from the 1.x HTTP dialect's
// producer that f47b530d removed.

const (
	// maxArtifactFilenameBytes and maxArtifactMIMEBytes bound display metadata.
	maxArtifactFilenameBytes = 256
	maxArtifactMIMEBytes     = 128
	// maxArtifactURLBytes bounds a forwarded https URL.
	maxArtifactURLBytes = 2048
)

// toolArtifacts returns an artifact event for each image block in a tool
// call's content, in order (AD1). Its identity is the tool call's id and the
// block's ordinal among the image blocks (AD2), so a re-sent update or a
// session/load replay names the same row. Audio, resources and every other
// block make none (AD7). The caller sets the session and the time.
func toolArtifacts(toolCallID string, content []acp.ToolCallContent) []event.Event {
	// A tool call with no id gives no identity the phone can replace by, so a
	// re-send would stack rows; it makes no artifact (MADR row A30).
	if toolCallID == "" {
		return nil
	}
	var out []event.Event
	n := 0
	for _, c := range content {
		if c.Content == nil || c.Content.Content.Image == nil {
			continue
		}
		out = append(out, event.Event{
			Type:            event.TypeArtifact,
			NativeMessageID: toolCallID,
			NativePartID:    toolCallID + "#" + strconv.Itoa(n),
			Artifact:        artifactFromImage(c.Content.Content.Image),
		})
		n++
	}
	return out
}

// emitToolArtifacts emits a tool call's image blocks as artifact events, right
// after the tool event they ride with, whatever the tool's status (AD5). The
// tool card's text is untouched and still says [image] (AD6).
func (s *session) emitToolArtifacts(toolCallID string, content []acp.ToolCallContent, now time.Time) {
	for _, ev := range toolArtifacts(toolCallID, content) {
		ev.SessionID, ev.Timestamp = s.localID, now
		s.emit(ev)
	}
}

// artifactFromImage builds a bounded artifact from an ACP image block (AD3,
// AD4).
//
// It always returns an artifact: one the daemon cannot safely carry is reported
// as metadata with Truncated set, because silently dropping a file the agent
// produced is worse than showing that it exists but could not be delivered.
func artifactFromImage(img *acp.ContentBlockImage) *event.Artifact {
	a := &event.Artifact{MIME: clipRunes(strings.TrimSpace(img.MimeType), maxArtifactMIMEBytes)}
	uri := ""
	if img.Uri != nil {
		uri = strings.TrimSpace(*img.Uri)
		a.Filename = clipRunes(uriBaseName(uri), maxArtifactFilenameBytes)
	}
	if data := strings.TrimSpace(img.Data); data != "" {
		decoded, n, err := decodeArtifactData(data)
		if err != nil {
			a.Truncated = true
			return a
		}
		a.Data, a.Bytes = decoded, n
		return a
	}
	if uri == "" {
		a.Truncated = true
		return a
	}
	u, err := validArtifactURL(uri)
	if err != nil {
		a.Truncated = true
		return a
	}
	a.URL = u
	return a
}

// uriBaseName is the last element of a URI's path, as plain text, or "" when
// there is none. A file: URI's directories never reach the wire, in either
// separator (a Windows path's backslashes included), and a path that ends in a
// separator names a directory, not a file. Controls and bidi overrides are
// dropped: the phone shows the name as a row's text.
func uriBaseName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "data" {
		return ""
	}
	p := u.Path
	if p == "" {
		p = u.Opaque
	}
	if p == "" || strings.HasSuffix(p, "/") || strings.HasSuffix(p, `\`) {
		return ""
	}
	b := path.Base(p)
	if i := strings.LastIndex(b, `\`); i >= 0 {
		b = b[i+1:]
	}
	if b == "." || b == "/" {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, b)
}

// validArtifactURL accepts only an https URL with a host and no userinfo.
//
// The daemon never fetches it, so the risk is not SSRF here but what a client
// is invited to open: http: is downgradeable, file: names the daemon host's own
// filesystem, and userinfo smuggles credentials into a link a user may share.
func validArtifactURL(raw string) (string, error) {
	if len(raw) > maxArtifactURLBytes {
		return "", fmt.Errorf("artifact url exceeds %d bytes", maxArtifactURLBytes)
	}
	if strings.ContainsAny(raw, " \t\r\n\x00") {
		return "", fmt.Errorf("artifact url has unexpected characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("artifact url is unparseable")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("artifact url scheme %q is not https", u.Scheme)
	}
	if u.User != nil {
		return "", fmt.Errorf("artifact url carries userinfo")
	}
	if u.Host == "" {
		return "", fmt.Errorf("artifact url has no host")
	}
	// The bound holds for what is forwarded: re-encoding can triple a URL.
	s := u.String()
	if len(s) > maxArtifactURLBytes {
		return "", fmt.Errorf("artifact url exceeds %d bytes once encoded", maxArtifactURLBytes)
	}
	return s, nil
}

// decodeArtifactData checks bounded, canonical standard base64 and returns it
// re-encoded with its decoded size. The bound is checked on the encoded length
// before decoding, so a huge payload never reaches the decoder.
func decodeArtifactData(data string) (string, int64, error) {
	if len(data) > base64.StdEncoding.EncodedLen(event.MaxArtifactInlineBytes) {
		return "", 0, fmt.Errorf("artifact data exceeds the inline budget")
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil {
		return "", 0, fmt.Errorf("artifact data is not canonical base64")
	}
	if len(decoded) == 0 {
		return "", 0, fmt.Errorf("artifact data decodes to zero bytes")
	}
	if int64(len(decoded)) > event.MaxArtifactInlineBytes {
		return "", 0, fmt.Errorf("artifact data exceeds the inline budget")
	}
	return base64.StdEncoding.EncodeToString(decoded), int64(len(decoded)), nil
}

// clipRunes truncates s to at most limit bytes on a rune boundary.
func clipRunes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
