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
            "event": {"oneOf": [{"$ref": "#/$defs/variant.identified_plan"}, {"$ref": "#/$defs/variant.plan"}]},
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
                    "answers": {"type": "object", "additionalProperties": {"type": "array", "items": {"type": "string"}}},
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


def go_version_run(version="go1.27.5"):
    def run(argv, input=None, capture_output=True, text=True, check=False, **kw):  # noqa: A002
        if argv[1:] == ["version"]:
            return subprocess.CompletedProcess(argv, 0, f"go version {version} darwin/arm64\n", "")
        if argv[1:] == ["env", "GOROOT"]:
            return subprocess.CompletedProcess(argv, 0, str(GOROOT) + "\n", "")
        return subprocess.CompletedProcess(argv, 0, input, "")
    return run


def cp1252_host_run(encodings):
    """A stand-in for subprocess.run on a Windows host whose ANSI code page is cp1252: text crosses the pipe in the
    encoding the call names, else in that code page, as Popen does there. The formatter it stands for reads its
    stdin as UTF-8 and refuses anything else, as gofmt ("illegal UTF-8 encoding") and dart format do. Records the
    encoding each formatter call named."""
    def run(argv, input=None, capture_output=True, text=False, check=False, encoding=None, **kw):  # noqa: A002
        if argv[1:] == ["env", "GOROOT"]:
            return subprocess.CompletedProcess(argv, 0, str(GOROOT) + "\n", "")
        encodings.append(encoding)
        codec = encoding or "cp1252"
        try:
            received = input.encode(codec).decode("utf-8")
        except UnicodeDecodeError:
            return subprocess.CompletedProcess(argv, 2, "", "<standard input>:1:1: illegal UTF-8 encoding")
        return subprocess.CompletedProcess(argv, 0, received.encode("utf-8").decode(codec), "")
    return run


class Tree:
    """A temporary repository root holding a schema and a go.mod."""

    def __init__(self, schema=None, gomod="module x\n\ngo 1.27.5\n"):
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
        self.assertIn('c.fail(c.at(p, "type"), "unknown event type")', self.go, "[CX5] the union is closed")
        self.assertNotIn("unknownType", self.go, "[CX5] no open-union path")

    def test_closed_object_reports_unknown_keys(self):
        self.assertIn("c.unknown(p, k)", self.go)

    def test_required_is_checked(self):
        s = base_schema()
        s["$defs"]["variant.plan"]["required"] = ["seq", "type"]
        self.assertIn('c.required(p, m, "seq", "type")', wiregen.go_validators(s))

    def test_rules_are_emitted(self):
        for call in ("c.bound(", "c.dateTime(", "c.base64(", "c.enum(", "c.constant("):
            self.assertIn(call, self.go)
        self.assertNotIn("c.either(", self.go, "[CX1] no alternative shape")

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
        self.assertNotIn("unknownType", self.dart, "[CX5] no open-union path")

    def test_closed_union_fails_on_unknown_type(self):
        self.assertIn("c.fail(c.at(p, 'type'), 'unknown event type');", self.dart, "[CX5]")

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
        for call in ("c.bound(", "c.dateTime(", "c.base64(", "c.enumOf(", "c.constant("):
            self.assertIn(call, self.dart)
        self.assertNotIn("c.either(", self.dart, "[CX1] no alternative shape")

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

    def test_legacy_shape_is_refused_by_path(self):
        self.refused(lambda s: s["$defs"]["event.Event"]["properties"]["answers"].update(
            {"x-mcr-legacy": [{"type": "array", "items": {"type": "string"}}]}),
                     "$defs/event.Event/properties/answers: unknown keyword x-mcr-legacy")  # [CX1]

    def test_feature_keyword_is_refused_by_path(self):
        self.refused(lambda s: s["$defs"]["variant.plan"].update({"x-mcr-feature": "keyframe"}),
                     "$defs/variant.plan: unknown keyword x-mcr-feature")  # [CX6]

    def test_an_open_union_is_refused(self):
        self.refused(lambda s: s["$defs"]["event"].update({"x-mcr-open": True}),
                     "$defs/event: a union is closed")  # [CX5]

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


