#!/usr/bin/env python3
"""Count a MADR's live decision rows.

A row is a line of a table whose header is `| Row | Condition | Outcome | Test | Plant |`. Rows are keyed by their id
(the first cell, with any `*(...)*` note and markup removed); a later row with the same id amends the earlier one. A
row id is live unless its last row has a struck cell (a cell that is `~~...~~`, with or without a `*(...)*` note
after it) or says it is superseded, or prose outside the tables retires it: "Row X is replaced by ...", "Struck above:
X, Y", or "Superseded rows above are struck in place: X, Y". A row whose test is retired but whose outcome still holds
stays live.
Each MADR states "Rows now: N live" after an amendment; this script gives the N those statements should hold.

Usage:
  python3 scripts/count_record_rows.py docs/decisions/<NNNN>-MADR-<slug>.md [--list]

Python 3.9 or later, standard library only.
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

HEADER = re.compile(r"^\|\s*Row\s*\|\s*Condition\s*\|\s*Outcome\s*\|\s*Test\s*\|\s*Plant\s*\|")
SEPARATOR = re.compile(r"^\|\s*-")


def cells(line: str) -> list[str]:
    return [c.strip() for c in line.strip().strip("|").split("|")]


def row_id(cell: str) -> str:
    cell = re.sub(r"\*\([^)]*\)\*", "", cell)
    cell = cell.replace("~~", "").replace("*", "").replace("`", "")
    return cell.split(",")[0].strip()


STRUCK_CELL = re.compile(r"^~~.*~~\s*(\*\(.*\)\*)?\s*$")


def is_dead(row: list[str]) -> bool:
    if row[0].startswith("~~") or "superseded" in row[0].lower():
        return True
    if any(STRUCK_CELL.match(c) for c in row[1:]):
        return True
    outcome = row[2] if len(row) > 2 else ""
    return bool(re.search(r"~~[^~]+~~\s*(\*\([^)]*superseded[^)]*\)\*|superseded)", outcome, re.I))


REPLACED = re.compile(r"Row ([A-Za-z][A-Za-z0-9-]*) is replaced by")
STRUCK = re.compile(r"^(?:Struck above|Superseded rows above are struck in place): (.*?)(?: \(\d+\))?\.?$")


def retired_in_prose(text: str) -> set:
    """Ids that prose retires: "Row X is replaced by" and "Struck above: X, Y (n)."""
    out = set(REPLACED.findall(text))
    for line in text.splitlines():
        m = STRUCK.match(line.strip())
        if m:
            out |= {x.strip() for x in m.group(1).split(",") if x.strip()}
    return out


def live_rows(text: str) -> tuple[dict, list]:
    """Each id's last row, and the ids in first-seen order."""
    last: dict = {}
    order: list = []
    in_table = False
    lines = text.splitlines()
    for line in lines:
        if HEADER.match(line):
            in_table = True
            continue
        if in_table and SEPARATOR.match(line):
            continue
        if in_table and line.startswith("|"):
            row = cells(line)
            rid = row_id(row[0])
            if rid not in last:
                order.append(rid)
            last[rid] = row
            continue
        in_table = False
    return last, order


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("madr", type=Path)
    parser.add_argument("--list", action="store_true", help="print each live id")
    args = parser.parse_args(argv)
    text = args.madr.read_text(encoding="utf-8")
    last, order = live_rows(text)
    retired = retired_in_prose(text)
    live = [r for r in order if not is_dead(last[r]) and r not in retired]
    if args.list:
        for r in live:
            print(r)
    print(f"{args.madr.name}: {len(order)} row ids, {len(live)} live, {len(order) - len(live)} struck or superseded")
    return 0


if __name__ == "__main__":
    sys.exit(main())
