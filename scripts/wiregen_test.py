"""Tests of scripts/wiregen.py (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, rows G1 to G3, G1c,
G1s, G2s, G2b, G6a, G7, G8 and PY1; P4 adds OR1, DV1 and the Dart target's checks).

Standard library only, no network and no real tree: each case builds a schema in a temporary directory, and the
formatter and `go version` calls are passed in. This file stays parseable by older interpreters so that, below the
3.12 floor, PY1's refusal is what fails rather than an import error.
"""

import copy
import hashlib
import io
import json
import os
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

import wiregen  # noqa: E402

SCRIPTS = Path(__file__).resolve().parent


def variant(typ, delivery="droppable", retention="telemetry", op="point", description="A test type."):
    return {
        "type": "object",
        "description": description,
        "additionalProperties": False,
        "properties": {
            "type": {"const": typ},
            "seq": {"$ref": "#/$defs/event.Event/properties/seq"},
        },
        "x-mcr-delivery": delivery,
        "x-mcr-retention": retention,
        "x-mcr-op": op,
    }


def base_schema():
    plan = variant("plan", "control", "progress", "replace", "Plan snapshots (MADR 0020).")
    plan["x-mcr-batch"] = True
    ident = variant("identified_plan", "control", "progress", "replace", "One identified plan.")
    ident["x-mcr-key"] = "plan_id"
    ident["properties"]["plan_content"] = {"$ref": "#/$defs/event.Event/properties/plan_content", "x-mcr-bound": 32768}
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "https://example.invalid/schema/mcremote-wire/1",
        "title": "mcremote-wire",
        "description": "fixture",
        "$defs": {
            "event": {"oneOf": [{"$ref": "#/$defs/variant.identified_plan"}, {"$ref": "#/$defs/variant.plan"}],
                      "x-mcr-open": True},
            "event.Event": {
                "type": "object",
                "additionalProperties": False,
                "properties": {
                    "type": {"type": "string"},
                    "seq": {"type": "integer", "x-mcr-omit": "empty"},
                    "plan_content": {"type": "string", "x-mcr-omit": "empty"},
                    "retry_at": {"type": "string", "format": "date-time", "x-mcr-omit": "zero"},
                    "data": {"type": ["string", "null"], "contentEncoding": "base64"},
                    "raw": {"x-mcr-raw": True},
                    "kind": {"type": "string", "enum": ["a", "b"], "x-mcr-open": True},
                    "answers": {"type": "object", "additionalProperties": {"type": "array", "items": {"type": "string"}},
                                "x-mcr-legacy": [{"type": "array", "items": {"type": "string"}}]},
                },
                "x-mcr-order": ["type", "seq", "plan_content", "retry_at", "data", "raw", "kind", "answers"],
            },
            "variant.plan": plan,
            "variant.identified_plan": ident,
        },
    }


def fake_formatter(calls=None, rc=0, stderr="", goroot=None):
    """A stand-in for subprocess.run: answers `go env GOROOT`, echoes stdin, records argv, returns rc."""
    def run(argv, input=None, capture_output=True, text=True, check=False, **kw):  # noqa: A002
        if argv[1:] == ["env", "GOROOT"]:
            return subprocess.CompletedProcess(argv, 0, str(goroot or GOROOT) + "\n", "")
        if calls is not None:
            calls.append(list(argv))
        return subprocess.CompletedProcess(argv, rc, input if rc == 0 else "", stderr)
    return run


def which_all(name):
    return "/usr/bin/" + name


# A GOROOT holding bin/gofmt, as `go env GOROOT` reports it to the fakes below.
_GOROOT = tempfile.TemporaryDirectory()
GOROOT = Path(_GOROOT.name)
(GOROOT / "bin").mkdir()
GOROOT_GOFMT = GOROOT / "bin" / ("gofmt.exe" if os.name == "nt" else "gofmt")
GOROOT_GOFMT.write_text("")


def tearDownModule():
    _GOROOT.cleanup()


def go_version_run(version="go1.27.4"):
    def run(argv, input=None, capture_output=True, text=True, check=False, **kw):  # noqa: A002
        if argv[1:] == ["version"]:
            return subprocess.CompletedProcess(argv, 0, f"go version {version} darwin/arm64\n", "")
        if argv[1:] == ["env", "GOROOT"]:
            return subprocess.CompletedProcess(argv, 0, str(GOROOT) + "\n", "")
        return subprocess.CompletedProcess(argv, 0, input, "")
    return run


class Tree:
    """A temporary repository root holding a schema and a go.mod."""

    def __init__(self, schema=None, gomod="module x\n\ngo 1.27.4\n"):
        self.dir = tempfile.TemporaryDirectory()
        self.root = Path(self.dir.name)
        (self.root / "schema").mkdir()
        (self.root / "internal/event").mkdir(parents=True)
        (self.root / "schema/mcremote-wire.schema.json").write_text(json.dumps(schema or base_schema()))
        (self.root / "go.mod").write_text(gomod)

    def main(self, *args, run=None, which=which_all, version=(3, 14)):
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            rc = wiregen.main(list(args), root=self.root, which=which, run=run or go_version_run(), version=version)
        return rc, out.getvalue(), err.getvalue()

    def close(self):
        self.dir.cleanup()


class PythonFloor(unittest.TestCase):
    """Row PY1 (MADR AD40)."""

    def test_refuses_python_below_floor(self):
        self.assertEqual(wiregen.check_python((3, 11)), "wiregen needs Python 3.12 or later; this is 3.11")
        self.assertIsNone(wiregen.check_python((3, 12)))
        tree = Tree()
        try:
            rc, _, err = tree.main(version=(3, 11))
            self.assertEqual(rc, 2)
            self.assertIn("wiregen needs Python 3.12 or later; this is 3.11", err)
        finally:
            tree.close()


