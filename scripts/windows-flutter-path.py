#!/usr/bin/env python3
"""Check, and repair if missing, a Windows host's Flutter SDK `bin` on that user's `Path`, over ssh.

0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD68 (row WP1): a
non-interactive ssh session on the Windows laptop finds `flutter` and `dart`
only through the user's `Path`, and `make ci-windows` runs the generator's Dart
check there. A run that finds the folder already listed changes nothing; that is
the usual case. Otherwise it adds the folder to one registry value,
`HKEY_CURRENT_USER\\Environment\\Path`, written as REG_EXPAND_SZ so the `%VAR%`
entries it holds keep expanding. A program run through run-heavy needs its full
name (`flutter.bat`), because run-heavy starts it without a shell.

Usage:
  python3 scripts/windows-flutter-path.py <ssh-target> [--sdk-bin '%USERPROFILE%\\sdk\\flutter\\bin'] [--dry-run]

The PowerShell runs as -EncodedCommand (UTF-16LE, base64), so the remote login
shell, which is bash on the laptop, never parses a `$`. Exit status: 0 when the
folder is on the user's Path after the run, 1 when ssh or PowerShell fails, 3 when
the folder holds no flutter.bat.

Python 3.9 or later (AGENTS.md's floor for scripts), standard library only.
"""

from __future__ import annotations

import argparse
import base64
import subprocess
import sys

DEFAULT_SDK_BIN = r"%USERPROFILE%\sdk\flutter\bin"

# {sdk} is substituted as a single-quoted PowerShell literal; nothing else in
# the template is formatted.
TEMPLATE = r"""
$ErrorActionPreference = 'Stop'
$entry = {sdk}
$expanded = [Environment]::ExpandEnvironmentVariables($entry)
if (-not (Test-Path -LiteralPath (Join-Path $expanded 'flutter.bat'))) {
    Write-Output "windows-flutter-path: no flutter.bat in $expanded"
    exit 3
}
$key = 'HKEY_CURRENT_USER\Environment'
$raw = (Get-Item 'HKCU:\Environment').GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
$parts = @($raw -split ';' | Where-Object { $_ -ne '' })
foreach ($p in $parts) {
    if ($p.TrimEnd('\') -ieq $entry.TrimEnd('\') -or [Environment]::ExpandEnvironmentVariables($p).TrimEnd('\') -ieq $expanded.TrimEnd('\')) {
        Write-Output 'windows-flutter-path: already on the user Path; nothing changed'
        exit 0
    }
}
[Microsoft.Win32.Registry]::SetValue($key, 'Path', (($parts + $entry) -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
Write-Output 'windows-flutter-path: added to the user Path; new sessions see it'
exit 0
"""


def ps_literal(text: str) -> str:
    """A single-quoted PowerShell string literal holding text verbatim."""
    return "'" + text.replace("'", "''") + "'"


def build_script(sdk_bin: str) -> str:
    return TEMPLATE.replace("{sdk}", ps_literal(sdk_bin))


def encode(script: str) -> str:
    """PowerShell's -EncodedCommand form: base64 of the UTF-16LE text."""
    return base64.b64encode(script.encode("utf-16-le")).decode("ascii")


def ssh_argv(target: str, script: str) -> list[str]:
    return ["ssh", "-o", "ControlPath=none", target,
            "powershell", "-NoProfile", "-NonInteractive", "-EncodedCommand", encode(script)]


def main(argv: list[str] | None = None, run=subprocess.run) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("target", help="the ssh target of the Windows host")
    parser.add_argument("--sdk-bin", default=DEFAULT_SDK_BIN,
                        help="the Flutter SDK's bin folder on that host; %%VAR%% entries are kept unexpanded")
    parser.add_argument("--dry-run", action="store_true", help="print the PowerShell and do nothing")
    args = parser.parse_args(argv)
    script = build_script(args.sdk_bin)
    if args.dry_run:
        print(script)
        return 0
    done = run(ssh_argv(args.target, script), capture_output=True, text=True, check=False)
    for line in (done.stdout or "").splitlines():
        if line.startswith("windows-flutter-path:"):
            print(line)
    if done.returncode not in (0, 3):
        print(f"windows-flutter-path: ssh or PowerShell exited {done.returncode}", file=sys.stderr)
        tail = (done.stderr or "").strip().splitlines()[-3:]
        for line in tail:
            print(f"  {line}", file=sys.stderr)
        return 1
    return done.returncode


if __name__ == "__main__":
    sys.exit(main())
