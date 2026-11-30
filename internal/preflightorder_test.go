package internal

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binSnapshot lists every file under the repository's bin/ with its size and
// modification time. A missing bin/ is an empty snapshot.
func binSnapshot(t *testing.T) map[string]string {
	t.Helper()
	snap := map[string]string{}
	root := filepath.Join("..", "bin")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		snap[filepath.ToSlash(path)] = fmt.Sprintf("%d %s", info.Size(), info.ModTime().UTC().Format("2006-01-02T15:04:05.000000000"))
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

// changedPaths names every path whose snapshot entry differs, sorted.
func changedPaths(before, after map[string]string) []string {
	var changed []string
	for k, v := range before {
		if after[k] != v {
			changed = append(changed, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed
}

// minSubMakes is how many sub-make lines `make -n preflight` echoes: check-records,
// markdownlint-docs, vet-tags, staticcheck, test-scripts, lint, verify-units and
// build (Makefile:444, :445, :463-466, :471, :475-476). Fewer means the output
// check below would pass without seeing them.
const minSubMakes = 8

// subMakeCommands returns, for each echoed line that invokes a sub-make (it
// passes --no-print-directory), the command word that runs it: the field just
// before the flag. It does not depend on where make lives or which make it is.
func subMakeCommands(out string) []string {
	var cmds []string
	for line := range strings.SplitSeq(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		before, _, found := strings.Cut(line, " --no-print-directory")
		if !found {
			continue
		}
		fields := strings.Fields(before)
		if len(fields) == 0 {
			continue
		}
		cmds = append(cmds, fields[len(fields)-1])
	}
	return cmds
}

// isMakeBinary reports whether cmd names a make program, by its base name.
func isMakeBinary(cmd string) bool {
	base := strings.ToLower(cmd[strings.LastIndexAny(cmd, `/\`)+1:])
	base = strings.TrimSuffix(base, ".exe")
	return base == "make" || base == "gmake" || strings.HasSuffix(base, "-make")
}

// TestPreflightFetchesPackagesBeforeFormatting is MADR 0249 Amendment C,
// AR17: `make preflight` resolves the phone app's packages before it formats,
// as CI does (ci.yml's "Pub get" before "Format"). On a copy that has never
// resolved them, dart format cannot read the project's settings or language
// version and reports files as changed.
//
// It reads the recipe's order from `make -n preflight MAKE=true`. Under -n GNU
// make still runs every recipe line that names $(MAKE), and preflight's release
// build is one, so a plain -n builds bin/mcremote and bin/mcrelay. MAKE=true
// turns those lines into `true …`, which runs nothing, and the order still
// shows. Two checks hold that: every echoed sub-make line must run `true`,
// never a make binary (PLAN Deviation 7), because a build into a bin/ that is
// already current writes nothing there; and the run must not change bin/, for
// the case where it would create it (PLAN Deviation 6).
func TestPreflightFetchesPackagesBeforeFormatting(t *testing.T) {
	args := []string{"-C", "..", "--no-print-directory", "-n", "preflight", "MAKE=true"}
	before := binSnapshot(t)
	out, err := exec.Command("make", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("make %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	if changed := changedPaths(before, binSnapshot(t)); len(changed) > 0 {
		t.Errorf("make %s changed %v; the dry run must write nothing", strings.Join(args, " "), changed)
	}
	cmds := subMakeCommands(string(out))
	if len(cmds) < minSubMakes {
		t.Errorf("make %s echoed %d sub-make line(s) %q; want at least %d", strings.Join(args, " "), len(cmds), cmds, minSubMakes)
	}
	for _, cmd := range cmds {
		switch {
		case isMakeBinary(cmd):
			t.Errorf("make %s ran a sub-make with %q; the dry run must run `true` instead, never a make binary",
				strings.Join(args, " "), cmd)
		case cmd != "true":
			t.Errorf("make %s ran a sub-make line with %q; want `true`", strings.Join(args, " "), cmd)
		}
	}
	pubGet, format := -1, -1
	for i, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if pubGet < 0 && strings.Contains(line, "cd apps/mobile && flutter pub get") {
			pubGet = i
		}
		if format < 0 && strings.Contains(line, "cd apps/mobile && dart format") {
			format = i
		}
	}
	if format < 0 {
		t.Fatalf("make %s runs no dart format in apps/mobile:\n%s", strings.Join(args, " "), out)
	}
	if pubGet < 0 || pubGet > format {
		t.Errorf("make %s: flutter pub get at line %d, dart format at line %d; want pub get first, as CI does",
			strings.Join(args, " "), pubGet, format)
	}
}