class Determinism(unittest.TestCase):
    """Rows G1 and G1s."""

    def test_two_runs_are_identical(self):
        s = base_schema()
        self.assertEqual(wiregen.go_semantics(s), wiregen.go_semantics(copy.deepcopy(s)))

    def test_output_independent_of_hash_seed(self):
        # Sixteen variants, so that any iteration in hash order shows up across seeds.
        schema = base_schema()
        for i in range(14):
            typ = f"extra_{i:02d}"
            schema["$defs"][f"variant.{typ}"] = variant(typ)
            schema["$defs"]["event"]["oneOf"].append({"$ref": f"#/$defs/variant.{typ}"})
        with tempfile.TemporaryDirectory() as d:
            path = Path(d) / "s.json"
            path.write_text(json.dumps(schema))
            code = (f"import json, sys; sys.path.insert(0, {str(SCRIPTS)!r}); import wiregen; "
                    f"s = json.load(open({str(path)!r})); "
                    f"sys.stdout.write(wiregen.go_semantics(s) + wiregen.go_validators(s))")
            outs = []
            for seed in ("1", "2"):
                env = dict(os.environ, PYTHONHASHSEED=seed)
                outs.append(subprocess.run([sys.executable, "-B", "-c", code], env=env, capture_output=True, text=True,
                                           check=True).stdout)
            outs.append(subprocess.run([sys.executable, "-I", "-B", "-c", code], capture_output=True, text=True,
                                       check=True).stdout)
            self.assertTrue(outs[0])
            self.assertEqual(outs[0], outs[1])
            self.assertEqual(outs[0], outs[2])


class Validators(unittest.TestCase):
    """Row GV1 (MADR AD52): the generated Go validators."""

    def setUp(self):
        self.go = wiregen.go_validators(base_schema())

    def test_a_checker_per_def(self):
        for name in base_schema()["$defs"]:
            fn = "d_" + name.replace(".", "_")
            self.assertIn(f"func (c *checker) {fn}(p string, v any)", self.go)
            self.assertIn(f"{name!r}: (*checker).{fn},".replace("'", '"'), self.go)

    def test_union_dispatches_on_type(self):
        self.assertIn('case "plan":\n\t\tc.d_variant_plan(p, v)', self.go)
        self.assertIn("c.unknownType(p, t)", self.go)

    def test_closed_object_reports_unknown_keys(self):
        self.assertIn("c.unknown(p, k)", self.go)

    def test_required_is_checked(self):
        s = base_schema()
        s["$defs"]["variant.plan"]["required"] = ["seq", "type"]
        self.assertIn('c.required(p, m, "seq", "type")', wiregen.go_validators(s))

    def test_rules_are_emitted(self):
        for call in ("c.bound(", "c.dateTime(", "c.base64(", "c.enum(", "c.either(", "c.constant("):
            self.assertIn(call, self.go)

    def test_property_ref_is_inlined(self):
        # variant.plan's seq is a $ref to event.Event/properties/seq: an integer check, not a def call.
        start = self.go.index("func (c *checker) d_variant_plan(")
        body = self.go[start:self.go.index("\n}\n", start)]
        self.assertIn('case "seq":', body)
        self.assertIn("c.integer(", body)


class DartValidators(unittest.TestCase):
    """Row DV2 (MADR AD82): the generated Dart validators mirror the Go ones."""

    def setUp(self):
        self.dart = "\n".join(wiregen.dart_validators(base_schema())) + "\n"

    def test_a_checker_per_def(self):
        for name in base_schema()["$defs"]:
            fn = wiregen.dart_checker_name(name)
            self.assertIn(f"void {fn}(_WireChecker c, String p, Object? v) {{", self.dart)
            self.assertIn(f"{wiregen.dart_str(name)}: {fn},", self.dart)

    def test_names_never_collide(self):
        s = base_schema()
        s["$defs"]["event_Event"] = {"type": "object", "x-mcr-order": []}
        with self.assertRaisesRegex(wiregen.GenError, "event_Event.*event.Event|event.Event.*event_Event"):
            wiregen.dart_validators(s)

    def test_union_dispatches_on_type(self):
        self.assertIn("case 'plan':\n      _checkVariantPlan(c, p, v);", self.dart)
        self.assertIn("c.unknownType(p, t);", self.dart)

    def test_closed_union_fails_on_unknown_type(self):
        s = base_schema()
        s["$defs"]["event"]["x-mcr-open"] = False
        self.assertIn("c.fail(c.at(p, 'type'), 'unknown event type');", "\n".join(wiregen.dart_validators(s)))

    def test_closed_object_reports_unknown_keys(self):
        self.assertIn("c.unknown(p, k);", self.dart)

    def test_closed_empty_object(self):
        s = base_schema()
        s["$defs"]["request.Empty"] = {"type": "object", "additionalProperties": False, "x-mcr-order": []}
        out = "\n".join(wiregen.dart_validators(s))
        start = out.index("void _checkRequestEmpty(")
        body = out[start:out.index("\n}\n", start)]
        self.assertIn("for (final k in _goSortedKeys(m)) {\n    c.unknown(p, k);", body)

    def test_required_is_checked(self):
        s = base_schema()
        s["$defs"]["variant.plan"]["required"] = ["type", "seq"]
        self.assertIn("c.required(p, m, const ['seq', 'type']);", "\n".join(wiregen.dart_validators(s)))

    def test_rules_are_emitted(self):
        for call in ("c.bound(", "c.dateTime(", "c.base64(", "c.enumOf(", "c.either(", "c.constant("):
            self.assertIn(call, self.dart)

    def test_raw_field_case_does_not_fall_through(self):
        start = self.dart.index("void _checkEventEvent(")
        body = self.dart[start:self.dart.index("\n}\n", start)]
        self.assertIn("case 'raw':\n        break;", body)

    def test_unused_locals_are_not_declared(self):
        # A closed object whose properties are raw: neither x nor q is read. The keys are named x and q, so only
        # their case labels, which are string literals, name them.
        s = base_schema()
        s["$defs"]["only.Raw"] = {"type": "object", "additionalProperties": False,
                                  "properties": {"x": {"x-mcr-raw": True}, "q": {"x-mcr-raw": True}},
                                  "x-mcr-order": ["x", "q"]}
        out = "\n".join(wiregen.dart_validators(s))
        start = out.index("void _checkOnlyRaw(")
        body = out[start:out.index("\n}\n", start)]
        self.assertNotIn("final x = ", body)
        self.assertNotIn("final q = ", body)

    def test_open_empty_object(self):
        s = base_schema()
        s["$defs"]["open.Empty"] = {"type": "object", "x-mcr-order": []}
        out = "\n".join(wiregen.dart_validators(s))
        start = out.index("void _checkOpenEmpty(")
        self.assertEqual(out[start:out.index("\n}\n", start)].split("\n")[1:], ["  c.object(p, v);"])

    def test_open_object_checks_extra_keys_by_its_schema(self):
        s = base_schema()
        s["$defs"]["some.Map"] = {"type": "object", "additionalProperties": {"type": "boolean"},
                                  "properties": {"a": {"type": "string"}}, "x-mcr-order": ["a"]}
        out = "\n".join(wiregen.dart_validators(s))
        start = out.index("void _checkSomeMap(")
        body = out[start:out.index("\n}\n", start)]
        self.assertIn("      default:\n        c.boolean(q, x);", body)

    def test_locals_declared_where_read(self):
        start = self.dart.index("void _checkVariantPlan(")
        body = self.dart[start:self.dart.index("\n}\n", start)]
        self.assertIn("    final x = m[k];\n    final q = c.at(p, k);", body)
        self.assertIn("      case 'seq':\n        c.integer(q, x);", body)

    def test_whole_def_ref_calls_its_checker(self):
        s = base_schema()
        s["$defs"]["holds.Event"] = {"type": "object", "additionalProperties": False,
                                     "properties": {"event": {"$ref": "#/$defs/event.Event"}},
                                     "x-mcr-order": ["event"]}
        out = "\n".join(wiregen.dart_validators(s))
        start = out.index("void _checkHoldsEvent(")
        self.assertIn("      case 'event':\n        _checkEventEvent(c, q, x);", out[start:out.index("\n}\n", start)])

    def test_nullable_value_checked_only_when_present(self):
        start = self.dart.index("void _checkEventEvent(")
        body = self.dart[start:self.dart.index("\n}\n", start)]
        self.assertIn("case 'data':\n        if (x != null) {", body)

    def test_unknown_type_refused(self):
        with self.assertRaisesRegex(wiregen.GenError, "no Dart check for type tuple"):
            wiregen._dart_check_type({"$defs": {}}, {}, "tuple", "x", "q", 0, 0)

    def test_dart_wire_carries_the_validators(self):
        text = wiregen.dart_wire(json.loads(REAL_SCHEMA.read_text(encoding="utf-8")))
        self.assertIn("List<WireViolation> wireValidateEvent(", text)
        self.assertIn("void _checkRequestEmpty(_WireChecker c, String p, Object? v) {", text)