def without_import(schema):
    """schema with its contract import and imported defs removed, as the trees of the Dart target's own cases want."""
    schema = copy.deepcopy(schema)
    schema.pop("x-mcr-import", None)
    for name in [n for n in schema["$defs"] if n.startswith(wiregen.IMPORT_PREFIX)]:
        del schema["$defs"][name]
    return schema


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
        super().__init__(schema or without_import(json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))))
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

    def test_unknown_types_read_as_null(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("static WireEvent? fromWire(Object? v) {", text, "[CX5]")
        self.assertIn("      _ => null,\n", text, "[CX5] an unknown type is no event")
        self.assertNotIn("WireUnknown", text, "[CX5] no catch-all event")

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

    def test_the_answers_map_is_read_keyed_only(self):
        text = wiregen.dart_wire(self.real())
        block = text[text.index("final class WireQuestionRespondPayload "):]
        block = block[:block.index("\n}\n")]
        self.assertIn("answers: _map(m['answers'], ", block, "[CX1] the keyed form only")
        self.assertNotIn("_mapOrOrdered", text, "[CX1] no ordered-list reader")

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

    def test_gofmt_text_is_utf8_on_a_non_utf8_host(self):
        """gofmt gets and returns UTF-8 whatever the host's locale encoding: Windows' ANSI code page broke it."""
        src = "package x\n\n// Café — “quoted”.\nvar s = \"naïve\"\n"
        encodings = []
        self.assertEqual(wiregen.format_go(src, which=which_all, run=cp1252_host_run(encodings)), src)
        self.assertEqual(encodings, ["utf-8"])

    def test_dart_format_text_is_utf8_on_a_non_utf8_host(self):
        """dart format gets and returns UTF-8 whatever the host's locale encoding."""
        src = "// Café — “quoted”.\nconst s = 'naïve';\n"
        encodings = []
        self.assertEqual(wiregen.format_dart(src, "3.12", which=which_all, run=cp1252_host_run(encodings)), src)
        self.assertEqual(encodings, ["utf-8"])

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
        self.assertIn("wiregen: compared 3 file(s)", out)  # semantics_gen.go, validate_gen.go and fold_gen.go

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
        self.assertIn("go version go1.26.3 differs from go.mod's go 1.27.5", err)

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
        self.assertIsNone(wiregen.go_version_problem("go version go1.27.9 linux/amd64", "go 1.27.5"))
        self.assertIsNotNone(wiregen.go_version_problem("go version go1.28.0 linux/amd64", "go 1.27.5"))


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


def contract_doc():
    """A small contract schema in the shape of authcontract.schema.json: an open enum with labels, one with the
    known value "", a nested object, and an object with x-nullable members, a date-time and an open map."""
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "https://example.invalid/authcontract/schema/v1",
        "$defs": {
            "Kind": {"type": "string", "enum": ["api_key", "value", "oauth"], "x-open-enum": True,
                     "x-enum-labels": {"api_key": "API key", "value": "A value", "oauth": "OAuth"}},
            "Paste": {"type": "string", "enum": ["", "code"], "x-open-enum": True},
            "Failure": {"type": "object", "additionalProperties": True, "required": ["kind", "retryable"],
                        "properties": {"kind": {"$ref": "#/$defs/Kind"}, "message": {"type": "string"},
                                       "retryable": {"type": "boolean"}}},
            "Step": {"type": "object", "additionalProperties": True, "required": ["schema_version", "seq", "kind"],
                     "properties": {
                         "schema_version": {"type": "integer"}, "seq": {"type": "integer"},
                         "kind": {"$ref": "#/$defs/Kind"}, "expires_at": {"type": "string", "format": "date-time"},
                         "accepts": {"$ref": "#/$defs/Paste"}, "default": {"type": "boolean", "x-nullable": True},
                         "error": {"$ref": "#/$defs/Failure", "x-nullable": True},
                         "links": {"type": "array", "items": {"type": "string"}},
                         "_meta": {"type": "object", "additionalProperties": {}}}},
            "Answer": {"type": "object", "additionalProperties": True, "required": ["schema_version", "seq"],
                       "properties": {
                           "schema_version": {"type": "integer"}, "seq": {"type": "integer"},
                           "paste": {"type": "string"}, "confirm": {"type": "boolean", "x-nullable": True},
                           "fields": {"type": "object", "additionalProperties": {"type": "string"}}}},
        },
    }


def declared_schema():
    """base_schema plus the declaration that makes wiregen import the contract."""
    s = base_schema()
    s["x-mcr-import"] = {"authcontract": {"module": wiregen.CONTRACT_MODULE}}
    return s


def imported_schema():
    return wiregen.apply_import(declared_schema(), contract_doc(), "v0.1.0", 1)


def forward_vector_text():
    return '{"kind": "a_future_kind"}\n'


class ContractTree(Tree):
    """A Tree whose schema declares the contract import, and a module directory that `go list` names."""

    def __init__(self, doc=None, schema=None):
        super().__init__(schema or declared_schema())
        self.mod = tempfile.TemporaryDirectory()
        mod = Path(self.mod.name)
        (mod / "authcontract.schema.json").write_text(json.dumps(doc or contract_doc()))
        (mod / "doc.go").write_text("package authcontract\n\n// SchemaVersion is the contract's.\nconst SchemaVersion = 1\n")
        (mod / "testdata/vectors/forward").mkdir(parents=True)
        (mod / "testdata/vectors/answer-a.json").write_text('{\n  "seq": 1\n}\n')
        (mod / "testdata/vectors/forward/step-x.json").write_text(forward_vector_text())
        self.module_dir = mod

    def run(self, version="v0.1.0", calls=None):
        """`go mod download -json` of the pinned module answers with the module directory; `flutter --version` the
        pin; every argv is recorded in calls."""
        base = go_version_run()
        mod = self.module_dir

        def run(argv, input=None, **kw):  # noqa: A002
            if calls is not None:
                calls.append(list(argv))
            if argv[1:4] == ["mod", "download", "-json"]:
                assert argv[4] == wiregen.CONTRACT_MODULE, "the module path is the generator's, not the schema's"
                out = json.dumps({"Path": argv[4], "Version": version, "Dir": str(mod)})
                return subprocess.CompletedProcess(argv, 0, out, "")
            if argv[1:] == ["--version"]:
                return subprocess.CompletedProcess(argv, 0, "Flutter 3.47.9 - channel stable\n", "")
            return base(argv, input=input, **kw)
        return run

    def close(self):
        super().close()
        self.mod.cleanup()


