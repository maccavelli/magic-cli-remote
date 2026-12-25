#!/usr/bin/env python3
"""Tests for scripts/vulncheck.py, the govulncheck gate.

Run from the repository root:  make test-scripts
                          or:  python3 -m unittest discover -s scripts -p '*_test.py'

One test per row of 0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md, Amendment A (G1 to G18, and G20 to G22 from the follow-up pass). Standard
library only, no network: govulncheck is never run; its report is a fixture file (GO_VULNCHECK_INPUT) or the result of
a patched subprocess.run. The fixtures follow `govulncheck -show verbose` output (v1.9.0).
"""

from __future__ import annotations

import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import vulncheck  # noqa: E402

GATE = HERE / "vulncheck.py"

BANNER = """Fetching vulnerabilities from the database...

Checking the code against the vulnerabilities...

The package pattern matched the following 2 root packages:
  example.com/m/cmd/a
  example.com/m/internal/b
Govulncheck scanned the following 3 modules and the go1.27.5 standard library:
  example.com/m
  golang.org/x/crypto@v0.60.0
  golang.org/x/net@v0.64.0
"""

CLEAN = BANNER + "\nNo vulnerabilities found.\n"

# The pre-change tree's real report (c2f0e7a5, go1.27.5, x/net v0.62.0), its findings part verbatim.
PRE_CHANGE = BANNER + """
=== Symbol Results ===

Vulnerability #1: GO-2026-7051
    Excessive CPU consumption in IDNA processing in net/http
  More info: https://pkg.go.dev/vuln/GO-2026-7051
  Module: golang.org/x/net
    Found in: golang.org/x/net@v0.62.0
    Fixed in: golang.org/x/net@v0.64.0
    Example traces found:
      #1: internal/daemon/daemon.go:523:26: daemon.Run calls http.Server.Serve, which eventually calls idna.Profile.ToASCII
      #2: internal/certs/acme.go:167:29: certs.EnsureACME calls certmagic.NewCache, which eventually calls idna.ToASCII

=== Package Results ===

No other vulnerabilities found.

=== Module Results ===

Vulnerability #1: GO-2026-7052
    Excessive CPU usage in ReverseProxy when forwarding many trailers in
    net/http/httputil
  More info: https://pkg.go.dev/vuln/GO-2026-7052
  Module: golang.org/x/net
    Found in: golang.org/x/net@v0.62.0
    Fixed in: golang.org/x/net@v0.64.0

Vulnerability #2: GO-2026-5932
    The golang.org/x/crypto/openpgp package is unmaintained, unsafe by design,
    and has known security issues
  More info: https://pkg.go.dev/vuln/GO-2026-5932
  Module: golang.org/x/crypto
    Found in: golang.org/x/crypto@v0.58.0
    Fixed in: golang.org/x/crypto@v0.58.1-0.20261009181718-2f1f834330b2

Your code is affected by 1 vulnerability from 1 module.
This scan also found 0 vulnerabilities in packages you import and 2
vulnerabilities in modules you require, but your code doesn't appear to call
these vulnerabilities.
"""

ALLOW_5932 = "GO-2026-5932\tgolang.org/x/crypto\t2026-09-29\tfixture\n"


def vuln(vid: str) -> str:
    """One finding block as govulncheck prints it."""
    return (
        f"Vulnerability #1: {vid}\n    A fixture advisory\n  More info: https://pkg.go.dev/vuln/{vid}\n"
        "  Module: golang.org/x/crypto\n    Found in: golang.org/x/crypto@v0.57.0\n    Fixed in: N/A\n\n"
    )


def report(called: str | None = None, imported: str | None = None, required: str | None = None) -> str:
    """A whole verbose report with the three sections; None leaves a section empty."""
    parts = [BANNER, "\n=== Symbol Results ===\n\n"]
    parts.append(vuln(called) if called else "No vulnerabilities found.\n\n")
    parts.append("=== Package Results ===\n\n")
    parts.append(vuln(imported) if imported else "No other vulnerabilities found.\n\n")
    parts.append("=== Module Results ===\n\n")
    parts.append(vuln(required) if required else "No other vulnerabilities found.\n\n")
    parts.append("Your code is affected by 0 vulnerabilities.\n")
    return "".join(parts)


