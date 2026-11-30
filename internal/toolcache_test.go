package internal

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// staticcheckBin asks the real Makefile for the cached staticcheck's path,
// with the host platform overridden when goos is set.
func staticcheckBin(t *testing.T, goos, goarch string) string {
	t.Helper()
	args := []string{"-C", "..", "--no-print-directory", "-s", "print-staticcheck-bin"}
	if goos != "" {
		args = append(args, "HOST_GOOS="+goos, "HOST_GOARCH="+goarch)
	}
	out, err := exec.Command("make", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("make %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestStaticcheckCacheIsKeyedByHostPlatform is MADR 0249 Amendment B: the
// cached staticcheck under bin/tools is named for the OS and architecture it
// was built for, as well as its version and Go, so a tree copied to another
// host builds its own instead of running one it cannot execute. A Windows
// build ends in .exe.
func TestStaticcheckCacheIsKeyedByHostPlatform(t *testing.T) {
	seen := map[string]string{}
	for _, p := range [][2]string{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "arm64"}, {"windows", "amd64"}} {
		goos, goarch := p[0], p[1]
		bin := staticcheckBin(t, goos, goarch)
		platform := goos + "/" + goarch
		if other, dup := seen[bin]; dup {
			t.Errorf("%s and %s share the cached staticcheck %q", other, platform, bin)
		}
		seen[bin] = platform
		if !strings.HasPrefix(bin, "bin/tools/staticcheck-") || !strings.Contains(bin, "-"+goos+"-"+goarch) {
			t.Errorf("%s: cached staticcheck = %q, want bin/tools/staticcheck-…-%s-%s", platform, bin, goos, goarch)
		}
		if exe := strings.HasSuffix(bin, ".exe"); exe != (goos == "windows") {
			t.Errorf("%s: cached staticcheck = %q, .exe suffix %t, want %t", platform, bin, exe, goos == "windows")
		}
	}
	// Unset, the Makefile names this host, the platform this test was built for.
	if bin := staticcheckBin(t, "", ""); !strings.Contains(bin, "-"+runtime.GOOS+"-"+runtime.GOARCH) {
		t.Errorf("this host's cached staticcheck = %q, want it named for %s-%s", bin, runtime.GOOS, runtime.GOARCH)
	}
}
