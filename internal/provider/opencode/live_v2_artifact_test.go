//go:build live_opencode

package opencode_test

// 0254 MADR row A21: OpenCode v2's `read` tool on a committed 1×1 PNG reaches
// Magic as one `artifact` event, through Magic's own provider (acpagent with
// the opencode Spec) on an isolated home. One free-model turn.
//
// Run with: go test -tags live_opencode ./internal/provider/opencode/ -run TestLiveV2ReadImageEmitsArtifact -count=1 -v

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
)

// TestLiveV2ReadImageEmitsArtifact: the model reads pixel.png with its read
// tool; the session emits exactly one artifact, `image/png`, whose data
// decodes to the fixture's bytes.
func TestLiveV2ReadImageEmitsArtifact(t *testing.T) {
	png, err := os.ReadFile(filepath.Join("testdata", "capture", "pixel.png"))
	if err != nil {
		t.Fatal(err)
	}
	h, s, evs := startLiveV2Session(t)
	if err := os.WriteFile(filepath.Join(h.project, "pixel.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	prompt := "Use your read tool to read the image file pixel.png in the current directory, then reply with its width and height in pixels."
	if err := s.Prompt(ctx, []provider.Content{{Type: "text", Text: prompt}}); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	busy := s.(interface{ Busy() bool })
	for deadline := time.Now().Add(5 * time.Minute); busy.Busy(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the turn did not end")
		}
	}

	var tools int
	var arts []*event.Artifact
	for _, ev := range evs.since(0) {
		switch ev.Type {
		case event.TypeToolCall, event.TypeToolUpdate:
			tools++
		case event.TypeArtifact:
			arts = append(arts, ev.Artifact)
		}
	}
	if tools == 0 {
		t.Fatal("[A21] the turn made no tool event; the model did not use its read tool, so nothing below can be checked")
	}
	if len(arts) != 1 || arts[0] == nil {
		t.Fatalf("[A21] %d artifact(s), want 1: %+v", len(arts), arts)
	}
	a := arts[0]
	if a.MIME != "image/png" || a.Truncated {
		t.Errorf("[A21] artifact mime %q truncated %v, want image/png carried", a.MIME, a.Truncated)
	}
	got, err := base64.StdEncoding.DecodeString(a.Data)
	if err != nil || !bytes.Equal(got, png) {
		t.Errorf("[A21] artifact data decodes to %d bytes (err %v), want the fixture's %d bytes", len(got), err, len(png))
	}
}
