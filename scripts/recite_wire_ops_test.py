"""Tests of recite_wire_ops.py (0251 P6, row S4o's cites). Standard library only."""

import importlib.util
import io
import json
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

_spec = importlib.util.spec_from_file_location("recite_wire_ops", Path(__file__).with_name("recite_wire_ops.py"))
rwo = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(rwo)


class Base(unittest.TestCase):
    def tree(self, ops, files, committed):
        """A repository whose working oracle is ops; committed holds HEAD's files, the oracle as ops by default."""
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        root = Path(d.name)
        (root / "testdata").mkdir()
        (root / rwo.OPS).write_text(json.dumps(ops, indent=2) + "\n")
        for rel, text in files.items():
            (root / rel).write_text(text)
        self.committed = {rwo.OPS: json.dumps(ops), **committed}
        return root

    def run_main(self, root, *args):
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            rc = rwo.main(list(args), root=root, old_text=lambda _root, rel: self.committed.get(rel))
        return rc, out.getvalue(), err.getvalue()

    def cite(self, root, typ):
        return json.loads((root / rwo.OPS).read_text())["types"][typ]["cite"]


class Recite(Base):
    def test_moves_a_cite_with_its_line(self):
        ops = {"types": {"plan": {"anchor": "case 'plan':", "cite": "r.dart:1", "op": "replace"}}}
        root = self.tree(ops, {"r.dart": "a\nb\ncase 'plan':\n"}, {"r.dart": "case 'plan':\n"})
        rc, out, _ = self.run_main(root, "--check")
        self.assertEqual(rc, 1, "[S4o] --check reports a move")
        self.assertIn("plan: r.dart:1 -> r.dart:3", out)
        rc, _, _ = self.run_main(root)
        self.assertEqual(rc, 0)
        self.assertEqual(self.cite(root, "plan"), "r.dart:3", "[S4o] rewritten")
        got = json.loads((root / rwo.OPS).read_text())
        self.assertEqual(got["types"]["plan"]["op"], "replace", "[S4o] nothing else changes")

    def test_a_second_run_changes_nothing(self):
        # A repeated anchor: a second run must start from the committed cite again, not from its own output.
        committed = "case 'a':\nkey one\nmiddle\nkey two\n"
        now = "case 'a':\nkey one\nnew\nnew\nmiddle\nkey two\n"
        ops = {"types": {"b": {"anchor": "key", "cite": "r.dart:4", "op": "upsert"}}}
        root = self.tree(ops, {"r.dart": now}, {"r.dart": committed})
        self.run_main(root)
        rc, out, err = self.run_main(root, "--check")
        self.assertEqual((rc, out), (0, ""), f"[S4o] idempotent: {err}")

    def test_a_repeated_anchor_follows_its_own_line(self):
        # The cite is the second "key"; a block inserted between the two must not move it onto the first.
        committed = "case 'a':\nkey one\nmiddle\nkey two\n"
        now = "case 'a':\nkey one\nnew\nnew\nmiddle\nkey two\n"
        ops = {"types": {"b": {"anchor": "key", "cite": "r.dart:4", "op": "upsert"}}}
        root = self.tree(ops, {"r.dart": now}, {"r.dart": committed})
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.cite(root, "b"), "r.dart:6", "[S4o] the same line, not another holding the anchor")

    def test_a_changed_line_takes_a_unique_anchor(self):
        ops = {"types": {"a": {"anchor": "case 'a':", "cite": "r.dart:1", "op": "point"}}}
        root = self.tree(ops, {"r.dart": "x\ncase 'a': // edited\n"}, {"r.dart": "case 'a':\n"})
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.cite(root, "a"), "r.dart:2", "[S4o] the one line that holds it")

    def test_an_entry_edited_in_the_working_oracle_is_kept(self):
        committed_ops = {"types": {"d": {"anchor": "old anchor", "cite": "g.go:1", "op": "point"}}}
        ops = {"types": {"d": {"anchor": "case 'd':", "cite": "r.dart:2", "op": "point"}}}
        root = self.tree(ops, {"r.dart": "x\ncase 'd':\ncase 'd':\n"}, {})
        self.committed[rwo.OPS] = json.dumps(committed_ops)
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.cite(root, "d"), "r.dart:2", "[S4o] a hand-made cite that holds its anchor stays")

    def test_an_unfollowable_repeated_anchor_is_a_problem(self):
        ops = {"types": {"b": {"anchor": "twice", "cite": "r.dart:1", "op": "point"}}}
        # The cited line itself changed, and two lines now hold the anchor.
        root = self.tree(ops, {"r.dart": "twice a\ntwice b\n"}, {"r.dart": "twice\n"})
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 1)
        self.assertIn("b: anchor 'twice' is on 2 lines of r.dart, and its cited line cannot be followed", err)


class Edges(Base):
    def test_an_unreadable_file_is_a_problem(self):
        ops = {"types": {"a": {"anchor": "x", "cite": "gone.dart:1", "op": "point"}}}
        root = self.tree(ops, {}, {})
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 1)
        self.assertIn("a: gone.dart:", err, "[S4o] the unreadable file named")

    def test_no_committed_file_still_places_a_unique_anchor(self):
        ops = {"types": {"a": {"anchor": "case 'a':", "cite": "r.dart:1", "op": "point"}}}
        root = self.tree(ops, {"r.dart": "x\ncase 'a':\n"}, {})
        rc, _, err = self.run_main(root)
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.cite(root, "a"), "r.dart:2")

    def test_check_with_nothing_to_move_passes(self):
        ops = {"types": {"a": {"anchor": "case 'a':", "cite": "r.dart:1", "op": "point"}}}
        root = self.tree(ops, {"r.dart": "case 'a':\n"}, {"r.dart": "case 'a':\n"})
        self.assertEqual(self.run_main(root, "--check")[0], 0, "[S4o] nothing to move")

    def test_committed_text_without_git_is_none(self):
        self.assertIsNone(rwo.committed_text(Path(tempfile.gettempdir()), "no/such/file"), "[S4o] git cannot say")


if __name__ == "__main__":
    unittest.main()