class GateCase(unittest.TestCase):
    """Runs vulncheck.main in-process, against a fixture report or a patched govulncheck."""

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name)
        self.allow = self.dir / "allow.txt"
        self.allow.write_text(ALLOW_5932, encoding="utf-8")
        self.empty_allow = self.dir / "empty-allow.txt"
        self.empty_allow.write_text("", encoding="utf-8")

    def gate(self, text: str, allow: Path) -> tuple[int, str, str]:
        """The gate on saved output, as GO_VULNCHECK_INPUT gives it."""
        src = self.dir / "in.txt"
        src.write_text(text, encoding="utf-8")
        env = {"GO_VULNCHECK_INPUT": str(src), "GO_VULNCHECK_ALLOW": str(allow)}
        return self.call(env)

    def gate_run(self, text: str, rc: int, allow: Path, which: str | None = "/fake/bin/govulncheck"):
        """The gate running a patched govulncheck that prints text and exits rc."""
        done = subprocess.CompletedProcess(args=[], returncode=rc, stdout=text)
        with mock.patch.object(vulncheck.shutil, "which", return_value=which) as w, mock.patch.object(
            vulncheck.subprocess, "run", return_value=done
        ) as run:
            got = self.call({"GO_VULNCHECK_ALLOW": str(allow)})
        return got, w, run

    def call(self, env: dict) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = vulncheck.main(env)
        return code, out.getvalue(), err.getvalue()


class Accepts(GateCase):
    def test_g01_clean_report_passes(self) -> None:
        code, out, err = self.gate(CLEAN, self.empty_allow)
        self.assertEqual(code, 0, err)
        self.assertIn("vulncheck: clear.", out)

    def test_g02_clean_report_warns_stale_entry(self) -> None:
        code, out, err = self.gate(CLEAN, self.allow)
        self.assertEqual(code, 0, err)
        self.assertIn("vulncheck: clear.", out)
        self.assertIn("GO-2026-5932 is allowlisted but no longer reported", err)

    def test_g03_allowlisted_required_passes(self) -> None:
        code, out, err = self.gate(report(required="GO-2026-5932"), self.allow)
        self.assertEqual(code, 0, err)
        self.assertIn("allowlisted required-module findings: GO-2026-5932", out)

    def test_g04_sections_without_findings_pass(self) -> None:
        code, out, err = self.gate(report(), self.allow)
        self.assertEqual(code, 0, err)
        self.assertIn("vulncheck: clear.", out)
        self.assertIn("GO-2026-5932 is allowlisted but no longer reported", err)