class Required(unittest.TestCase):
    """Row S6r (MADR AD55): required lists derived from the corpus."""

    def test_fields_in_every_frame_become_required(self):
        tree = Tree()
        try:
            case = tree.root / "testdata/wire-corpus/c1"
            case.mkdir(parents=True)
            (case / "events.jsonl").write_text(
                '{"type":"plan","seq":1,"session_id":"s","data":"eA=="}\n{"type":"plan","session_id":"s"}\n')
            rc, _, _ = tree.main("--derive-required")
            self.assertEqual(rc, 0)
            schema = json.loads((tree.root / "schema/mcremote-wire.schema.json").read_text())
            self.assertEqual(schema["$defs"]["variant.plan"]["required"], ["session_id", "type"])
            self.assertNotIn("required", schema["$defs"]["variant.identified_plan"])
        finally:
            tree.close()

    def test_omitempty_field_present_everywhere_is_not_required(self):
        """Row S6r2 (AD55 as amended): a field Go may omit stays optional though every frame holds it."""
        schema = base_schema()
        plan = schema["$defs"]["variant.plan"]["properties"]
        plan["retry_at"] = {"$ref": "#/$defs/event.Event/properties/retry_at"}
        plan["kind"] = {"type": "string", "enum": ["a"], "x-mcr-omit": "empty"}
        tree = Tree(schema)
        try:
            case = tree.root / "testdata/wire-corpus/c1"
            case.mkdir(parents=True)
            frame = '{"type":"plan","seq":1,"session_id":"s","retry_at":"2026-01-01T00:00:00Z","kind":"a"}\n'
            (case / "events.jsonl").write_text(frame * 2)
            rc, _, _ = tree.main("--derive-required")
            self.assertEqual(rc, 0)
            got = json.loads((tree.root / "schema/mcremote-wire.schema.json").read_text())
            self.assertEqual(got["$defs"]["variant.plan"]["required"], ["session_id", "type"])
        finally:
            tree.close()


class Output(unittest.TestCase):
    """What the Go target holds (G4's tables, AD4; G1c's comments, AD49)."""

    def test_tables_and_bound(self):
        go = wiregen.go_semantics(base_schema())
        self.assertIn('"plan": {control: true, class: ClassProgress, op: "replace"}', go)
        self.assertIn('"identified_plan": {control: true, class: ClassProgress, op: "replace", key: "plan_id"}', go)
        self.assertIn("BoundIdentifiedPlanPlanContent = 32768", go)
        self.assertTrue(go.startswith("// Code generated by scripts/wiregen.py"))

    def test_description_emitted_as_comment(self):
        go = wiregen.go_semantics(base_schema())
        self.assertIn("\t// Plan snapshots (MADR 0020).\n\t\"plan\":", go)

    def test_long_description_never_splits_a_hyphenated_word(self):
        s = base_schema()
        # 95 characters, a space, then "sub-" ends exactly at the wrap width of 100.
        s["$defs"]["variant.plan"]["description"] = "a" * 95 + " sub-agents finish."
        go = wiregen.go_semantics(s)
        self.assertIn("sub-agents", go)

    def test_variant_without_description_refused(self):
        s = base_schema()
        del s["$defs"]["variant.plan"]["description"]
        errs = wiregen.validate(s)
        self.assertIn("$defs/variant.plan: a variant needs a description (AD49)", errs)