class ContractImport(unittest.TestCase):
    """Rows S53, S54 and S74 (0246-MADR): the contract's defs imported into the wire schema, its vectors copied, the
    drift gate holding both."""

    def setUp(self):
        self.tree = ContractTree()
        self.schema_path = self.tree.root / wiregen.SCHEMA

    def tearDown(self):
        self.tree.close()

    def go(self, *args):
        return self.tree.main(*args, run=self.tree.run())

    def test_write_imports_defs_copies_vectors_and_stamps_the_written_file(self):
        rc, out, err = self.go("--go")
        self.assertEqual(rc, 0, err)
        written = json.loads(self.schema_path.read_text())
        self.assertEqual(sorted(n for n in written["$defs"] if n.startswith("authcontract.")),
                         ["authcontract.Answer", "authcontract.Failure", "authcontract.Kind", "authcontract.Paste",
                          "authcontract.Step"])
        self.assertEqual(written["x-mcr-import"]["authcontract"],
                         {"module": wiregen.CONTRACT_MODULE, "version": "v0.1.0", "schema_version": 1})
        self.assertEqual(written["$defs"]["authcontract.Step"]["x-mcr-order"],
                         ["schema_version", "seq", "kind", "expires_at", "accepts", "default", "error", "links",
                          "_meta"], "the contract's own order is kept")
        self.assertEqual(written["$defs"]["authcontract.Step"]["properties"]["error"]["$ref"],
                         "#/$defs/authcontract.Failure", "a $ref follows the import")
        vec = self.tree.root / wiregen.VECTOR_DIRS["go"]
        self.assertEqual((vec / "answer-a.json").read_text(), '{\n  "seq": 1\n}\n', "byte for byte")
        self.assertEqual((vec / "forward/step-x.json").read_text(), forward_vector_text())
        gen = (self.tree.root / wiregen.GO_VALIDATE).read_text()
        self.assertIn('SchemaSHA256 = "' + hashlib.sha256(self.schema_path.read_bytes()).hexdigest() + '"', gen,
                      "the hash is the imported schema file's")

    def test_a_go_run_writes_no_dart_vectors_and_a_dart_run_no_go_ones(self):
        self.go("--go")
        self.assertFalse((self.tree.root / wiregen.VECTOR_DIRS["dart"]).exists())

    def test_write_then_check_passes_and_a_second_write_changes_nothing(self):
        self.assertEqual(self.go("--go")[0], 0)
        first = self.schema_path.read_bytes()
        self.assertEqual(self.go("--go")[0], 0)
        self.assertEqual(self.schema_path.read_bytes(), first, "two runs are identical")
        rc, out, err = self.go("--check", "--go")
        self.assertEqual(rc, 0, err)
        self.assertIn("wiregen: compared 6 file(s)", out)  # the schema, three Go files, two vectors

    def test_a_hand_edit_to_an_imported_def_fails_the_check(self):
        self.go("--go")
        doc = json.loads(self.schema_path.read_text())
        doc["$defs"]["authcontract.Answer"]["properties"]["paste"]["type"] = "integer"
        self.schema_path.write_text(wiregen.canonical(doc))
        rc, _, err = self.go("--check", "--go")
        self.assertEqual(rc, 1)
        self.assertIn(f"{wiregen.SCHEMA} differs from a fresh run", err)

    def test_one_byte_of_a_copied_vector_fails_the_check(self):
        self.go("--go")
        copy_ = self.tree.root / wiregen.VECTOR_DIRS["go"] / "answer-a.json"
        copy_.write_text(copy_.read_text().replace("1", "2"))
        rc, _, err = self.go("--check", "--go")
        self.assertEqual(rc, 1)
        self.assertIn("internal/protocol/testdata/authcontract/answer-a.json differs from a fresh run", err)

    def test_a_vector_the_module_no_longer_has_fails_the_check_and_is_removed_by_a_write(self):
        self.go("--go")
        stale = self.tree.root / wiregen.VECTOR_DIRS["go"] / "answer-gone.json"
        stale.write_text("{}\n")
        rc, _, err = self.go("--check", "--go")
        self.assertEqual(rc, 1)
        self.assertIn("answer-gone.json is not one of the contract's vectors", err)
        self.assertEqual(self.go("--go")[0], 0)
        self.assertFalse(stale.exists())

    def test_a_new_module_version_fails_the_check_until_written(self):
        self.go("--go")
        rc, _, err = self.tree.main("--check", "--go", run=self.tree.run("v0.2.0"))
        self.assertEqual(rc, 1)
        self.assertIn(f"{wiregen.SCHEMA} differs from a fresh run", err)

    def download_failing(self, rc, stdout, stderr):
        def run(argv, input=None, **kw):  # noqa: A002
            if argv[1:3] == ["mod", "download"]:
                return subprocess.CompletedProcess(argv, rc, stdout, stderr)
            return go_version_run()(argv, input=input, **kw)
        return run

    def test_a_failing_download_fails_the_go_check_loudly(self):
        self.go("--go")
        want = f"`go mod download -json {wiregen.CONTRACT_MODULE}` failed (exit 1): "
        for stdout, stderr, why in (("", "dial tcp: lookup proxy", "dial tcp: lookup proxy"),
                                    (json.dumps({"Error": "no matching versions"}), "", "no matching versions")):
            with self.subTest(why=why):
                rc, _, err = self.tree.main("--check", "--go", run=self.download_failing(1, stdout, stderr))
                self.assertEqual(rc, 1)
                self.assertIn(want + why, err)

    def test_an_empty_dir_with_exit_zero_is_refused_not_read_as_a_module(self):
        """`go list -m -f {{.Dir}}` exits 0 with an empty Dir for a module that is not extracted."""
        out = json.dumps({"Path": wiregen.CONTRACT_MODULE, "Version": "v0.1.0", "Dir": ""})
        rc, _, err = self.tree.main("--check", "--go", run=self.download_failing(0, out, ""))
        self.assertEqual(rc, 1)
        self.assertIn("failed (exit 0): no Dir in its answer", err)

    def test_the_module_is_the_generators_not_the_schemas(self):
        tree = ContractTree(schema=declared_schema())
        try:
            path = tree.root / wiregen.SCHEMA
            doc = json.loads(path.read_text())
            doc["x-mcr-import"]["authcontract"]["module"] = "example.invalid/other/authcontract"
            path.write_text(json.dumps(doc))
            rc, _, err = tree.main("--go", run=tree.run())
            self.assertEqual(rc, 1)
            self.assertIn(f"module must be {wiregen.CONTRACT_MODULE}, the one module this generator imports", err)
        finally:
            tree.close()

    def test_the_go_check_downloads_and_the_dart_check_reads_the_committed_files_and_never_runs_go(self):
        with mock.patch.object(wiregen, "dart_wire", lambda schema, stamp=None: "// generated\n"):
            (self.tree.root / "apps/mobile").mkdir(parents=True)
            (self.tree.root / "apps/mobile/pubspec.yaml").write_text("environment:\n  sdk: ^3.12.2\n")
            (self.tree.root / ".github/workflows").mkdir(parents=True)
            (self.tree.root / ".github/workflows/ci.yml").write_text(CI_PIN)
            self.assertEqual(self.go()[0], 0)
            calls = []
            rc, out, err = self.tree.main("--check", "--go", run=self.tree.run(calls=calls))
            self.assertEqual(rc, 0, err)
            self.assertTrue(any(c[1:4] == ["mod", "download", "-json"] for c in calls), "the Go check downloads")
            calls = []
            no_go = lambda name: None if name == "go" else which_all(name)  # noqa: E731
            rc, out, err = self.tree.main("--check", "--dart", run=self.tree.run(calls=calls), which=no_go)
            self.assertEqual(rc, 0, err)
            self.assertFalse(any(c[0].endswith("go") for c in calls), f"the Dart check ran go: {calls}")
            self.assertIn("wiregen: compared 3 file(s)", out)  # wire_gen.dart and the two vector copies
            copy_ = self.tree.root / wiregen.VECTOR_DIRS["dart"] / "answer-a.json"
            copy_.write_text(copy_.read_text().replace("1", "2"))
            rc, _, err = self.tree.main("--check", "--dart", run=self.tree.run(), which=no_go)
            self.assertEqual(rc, 1)
            self.assertIn("apps/mobile/test/fixtures/authcontract/answer-a.json differs from a fresh run", err)

    def test_a_schema_without_the_declaration_imports_nothing(self):
        tree = Tree()
        try:
            rc, out, err = tree.main("--go", run=go_version_run())
            self.assertEqual(rc, 0, err)
            self.assertIn("wiregen: wrote 3 file(s)", out)
        finally:
            tree.close()


