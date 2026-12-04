#!/usr/bin/env python3
"""Move each testdata/wire-ops.json cite to the line that now holds its anchor.

0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, row S4o: each entry's `cite` is `path:line`, and that
line must hold its `anchor`. Editing a cited file shifts lines and breaks the cites. The cites are written against the
committed files, so this script starts from the committed oracle (`git show HEAD:testdata/wire-ops.json`), diffs each
committed cited file against the working one, maps each cited line to where that same line now stands, and keeps the
mapping only if the new line still holds the anchor. A cited line the edit changed or removed has no mapping; it then
takes the anchor's line if exactly one line holds it. An entry changed in the working oracle (its anchor or cite) is
kept when its line holds its anchor. Anything else is reported and its entry left alone, and the exit status is 1.
Starting from the committed oracle makes a second run change nothing.

Usage:
  python3 scripts/recite_wire_ops.py [--check]

--check reports what would change and exits 1 if anything would. Python 3.9 or later, standard library only.
"""

from __future__ import annotations

import argparse
import difflib
import json
import subprocess
import sys
from pathlib import Path
from typing import Callable, Optional

OPS = "testdata/wire-ops.json"


def committed_text(root: Path, rel: str) -> Optional[str]:
    """The file as HEAD has it, or None when git cannot say."""
    done = subprocess.run(["git", "-C", str(root), "show", f"HEAD:{rel}"], capture_output=True, text=True,
                          check=False)
    return done.stdout if done.returncode == 0 else None


def line_map(old: list, new: list) -> dict:
    """Old line number to new line number, for the lines an edit left in place."""
    out = {}
    for tag, i1, i2, j1, _ in difflib.SequenceMatcher(a=old, b=new, autojunk=False).get_opcodes():
        if tag == "equal":
            for k in range(i2 - i1):
                out[i1 + k + 1] = j1 + k + 1
    return out


def recite(root: Path, data: dict,
           old_text: Callable[[Path, str], Optional[str]] = committed_text) -> tuple[list[str], list[str]]:
    """Update data's cites in place. Returns (changes, problems)."""
    changes, problems = [], []
    files: dict = {}
    head_text = old_text(root, OPS)
    head = json.loads(head_text).get("types", {}) if head_text else {}
    for typ in sorted(data.get("types", {})):
        entry = data["types"][typ]
        was = head.get(typ)
        edited = was is None or was.get("anchor") != entry["anchor"]
        start = entry["cite"] if edited else was["cite"]
        rel, _, old_s = start.partition(":")
        old = int(old_s)
        if rel not in files:
            try:
                new_lines = (root / rel).read_text(encoding="utf-8").splitlines()
            except OSError as exc:
                problems.append(f"{typ}: {rel}: {exc}")
                files[rel] = None
                continue
            before = old_text(root, rel)
            mapping = line_map(before.splitlines(), new_lines) if before is not None else {}
            files[rel] = (new_lines, mapping)
        if files[rel] is None:
            continue
        lines, mapping = files[rel]
        hits = [i + 1 for i, line in enumerate(lines) if entry["anchor"] in line]
        new = old if edited else mapping.get(old)
        if new is None or new not in hits:
            new = hits[0] if len(hits) == 1 else None
        if new is None:
            problems.append(f"{typ}: anchor {entry['anchor']!r} is on {len(hits)} lines of {rel}, and its cited line"
                            " cannot be followed")
            continue
        current = int(entry["cite"].partition(":")[2])
        if new != current:
            changes.append(f"{typ}: {rel}:{current} -> {rel}:{new}")
            entry["cite"] = f"{rel}:{new}"
    return changes, problems


def main(argv: list[str] | None = None, root: Path | None = None,
         old_text: Callable[[Path, str], Optional[str]] = committed_text) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--check", action="store_true", help="report only; exit 1 if a cite would move")
    args = parser.parse_args(argv)
    root = root or Path(__file__).resolve().parent.parent
    path = root / OPS
    text = path.read_text(encoding="utf-8")
    data = json.loads(text)
    changes, problems = recite(root, data, old_text)
    for c in changes:
        print(f"recite_wire_ops: {c}")
    for p in problems:
        print(f"recite_wire_ops: {p}", file=sys.stderr)
    if not args.check and changes:
        indent = 2 if text.startswith("{\n  ") else None
        path.write_bytes((json.dumps(data, indent=indent, ensure_ascii=False) + "\n").encode("utf-8"))
    return 1 if problems or (args.check and changes) else 0


if __name__ == "__main__":
    sys.exit(main())