class Refusals(unittest.TestCase):
    """Rows G2, G2s and G2b: constructs outside the subset are refused by schema path."""

    def refused(self, mutate, want):
        s = base_schema()
        mutate(s)
        errs = wiregen.validate(s)
        self.assertTrue(any(want in e for e in errs), f"want {want!r} in {errs}")

    def test_all_of(self):
        self.refused(lambda s: s["$defs"]["event.Event"].update({"allOf": []}),
                     "$defs/event.Event: keyword allOf is outside the subset")

    def test_pattern_properties(self):
        self.refused(lambda s: s["$defs"]["event.Event"].update({"patternProperties": {}}),
                     "$defs/event.Event: keyword patternProperties is outside the subset")

    def test_unknown_mcr_keyword(self):
        self.refused(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-frobnicate": 1}),
                     "$defs/variant.plan: unknown keyword x-mcr-frobnicate")

    def test_omit_value(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["seq"].update({"x-mcr-omit": "never"}),
                     "$defs/event.Event/properties/seq: x-mcr-omit must be empty or zero")

    def test_raw_value(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["raw"].update({"x-mcr-raw": False}),
                     "$defs/event.Event/properties/raw: x-mcr-raw must be true")

    def test_type_union(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["seq"].update({"type": ["string", "number"]}),
                     "$defs/event.Event/properties/seq: type must be one type or [T, \"null\"]")

    def test_format(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["retry_at"].update({"format": "uri"}),
                     "$defs/event.Event/properties/retry_at: format must be date-time")

    def test_legacy_shape(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["answers"].update({"x-mcr-legacy": {}}),
                     "$defs/event.Event/properties/answers: x-mcr-legacy must be a list of schemas")

    def test_content_encoding(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["data"].update({"contentEncoding": "base32"}),
                     "$defs/event.Event/properties/data: contentEncoding must be base64")

    def test_bad_ref(self):
        self.refused(lambda s: s["$defs"]["variant.plan"]["properties"]["seq"].update(
            {"$ref": "#/$defs/event.Event/properties/nope"}),
            "$defs/variant.plan/properties/seq: $ref #/$defs/event.Event/properties/nope does not resolve")

    def test_bad_delivery(self):
        self.refused(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-delivery": "sometimes"}),
                     "$defs/variant.plan: x-mcr-delivery must be control or droppable")

    def test_enum_without_open(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["kind"].pop("x-mcr-open"),
                     "$defs/event.Event/properties/kind: an enum needs x-mcr-open true or false")

    def test_bad_retention(self):
        self.refused(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-retention": "forever"}),
                     "$defs/variant.plan: x-mcr-retention must be one of")

    def test_bad_op(self):
        self.refused(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-op": "merge"}),
                     "$defs/variant.plan: x-mcr-op must be one of")

    def test_variant_const_must_match_its_name(self):
        self.refused(lambda s: s["$defs"]["variant.plan"]["properties"]["type"].update({"const": "planx"}),
                     "$defs/variant.plan: properties/type must be {\"const\": \"plan\"}")

    def test_union_arm_must_be_a_variant(self):
        self.refused(lambda s: s["$defs"]["event"]["oneOf"].append({"$ref": "#/$defs/event.Event"}),
                     "$defs/event/oneOf/2: an arm must be a $ref to a variant with a const type")

    def test_top_level_keyword(self):
        self.refused(lambda s: s.update({"definitions": {}}), "(root): keyword definitions is outside the subset")

    def test_bound_must_be_positive(self):
        self.refused(lambda s: s["$defs"]["variant.identified_plan"]["properties"]["plan_content"].update(
            {"x-mcr-bound": 0}), "plan_content: x-mcr-bound must be a positive integer")

    def test_main_exits_one_naming_the_path(self):
        s = base_schema()
        s["$defs"]["event.Event"]["allOf"] = []
        tree = Tree(s)
        try:
            rc, _, err = tree.main(run=fake_formatter())
            self.assertEqual(rc, 1)
            self.assertIn("$defs/event.Event: keyword allOf is outside the subset", err)
        finally:
            tree.close()

    def test_base_schema_is_accepted(self):
        self.assertEqual(wiregen.validate(base_schema()), [])