class CheckLeavesGoSumAlone(unittest.TestCase):
    """Rows W1 to W3 (0259-MADR): `--check` downloads with GOFLAGS=-mod=readonly and never changes go.sum."""

    GO_SUM = b"example.com/m v1.0.0 h1:abc=\n"

    def setUp(self):
        self.tree = ContractTree()
        self.go_sum = self.tree.root / "go.sum"
        self.go_sum.write_bytes(self.GO_SUM)
        self.assertEqual(self.tree.main("--go", run=self.tree.run())[0], 0)

    def tearDown(self):
        self.tree.close()

    def download_run(self, writes_go_sum, envs):
        """The contract run, recording the env of each download; with writes_go_sum a download appends to go.sum."""
        base = self.tree.run()

        def run(argv, input=None, **kw):  # noqa: A002
            if argv[1:4] == ["mod", "download", "-json"]:
                envs.append(kw.get("env"))
                if writes_go_sum:
                    with open(self.go_sum, "ab") as fh:
                        fh.write(b"example.com/new v1.0.0 h1:def=\n")
            return base(argv, input=input, **kw)
        return run

    def test_w1_a_check_with_a_complete_go_sum_downloads_read_only_and_changes_nothing(self):
        envs = []
        rc, out, err = self.tree.main("--check", "--go", run=self.download_run(False, envs))
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.go_sum.read_bytes(), self.GO_SUM)
        self.assertEqual(len(envs), 1)
        self.assertIn("-mod=readonly", (envs[0] or {}).get("GOFLAGS", "").split())

    def test_w2_a_check_whose_download_writes_go_sum_fails_and_restores_it(self):
        envs = []
        rc, out, err = self.tree.main("--check", "--go", run=self.download_run(True, envs))
        self.assertNotEqual(rc, 0, out)
        self.assertIn("go.sum", err)
        self.assertEqual(self.go_sum.read_bytes(), self.GO_SUM, "the file is put back")

    def test_w2_a_download_that_creates_go_sum_is_undone(self):
        self.go_sum.unlink()
        envs = []
        rc, out, err = self.tree.main("--check", "--go", run=self.download_run(True, envs))
        self.assertNotEqual(rc, 0, out)
        self.assertIn("go.sum", err)
        self.assertFalse(self.go_sum.exists(), "a file the check created is removed")

    def test_w3_generate_mode_downloads_as_before(self):
        envs = []
        rc, out, err = self.tree.main("--go", run=self.download_run(True, envs))
        self.assertEqual(rc, 0, err)
        self.assertNotIn("-mod=readonly", ((envs[0] or {}).get("GOFLAGS") or "").split())
        self.assertNotEqual(self.go_sum.read_bytes(), self.GO_SUM, "generate may extend go.sum")


