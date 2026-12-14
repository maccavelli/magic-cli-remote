"""Tests of tools/vendor-icons/sync.sh: rows I1, I2, I7, I8 and H1-H6 of
0179-PLAN-gobble-phone-icon.md. Standard library only, no network, no real tree.

Each case copies the real sync.sh and its inputs into a temporary tree (sync.sh
derives the repository from its own path, so it writes only there), puts a stub
`curl` and `dart` first on PATH, and runs it with bash.
"""

import hashlib
import io
import os
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path

REAL = Path(__file__).resolve().parent.parent
VI = Path("tools") / "vendor-icons"
ASSETS_REL = Path("apps") / "mobile" / "assets" / "vendor_icons"
MANIFEST_REL = Path("apps") / "mobile" / "lib" / "features" / "widgets" / "vendor_icon_manifest.g.dart"

NPM_URL = "https://registry.npmjs.org/@lobehub/icons-static-svg/-/icons-static-svg-1.94.0.tgz"
GOBBLE_URL = "https://raw.githubusercontent.com/maccavelli/gobble-cli/main/assets/gobble.svg"
GOBBLE_SHA = "5c7e6c823f2d6ce65cb3d318d85c74378c40485b5fac6b7a6d81124103154685"

LOBE_SVG = b'<svg xmlns="http://www.w3.org/2000/svg"><title>lobe</title></svg>\n'
DECOY_SVG = b'<svg xmlns="http://www.w3.org/2000/svg"><title>decoy-gobble</title></svg>\n'

# H2: one line, `exec python3 <stub>`; the stub is the only code that answers a download.
CURL_STUB = r'''
import os, sys

args = sys.argv[1:]
out = args[args.index("-o") + 1] if "-o" in args else None
url = args[-1]
with open(os.environ["STUB_LOG"], "a") as log:
    log.write(url + "\n")
fixtures = os.environ["STUB_FIXTURES"]
mode = os.environ.get("STUB_GOBBLE", "ok")


def serve(name, extra=b""):
    with open(os.path.join(fixtures, name), "rb") as f:
        data = f.read() + extra
    with open(out, "wb") as f:
        f.write(data)


if url == os.environ["STUB_NPM_URL"]:
    serve("pkg.tgz")
elif url == os.environ["STUB_GOBBLE_URL"]:
    if mode == "http_error":
        sys.exit(22)
    if mode == "transfer":
        sys.exit(56)
    if mode == "html":
        with open(out, "wb") as f:
            f.write(b"<!DOCTYPE html><html><body>404: Not Found</body></html>\n")
    elif mode == "altered":
        serve("gobble.svg", b" ")
    else:
        serve("gobble.svg")
else:
    sys.exit(22)
'''

# I7: a `gobble` on PATH that reports different version, commit and time per run
# (STUB_GOBBLE_META). A sync.sh that reads any of it into its outputs changes
# them between the "a" and "b" runs, and shows up in the version/commit/time scans.
GOBBLE_STUB = r'''
import os, sys

META = {
    "a": ("1.2.3", "a" * 40, "2026-01-02T03:04:05Z"),
    "b": ("9.8.7", "b" * 40, "2031-12-30T23:59:58Z"),
}
version, commit, stamp = META[os.environ.get("STUB_GOBBLE_META", "a")]
print("gobble version %s commit %s built %s" % (version, commit, stamp))
'''

# H6 helper text and H5 markers
WSL_MARKERS = ("\\system32\\", "\\windowsapps\\")


class HarnessError(Exception):
    pass


def find_bash(which=shutil.which, platform=sys.platform):
    """H5: the bash to run sync.sh with; on Windows never a WSL launcher."""
    path = which("bash")
    if path is None:
        raise HarnessError("no bash on PATH")
    if platform == "win32":
        low = path.lower().replace("/", "\\")
        for marker in WSL_MARKERS:
            if marker in low:
                raise HarnessError("bash at %s is a WSL launcher, not Git Bash" % path)
    return path


