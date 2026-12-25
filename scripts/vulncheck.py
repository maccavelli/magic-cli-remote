#!/usr/bin/env python3
"""govulncheck gate: no dependency with a known advisory.

Decisions: 0174-MADR-keep-dependencies-free-of-known-advisories.md (D3, D4), and
0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md (Amendment A, rows G1 to G22), which ported the gate from
its shell predecessor and taught it govulncheck's clean report.

govulncheck reports findings at three levels: code this module calls ("Symbol Results"), packages it imports
("Package Results") and modules it requires ("Module Results"). Its "No vulnerabilities found" line under Symbol
Results speaks for the first level only, so a gate that trusts it misses the other two. This one fails on:
  - any called or imported finding, allowlisted or not;
  - any required-module finding not listed in scripts/vulncheck-allow.txt.
An allowlisted ID is accepted only at the module level: if it ever reaches the imported or called level, the reason
it was allowed no longer holds.

A module with no finding at any level gets no sections at all: the verbose report lists what it scanned and ends with
"No vulnerabilities found.". That report, with govulncheck's exit status 0, is clear. Any other output without the
three sections is refused rather than passed.

Usage: python3 scripts/vulncheck.py      (make vulncheck; called by scripts/go-precheck.sh)
Exit:  0 clear (or the vulnerability database unreachable) · 1 a finding, or govulncheck failed ·
       2 govulncheck missing or its output unrecognised.
Env:
  GO_VULNCHECK_INPUT=<file>   (relative: to the repository root) read saved `govulncheck -show verbose` output instead of running it (its exit status is
                              taken as 0)
  GO_VULNCHECK_ALLOW=<file>   allowlist to use (default scripts/vulncheck-allow.txt)

Standard library only. Its tests are scripts/vulncheck_test.py, run by `make test-scripts`.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Mapping, NamedTuple

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_ALLOW = "scripts/vulncheck-allow.txt"
GOVULNCHECK_PIN = "golang.org/x/vuln/cmd/govulncheck@v1.9.0"

SECTIONS = {
    "=== Symbol Results ===": "called",
    "=== Package Results ===": "imported",
    "=== Module Results ===": "required",
}
SCAN_BANNER = "Govulncheck scanned the following"
CLEAN_LINE = "No vulnerabilities found."
# Exit 3 is govulncheck's "called vulnerabilities found"; the parse reports them.
EXIT_FOUND = 3
# govulncheck wraps every vulnerability-database fetch failure as "fetching vulnerabilities: <cause>"
# (golang.org/x/vuln@v1.9.0 internal/vulncheck/fetch.go:29); only such a line, with a network cause, is a skip.
DB_FETCH_ERROR = re.compile(
    r"fetching vulnerabilities: .*(no such host|connection refused|timeout|dial tcp|proxy)", re.IGNORECASE
)
FINDING = re.compile(r"^Vulnerability #[0-9]+: (\S+)")
TAIL_LINES = 30


class Result(NamedTuple):
    code: int
    out: list[str]
    err: list[str]


def read_allowlist(path: Path) -> list[str]:
    """The allowlisted IDs: the first tab-separated field of each line that is not blank or a comment."""
    if not path.is_file():
        return []
    ids = set()
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        vid = "".join(line.split("\t", 1)[0].split())
        if vid:
            ids.add(vid)
    return sorted(ids)


def parse_findings(lines: list[str]) -> list[tuple[str, str]]:
    """(level, ID) for each finding, the level taken from the section it is listed under."""
    findings = []
    level = ""
    for line in lines:
        if line in SECTIONS:
            level = SECTIONS[line]
            continue
        m = FINDING.match(line)
        if m and level:
            findings.append((level, m.group(1)))
    return findings


def is_clean_report(lines: list[str]) -> bool:
    """govulncheck's verbose report of a module with no finding at any level."""
    non_blank = [line.strip() for line in lines if line.strip()]
    return (
        bool(non_blank)
        and non_blank[-1] == CLEAN_LINE
        and any(line.startswith(SCAN_BANNER) for line in non_blank)
        and not any(line in SECTIONS for line in lines)
    )


def tail(lines: list[str]) -> list[str]:
    return ["  " + line for line in lines[-TAIL_LINES:]]


