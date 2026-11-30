package gobble

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// captureDriverFile is the release capture, which spends quota (MADR 0249
// Amendment D, AD13).
const captureDriverFile = "capture_gobble_test.go"

// goListTestFiles lists this package's test files that compile, and those the
// build constraints leave out, with tags added to the build.
func goListTestFiles(t *testing.T, tags ...string) (compiled, ignored []string) {
	t.Helper()
	args := []string{"list"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, "-f", "{{join .TestGoFiles \" \"}}|{{join .IgnoredGoFiles \" \"}}", ".")
	out, err := exec.Command("go", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	c, i, _ := strings.Cut(strings.TrimSpace(string(out)), "|")
	return strings.Fields(c), strings.Fields(i)
}

// TestCaptureDriverNeedsItsTag is AR19 (AD14): without the capture_gobble tag
// the release capture is not compiled, so no `go test ./...`, race run,
// preflight or CI job can reach it; with the tag it is.
func TestCaptureDriverNeedsItsTag(t *testing.T) {
	compiled, ignored := goListTestFiles(t)
	if slices.Contains(compiled, captureDriverFile) || !slices.Contains(ignored, captureDriverFile) {
		t.Errorf("untagged, %s is compiled %t and ignored %t; want it left out of every untagged build",
			captureDriverFile, slices.Contains(compiled, captureDriverFile), slices.Contains(ignored, captureDriverFile))
	}
	if compiled, _ := goListTestFiles(t, "capture_gobble"); !slices.Contains(compiled, captureDriverFile) {
		t.Errorf("with -tags capture_gobble, %s is not compiled; the tag must be what gates it", captureDriverFile)
	}
}
