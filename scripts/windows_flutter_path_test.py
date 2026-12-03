"""Tests of windows-flutter-path.py: row WP1 (0251 MADR AD68). Standard library only."""

import base64
import importlib.util
import io
import subprocess
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

_spec = importlib.util.spec_from_file_location("windows_flutter_path", Path(__file__).with_name("windows-flutter-path.py"))
wfp = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(wfp)


def decoded(argv):
    return base64.b64decode(argv[argv.index("-EncodedCommand") + 1]).decode("utf-16-le")


class Script(unittest.TestCase):
    def test_writes_the_user_path_as_expand_string(self):
        script = wfp.build_script(wfp.DEFAULT_SDK_BIN)
        self.assertIn(r"'HKEY_CURRENT_USER\Environment'", script, "[WP1] the user's Path, not the machine's")
        self.assertNotIn("HKEY_LOCAL_MACHINE", script, "[WP1] the machine Path is never written")
        self.assertIn("RegistryValueKind]::ExpandString", script, "[WP1] REG_EXPAND_SZ keeps %VAR% entries expanding")
        self.assertIn("DoNotExpandEnvironmentNames", script, "[WP1] the stored value is read unexpanded")

    def test_sdk_folder_is_a_quoted_literal(self):
        script = wfp.build_script(r"C:\it's\bin")
        self.assertIn(r"$entry = 'C:\it''s\bin'", script, "[WP1] a quote in the folder is doubled, not interpreted")

    def test_already_listed_changes_nothing(self):
        script = wfp.build_script(wfp.DEFAULT_SDK_BIN)
        found = script.index("already on the user Path")
        self.assertLess(found, script.index("::SetValue("), "[WP1] the listed check comes before any write")


class Ssh(unittest.TestCase):
    def test_argv_is_a_list_with_the_encoded_script(self):
        argv = wfp.ssh_argv("win-host", "Write-Output 'é $x'")
        self.assertEqual(argv[:4], ["ssh", "-o", "ControlPath=none", "win-host"])
        self.assertEqual(argv[4:8], ["powershell", "-NoProfile", "-NonInteractive", "-EncodedCommand"])
        self.assertEqual(decoded(argv), "Write-Output 'é $x'", "[WP1] the script arrives byte for byte")

    def run_main(self, rc, stdout="", stderr=""):
        calls = []

        def run(argv, **kw):
            calls.append(argv)
            return subprocess.CompletedProcess(argv, rc, stdout, stderr)

        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            got = wfp.main(["win-host"], run=run)
        return got, calls, out.getvalue(), err.getvalue()

    def test_success_reports_the_script_line(self):
        rc, calls, out, _ = self.run_main(0, "noise\nwindows-flutter-path: added to the user Path; new sessions see it\n")
        self.assertEqual(rc, 0)
        self.assertEqual(len(calls), 1)
        self.assertIn("SetValue", decoded(calls[0]))
        self.assertEqual(out, "windows-flutter-path: added to the user Path; new sessions see it\n")

    def test_missing_sdk_is_exit_3(self):
        rc, _, out, _ = self.run_main(3, "windows-flutter-path: no flutter.bat in X\n")
        self.assertEqual(rc, 3)
        self.assertIn("no flutter.bat", out)

    def test_ssh_failure_is_exit_1(self):
        rc, _, _, err = self.run_main(255, "", "ssh: connect refused\n")
        self.assertEqual(rc, 1)
        self.assertIn("exited 255", err)
        self.assertIn("connect refused", err)


if __name__ == "__main__":
    unittest.main()
