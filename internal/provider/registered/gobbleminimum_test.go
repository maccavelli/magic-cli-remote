package registered_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/provider/gobble"
)

var (
	// gobbleMinimumNote is a shipped config's statement of gobble's minimum.
	gobbleMinimumNote = regexp.MustCompile(`Supported minimum: gobble ([0-9]+(?:\.[0-9]+)+)`)
	// gobbleTransportNote is its note on the MCP transport gobble advertises.
	gobbleTransportNote = regexp.MustCompile(`\(http, as of ([0-9]+(?:\.[0-9]+)+)\)`)
)

// TestShippedConfigsStateGobblesMinimum is MADR 0249 AR37 (AD31): every
// shipped config, the embedded default setup-service writes among them, states
// gobble's supported minimum and the version its MCP transport note was
// checked at as gobble.KnownGoodVersion, once each, so neither note is left
// behind when the minimum moves.
func TestShippedConfigsStateGobblesMinimum(t *testing.T) {
	for _, rel := range shippedConfigs {
		b, err := os.ReadFile(filepath.Join(repoRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		for name, re := range map[string]*regexp.Regexp{"minimum": gobbleMinimumNote, "transport": gobbleTransportNote} {
			got := re.FindAllStringSubmatch(string(b), -1)
			if len(got) != 1 {
				t.Errorf("%s: %d gobble %s note(s); want exactly one", rel, len(got), name)
				continue
			}
			if got[0][1] != gobble.KnownGoodVersion {
				t.Errorf("%s: the gobble %s note says %s; want gobble.KnownGoodVersion, %s", rel, name, got[0][1], gobble.KnownGoodVersion)
			}
		}
	}
}