class Order(unittest.TestCase):
    """Row OR1 (MADR AD63): an object def's x-mcr-order is exactly its properties, in Go's order."""

    def errs(self, mutate):
        s = base_schema()
        mutate(s)
        return wiregen.validate(s)

    def test_missing_order_refused(self):
        errs = self.errs(lambda s: s["$defs"]["event.Event"].pop("x-mcr-order"))
        self.assertIn("$defs/event.Event: an object def needs x-mcr-order (AD63)", errs)

    def test_order_must_name_every_property_once(self):
        errs = self.errs(lambda s: s["$defs"]["event.Event"]["x-mcr-order"].pop())
        self.assertIn("$defs/event.Event: x-mcr-order must list each property exactly once; missing answers", errs)
        errs = self.errs(lambda s: s["$defs"]["event.Event"]["x-mcr-order"].append("seq"))
        self.assertIn("$defs/event.Event: x-mcr-order must list each property exactly once; twice seq", errs)
        errs = self.errs(lambda s: s["$defs"]["event.Event"]["x-mcr-order"].append("bogus"))
        self.assertIn("$defs/event.Event: x-mcr-order must list each property exactly once; unknown bogus", errs)

    def test_order_must_be_a_list_of_names(self):
        errs = self.errs(lambda s: s["$defs"]["event.Event"].update({"x-mcr-order": "type"}))
        self.assertIn("$defs/event.Event: x-mcr-order must be a list of property names", errs)

    def test_variant_takes_no_order(self):
        errs = self.errs(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-order": ["type", "seq"]}))
        self.assertIn("$defs/variant.plan: a variant takes event.Event's x-mcr-order, not its own", errs)


REAL_SCHEMA = SCRIPTS.parent / "schema/mcremote-wire.schema.json"
CI_PIN = 'env:\n  FLUTTER_VERSION: "3.47.9"\n'


def flutter_run(version="3.47.9", calls=None):
    """go_version_run, plus `flutter --version` naming version; records every argv in calls."""
    base = go_version_run()

    def run(argv, input=None, **kw):  # noqa: A002
        if calls is not None:
            calls.append(list(argv))
        if argv[1:] == ["--version"]:
            return subprocess.CompletedProcess(argv, 0, f"Flutter {version} - channel stable\n", "")
        return base(argv, input=input, **kw)
    return run


class DartTree(Tree):
    """A Tree holding the real schema, a pubspec and a ci.yml with CI's Flutter pin."""

    def __init__(self, schema=None):
        super().__init__(schema or json.loads(REAL_SCHEMA.read_text(encoding="utf-8")))
        (self.root / "apps/mobile").mkdir(parents=True)
        (self.root / "apps/mobile/pubspec.yaml").write_text("environment:\n  sdk: ^3.12.2\n")
        (self.root / ".github/workflows").mkdir(parents=True)
        (self.root / ".github/workflows/ci.yml").write_text(CI_PIN)


class FlutterPin(unittest.TestCase):
    """Row DV1 (MADR AD69): the Dart target needs the Flutter that CI pins."""

    def setUp(self):
        self.tree = DartTree()
        self.out = self.tree.root / wiregen.DART_WIRE

    def tearDown(self):
        self.tree.close()

    def test_other_version_fails_and_writes_nothing(self):
        for args in (("--dart",), ("--check", "--dart"), ()):
            rc, _, err = self.tree.main(*args, run=flutter_run("3.47.8"))
            self.assertEqual(rc, 1, args)
            self.assertIn("flutter 3.47.8 differs from .github/workflows/ci.yml's FLUTTER_VERSION 3.47.9", err)
            self.assertFalse(self.out.exists(), "[DV1] nothing is written")

    def test_flutter_missing_fails(self):
        rc, _, err = self.tree.main("--dart", run=flutter_run(),
                                    which=lambda name: None if name == "flutter" else which_all(name))
        self.assertEqual(rc, 1)
        self.assertIn("flutter not found on PATH", err)

    def test_pinned_version_writes_then_checks(self):
        rc, _, err = self.tree.main("--dart", run=flutter_run())
        self.assertEqual(rc, 0, err)
        self.assertTrue(self.out.exists())
        rc, out, err = self.tree.main("--check", "--dart", run=flutter_run())
        self.assertEqual(rc, 0, err)
        self.assertIn("wiregen: compared 1 file(s)", out)

    def test_ci_without_a_pin_fails(self):
        (self.tree.root / ".github/workflows/ci.yml").write_text("env: {}\n")
        rc, _, err = self.tree.main("--dart", run=flutter_run())
        self.assertEqual(rc, 1)
        self.assertIn(".github/workflows/ci.yml: no FLUTTER_VERSION", err)

    def test_unreadable_flutter_version_fails(self):
        def run(argv, input=None, **kw):  # noqa: A002
            if argv[1:] == ["--version"]:
                return subprocess.CompletedProcess(argv, 1, "", "boom")
            return go_version_run()(argv, input=input, **kw)
        rc, _, err = self.tree.main("--dart", run=run)
        self.assertEqual(rc, 1)
        self.assertIn("cannot read a version from `flutter --version` (exit 1)", err)

    def test_version_after_a_notice_line_is_read(self):
        def run(argv, input=None, **kw):  # noqa: A002
            if argv[1:] == ["--version"]:
                return subprocess.CompletedProcess(argv, 0, "A new version is available.\nFlutter 3.47.9 - x\n", "")
            return go_version_run()(argv, input=input, **kw)
        rc, _, err = self.tree.main("--dart", run=run)
        self.assertEqual(rc, 0, err)

    def test_go_only_never_asks_flutter(self):
        calls = []
        self.tree.main("--go", run=flutter_run("0.0.1", calls))
        self.assertFalse(any(c[1:] == ["--version"] and "flutter" in c[0] for c in calls))


class DartTarget(unittest.TestCase):
    """The Dart emitter (MADR AD63 to AD66): deterministic, Go-ordered, and bound to SessionEvent's map."""

    def real(self):
        return json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))

    def test_two_runs_are_identical(self):
        s = self.real()
        self.assertEqual(wiregen.dart_wire(s), wiregen.dart_wire(copy.deepcopy(s)))

    def test_writes_keys_in_go_order(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["x-mcr-order"] = ["priority", "status", "content"]
        text = wiregen.dart_wire(s)
        block = text[text.index("final class WirePlanEntry "):]
        block = block[block.index("toWire() =>"):block.index("};")]
        keys = ["'priority'", "'status'", "'content'"]
        self.assertEqual(sorted(keys, key=block.index), keys, "[OR1] the generator follows x-mcr-order")

    def test_unmapped_event_key_fails(self):
        s = self.real()
        s["$defs"]["event.Event"]["properties"]["brand_new"] = {"type": "string", "x-mcr-omit": "empty"}
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("no SessionEvent parameter or skip entry for brand_new", str(cm.exception))

    def test_stale_map_entry_fails(self):
        s = self.real()
        del s["$defs"]["event.Event"]["properties"]["device_id"]
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("names keys event.Event lacks: device_id", str(cm.exception))

    def test_unknown_types_go_to_wire_unknown(self):
        self.assertIn("final t => WireUnknown(t, m),", wiregen.dart_wire(self.real()), "[D4]")

    def test_raw_and_nullable_shapes(self):
        s = self.real()
        props = s["$defs"]["event.PlanEntry"]["properties"]
        props["blob"] = {"x-mcr-raw": True}
        props["note"] = {"type": ["string", "null"]}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"] += ["blob", "note"]
        text = wiregen.dart_wire(s)
        block = text[text.index("final class WirePlanEntry "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("final Object? blob;", block, "[AD66] raw is Object?")
        self.assertIn("'blob': blob,", block, "[AD64] raw is written as held")
        self.assertIn("final String? note;", block, "[AD66] [T, null] is T?")
        self.assertIn("'note': note,", block, "[AD64] Go writes a nil [T, null] field as null, not T's zero")

    def test_never_omitted_field_writes_its_zero(self):
        text = wiregen.dart_wire(self.real())
        block = text[text.index("final class WireAttachmentInfo "):]
        self.assertIn("'kind': kind ?? '',", block[:block.index("\n}\n")], "[AD64] Go always writes kind")

    def test_time_fields_have_a_datetime_getter(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("DateTime? get retryAtTime => _time(retryAt);", text, "[AD64]")
        self.assertIn("DateTime? get timestampTime => _time(timestamp);", text, "[AD64]")

    def test_a_legacy_shape_other_than_an_ordered_map_is_refused(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["properties"]["content"]["x-mcr-legacy"] = [{"type": "array"}]
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("$defs/event.PlanEntry/properties/content: the Dart target reads only an ordered-list legacy",
                      str(cm.exception))

    def test_the_ordered_map_legacy_form_is_read_by_index(self):
        text = wiregen.dart_wire(self.real())
        block = text[text.index("final class WireQuestionRespondPayload "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("answers: _mapOrOrdered(m['answers'], ", block, "[AD66] the legacy list read by index")

    def test_unsupported_shape_names_its_path(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["properties"]["odd"] = {"type": "object"}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"].append("odd")
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("$defs/event.PlanEntry/properties/odd: the Dart target has no shape for this property yet",
                      str(cm.exception))

    def test_a_map_is_read_and_written_with_sorted_keys(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["properties"]["tags"] = {
            "type": "object", "additionalProperties": {"type": "string"}, "x-mcr-omit": "empty"}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"].append("tags")
        text = wiregen.dart_wire(s)
        block = text[text.index("final class WirePlanEntry "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("final Map<String, String>? tags;", block, "[AD77] a map")
        self.assertIn("tags: _map(m['tags'], (v) => _str(v))", block, "[AD77] read")
        self.assertIn("(v.keys.toList()..sort(_goKeyOrder))", block, "[AD63] keys written in Go's byte order")

    def test_every_payload_root_has_a_class_and_a_reader(self):
        s = self.real()
        text = wiregen.dart_wire(s)
        reg = text[text.index("const wirePayloadReaders"):]
        reg = reg[:reg.index("};")]
        roots = [n for n in s["$defs"] if n.startswith("protocol.") and n.endswith("Payload")]
        self.assertEqual(len(roots), 84)
        for r in roots:
            cls = wiregen.dart_def_class(r)
            self.assertIn(f"final class {cls} implements WireValue {{", text, f"[AD77] {r}")
            self.assertIn(f"  '{r}': {cls}.fromWire,", reg, f"[D5] {r} in the registry")

    def test_rarer_shapes(self):
        s = self.real()
        props = s["$defs"]["event.PlanEntry"]["properties"]
        props["blobs"] = {"type": "array", "items": {"x-mcr-raw": True}}
        props["counts"] = {"type": "object", "additionalProperties": {"type": "integer"}}
        props["ids"] = {"type": "array", "items": {"type": "integer"}}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"] += ["blobs", "counts", "ids"]
        text = wiregen.dart_wire(s)
        block = text[text.index("final class WirePlanEntry "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("blobs: _listN(m['blobs'], (v) => v)", block, "[AD64] a list of raw values keeps a null item")
        self.assertIn("List<T?>? _listN<", text, "[AD64] the helper is emitted because it is used")
        self.assertIn("null => const <String, Object?>{}", block, "[AD64] a map Go always writes, empty when null")
        self.assertIn("null => const <Object?>[]", block, "[AD64] a list Go always writes, empty when null")

    def test_an_omitted_raw_field_keeps_a_received_json_null(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["properties"]["blob"] = {"x-mcr-raw": True, "x-mcr-omit": "empty"}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"].append("blob")
        text = wiregen.dart_wire(s)
        block = text[text.index("final class WirePlanEntry "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("blob: _raw(m, 'blob')", block, "[AD64] a sent JSON null kept apart from an absent key")
        self.assertIn("'blob': ?blob,", block, "[AD64] written when sent, null included")

    def test_a_map_legacy_form_other_than_an_ordered_list_is_refused(self):
        s = self.real()
        props = s["$defs"]["event.PlanEntry"]["properties"]
        props["tags"] = {"type": "object", "additionalProperties": {"type": "string"},
                         "x-mcr-legacy": [{"type": "string"}]}
        s["$defs"]["event.PlanEntry"]["x-mcr-order"].append("tags")
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("tags: the Dart target reads only an ordered-list legacy form of a map", str(cm.exception))

    def test_nullable_items_raw_null_and_the_zero_event(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("final Map<String, String?>? env;", text, "[AD64] Go's map[string]*string keeps a null value")
        self.assertIn("env: _mapN(m['env'], (v) => _str(v))", text, "[AD64] read with its nulls")
        self.assertIn("_raw(m, 'statement')", text, "[AD64] a raw field keeps a received JSON null")
        self.assertIn("'type': '', 'session_id': '', 'timestamp': '0001-01-01T00:00:00Z'", text, "[AD64] Go's zero event")
        self.assertNotIn("_listN<", text, "[AD64] an unused helper is not emitted")

    def test_an_event_inside_a_payload_is_a_wire_event(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("final List<WireEvent>? events;", text, "[AD77] history's events are WireEvents")

    def test_enum_constant_collision_fails(self):
        s = self.real()
        s["$defs"]["event.PlanEntry"]["properties"]["priority"]["enum"] = ["in_progress", "in-progress"]
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.dart_wire(s)
        self.assertIn("two values name the constant inProgress", str(cm.exception))

    def test_non_omitted_object_writes_its_zero(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("'amount': amount ?? const WireNumber('0'),", text, "[AD64] Go always writes amount")

    def test_op_key_and_batch_tables(self):
        s = self.real()
        text = wiregen.dart_wire(s)
        ops = text[text.index("const wireOps"):]
        ops = ops[:ops.index("};")]
        keys = text[text.index("const wireKeys"):]
        keys = keys[:keys.index("};")]
        batch = text[text.index("const wireBatchable"):]
        batch = batch[:batch.index("};")]
        variants = [n[len("variant."):] for n in s["$defs"] if n.startswith("variant.")]
        for typ in variants:
            node = s["$defs"]["variant." + typ]
            self.assertIn(f"  '{typ}': '{node['x-mcr-op']}',", ops, "[S4a] every type's op")
            key = node.get("x-mcr-key")
            self.assertEqual(f"  '{typ}': '{key}'," in keys, bool(key), f"[S4a] {typ}'s key")
            self.assertEqual(f"  '{typ}'," in batch, bool(node.get("x-mcr-batch")), f"[G5a] {typ}")

    def test_enum_values_are_string_constants(self):
        self.assertIn("static const inProgress = 'in_progress';", wiregen.dart_wire(self.real()), "[D3]")


class Formatters(unittest.TestCase):
    """Rows G3 and G7."""

    def test_gofmt_missing(self):
        with tempfile.TemporaryDirectory() as empty:
            with self.assertRaises(wiregen.GenError) as cm:
                wiregen.format_go("package x\n", which=which_all, run=fake_formatter(goroot=empty))
        self.assertIn("gofmt not found at", str(cm.exception))

    def test_gofmt_from_goroot_not_path(self):
        """Row G8g: an older gofmt first on PATH is never the one run."""
        calls = []
        wiregen.format_go("package x\n", which=lambda name: "/old/toolchain/bin/" + name,
                          run=fake_formatter(calls))
        self.assertEqual(calls, [[str(GOROOT_GOFMT)]])

    def test_goroot_without_gofmt(self):
        with tempfile.TemporaryDirectory() as empty:
            with self.assertRaises(wiregen.GenError) as cm:
                wiregen.format_go("package x\n", which=which_all, run=fake_formatter(goroot=empty))
        self.assertIn(str(Path(empty) / "bin"), str(cm.exception))

    def test_go_missing_for_formatting(self):
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.format_go("package x\n", which=lambda name: None, run=fake_formatter())
        self.assertIn("go not found on PATH", str(cm.exception))

    def test_gofmt_failing(self):
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.format_go("package x\n", which=which_all, run=fake_formatter(rc=2, stderr="1:1: expected"))
        self.assertIn("gofmt", str(cm.exception))
        self.assertIn("1:1: expected", str(cm.exception))

    def test_dart_format_missing(self):
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.format_dart("void main() {}\n", "3.12", which=lambda name: None, run=fake_formatter())
        self.assertIn("dart", str(cm.exception))

    def test_dart_language_version_from_pubspec(self):
        self.assertEqual(wiregen.dart_language_version("environment:\n  sdk: ^3.12.2\n"), "3.12")
        self.assertEqual(wiregen.dart_language_version("environment:\n  sdk: '>=3.12.2 <4.0.0'\n"), "3.12")
        with self.assertRaises(wiregen.GenError):
            wiregen.dart_language_version("name: x\n")

    def test_dart_bat_found_by_which(self):
        calls = []
        bat = "C:\\flutter\\bin\\dart.bat"
        wiregen.format_dart("void main() {}\n", "3.12", which=lambda name: bat if name == "dart" else None,
                            run=fake_formatter(calls))
        self.assertEqual(calls[0][:4], [bat, "format", "--language-version", "3.12"])

    def test_output_is_lf_on_a_crlf_host(self):
        # write_outputs writes bytes, so no text layer translates "\n". The plant for
        # this row converts to os.linesep, which this case sets to CRLF.
        saved = os.linesep
        try:
            os.linesep = "\r\n"
            with tempfile.TemporaryDirectory() as d:
                wiregen.write_outputs(Path(d), {"a/b.go": "line one\nline two\n"})
                self.assertEqual((Path(d) / "a/b.go").read_bytes(), b"line one\nline two\n")
        finally:
            os.linesep = saved

    def test_malformed_variant_is_refused_not_a_traceback(self):
        s = base_schema()
        s["$defs"]["variant.plan"]["properties"]["type"] = True
        errs = wiregen.validate(s)
        self.assertTrue(any("$defs/variant.plan: properties/type must be" in e for e in errs), errs)

    def test_bound_outside_a_variant_property_is_refused(self):
        s = base_schema()
        s["$defs"]["event.Event"]["properties"]["seq"]["x-mcr-bound"] = 5
        errs = wiregen.validate(s)
        self.assertIn("$defs/event.Event/properties/seq: x-mcr-bound is read only on a variant's direct property",
                      errs)


class Check(unittest.TestCase):
    """Rows G1 (committed against fresh), G6a (zero files) and G8 (CR, Go version)."""

    def setUp(self):
        self.tree = Tree()

    def tearDown(self):
        self.tree.close()

    def test_write_then_check_passes_and_counts(self):
        rc, _, _ = self.tree.main("--go", run=go_version_run())
        self.assertEqual(rc, 0)
        rc, out, err = self.tree.main("--check", "--go", run=go_version_run())
        self.assertEqual(rc, 0, err)
        self.assertIn("wiregen: compared 2 file(s)", out)

    def test_drift_fails_naming_the_file(self):
        self.tree.main("--go", run=go_version_run())
        target = self.tree.root / "internal/event/semantics_gen.go"
        target.write_text(target.read_text() + "// hand edit\n")
        rc, _, err = self.tree.main("--check", "--go", run=go_version_run())
        self.assertEqual(rc, 1)
        self.assertIn("internal/event/semantics_gen.go differs from a fresh run", err)

    def test_missing_output_fails(self):
        rc, _, err = self.tree.main("--check", "--go", run=go_version_run())
        self.assertEqual(rc, 1)
        self.assertIn("internal/event/semantics_gen.go is missing", err)

    def test_zero_files_fails(self):
        with mock.patch.object(wiregen, "outputs", return_value={}):
            rc, out, err = self.tree.main("--check", "--go", run=go_version_run())
        self.assertEqual(rc, 1)
        self.assertIn("wiregen: compared 0 file(s)", out)
        self.assertIn("compared no files", err)

    def test_cr_fails_naming_the_file(self):
        self.tree.main("--go", run=go_version_run())
        target = self.tree.root / "internal/event/semantics_gen.go"
        target.write_bytes(target.read_bytes().replace(b"\n", b"\r\n"))
        rc, _, err = self.tree.main("--check", "--go", run=go_version_run())
        self.assertEqual(rc, 1)
        self.assertIn("CRLF in internal/event/semantics_gen.go: re-checkout", err)

    def test_go_version_mismatch_fails(self):
        self.tree.main("--go", run=go_version_run())
        rc, _, err = self.tree.main("--check", "--go", run=go_version_run("go1.26.3"))
        self.assertEqual(rc, 1)
        self.assertIn("go version go1.26.3 differs from go.mod's go 1.27.4", err)

    def test_unreadable_schema_exits_one(self):
        (self.tree.root / "schema/mcremote-wire.schema.json").write_text("{not json")
        rc, _, err = self.tree.main("--go", run=go_version_run())
        self.assertEqual(rc, 1)
        self.assertIn("schema/mcremote-wire.schema.json", err)

    def test_bad_usage_exits_two(self):
        rc, _, _ = self.tree.main("--frobnicate", run=go_version_run())
        self.assertEqual(rc, 2)

    def test_go_missing_fails_the_check(self):
        self.tree.main("--go", run=go_version_run())
        rc, _, err = self.tree.main("--check", "--go", run=go_version_run(),
                                    which=lambda name: None if name == "go" else which_all(name))
        self.assertEqual(rc, 1)
        self.assertIn("go not found on PATH", err)

    def test_go_patch_difference_is_allowed(self):
        self.assertIsNone(wiregen.go_version_problem("go version go1.27.9 linux/amd64", "go 1.27.4"))
        self.assertIsNotNone(wiregen.go_version_problem("go version go1.28.0 linux/amd64", "go 1.27.4"))


def envelope_schema():
    """base_schema with two payload defs that name envelope types (AD81, AD85, AD86; rows RV1 and RS1)."""
    s = base_schema()
    s["$defs"]["request.Empty"] = {"type": "object", "additionalProperties": False, "properties": {},
                                   "x-mcr-order": [], "x-mcr-request": ["ping", "devices.list"]}
    s["$defs"]["protocol.HelloPayload"] = {
        "type": "object", "additionalProperties": False, "properties": {"name": {"type": "string"}},
        "x-mcr-order": ["name"], "x-mcr-request": ["hello"], "x-mcr-response": ["hello_ok", "hello_again"]}
    return s


class EnvelopeMaps(unittest.TestCase):
    """Rows RV1 and RS1 (AD81, AD85, AD86): x-mcr-request and x-mcr-response, checked and emitted."""

    def refused(self, mutate, want):
        s = envelope_schema()
        mutate(s)
        errs = wiregen.validate(s)
        self.assertTrue(any(want in e for e in errs), f"want {want!r} in {errs}")

    def test_valid_maps_pass(self):
        self.assertEqual(wiregen.validate(envelope_schema()), [])

    def test_go_maps_emitted_sorted(self):
        go = wiregen.go_validators(envelope_schema())
        self.assertIn('var requestDefs = map[string]string{\n\t"devices.list": "request.Empty",\n'
                      '\t"hello": "protocol.HelloPayload",\n\t"ping": "request.Empty",\n}', go)
        self.assertIn('var responseDefs = map[string]string{\n\t"hello_again": "protocol.HelloPayload",\n'
                      '\t"hello_ok": "protocol.HelloPayload",\n}', go)

    def test_dart_maps_emitted_sorted(self):
        s = json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))
        for node in s["$defs"].values():
            node.pop("x-mcr-request", None)
            node.pop("x-mcr-response", None)
        s["$defs"]["request.Empty"] = envelope_schema()["$defs"]["request.Empty"]
        s["$defs"]["protocol.SessionIDPayload"]["x-mcr-request"] = ["session.close"]
        s["$defs"]["protocol.ErrorPayload"]["x-mcr-response"] = ["error", "auth_error"]
        dart = wiregen.dart_wire(s)
        self.assertIn("const wireRequestDefs = <String, String>{\n  'devices.list': 'request.Empty',\n"
                      "  'ping': 'request.Empty',\n  'session.close': 'protocol.SessionIDPayload',\n};", dart)
        self.assertIn("const wireResponseDefs = <String, String>{\n  'auth_error': 'protocol.ErrorPayload',\n"
                      "  'error': 'protocol.ErrorPayload',\n};", dart)

    def test_not_a_list_refused(self):
        self.refused(lambda s: s["$defs"]["request.Empty"].update({"x-mcr-request": "ping"}),
                     "$defs/request.Empty: x-mcr-request must be a non-empty list of envelope types")

    def test_empty_list_refused(self):
        self.refused(lambda s: s["$defs"]["request.Empty"].update({"x-mcr-request": []}),
                     "$defs/request.Empty: x-mcr-request must be a non-empty list of envelope types")

    def test_non_string_refused(self):
        self.refused(lambda s: s["$defs"]["protocol.HelloPayload"].update({"x-mcr-response": ["hello_ok", 3]}),
                     "$defs/protocol.HelloPayload: x-mcr-response must be a non-empty list of envelope types")

    def test_empty_string_refused(self):
        self.refused(lambda s: s["$defs"]["protocol.HelloPayload"].update({"x-mcr-response": [""]}),
                     "$defs/protocol.HelloPayload: x-mcr-response must be a non-empty list of envelope types")

    def test_repeat_in_one_list_refused(self):
        self.refused(lambda s: s["$defs"]["request.Empty"].update({"x-mcr-request": ["ping", "ping"]}),
                     "$defs/request.Empty: x-mcr-request names ping twice")

    def test_nested_keyword_refused(self):
        self.refused(lambda s: s["$defs"]["protocol.HelloPayload"]["properties"]["name"].update(
            {"x-mcr-request": ["x"]}),
            "$defs/protocol.HelloPayload/properties/name: x-mcr-request is read only on a top-level def")

    def test_type_named_by_two_defs_refused(self):
        self.refused(lambda s: s["$defs"]["protocol.HelloPayload"].update({"x-mcr-request": ["hello", "ping"]}),
                     "x-mcr-request: ping is named by $defs/protocol.HelloPayload and $defs/request.Empty")

    def test_closed_empty_object_checker_declares_nothing_unused(self):
        go = wiregen.go_validators(envelope_schema())
        body = go[go.index("func (c *checker) d_request_Empty("):]
        body = body[:body.index("\n}\n")]
        self.assertEqual(body.split("\n")[1:], ["\tm, ok := c.object(p, v)", "\tif !ok {", "\t\treturn", "\t}",
                                                "\tfor _, k := range sortedKeys(m) {", "\t\tc.unknown(p, k)", "\t}"])

    def test_request_and_response_lists_are_separate(self):
        s = envelope_schema()
        s["$defs"]["request.Empty"]["x-mcr-response"] = ["ping"]
        self.assertEqual(wiregen.validate(s), [])


class SchemaStamp(unittest.TestCase):
    """Row NR1 (MADR AD98, AD117): the schema's rev and hash, in both targets."""

    def test_hash_reads_crlf_as_lf(self):
        lf = b'{"$id": "https://example.invalid/schema/mcremote-wire/7"}\n'
        crlf = lf.replace(b"\n", b"\r\n")
        rev, digest = wiregen.schema_stamp(crlf)
        self.assertEqual(wiregen.schema_stamp(lf), (rev, digest), "[NR1] CRLF bytes hash differently from LF bytes")
        self.assertEqual(digest, hashlib.sha256(lf).hexdigest(), "[NR1] the hash is not SHA-256 of the LF text")

    def test_rev_is_the_id_integer(self):
        rev, _ = wiregen.schema_stamp(b'{"$id": "https://example.invalid/schema/mcremote-wire/12"}')
        self.assertEqual(rev, 12, "[NR1] rev is not the $id's integer")

    def test_an_id_without_an_integer_is_refused(self):
        for text in (b'{"$id": "https://example.invalid/mcremote-wire/x"}', b"{}", b'{"$id": "https://e/0"}'):
            with self.assertRaisesRegex(wiregen.GenError, r"\$id"):
                wiregen.schema_stamp(text)

    def test_both_targets_emit_the_stamp(self):
        schema = json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))
        stamp = (3, "ab" * 32)
        go = wiregen.go_validators(schema, stamp)
        self.assertIn("SchemaRev = 3", go, "[NR1] Go does not carry SchemaRev")
        self.assertIn('SchemaSHA256 = "' + "ab" * 32 + '"', go, "[NR1] Go does not carry SchemaSHA256")
        dart = wiregen.dart_wire(schema, stamp)
        self.assertIn("const int wireSchemaRev = 3;", dart, "[NR1] Dart does not carry the rev")
        self.assertIn("const String wireSchemaSha256 =", dart, "[NR1] Dart does not carry the hash")
        self.assertIn("ab" * 32, dart, "[NR1] Dart's hash is not the stamp's")


class RelayDefs(unittest.TestCase):
    """Row RL9 (MADR AD120): the relay.* payloads are Dart payload roots beside protocol.*, with their own class names."""

    def test_relay_classes_do_not_clash_with_protocol_ones(self):
        self.assertEqual(wiregen.dart_def_class("relay.ErrorPayload"), "WireRelayErrorPayload", "[RL9] relay class name")
        self.assertEqual(wiregen.dart_def_class("protocol.ErrorPayload"), "WireErrorPayload", "[RL9] protocol class name")

    def test_relay_payloads_have_readers(self):
        schema = json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))
        dart = wiregen.dart_wire(schema)
        for name in ("JoinPayload", "RegisterPayload", "SessionPayload", "TunnelPayload", "ErrorPayload"):
            self.assertIn(f"'relay.{name}': WireRelay{name}.fromWire,", dart, f"[RL9] no payload reader for relay.{name}")


if __name__ == "__main__":
    unittest.main()