# Tests can swap these two to prove H5 fails closed.
_which = shutil.which
_platform = sys.platform


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def approved_svg():
    path = REAL / ASSETS_REL / "gobble.svg"
    if not path.is_file():
        raise HarnessError("the approved SVG is not committed at %s" % path)
    return path.read_bytes()


def real_state():
    """H1: digest of the real tree's asset directory and manifest."""
    state = {}
    assets = REAL / ASSETS_REL
    if assets.is_dir():
        for p in sorted(assets.iterdir()):
            state[p.name] = sha256(p.read_bytes())
    manifest = REAL / MANIFEST_REL
    state["<manifest>"] = sha256(manifest.read_bytes()) if manifest.is_file() else None
    return state


def tree_state(root):
    out = {}
    for p in sorted(Path(root).rglob("*")):
        if p.is_file() and p.name not in ("curl.log", "dart.log"):
            out[str(p.relative_to(root))] = sha256(p.read_bytes())
    return out


def lobe_tgz(decoy=False):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tar:
        names = [("openai.svg", LOBE_SVG), ("anthropic.svg", LOBE_SVG + b"<!-- other -->\n")]
        if decoy:
            names.append(("gobble.svg", DECOY_SVG))
        for name, data in names:
            info = tarfile.TarInfo("package/icons/" + name)
            info.size = len(data)
            tar.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def write_exec(path, text):
    with open(str(path), "w", newline="\n") as f:
        f.write(text)
    path.chmod(path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


class Case(unittest.TestCase):
    """One temporary tree per test, plus the H1 check that the real tree did not move."""

    def setUp(self):
        self.before = real_state()
        self.addCleanup(self.assert_real_tree_unchanged)
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.tmp = Path(self._tmp.name)
        self.root = self.tmp / "repo"
        self.bin = self.tmp / "bin"
        self.fixtures = self.tmp / "fixtures"
        self.log = self.tmp / "curl.log"
        self.dartlog = self.tmp / "dart.log"
        for d in (self.bin, self.fixtures):
            d.mkdir()
        try:
            self.bash = find_bash(_which, _platform)
        except HarnessError as err:
            self.fail("[H5] %s" % err)
        write_exec(self.bin / "curl", '#!/bin/sh\nexec "%s" "$(dirname "$0")/curl_stub.py" "$@"\n' % Path(sys.executable).as_posix())
        with open(str(self.bin / "curl_stub.py"), "w", newline="\n") as f:
            f.write(CURL_STUB)
        write_exec(self.bin / "gobble", '#!/bin/sh\nexec "%s" "$(dirname "$0")/gobble_stub.py" "$@"\n' % Path(sys.executable).as_posix())
        with open(str(self.bin / "gobble_stub.py"), "w", newline="\n") as f:
            f.write(GOBBLE_STUB)
        write_exec(self.bin / "dart",'#!/bin/sh\necho "$@" >> "%s"\nexit 0\n' % self.dartlog.as_posix())

    def assert_real_tree_unchanged(self):
        self.assertEqual(self.before, real_state(), "[H1] the real tree's assets or manifest changed")

    def make_tree(self, license=True, notice=True, decoy=False, seed=False):
        vi = self.root / VI
        vi.mkdir(parents=True)
        for name in ("sync.sh", "ids.txt", "map.json"):
            shutil.copyfile(REAL / VI / name, vi / name)
        for name, wanted in (("gobble-LICENSE", license), ("gobble-NOTICE", notice)):
            if wanted:
                shutil.copyfile(REAL / VI / name, vi / name)
        (self.root / MANIFEST_REL).parent.mkdir(parents=True)
        (self.root / ASSETS_REL).parent.mkdir(parents=True, exist_ok=True)
        if seed:
            (self.root / ASSETS_REL).mkdir()
            (self.root / ASSETS_REL / "seed.svg").write_text("<svg>seed</svg>\n")
            (self.root / MANIFEST_REL).write_text("// seeded manifest\n")
        (self.fixtures / "pkg.tgz").write_bytes(lobe_tgz(decoy))
        try:
            (self.fixtures / "gobble.svg").write_bytes(approved_svg())
        except HarnessError as err:
            self.fail("[I1] %s" % err)

    def run_sync(self, mode="ok", meta="a"):
        env = dict(os.environ)
        # A user's BASH_ENV can reorder PATH, which would put a real curl or dart ahead of the stubs.
        env.pop("BASH_ENV", None)
        env.pop("ENV", None)
        env.update(
            PATH=str(self.bin) + os.pathsep + env.get("PATH", ""),
            STUB_LOG=str(self.log),
            STUB_FIXTURES=str(self.fixtures),
            STUB_NPM_URL=NPM_URL,
            STUB_GOBBLE_URL=GOBBLE_URL,
            STUB_GOBBLE=mode,
            STUB_GOBBLE_META=meta,
        )
        return subprocess.run(
            [self.bash, (self.root / VI / "sync.sh").as_posix()],
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            universal_newlines=True,
            timeout=120,
        )

    def urls(self):
        return self.log.read_text().split() if self.log.exists() else []

    def slurp(self, path, row):
        """Read a file the case expects; a missing one is a FAIL line, not an error."""
        self.assertTrue(Path(path).is_file(), "[%s] %s was not written" % (row, Path(path).name))
        return Path(path).read_bytes()

    def manifest_entries(self):
        text = (self.root / MANIFEST_REL).read_text()
        return dict(re.findall(r"'([^']+)':\s*'([^']+)'", text))


class Import(Case):
    def test_i1_import_and_repeat(self):
        self.make_tree()
        first = self.run_sync()
        self.assertEqual(0, first.returncode, "[I1] sync failed: %s" % first.stderr)
        assets = self.root / ASSETS_REL
        got = self.slurp(assets / "gobble.svg", "I1")
        self.assertEqual(approved_svg(), got, "[I1] gobble.svg is not the approved bytes")
        self.assertEqual(GOBBLE_SHA, sha256(got), "[I1] gobble.svg digest")
        entries = self.manifest_entries()
        self.assertEqual("assets/vendor_icons/gobble.svg", entries.get("gobble"), "[I1] gobble mapping")
        self.assertEqual("assets/vendor_icons/openai.svg", entries.get("openai"), "[I1] a Lobe mapping is kept")
        header = (self.root / MANIFEST_REL).read_text().split("const Map")[0]
        self.assertIn("@lobehub/icons-static-svg 1.94.0 (MIT)", header, "[I1] the Lobe header line stays")
        gobble_lines = [l for l in header.splitlines() if GOBBLE_URL in l]
        self.assertEqual(1, len(gobble_lines), "[I1] exactly one header line names Gobble's source URL")
        self.assertIn(GOBBLE_SHA, gobble_lines[0], "[I1] the header line carries the digest")
        self.assertIn("Apache-2.0", gobble_lines[0], "[I1] the header line names Apache-2.0")
        self.assertNotIn("MIT", gobble_lines[0], "[I1] Gobble is never labelled MIT")
        counted = re.search(r"// (\d+) of (\d+) known upstream ids", header)
        self.assertIsNotNone(counted, "[I1] count line")
        self.assertEqual(len(entries), int(counted.group(1)), "[I1] the count line counts gobble as matched")
        for name in ("LICENSE", "NOTICE"):
            self.assertEqual(
                (self.root / VI / ("gobble-" + name)).read_bytes(),
                self.slurp(assets / ("gobble-" + name), "I1"),
                "[I1] gobble-%s is the committed input" % name,
            )
        source = self.slurp(assets / "gobble-SOURCE.txt", "I1").decode("utf-8")
        # "LICENSE" and "NOTICE" alone are substrings of "gobble-LICENSE": assert the mapping phrases.
        for needle in (
            GOBBLE_URL,
            GOBBLE_SHA,
            "Apache-2.0",
            "gobble-LICENSE is the upstream LICENSE file",
            "gobble-NOTICE is the upstream NOTICE file",
        ):
            self.assertIn(needle, source, "[I1] gobble-SOURCE.txt names %s" % needle)
        snapshot = tree_state(self.root)
        second = self.run_sync()
        self.assertEqual(0, second.returncode, "[I1] second sync failed: %s" % second.stderr)
        self.assertEqual(snapshot, tree_state(self.root), "[I1] a second run is not byte-identical")

    def test_h3_dart_stub_formats_the_manifest(self):
        self.make_tree()
        self.assertEqual(0, self.run_sync().returncode, "[H3] sync failed")
        logged = self.dartlog.read_text() if self.dartlog.exists() else ""
        self.assertIn("format", logged, "[H3] the dart stub was not called with format")
        self.assertIn("vendor_icon_manifest.g.dart", logged, "[H3] the dart stub was not given the manifest")

    def test_h1_writes_only_under_its_temporary_tree(self):
        self.make_tree()
        self.assertEqual(0, self.run_sync().returncode, "[H1] sync failed")
        self.assertTrue((self.root / ASSETS_REL / "openai.svg").is_file(), "[H1] output is under the temporary tree")

    def test_i8_lobe_decoy_does_not_take_gobble(self):
        self.make_tree(decoy=True)
        result = self.run_sync()
        self.assertEqual(0, result.returncode, "[I8] sync failed: %s" % result.stderr)
        got = self.slurp(self.root / ASSETS_REL / "gobble.svg", "I8")
        self.assertNotEqual(DECOY_SVG, got, "[I8] Lobe's gobble.svg took over the icon")
        self.assertEqual(approved_svg(), got, "[I8] gobble.svg is not the approved bytes")
        self.assertEqual("assets/vendor_icons/gobble.svg", self.manifest_entries().get("gobble"), "[I8] mapping")

    def test_i7_digest_only_identity(self):
        self.make_tree()
        self.assertEqual(0, self.run_sync(meta="a").returncode, "[I7] first run failed")
        self.assertEqual([NPM_URL, GOBBLE_URL], self.urls(), "[I7] the downloads are not exactly the npm tarball and the icon URL")
        for url in self.urls():
            for word in ("release", "/tags", "api.github.com", "/commit"):
                self.assertNotIn(word, url, "[I7] %s in a download URL" % word)
        snapshot = tree_state(self.root)
        self.assertEqual(0, self.run_sync(meta="b").returncode, "[I7] second run failed")
        self.assertEqual(snapshot, tree_state(self.root), "[I7] different simulated Gobble metadata changed the outputs")
        source = self.slurp(self.root / ASSETS_REL / "gobble-SOURCE.txt", "I7").decode("utf-8")
        header = (self.root / MANIFEST_REL).read_text().split("const Map")[0]
        gobble_line = [l for l in header.splitlines() if GOBBLE_URL in l]
        self.assertEqual(1, len(gobble_line), "[I7] exactly one manifest header line names Gobble")
        for label, text in (("gobble-SOURCE.txt", source), ("manifest Gobble header line", gobble_line[0])):
            self.assertIsNone(re.search(r"\bv?\d+\.\d+\.\d+\b", text), "[I7] %s holds a version" % label)
            self.assertIsNone(re.search(r"\b[0-9a-f]{40}\b", text), "[I7] %s holds a commit" % label)
            self.assertIsNone(re.search(r"\d{4}-\d{2}-\d{2}|\d{2}:\d{2}", text), "[I7] %s holds a timestamp" % label)
            for word in ("version", "tag", "release", "commit"):
                self.assertNotIn(word, text.lower(), "[I7] %s mentions %s" % (label, word))
        text = (self.root / VI / "sync.sh").read_text()
        self.assertIn("GOBBLE_ICON_SHA256=" + GOBBLE_SHA, text, "[I7] the digest pin")
        self.assertIn("GOBBLE_ICON_URL=" + GOBBLE_URL, text, "[I7] the branch URL")
        self.assertNotIn("GOBBLE_ICON_REF", text, "[I7] no ref pin")

    def test_i7_altered_bytes_fail(self):
        self.make_tree(seed=True)
        result = self.run_sync(mode="altered")
        self.assertNotEqual(0, result.returncode, "[I7] altered bytes were accepted")


class Failures(Case):
    """I2: each failure exits nonzero and leaves a seeded tree byte-identical."""

    def check_fails(self, row, **kwargs):
        mode = kwargs.pop("mode", "ok")
        self.make_tree(seed=True, **kwargs)
        snapshot = tree_state(self.root / "apps")
        result = self.run_sync(mode=mode)
        self.assertNotEqual(0, result.returncode, "[%s] sync succeeded" % row)
        self.assertTrue(result.stderr.strip(), "[%s] no message on stderr" % row)
        self.assertEqual(snapshot, tree_state(self.root / "apps"), "[%s] outputs changed by a failed sync" % row)

    def test_i2_http_error(self):
        self.check_fails("I2 http-error", mode="http_error")

    def test_i2_transfer_failure(self):
        self.check_fails("I2 transfer-failure", mode="transfer")

    def test_i2_html_body(self):
        self.check_fails("I2 html-body", mode="html")

    def test_i2_altered_bytes(self):
        self.check_fails("I2 altered-bytes", mode="altered")

    def test_i2_missing_license(self):
        self.check_fails("I2 missing-license", license=False)

    def test_i2_missing_notice(self):
        self.check_fails("I2 missing-notice", notice=False)


class Real(unittest.TestCase):
    """The committed tree itself."""

    def test_committed_icon_and_mapping(self):
        try:
            committed = approved_svg()
        except HarnessError as err:
            self.fail("[I1] %s" % err)
        self.assertEqual(GOBBLE_SHA, sha256(committed), "[I1] the committed gobble.svg digest")
        text = (REAL / MANIFEST_REL).read_text()
        self.assertIn("'gobble': 'assets/vendor_icons/gobble.svg',", text, "[I3] the committed manifest has gobble")
        ids = (REAL / VI / "ids.txt").read_text().split()
        self.assertEqual(1, ids.count("gobble"), "[I1] ids.txt lists gobble once")

    def test_committed_inputs_match_bundle(self):
        for name in ("LICENSE", "NOTICE"):
            src = REAL / VI / ("gobble-" + name)
            dst = REAL / ASSETS_REL / ("gobble-" + name)
            self.assertTrue(src.is_file(), "[I1] gobble-%s input is committed" % name)
            self.assertTrue(dst.is_file(), "[I1] gobble-%s is bundled" % name)
            self.assertEqual(src.read_bytes(), dst.read_bytes(),"[I1] bundled gobble-%s differs from its input" % name)


class Harness(unittest.TestCase):
    def test_h5_wsl_launcher_is_refused_on_windows(self):
        for path in (r"C:\Windows\System32\bash.exe", r"C:\Users\u\AppData\Local\Microsoft\WindowsApps\bash.exe"):
            with self.assertRaises(HarnessError, msg="[H5] %s was accepted" % path):
                find_bash(lambda _name, p=path: p, "win32")
        ok = r"C:\Program Files\Git\usr\bin\bash.exe"
        self.assertEqual(ok, find_bash(lambda _name: ok, "win32"), "[H5] Git Bash is refused")
        self.assertEqual("/bin/bash", find_bash(lambda _name: "/bin/bash", "darwin"), "[H5] a POSIX bash is refused")

    def test_h5_the_runs_use_the_checked_bash(self):
        try:
            found = find_bash(_which, _platform)
        except HarnessError as err:
            self.fail("[H5] %s" % err)
        self.assertTrue(found, "[H5] the harness bash")

    def test_h6_a_failure_names_its_case_and_the_run_continues(self):
        class Inner(unittest.TestCase):
            def test_a_fails(self):
                self.fail("[ROW] named failure")

            def test_b_runs(self):
                pass

        stream = io.StringIO()
        result = unittest.TextTestRunner(stream=stream, verbosity=0).run(unittest.defaultTestLoader.loadTestsFromTestCase(Inner))
        self.assertEqual(2, result.testsRun, "[H6] the run stopped after a failure")
        self.assertIn("FAIL: test_a_fails", stream.getvalue(), "[H6] no FAIL line naming the case")
        self.assertIn("[ROW] named failure", stream.getvalue(), "[H6] the failure text is lost")


if __name__ == "__main__":
    unittest.main()