class ContractRefusals(unittest.TestCase):
    """Row S53: the contract's own schema is held to D9's list, each refusal by name."""

    def refused(self, mutate, want):
        doc = contract_doc()
        mutate(doc)
        errs = wiregen.contract_errors(doc)
        self.assertTrue(any(want in e for e in errs), f"want {want!r} in {errs}")
        tree = ContractTree(doc)
        try:
            rc, _, err = tree.main("--go", run=tree.run())
            self.assertEqual(rc, 1)
            self.assertIn(want, err)
        finally:
            tree.close()

    def test_the_contract_as_it_is_passes(self):
        self.assertEqual(wiregen.contract_errors(contract_doc()), [])

    def test_one_of_is_refused_by_name(self):
        self.refused(lambda d: d["$defs"]["Step"]["properties"]["seq"].update({"oneOf": []}),
                     "$defs/Step/properties/seq: keyword oneOf is outside the contract's list")

    def test_an_enum_without_x_open_enum_is_refused(self):
        self.refused(lambda d: d["$defs"]["Paste"].pop("x-open-enum"), "$defs/Paste: an enum needs x-open-enum true")

    def test_a_keyword_outside_the_list_is_refused_by_name(self):
        self.refused(lambda d: d["$defs"]["Answer"].update({"pattern": "x"}),
                     "$defs/Answer: keyword pattern is outside the contract's list")

    def test_a_top_level_keyword_outside_the_list_is_refused(self):
        self.refused(lambda d: d.update({"title": "x"}), "(contract): keyword title is outside the contract's list")

    def test_a_format_other_than_date_time_is_refused(self):
        self.refused(lambda d: d["$defs"]["Step"]["properties"]["expires_at"].update({"format": "uri"}),
                     "$defs/Step/properties/expires_at: format must be date-time")

    def test_labels_must_cover_exactly_the_values(self):
        self.refused(lambda d: d["$defs"]["Kind"]["x-enum-labels"].pop("oauth"),
                     "$defs/Kind: x-enum-labels must give a string label to each enum value, and only those")

    def test_a_ref_that_does_not_resolve_is_refused(self):
        self.refused(lambda d: d["$defs"]["Failure"]["properties"]["kind"].update({"$ref": "#/$defs/Nope"}),
                     "$defs/Failure/properties/kind: $ref #/$defs/Nope does not resolve")

    def test_x_enum_labels_dropped_from_the_accepted_list_refuses_the_labelled_schema(self):
        with mock.patch.object(wiregen, "CONTRACT_KEYWORDS", wiregen.CONTRACT_KEYWORDS - {"x-enum-labels"}):
            errs = wiregen.contract_errors(contract_doc())
        self.assertIn("$defs/Kind: keyword x-enum-labels is outside the contract's list", errs)

    def test_the_annotations_are_read_on_imported_defs_only(self):
        s = declared_schema()
        s["$defs"]["event.Event"]["properties"]["kind"]["x-nullable"] = True
        s["$defs"]["event.Event"]["properties"]["data"]["x-open-enum"] = True
        errs = wiregen.validate(s)
        self.assertIn("$defs/event.Event/properties/kind: keyword x-nullable is read only on an imported def", errs)
        self.assertIn("$defs/event.Event/properties/data: keyword x-open-enum is read only on an imported def", errs)

    def test_a_malformed_declaration_is_refused(self):
        mod = wiregen.CONTRACT_MODULE
        for decl, want in ((["x"], "x-mcr-import must be an object holding authcontract only"),
                           ({"authcontract": {}}, "module must name a Go module"),
                           ({"authcontract": {"module": "m"}}, "module must be " + mod),
                           ({"authcontract": {"module": mod, "extra": 1}}, "unknown member extra"),
                           ({"authcontract": {"module": mod, "version": "1"}}, "version must be a semantic version tag")):
            with self.subTest(decl=decl):
                s = declared_schema()
                s["x-mcr-import"] = decl
                self.assertTrue(any(want in e for e in wiregen.validate(s)), (decl, wiregen.validate(s)))


class ContractMapping(unittest.TestCase):
    """Row S90: an imported def maps to the authcontract Go type; the Go output writes no struct, validator or alias
    for it."""

    def test_go_output_has_nothing_for_an_imported_def(self):
        s = imported_schema()
        self.assertEqual(wiregen.validate(s), [])
        for name, text in (("validators", wiregen.go_validators(s)), ("semantics", wiregen.go_semantics(s))):
            self.assertNotIn("authcontract", text, f"[S90] the Go {name} name an imported def")
            for short in ("Answer", "Step", "Failure", "Kind", "Paste"):
                self.assertNotRegex(text, rf"type\s+{short}\b", f"[S90] a Go type {short} is generated")
        self.assertNotIn("struct", wiregen.go_validators(s))

    def test_native_defs_leave_out_exactly_the_imported_ones(self):
        s = imported_schema()
        native = wiregen.native_defs(s)
        self.assertEqual(sorted(set(s["$defs"]) - set(native)),
                         sorted(n for n in s["$defs"] if n.startswith("authcontract.")))
        self.assertEqual(set(native), set(base_schema()["$defs"]))