def evaluate(text: str, rc: int, allowed: list[str], allow_name: str) -> Result:
    """Judge one govulncheck run: its output and its exit status."""
    lines = text.splitlines()
    err: list[str] = []

    if rc not in (0, EXIT_FOUND):
        # An unreachable database is not a finding and must not make offline work impossible. A report with a
        # finding in it, or any other failure that merely mentions a proxy, is never a skip.
        if not any(FINDING.match(line) for line in lines) and any(DB_FETCH_ERROR.search(line) for line in lines):
            return Result(0, [], ["vulncheck: could not reach the vulnerability database; skipped."])
        return Result(1, [], [f"vulncheck: govulncheck exited {rc}:"] + tail(lines))

    present = [heading for heading in SECTIONS if heading in lines]
    if not present and rc == 0 and is_clean_report(lines):
        findings: list[tuple[str, str]] = []
    elif len(present) == len(SECTIONS):
        findings = parse_findings(lines)
    else:
        missing = next((h for h in SECTIONS if h not in present), next(iter(SECTIONS)))
        return Result(
            2,
            [],
            [f'vulncheck: govulncheck output has no "{missing}" section and is not its clean report; '
             "refusing to pass blind."],
        )

    if rc == EXIT_FOUND and not any(level in ("called", "imported") or vid in allowed for level, vid in findings):
        return Result(
            2,
            [],
            ["vulncheck: govulncheck exited 3 (called vulnerabilities found) but the output has no finding "
             "this gate recognises; refusing to pass blind."],
        )

    failed = False
    accepted = []
    for level, vid in findings:
        if level in ("called", "imported"):
            if vid in allowed:
                err.append(
                    f"vulncheck: {vid} is {level} by this module. It is allowlisted only as a required module "
                    "that is not in the build, so that no longer holds."
                )
            else:
                err.append(f"vulncheck: {vid} is {level} by this module.")
            failed = True
        elif vid in allowed:
            accepted.append(vid)
        else:
            err.append(f"vulncheck: {vid} affects a required module and is not in {allow_name}.")
            failed = True

    reported = {vid for _, vid in findings}
    for vid in allowed:
        if vid not in reported:
            err.append(f"vulncheck: {vid} is allowlisted but no longer reported; remove it from {allow_name}.")

    if failed:
        return Result(1, [], err + ["vulncheck: govulncheck -show verbose (tail):"] + tail(lines))
    if accepted:
        return Result(0, ["vulncheck: clear; allowlisted required-module findings: " + " ".join(accepted)], err)
    return Result(0, ["vulncheck: clear."], err)


def run_govulncheck(exe: str) -> tuple[int, str]:
    """govulncheck -show verbose over the module, stderr merged into its output."""
    done = subprocess.run(
        [exe, "-show", "verbose", "./..."],
        cwd=str(REPO_ROOT),
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    return done.returncode, done.stdout or ""


def main(environ: Mapping[str, str] | None = None) -> int:
    env = os.environ if environ is None else environ
    allow_name = env.get("GO_VULNCHECK_ALLOW") or DEFAULT_ALLOW
    allow_path = Path(allow_name)
    if not allow_path.is_absolute():
        allow_path = REPO_ROOT / allow_path

    saved = env.get("GO_VULNCHECK_INPUT")
    if saved:
        saved_path = Path(saved)
        if not saved_path.is_absolute():
            saved_path = REPO_ROOT / saved_path
        try:
            text = saved_path.read_text(encoding="utf-8", errors="replace")
        except OSError as exc:
            print(f"vulncheck: cannot read {saved}: {exc}", file=sys.stderr)
            return 2
        rc = 0
    else:
        exe = shutil.which("govulncheck")
        if not exe:
            print("vulncheck: govulncheck not found in PATH.", file=sys.stderr)
            print(f"  install: go install {GOVULNCHECK_PIN}", file=sys.stderr)
            return 2
        rc, text = run_govulncheck(exe)

    result = evaluate(text, rc, read_allowlist(allow_path), allow_name)
    for line in result.err:
        print(line, file=sys.stderr)
    for line in result.out:
        print(line)
    return result.code


if __name__ == "__main__":
    sys.exit(main())