class Findings(GateCase):
    def test_g05_required_not_allowlisted_fails(self) -> None:
        code, _, err = self.gate(report(required="GO-2026-5932"), self.empty_allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-5932 affects a required module and is not in", err)
        self.assertIn("govulncheck -show verbose (tail)", err)

    def test_g05b_another_required_id_fails(self) -> None:
        code, _, err = self.gate(report(required="GO-2026-6354"), self.allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-6354 affects a required module", err)

    def test_g06_allowlisted_imported_fails(self) -> None:
        code, _, err = self.gate(report(imported="GO-2026-5932"), self.allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-5932 is imported by this module. It is allowlisted only", err)

    def test_g06b_allowlisted_called_fails(self) -> None:
        code, _, err = self.gate(report(called="GO-2026-5932"), self.allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-5932 is called by this module. It is allowlisted only", err)

    def test_g07_called_not_allowlisted_fails(self) -> None:
        code, _, err = self.gate(report(called="GO-2026-7051"), self.allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-7051 is called by this module.", err)
        self.assertNotIn("GO-2026-7051 is called by this module. It is allowlisted", err)

    def test_g08_pre_change_report_fails(self) -> None:
        code, out, err = self.gate(PRE_CHANGE, self.allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-7051 is called by this module.", err)
        self.assertIn("GO-2026-7052 affects a required module and is not in", err)
        self.assertNotIn("GO-2026-5932 affects", err)
        self.assertNotIn("vulncheck: clear", out)


class Refusals(GateCase):
    def test_g09_partial_sections_refused(self) -> None:
        for keep in ("=== Symbol Results ===", "=== Package Results ===", "=== Module Results ==="):
            with self.subTest(dropped_all_but=keep):
                text = report()
                for heading in ("=== Symbol Results ===", "=== Package Results ===", "=== Module Results ==="):
                    if heading != keep:
                        text = text.replace(heading + "\n", "")
                code, out, err = self.gate(text, self.allow)
                self.assertEqual(code, 2, out + err)
                self.assertIn("refusing to pass blind", err)

    def test_g09b_two_of_three_sections_refused(self) -> None:
        headings = ("=== Symbol Results ===", "=== Package Results ===", "=== Module Results ===")
        for dropped in headings:
            with self.subTest(dropped=dropped):
                code, out, err = self.gate(report().replace(dropped + "\n", ""), self.allow)
                self.assertEqual(code, 2, out + err)
                self.assertIn("refusing to pass blind", err)

    def test_g10_bare_clean_line_refused(self) -> None:
        code, out, err = self.gate("No vulnerabilities found.\n", self.allow)
        self.assertEqual(code, 2, out + err)
        self.assertIn("refusing to pass blind", err)

    def test_g11_empty_output_refused(self) -> None:
        code, out, err = self.gate("", self.allow)
        self.assertEqual(code, 2, out + err)
        self.assertIn("refusing to pass blind", err)

    def test_g12_clean_shape_with_exit_3_refused(self) -> None:
        (code, out, err), _, _ = self.gate_run(CLEAN, 3, self.empty_allow)
        self.assertEqual(code, 2, out + err)
        self.assertIn("refusing to pass blind", err)


    def test_g21_exit_3_without_recognised_finding_refused(self) -> None:
        # Owner, 2026-12-11: exit 3 with all three sections but no finding the parser recognises is not clear.
        unparsed = report().replace("No vulnerabilities found.\n", "Vulnerability GO-2026-7051 (unparsed shape)\n", 1)
        for name, text in (("no finding lines", report()), ("unparsed shape", unparsed)):
            with self.subTest(case=name):
                (code, out, err), _, _ = self.gate_run(text, 3, self.empty_allow)
                self.assertEqual(code, 2, out + err)
                self.assertIn("refusing to pass blind", err)
                self.assertNotIn("vulncheck: clear", out)

    def test_g21b_exit_3_with_called_finding_fails(self) -> None:
        (code, _, err), _, _ = self.gate_run(report(called="GO-2026-7051"), 3, self.empty_allow)
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-7051 is called by this module.", err)


class Running(GateCase):
    def test_g13_govulncheck_missing(self) -> None:
        (code, _, err), _, run = self.gate_run(CLEAN, 0, self.empty_allow, which=None)
        self.assertEqual(code, 2)
        self.assertIn("govulncheck not found in PATH", err)
        self.assertIn("go install golang.org/x/vuln/cmd/govulncheck@v1.9.0", err)
        run.assert_not_called()

    def test_g14_unreachable_database_skips(self) -> None:
        # govulncheck's wording: "fetching vulnerabilities: <cause>" (x/vuln v1.9.0 internal/vulncheck/fetch.go).
        for cause in (
            'Get "https://vuln.go.dev/index/modules.json.gz": dial tcp: lookup vuln.go.dev: no such host',
            "Get ...: Proxy refused",
            "i/o TIMEOUT",
        ):
            with self.subTest(cause=cause):
                text = "Fetching vulnerabilities from the database...\ngovulncheck: fetching vulnerabilities: " + cause
                (code, out, err), _, _ = self.gate_run(text + "\n", 1, self.empty_allow)
                self.assertEqual(code, 0, out + err)
                self.assertIn("could not reach the vulnerability database; skipped.", err)

    def test_g20_only_database_fetch_errors_skip(self) -> None:
        # Owner, 2026-12-11: a real report (ReverseProxy in an advisory), a module-fetch failure naming the Go
        # module proxy, or a network word outside a database fetch error is never a skip.
        cases = {
            "report with ReverseProxy": (PRE_CHANGE, 1),
            "module fetch via proxy.golang.org": (
                "go: golang.org/x/net@v0.64.0: reading https://proxy.golang.org/golang.org/x/net/@v/v0.64.0.mod: "
                "404 Not Found\n",
                1,
            ),
            "bare no such host": ("dial tcp: lookup vuln.go.dev: no such host\n", 1),
            "fetch error plus a finding": (
                "govulncheck: fetching vulnerabilities: i/o timeout\n" + vuln("GO-2026-7051"),
                1,
            ),
        }
        for name, (text, rc) in cases.items():
            with self.subTest(case=name):
                (code, out, err), _, _ = self.gate_run(text, rc, self.allow)
                self.assertEqual(code, 1, out + err)
                self.assertNotIn("skipped", err)

    def test_g15_govulncheck_failure_fails(self) -> None:
        (code, _, err), _, _ = self.gate_run("go: errors parsing go.mod\n", 1, self.empty_allow)
        self.assertEqual(code, 1)
        self.assertIn("govulncheck exited 1", err)
        self.assertIn("errors parsing go.mod", err)

    def test_g16_runs_govulncheck_verbose_at_root(self) -> None:
        (code, out, err), which, run = self.gate_run(CLEAN, 0, self.empty_allow)
        self.assertEqual(code, 0, out + err)
        which.assert_called_once_with("govulncheck")
        run.assert_called_once()
        args, kwargs = run.call_args
        self.assertEqual(args[0], ["/fake/bin/govulncheck", "-show", "verbose", "./..."])
        self.assertEqual(Path(kwargs["cwd"]).resolve(), HERE.parent.resolve())
        self.assertIs(kwargs.get("stderr"), subprocess.STDOUT)
        self.assertFalse(kwargs.get("shell", False))


class Allowlist(GateCase):
    def test_g17_allowlist_parsing(self) -> None:
        text = (
            "# a comment\r\n"
            "\r\n"
            "   # an indented comment\n"
            "GO-2026-0002\tmod\t2026-01-01\treason with\ttabs\r\n"
            "  GO-2026-0001 \tmod\n"
            "GO-2026-0002\tduplicate\n"
        )
        self.allow.write_text(text, encoding="utf-8")
        self.assertEqual(vulncheck.read_allowlist(self.allow), ["GO-2026-0001", "GO-2026-0002"])

    def test_g17b_absent_allowlist_is_empty(self) -> None:
        self.assertEqual(vulncheck.read_allowlist(self.dir / "missing.txt"), [])
        code, _, err = self.gate(report(required="GO-2026-5932"), self.dir / "missing.txt")
        self.assertEqual(code, 1)
        self.assertIn("GO-2026-5932 affects a required module and is not in", err)


class RelativeInput(GateCase):
    def test_g22_relative_input_resolves_against_repo_root(self) -> None:
        # Review minor M1: like GO_VULNCHECK_ALLOW, a relative GO_VULNCHECK_INPUT is read from the repository
        # root, not the caller's cwd. The root is patched to the temp dir; the cwd stays wherever the test runs.
        (self.dir / "rel-in.txt").write_text(CLEAN, encoding="utf-8")
        self.assertNotEqual(Path.cwd().resolve(), self.dir.resolve())
        with mock.patch.object(vulncheck, "REPO_ROOT", self.dir):
            code, out, err = self.call({"GO_VULNCHECK_INPUT": "rel-in.txt", "GO_VULNCHECK_ALLOW": str(self.empty_allow)})
        self.assertEqual(code, 0, err)
        self.assertIn("vulncheck: clear.", out)


class Process(GateCase):
    """The script as a process, the way `make vulncheck` and scripts/go-precheck.sh run it."""

    def run_script(self, text: str, allow: Path) -> subprocess.CompletedProcess:
        src = self.dir / "in.txt"
        src.write_text(text, encoding="utf-8")
        env = dict(os.environ, GO_VULNCHECK_INPUT=str(src), GO_VULNCHECK_ALLOW=str(allow), PYTHONDONTWRITEBYTECODE="1")
        return subprocess.run(
            [sys.executable, str(GATE)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, check=False
        )

    def test_g18_script_process_clean(self) -> None:
        done = self.run_script(CLEAN, self.empty_allow)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("vulncheck: clear.", done.stdout)

    def test_g18b_script_process_finding(self) -> None:
        done = self.run_script(PRE_CHANGE, self.allow)
        self.assertEqual(done.returncode, 1, done.stderr)
        self.assertIn("GO-2026-7051 is called by this module.", done.stderr)


if __name__ == "__main__":
    unittest.main()
