"""Tests of scripts/prepush_guard.py (0246-PLAN P1).

Standard library only, no network and no real tree: every `subprocess.run` is patched, and the cases pin what the
guard is fed (the ref line, from argument-list git calls), how it is called (never through a shell), and that its
exit status comes back unchanged.
"""

import os
import subprocess
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

import prepush_guard  # noqa: E402

HEAD = "a" * 40
REMOTE = "b" * 40
URL = "https://example.invalid/owner/repo.git"


class FakeRun:
    """A stand-in for subprocess.run: answers the three git calls, records every call, and gives the guard's exit."""

    def __init__(self, guard_rc=0, git_rc=0):
        self.calls = []
        self.guard_rc = guard_rc
        self.git_rc = git_rc

    def __call__(self, argv, **kw):
        self.calls.append((list(argv), kw))
        if argv[0] == "git":
            out = {("rev-parse", "HEAD"): HEAD, ("rev-parse", "origin/master"): REMOTE,
                   ("rev-parse", "origin/dev"): "c" * 40, ("remote", "get-url"): URL}[(argv[1], argv[2])]
            return subprocess.CompletedProcess(argv, self.git_rc, out + "\n" if not self.git_rc else "", "fatal")
        return subprocess.CompletedProcess(argv, self.guard_rc)

    def guard_call(self):
        return [c for c in self.calls if c[0][0] != "git"][-1]


class Guard(unittest.TestCase):
    def run_main(self, fake, *args):
        with mock.patch.object(subprocess, "run", fake):
            return prepush_guard.main(list(args))

    def test_the_guard_is_fed_head_then_origin_in_that_order(self):
        fake = FakeRun()
        self.assertEqual(self.run_main(fake), 0)
        want = "refs/heads/master %s refs/heads/master %s\n" % (HEAD, REMOTE)
        self.assertEqual(fake.guard_call()[1]["input"], want, "[ref line] HEAD, then origin/master")

    def test_the_guard_is_called_with_pre_push_origin_and_the_remote_url(self):
        fake = FakeRun()
        self.run_main(fake)
        argv = fake.guard_call()[0]
        self.assertEqual(argv[0], sys.executable)
        self.assertEqual(argv[1], os.path.expanduser("~/.global-git-hooks/github-disclosure.py"))
        self.assertEqual(argv[2:], ["pre-push", "origin", URL])

    def test_no_call_goes_through_a_shell(self):
        fake = FakeRun()
        self.run_main(fake)
        self.assertEqual(len(fake.calls), 4)
        for argv, kw in fake.calls:
            self.assertIsInstance(argv, list, "an argument list, never a command string")
            self.assertFalse(kw.get("shell"), "no shell")
            self.assertNotIn("|", argv)

    def test_the_guards_exit_status_comes_back_unchanged(self):
        for rc in (0, 1, 3):
            with self.subTest(rc=rc):
                self.assertEqual(self.run_main(FakeRun(guard_rc=rc)), rc, "[exit] %d" % rc)

    def test_another_branch_is_named_in_both_refs(self):
        fake = FakeRun()
        self.run_main(fake, "dev")
        self.assertEqual(fake.guard_call()[1]["input"], "refs/heads/dev %s refs/heads/dev %s\n" % (HEAD, "c" * 40))

    def test_a_failing_git_call_stops_before_the_guard_and_exits_two(self):
        fake = FakeRun(git_rc=128)
        self.assertEqual(self.run_main(fake), 2)
        self.assertFalse([c for c in fake.calls if c[0][0] != "git"], "the guard is never run on a bad ref")

    def test_extra_arguments_are_refused(self):
        self.assertEqual(self.run_main(FakeRun(), "a", "b"), 2)


if __name__ == "__main__":
    unittest.main()