class ContractDart(unittest.TestCase):
    """Rows S53 and S55: the contract's Dart types, by the schema alone."""

    def setUp(self):
        self.dart = "\n".join(wiregen.dart_contract(imported_schema())) + "\n"

    def test_two_runs_are_identical(self):
        self.assertEqual(self.dart, "\n".join(wiregen.dart_contract(copy.deepcopy(imported_schema()))) + "\n")

    def test_an_open_enum_is_an_extension_type_that_keeps_unknown_values(self):
        self.assertIn("extension type const AuthContractKind(String value) {", self.dart)
        self.assertIn("static const apiKey = AuthContractKind('api_key');", self.dart)
        self.assertIn("bool get isKnown => values.contains(this);", self.dart)
        self.assertIn("static const values = <AuthContractKind>[apiKey, value_, oauth];", self.dart,
                      "a value named like the representation gets a trailing underscore")

    def test_labels_come_from_the_schema_and_an_unknown_value_is_its_own_label(self):
        self.assertIn("String get label => switch (value) {", self.dart)
        self.assertIn("'api_key' => 'API key',", self.dart)
        self.assertIn("_ => value,", self.dart)
        paste = self.dart[self.dart.index("extension type const AuthContractPaste"):]
        self.assertNotIn("String get label", paste[:paste.index("\n}\n")], "no labels, no getter")

    def test_the_empty_known_value_gets_the_named_constant_none(self):
        self.assertIn("static const none = AuthContractPaste('');", self.dart)

    def test_to_json_writes_a_member_by_the_schema_alone(self):
        step = self.dart[self.dart.index("final class AuthContractStep"):]
        step = step[:step.index("\n}\n")]
        self.assertIn("'seq': seq,", step, "a required member is always written")
        self.assertIn("if (default_ != null) 'default': default_,", step, "an x-nullable member whenever not null")
        self.assertIn("if (error case final v?) 'error': v.toJson(),", step)
        self.assertIn("if (expiresAt.isNotEmpty) 'expires_at': expiresAt,", step, "any other when not its zero value")
        self.assertIn("final String expiresAt;", step, "a date-time stays the String it was read as")
        answer = self.dart[self.dart.index("final class AuthContractAnswer"):]
        self.assertIn("if (confirm != null) 'confirm': confirm,", answer[:answer.index("\n}\n")],
                      "false is written: only null is omitted")

    def test_the_helpers_are_emitted_only_when_called(self):
        self.assertIn("bool _acEq(", self.dart)
        doc = contract_doc()
        doc["$defs"] = {"Paste": doc["$defs"]["Paste"]}
        only_enum = "\n".join(wiregen.dart_contract(wiregen.apply_import(declared_schema(), doc, "v0.1.0", 1)))
        self.assertNotIn("_ac", only_enum, "an enum alone calls no helper")

    def test_the_version_and_schema_version_are_the_imports(self):
        self.assertIn("const String authContractVersion = 'v0.1.0';", self.dart)
        self.assertIn("const int authContractSchemaVersion = 1;", self.dart)
        self.assertIn("this.schemaVersion = authContractSchemaVersion,", self.dart)

    def test_dart_wire_carries_the_contract_types(self):
        real = json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))
        text = wiregen.dart_wire(wiregen.apply_import(real, contract_doc(), "v0.1.0", 1))
        self.assertIn("final class AuthContractAnswer {", text)
        self.assertEqual(text.count("const String authContractVersion"), 1)

    def test_a_shape_the_target_does_not_read_is_named(self):
        s = imported_schema()
        s["$defs"]["authcontract.Answer"]["properties"]["paste"] = {"type": "number"}
        with self.assertRaisesRegex(wiregen.GenError, r"authcontract.Answer/properties/paste: a shape"):
            wiregen.dart_contract(s)


def parent_and_current(mutate, rev=1):
    """The canonical bytes of base_schema's real-world stand-in, before and after mutate, the second at rev."""
    parent = base_schema()
    parent["$defs"]["protocol.Mode"] = {"type": "object", "additionalProperties": True,
                                        "properties": {"mode": {"type": "string", "enum": ["a", "b"],
                                                                "x-mcr-open": False},
                                                       "note": {"type": "string"},
                                                       "limit": {"type": "string", "x-mcr-bound": 100},
                                                       "kind": {"const": "a"},
                                                       "pick": {"oneOf": [{"$ref": "#/$defs/protocol.Mode"}]}},
                                        "x-mcr-order": ["mode", "note", "limit", "kind", "pick"],
                                        "x-mcr-request": ["mode.set"]}
    current = copy.deepcopy(parent)
    mutate(current["$defs"])
    current["$id"] = current["$id"].rsplit("/", 1)[0] + f"/{rev}"
    return wiregen.canonical(parent).encode(), wiregen.canonical(current).encode()


