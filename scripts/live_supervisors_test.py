#!/usr/bin/env python3
"""Tests for scripts/live_supervisors.py (0253-PLAN, row S19).

Run from the repository root:  make test-scripts
                          or:  python3 -m unittest discover -s scripts -p '*_test.py'

No container engine runs: `engine` is patched, so `uname -m` in the image is whatever the test says. Standard library
only, written for Python 3.9.
"""

import os
import subprocess
import sys
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import live_supervisors  # noqa: E402


def machine(name):
    """An engine stub whose image reports `uname -m` as name."""
    def engine(*args, **kwargs):
        return subprocess.CompletedProcess(list(args), 0, stdout=name + "\n", stderr="")
    return engine


class GoarchTest(unittest.TestCase):
    def test_goarch_maps_an_amd64_image(self):
        with mock.patch.object(live_supervisors, "engine", machine("x86_64")):
            self.assertEqual(live_supervisors.goarch("img"), "amd64")

    def test_goarch_refuses_an_arm64_image(self):
        # linux/arm64 is no release target (0253): a build under test for it refuses every update, so the run
        # is refused before anything is built.
        with mock.patch.object(live_supervisors, "engine", machine("aarch64")):
            with self.assertRaises(RuntimeError) as cm:
                live_supervisors.goarch("img")
        msg = str(cm.exception)
        self.assertIn("0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md", msg)
        self.assertIn("linux/amd64 host", msg)


if __name__ == "__main__":
    unittest.main()
