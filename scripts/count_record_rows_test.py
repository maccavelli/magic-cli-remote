"""Tests of count_record_rows.py (0251 MADR Amendment V, the row count). Standard library only."""

import importlib.util
import io
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

_spec = importlib.util.spec_from_file_location("count_record_rows", Path(__file__).with_name("count_record_rows.py"))
crr = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(crr)

MADR = """# A record

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| A1 | a | live | t | p |
| A2 | a | ~~gone~~ *(Amendment A: superseded by row A2a.)* | t | p |
| ~~A3~~ | a | struck | t | p |
| A4 | a | first | t | p |
| A5 | a | replaced in prose | t | p |
| A6 | a | struck in a list | t | p |
| A7 | ~~a condition~~ *(Amendment A: moved to A1.)* | equal | t | p |
| A8 | a | struck in place | t | p |

Some text.

* **Row A5 is replaced by A5a.**

Struck above: A6 (1).

Superseded rows above are struck in place: A8 (1).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| A2a | a | new | t | p |
| A4 | a | amended in place | t | p |
| W1, superseded | a | no longer holds | t | p |
"""


class Count(unittest.TestCase):
    def run_on(self, text, *args):
        with tempfile.TemporaryDirectory() as d:
            path = Path(d) / "0001-MADR-x.md"
            path.write_text(text)
            out = io.StringIO()
            with redirect_stdout(out):
                rc = crr.main([str(path), *args])
        return rc, out.getvalue()

    def test_counts_live_ids_once(self):
        rc, out = self.run_on(MADR, "--list")
        self.assertEqual(rc, 0)
        self.assertEqual(out.splitlines()[:-1], ["A1", "A4", "A2a"], "[RC1] live ids, an amended id once")
        self.assertIn("10 row ids, 3 live, 7 struck or superseded", out)

    def test_a_row_outside_a_decision_table_is_not_counted(self):
        text = "| Phone | Daemon | Result | Rows |\n| --- | --- | --- | --- |\n| B1 | x | y | z |\n" + MADR
        _, out = self.run_on(text)
        self.assertIn("10 row ids, 3 live", out, "[RC1] other tables are not decision rows")


if __name__ == "__main__":
    unittest.main()
