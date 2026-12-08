#!/usr/bin/env python3
"""Run the global disclosure guard over the commits a push would send (AGENTS.md, "Host identifiers never appear in
records"; 0246-PLAN P1, the owner's ruling "Keep it in P1 (Recommended)").

Usage:
  python3 scripts/prepush_guard.py [BRANCH]    BRANCH defaults to master

It reads HEAD and origin/BRANCH with `git rev-parse` and the URL of origin with `git remote get-url origin`, each an
argument-list call, then writes the one ref line the guard's pre-push mode expects,

  refs/heads/BRANCH <HEAD> refs/heads/BRANCH <origin/BRANCH>

to the stdin of `python3 ~/.global-git-hooks/github-disclosure.py pre-push origin <URL>`. Its exit status is the
guard's, unchanged: 1 is a refusal, and nothing is pushed on it. No shell is involved. Standard library only, and
written for the oldest python3 a developer's macOS ships (3.9).

Exit status: the guard's; 2 when git or the guard cannot be run.
"""

import os
import subprocess
import sys

GUARD = os.path.join("~", ".global-git-hooks", "github-disclosure.py")


def git(*args):
    """The stripped stdout of a git command, or raise OSError naming it."""
    proc = subprocess.run(["git", *args], capture_output=True, text=True, check=False)
    out = (proc.stdout or "").strip()
    if proc.returncode != 0 or not out:
        raise OSError("git %s failed (exit %d): %s" % (" ".join(args), proc.returncode, (proc.stderr or "").strip()))
    return out


def ref_line(branch, head, remote_head):
    return "refs/heads/%s %s refs/heads/%s %s\n" % (branch, head, branch, remote_head)


def run_guard(branch="master", python=None):
    """The guard's exit status over the commits HEAD has beyond origin/branch."""
    head = git("rev-parse", "HEAD")
    remote_head = git("rev-parse", "origin/" + branch)
    url = git("remote", "get-url", "origin")
    argv = [python or sys.executable, os.path.expanduser(GUARD), "pre-push", "origin", url]
    proc = subprocess.run(argv, input=ref_line(branch, head, remote_head), text=True, check=False)
    return proc.returncode


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    if len(args) > 1 or args[:1] in (["-h"], ["--help"]):
        print(__doc__)
        return 2
    try:
        return run_guard(args[0] if args else "master")
    except OSError as exc:
        print("prepush_guard: %s" % exc, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