class RevRule(unittest.TestCase):
    """Row S73 (0246-MADR) and the rule after 0251-PLAN's phase table: --check-rev."""

    BREAKING = {
        "a removed property": (lambda d: d["protocol.Mode"]["properties"].pop("note"), "property note removed"),
        "a removed def": (lambda d: d.pop("protocol.Mode"), "def removed or renamed"),
        "a property added to required": (lambda d: d["protocol.Mode"].update({"required": ["note"]}),
                                         "property note added to required"),
        "a changed type": (lambda d: d["protocol.Mode"]["properties"]["note"].update({"type": "integer"}),
                           "type changed (was 'string', now 'integer')"),
        "a changed format": (lambda d: d["protocol.Mode"]["properties"]["note"].update({"format": "date-time"}),
                             "format added"),
        "an x-mcr-bound raised": (lambda d: d["protocol.Mode"]["properties"]["limit"].update({"x-mcr-bound": 200}),
                                  "x-mcr-bound raised from 100 to 200"),
        "a const added": (lambda d: d["protocol.Mode"]["properties"]["note"].update({"const": "x"}), "const added"),
        "a const changed": (lambda d: d["protocol.Mode"]["properties"]["kind"].update({"const": "b"}),
                            "const changed (was 'a', now 'b')"),
        "an arm added to a closed oneOf": (
            lambda d: d["protocol.Mode"]["properties"]["pick"]["oneOf"].append({"$ref": "#/$defs/protocol.Later"}),
            "oneOf arm #/$defs/protocol.Later added to a closed oneOf"),
        "a closed enum dropped": (
            lambda d: (d["protocol.Mode"]["properties"]["mode"].pop("enum"),
                       d["protocol.Mode"]["properties"]["mode"].pop("x-mcr-open")), "a closed enum was dropped"),
        "additionalProperties from any value to a schema": (
            lambda d: d["protocol.Mode"].update({"additionalProperties": {"type": "string"}}),
            "additionalProperties narrowed from any value to a schema"),
        "a value added to a closed enum": (lambda d: d["protocol.Mode"]["properties"]["mode"]["enum"].append("c"),
                                           "value added to a closed enum: c"),
        "a value removed from an enum": (lambda d: d["protocol.Mode"]["properties"]["mode"]["enum"].remove("b"),
                                         "enum value removed or renamed: b"),
        "additionalProperties narrowed": (lambda d: d["protocol.Mode"].update({"additionalProperties": False}),
                                          "additionalProperties narrowed"),
        "a request mapping removed": (lambda d: d["protocol.Mode"].pop("x-mcr-request"), "x-mcr-request: mode.set"),
    }

    def test_each_breaking_change_with_rev_unchanged_fails(self):
        for label, (mutate, want) in self.BREAKING.items():
            with self.subTest(label):
                old, new = parent_and_current(mutate)
                problems = wiregen.check_rev(old, new)
                self.assertTrue(any(want in p for p in problems), f"[S73] {label}: want {want!r} in {problems}")

    def test_the_same_changes_with_rev_raised_pass(self):
        for label, (mutate, _) in self.BREAKING.items():
            with self.subTest(label):
                old, new = parent_and_current(mutate, rev=2)
                self.assertEqual(wiregen.check_rev(old, new), [], f"[S73] {label}: a raised rev passes")

    def test_a_lowered_bound_an_arm_added_to_an_open_oneof_and_a_widened_additional_properties_pass(self):
        def widen(d):
            d["protocol.Mode"]["properties"]["limit"]["x-mcr-bound"] = 50
            d["protocol.Mode"]["properties"]["pick"]["x-mcr-open"] = True
        old, new = parent_and_current(widen)
        parent = json.loads(new)
        current = copy.deepcopy(parent)
        current["$defs"]["protocol.Mode"]["properties"]["pick"]["oneOf"].append({"$ref": "#/$defs/protocol.Later"})
        self.assertEqual(wiregen.check_rev(old, new), [])
        self.assertEqual(wiregen.check_rev(wiregen.canonical(parent).encode(), wiregen.canonical(current).encode()), [])

    def test_a_new_optional_property_with_rev_unchanged_passes(self):
        old, new = parent_and_current(lambda d: (d["protocol.Mode"]["properties"].update({"extra": {"type": "string"}}),
                                                 d["protocol.Mode"]["x-mcr-order"].append("extra")))
        self.assertNotEqual(old, new)
        self.assertEqual(wiregen.check_rev(old, new), [])

    def test_a_new_def_and_a_value_added_to_an_open_enum_pass(self):
        old, _ = parent_and_current(lambda d: None)
        parent = json.loads(old)
        parent["$defs"]["protocol.Mode"]["properties"]["mode"]["x-mcr-open"] = True
        current = copy.deepcopy(parent)
        current["$defs"]["protocol.Mode"]["properties"]["mode"]["enum"].append("c")
        current["$defs"]["protocol.Other"] = {"type": "object", "additionalProperties": False, "properties": {},
                                              "x-mcr-order": []}
        self.assertEqual(wiregen.check_rev(wiregen.canonical(parent).encode(), wiregen.canonical(current).encode()),
                         [])

    def test_a_value_added_to_an_imported_open_enum_passes_and_to_a_closed_one_fails(self):
        old = imported_schema()
        new = copy.deepcopy(old)
        new["$defs"]["authcontract.Kind"]["enum"].append("later")
        new["$defs"]["authcontract.Kind"]["x-enum-labels"]["later"] = "Later"
        self.assertEqual(wiregen.check_rev(wiregen.canonical(old).encode(), wiregen.canonical(new).encode()), [])
        del new["$defs"]["authcontract.Kind"]["x-open-enum"]
        problems = wiregen.check_rev(wiregen.canonical(old).encode(), wiregen.canonical(new).encode())
        self.assertTrue(any("closed" in p for p in problems), problems)

    def test_an_unchanged_schema_passes_and_a_fallen_rev_fails(self):
        old, new = parent_and_current(lambda d: None)
        self.assertEqual(wiregen.check_rev(old, new), [])
        old, new = parent_and_current(lambda d: d["protocol.Mode"].update({"description": "x"}), rev=1)
        low = json.loads(old)
        low["$id"] = low["$id"].rsplit("/", 1)[0] + "/3"
        self.assertEqual(wiregen.check_rev(wiregen.canonical(low).encode(), new), ["rev fell from 3 to 1"])

    def test_the_command_exits_one_naming_the_change_and_zero_when_it_holds(self):
        tree = Tree()
        try:
            old, new = parent_and_current(lambda d: d["protocol.Mode"]["properties"].pop("note"))
            (tree.root / wiregen.SCHEMA).write_bytes(new)
            parent = tree.root / "parent.json"
            parent.write_bytes(old)
            rc, _, err = tree.main("--check-rev", str(parent))
            self.assertEqual(rc, 1)
            self.assertIn("rev stays 1 but an older build cannot read the schema: $defs/protocol.Mode: property note "
                          "removed", err)
            (tree.root / wiregen.SCHEMA).write_bytes(old)
            rc, out, err = tree.main("--check-rev", str(parent))
            self.assertEqual(rc, 0, err)
            rc, _, err = tree.main("--check-rev", str(tree.root / "missing.json"))
            self.assertEqual(rc, 1)
            self.assertIn("--check-rev:", err)
        finally:
            tree.close()


