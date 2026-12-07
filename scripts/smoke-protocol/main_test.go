package main

import (
	"encoding/json"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// TestAuthFrameCarriesWire is row VM6: the frame the smoke run's auth builder
// returns carries `wire` with the schema's rev and hash, so the daemon's
// version check (0251 P9, VM2) does not refuse it.
func TestAuthFrameCarriesWire(t *testing.T) {
	env, err := authFrame("id-1", "device-token")
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	var frame struct {
		V       int    `json:"v"`
		Type    string `json:"type"`
		ID      string `json:"id"`
		Token   string `json:"token"`
		Payload struct {
			Token     string `json:"token"`
			Protocols []int  `json:"protocols"`
			Wire      *struct {
				Rev          int    `json:"rev"`
				SchemaSHA256 string `json:"schema_sha256"`
			} `json:"wire"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(b, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "auth" || frame.ID != "id-1" || frame.Payload.Token != "device-token" || frame.Token != "device-token" {
		t.Errorf("[VM6] the auth frame changed shape: %s", b)
	}
	if len(frame.Payload.Protocols) != 2 || frame.Payload.Protocols[0] != 2 || frame.Payload.Protocols[1] != 1 {
		t.Errorf("[VM6] protocols is %v, want [2 1]: %s", frame.Payload.Protocols, b)
	}
	if frame.Payload.Wire == nil {
		t.Fatalf("[VM6] the auth frame has no wire: %s", b)
	}
	if frame.Payload.Wire.Rev != wire.SchemaRev || frame.Payload.Wire.SchemaSHA256 != wire.SchemaSHA256 {
		t.Errorf("[VM6] wire is %+v, want rev %d and hash %s", *frame.Payload.Wire, wire.SchemaRev, wire.SchemaSHA256)
	}
}