class FoldEmitter(unittest.TestCase):
    """Rows K2 and S8 (0251 AD2, AD10, AD27): the keyed-state fold is emitted in Go and in Dart from the schema."""

    def real(self):
        return json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))

    def test_keyed_types_are_replace_set_and_keyless_upsert(self):
        rules = wiregen.fold_rules(self.real())
        self.assertEqual(rules["identified_plan"], ("replace", "plan_id", [("plan_removed", "remove")]))
        self.assertEqual(rules["session_mode"], ("upsert", "", []))
        self.assertEqual(rules["usage_update"], ("set", "", []))
        for typ in ("session_config", "tool_call", "codex_progress", "notice", "assistant_message_chunk"):
            self.assertNotIn(typ, rules, f"[K2] {typ} is not keyed")

    def test_go_fold_holds_the_rules_and_the_three_steps(self):
        text = wiregen.go_fold(self.real())
        self.assertIn('"identified_plan": {op: "replace", key: "plan_id", when: []foldWhen{{"plan_removed", "remove"}}},',
                      text, "[S8] the Go fold must carry x-mcr-op-when")
        for name in ("func Keyed(", "func foldKey(", "func foldOp(", "func foldMerge(", "func foldEmpty("):
            self.assertIn(name, text, f"[K2] {name}")

    def test_dart_fold_holds_the_rules_and_the_three_steps(self):
        text = wiregen.dart_wire(self.real())
        self.assertIn("'identified_plan': (op: 'replace', key: 'plan_id', when: {'plan_removed': 'remove'}),", text,
                      "[S8] the Dart fold must carry x-mcr-op-when")
        for name in ("bool wireKeyed(", "String wireFoldKey(", "String? wireFoldOp(", "wireFoldMerge("):
            self.assertIn(name, text, f"[K2] {name}")

    def test_both_folds_name_the_same_types(self):
        s = self.real()
        types = sorted(wiregen.fold_rules(s))
        go = wiregen.go_fold(s)
        dart = wiregen.dart_wire(s)
        for typ in types:
            self.assertIn(f'"{typ}": {{op: ', go)
            self.assertIn(f"'{typ}': (op: ", dart)

    def test_a_conditional_op_the_state_does_not_hold_is_refused(self):
        s = self.real()
        s["$defs"]["variant.identified_plan"]["x-mcr-op-when"] = {"plan_removed": "append"}
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.fold_rules(s)
        self.assertIn("which the keyed state does not hold", str(cm.exception))

    def test_a_key_path_that_is_not_one_field_is_refused(self):
        s = self.real()
        s["$defs"]["variant.identified_plan"]["x-mcr-key"] = "a.b"
        with self.assertRaises(wiregen.GenError) as cm:
            wiregen.fold_rules(s)
        self.assertIn("must be one field name", str(cm.exception))


class OpWhen(unittest.TestCase):
    """Row S8 (0251 AD27): x-mcr-op-when maps a boolean property to the op that applies while it is true."""

    def schema(self, when=None, prop=None):
        s = base_schema()
        event_def = s["$defs"]["event.Event"]
        event_def["properties"]["plan_removed"] = {"type": "boolean", "x-mcr-omit": "empty"}
        event_def["x-mcr-order"].append("plan_removed")
        ident = s["$defs"]["variant.identified_plan"]
        ident["properties"]["plan_removed"] = prop or {"$ref": "#/$defs/event.Event/properties/plan_removed"}
        ident["x-mcr-op-when"] = {"plan_removed": "remove"} if when is None else when
        return s

    def refused(self, s, want):
        errs = wiregen.validate(s)
        self.assertTrue(any(want in e for e in errs), f"want {want!r} in {errs}")

    def test_a_valid_map_is_accepted(self):
        self.assertEqual(wiregen.validate(self.schema()), [])

    def test_go_table_holds_the_conditional_op(self):
        text = wiregen.go_semantics(self.schema())
        self.assertIn('opWhen: []OpWhen{{"plan_removed", "remove"}}', text, "[S8] the generator ignored x-mcr-op-when")
        self.assertIn("func OpWhenOf(t Type) []OpWhen", text)

    def test_a_type_without_one_has_no_entry(self):
        text = wiregen.go_semantics(base_schema())
        self.assertNotIn("opWhen: []OpWhen", text)

    def test_dart_table_holds_the_conditional_op(self):
        text = wiregen.dart_wire(json.loads(REAL_SCHEMA.read_text(encoding="utf-8")))
        table = text[text.index("const wireOpWhen"):]
        table = table[:table.index("};\n")]
        self.assertIn("'identified_plan': {'plan_removed': 'remove'},", table, "[S8] the Dart table")
        self.assertNotIn("session_config", table, "[S8] session_config has no conditional op (AD107)")

    def test_the_real_schema_marks_identified_plan(self):
        s = json.loads(REAL_SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(s["$defs"]["variant.identified_plan"].get("x-mcr-op-when"), {"plan_removed": "remove"})

    def test_an_empty_map_is_refused(self):
        self.refused(self.schema(when={}), "x-mcr-op-when must be a map from a boolean property to an op")

    def test_an_unknown_op_is_refused(self):
        self.refused(self.schema(when={"plan_removed": "merge"}), "x-mcr-op-when plan_removed must be one of")

    def test_the_types_own_op_is_refused(self):
        self.refused(self.schema(when={"plan_removed": "replace"}), "names the type's own op")

    def test_a_property_that_is_not_boolean_is_refused(self):
        self.refused(self.schema(prop={"type": "string"}), "must name a boolean property of the variant")

    def test_a_missing_property_is_refused(self):
        self.refused(self.schema(when={"nope": "remove"}), "x-mcr-op-when nope must name a boolean property")


if __name__ == "__main__":
    unittest.main()
