#!/usr/bin/env python3
"""Generate code from schema/mcremote-wire.schema.json, the phone wire's schema.

Decided by docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (D4, AD3 to AD5, AD31, AD36,
AD40, AD41, AD43, AD44, AD49). Python 3.12 or later, standard library only.

Usage:
  python3 scripts/wiregen.py [--go] [--dart]           write the generated files
  python3 scripts/wiregen.py --check [--go] [--dart]   compare them with a fresh run
  python3 scripts/wiregen.py --check-rev PARENT        fail on a schema change an older build cannot read, rev kept

With neither --go nor --dart, both targets. The schema's top-level `x-mcr-import` declares the contract module whose
`$defs` are imported as `authcontract.*` defs (0246-MADR D9, S74): they are rewritten from the pinned module, its golden
vectors are copied under internal/protocol/testdata/authcontract and apps/mobile/test/fixtures/authcontract, the
phone's contract types are emitted into wire_gen.dart, and nothing is generated in Go for them (S90). Targets today:
  Go:   internal/event/semantics_gen.go, each event type's delivery, retention class, op and key, and the
        x-mcr-bound constants; IsControl, ClassOf and OpOf read it.
  Dart: none until P4.

The generator accepts only the subset of JSON Schema the wire uses and refuses anything else by schema path. Output
is formatted with gofmt (and dart format, from P4), found with shutil.which, and written with LF on every host.
--check prints how many files it compared, and fails on zero, on a difference, on a CR in a compared file, and (for
--go) when `go version` differs from go.mod's go line in major or minor.

Exit status: 0 on success; 1 on a refused schema, a formatter failure or a failed check; 2 on bad usage or a Python
older than 3.12.
"""

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import textwrap
from pathlib import Path

MIN_PYTHON = (3, 12)
SCHEMA = "schema/mcremote-wire.schema.json"
GO_SEMANTICS = "internal/event/semantics_gen.go"
GO_VALIDATE = "internal/wire/validate_gen.go"
GO_FOLD = "internal/wire/fold_gen.go"
PUBSPEC = "apps/mobile/pubspec.yaml"
CORPUS = "testdata/wire-corpus"

SIMPLE_TYPES = {"object", "array", "string", "integer", "number", "boolean", "null"}
OPS = ("append", "upsert", "replace", "remove", "set", "point", "status")
DELIVERY = ("control", "droppable")
CLASSES = {"anchor": "ClassAnchor", "content": "ClassContent", "progress": "ClassProgress",
           "telemetry": "ClassTelemetry"}
MCR_KEYWORDS = {"x-mcr-op", "x-mcr-op-when", "x-mcr-key", "x-mcr-delivery", "x-mcr-retention", "x-mcr-batch",
                "x-mcr-bound", "x-mcr-open", "x-mcr-omit", "x-mcr-raw", "x-mcr-redact", "x-mcr-order",
                "x-mcr-go-only", "x-mcr-request", "x-mcr-response"}
# The envelope maps (AD81, AD85, AD86; rows RV1 and RS1): keyword -> the Go and Dart names of its map.
ENVELOPE_MAPS = {"x-mcr-request": ("requestDefs", "wireRequestDefs"),
                 "x-mcr-response": ("responseDefs", "wireResponseDefs")}
NODE_KEYWORDS = {"type", "properties", "items", "additionalProperties", "format", "contentEncoding", "$ref", "enum",
                 "const", "oneOf", "description", "required"} | MCR_KEYWORDS
# The three annotations of the sibling auth contract (0246-MADR D9, S74), read on imported defs only.
CONTRACT_ANNOTATIONS = {"x-open-enum", "x-nullable", "x-enum-labels"}
TOP_KEYWORDS = {"$schema", "$id", "title", "description", "$defs", "x-mcr-import"}
# The keywords the contract's own schema may use (0246-MADR D9, as amended 2026-11-13); any other is refused by name.
CONTRACT_KEYWORDS = {"$schema", "$id", "$defs", "$ref", "type", "properties", "required", "enum", "items",
                     "additionalProperties", "format"} | CONTRACT_ANNOTATIONS
IMPORT_NAME = "authcontract"
# The one module the generator imports, pinned here: a schema that names another is refused (0246-PLAN P1, pass 2).
CONTRACT_MODULE = "github.com/maccavelli/go-llmprovider-sdk/authcontract"
IMPORT_PREFIX = IMPORT_NAME + "."
DART_CONTRACT = "AuthContract"
VECTOR_DIRS = {"go": "internal/protocol/testdata/authcontract", "dart": "apps/mobile/test/fixtures/authcontract"}


class GenError(Exception):
    """A failure the generator reports by name and exits 1 on."""


def check_python(version: tuple) -> "str | None":
    """The refusal for an interpreter below the floor (row PY1), or None."""
    if tuple(version[:2]) < MIN_PYTHON:
        return f"wiregen needs Python 3.12 or later; this is {version[0]}.{version[1]}"
    return None


def schema_stamp(data: bytes) -> tuple:
    """The schema's (rev, sha256 hex) from the file's bytes (row NR1, AD98): rev is the integer ending `$id`, and the
    hash is of the text with CRLF read as LF, so a checkout with other line endings stamps the same."""
    try:
        doc = json.loads(data.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as exc:
        raise GenError(f"{SCHEMA}: not JSON: {exc}") from exc
    ident = doc.get("$id") if isinstance(doc, dict) else None
    match = re.search(r"/([1-9][0-9]*)$", ident) if isinstance(ident, str) else None
    if not match:
        raise GenError(f"{SCHEMA}: $id does not end in a revision integer of 1 or more")
    return int(match.group(1)), hashlib.sha256(data.replace(b"\r\n", b"\n")).hexdigest()


# --- the subset --------------------------------------------------------------------------------------------------

def resolve(schema: dict, ref: str) -> "dict | None":
    if not ref.startswith("#/"):
        return None
    node = schema
    for part in ref[2:].split("/"):
        if not isinstance(node, dict) or part not in node:
            return None
        node = node[part]
    return node if isinstance(node, dict) else None


def validate(schema: dict) -> list:
    """Every way schema leaves the subset (rows G2, G2s, G2b, G1c), as messages naming the schema path."""
    errs: list = []
    if not isinstance(schema, dict):
        return ["(root): the schema is not an object"]
    for key in sorted(set(schema) - TOP_KEYWORDS):
        errs.append(f"(root): keyword {key} is outside the subset")
    errs += _import_errors(schema.get("x-mcr-import"))
    defs = schema.get("$defs")
    if not isinstance(defs, dict):
        return errs + ["(root): $defs is missing"]
    for name in sorted(defs):
        node = defs[name]
        path = f"$defs/{name}"
        _node(schema, node, path, errs)
        if name.startswith("variant."):
            _variant(schema, node, name[len("variant."):], path, errs)
        _order(node, name, path, errs)
    for keyword in ENVELOPE_MAPS:
        envelope_map(defs, keyword, errs)
    return errs


def _import_errors(decl) -> list:
    """The refusals for the top-level x-mcr-import declaration (0246-MADR S74): absent, or an object holding only
    `authcontract`, whose module names the Go module to import and whose other members the generator fills."""
    if decl is None:
        return []
    if not isinstance(decl, dict) or set(decl) != {IMPORT_NAME}:
        return [f"(root): x-mcr-import must be an object holding {IMPORT_NAME} only"]
    entry = decl[IMPORT_NAME]
    where = f"(root)/x-mcr-import/{IMPORT_NAME}"
    if not isinstance(entry, dict) or not isinstance(entry.get("module"), str) or not entry["module"]:
        return [f"{where}: module must name a Go module"]
    if entry["module"] != CONTRACT_MODULE:
        return [f"{where}: module must be {CONTRACT_MODULE}, the one module this generator imports"]
    errs = [f"{where}: unknown member {k}" for k in sorted(set(entry) - {"module", "version", "schema_version"})]
    version = entry.get("version")
    if "version" in entry and not (isinstance(version, str) and re.fullmatch(r"v\d+\.\d+\.\d+\S*", version)):
        errs.append(f"{where}: version must be a semantic version tag")
    sv = entry.get("schema_version")
    if "schema_version" in entry and (not isinstance(sv, int) or isinstance(sv, bool) or sv < 1):
        errs.append(f"{where}: schema_version must be a positive integer")
    return errs


def envelope_map(defs: dict, keyword: str, errs: "list | None" = None) -> dict:
    """keyword's map from envelope type to def (rows RV1 and RS1). Each refusal is appended to errs by path."""
    errs = [] if errs is None else errs
    owner: dict = {}
    for name in sorted(defs):
        node = defs[name]
        if not isinstance(node, dict) or keyword not in node:
            continue
        types = node[keyword]
        path = f"$defs/{name}"
        if not isinstance(types, list) or not types or not all(isinstance(t, str) and t for t in types):
            errs.append(f"{path}: {keyword} must be a non-empty list of envelope types")
            continue
        for typ in types:
            if typ in owner and owner[typ] == name:
                errs.append(f"{path}: {keyword} names {typ} twice")
            elif typ in owner:
                errs.append(f"{keyword}: {typ} is named by $defs/{owner[typ]} and {path}")
            else:
                owner[typ] = name
    return owner


def _order(node, name: str, path: str, errs: list) -> None:
    """Row OR1 (AD63): an object def lists its keys in Go's order; a variant follows event.Event's."""
    if not isinstance(node, dict) or not isinstance(node.get("properties"), dict):
        return
    order = node.get("x-mcr-order")
    if name.startswith("variant."):
        if order is not None:
            errs.append(f"{path}: a variant takes event.Event's x-mcr-order, not its own")
        return
    if order is None:
        errs.append(f"{path}: an object def needs x-mcr-order (AD63)")
        return
    if not isinstance(order, list) or not all(isinstance(k, str) for k in order):
        errs.append(f"{path}: x-mcr-order must be a list of property names")
        return
    props = node["properties"]
    seen: set = set()
    for k in order:
        if k in seen:
            errs.append(f"{path}: x-mcr-order must list each property exactly once; twice {k}")
        elif k not in props:
            errs.append(f"{path}: x-mcr-order must list each property exactly once; unknown {k}")
        seen.add(k)
    for k in sorted(set(props) - seen):
        errs.append(f"{path}: x-mcr-order must list each property exactly once; missing {k}")


def type_const(node) -> "str | None":
    """A variant's properties/type/const, or None when any level is missing or not an object."""
    props = node.get("properties") if isinstance(node, dict) else None
    typ = props.get("type") if isinstance(props, dict) else None
    const = typ.get("const") if isinstance(typ, dict) else None
    return const if isinstance(const, str) else None


def _op_when(schema: dict, node: dict, path: str, errs: list) -> None:
    """Row S8 (AD27): x-mcr-op-when maps a boolean property of the variant to the op that applies when it is true."""
    when = node["x-mcr-op-when"]
    if not isinstance(when, dict) or not when:
        errs.append(f"{path}: x-mcr-op-when must be a map from a boolean property to an op")
        return
    props = node.get("properties") if isinstance(node.get("properties"), dict) else {}
    for field in sorted(when):
        op = when[field]
        if op not in OPS:
            errs.append(f"{path}: x-mcr-op-when {field} must be one of {', '.join(OPS)}")
        elif op == node.get("x-mcr-op"):
            errs.append(f"{path}: x-mcr-op-when {field} names the type's own op")
        prop = props.get(field)
        target = resolve(schema, prop["$ref"]) if isinstance(prop, dict) and "$ref" in prop else prop
        if not isinstance(target, dict) or target.get("type") != "boolean":
            errs.append(f"{path}: x-mcr-op-when {field} must name a boolean property of the variant")


def _variant(schema: dict, node: dict, typ: str, path: str, errs: list) -> None:
    if not isinstance(node, dict):
        return
    desc = node.get("description")
    if not isinstance(desc, str) or not desc.strip():
        errs.append(f"{path}: a variant needs a description (AD49)")
    if node.get("x-mcr-delivery") not in DELIVERY:
        errs.append(f"{path}: x-mcr-delivery must be control or droppable")
    if node.get("x-mcr-retention") not in CLASSES:
        errs.append(f"{path}: x-mcr-retention must be one of {', '.join(CLASSES)}")
    if node.get("x-mcr-op") not in OPS:
        errs.append(f"{path}: x-mcr-op must be one of {', '.join(OPS)}")
    if "x-mcr-key" in node and not isinstance(node["x-mcr-key"], str):
        errs.append(f"{path}: x-mcr-key must be a string")
    if "x-mcr-op-when" in node:
        _op_when(schema, node, path, errs)
    if "x-mcr-batch" in node and not isinstance(node["x-mcr-batch"], bool):
        errs.append(f"{path}: x-mcr-batch must be true or false")
    const = type_const(node)
    if const != typ:
        errs.append(f"{path}: properties/type must be {{\"const\": {json.dumps(typ)}}}")


def _node(schema: dict, node, path: str, errs: list) -> None:
    if not isinstance(node, dict):
        errs.append(f"{path}: a schema must be an object")
        return
    imp = path.startswith("$defs/" + IMPORT_PREFIX)
    for key in sorted(node):
        if key.startswith("x-mcr-") and key not in MCR_KEYWORDS:
            errs.append(f"{path}: unknown keyword {key}")
        elif key in CONTRACT_ANNOTATIONS and not imp:
            errs.append(f"{path}: keyword {key} is read only on an imported def")
        elif key not in NODE_KEYWORDS and key not in CONTRACT_ANNOTATIONS:
            errs.append(f"{path}: keyword {key} is outside the subset")
    for keyword in ENVELOPE_MAPS:
        if keyword in node and not re.fullmatch(r"\$defs/[^/]+", path):
            errs.append(f"{path}: {keyword} is read only on a top-level def")
    if "type" in node:
        t = node["type"]
        ok = (isinstance(t, str) and t in SIMPLE_TYPES) or (
            isinstance(t, list) and len(t) == 2 and t[1] == "null" and t[0] in SIMPLE_TYPES - {"null"})
        if not ok:
            errs.append(f"{path}: type must be one type or [T, \"null\"]")
    if "x-mcr-omit" in node and node["x-mcr-omit"] not in ("empty", "zero"):
        errs.append(f"{path}: x-mcr-omit must be empty or zero")
    if "x-mcr-raw" in node and node["x-mcr-raw"] is not True:
        errs.append(f"{path}: x-mcr-raw must be true")
    if "format" in node and node["format"] != "date-time":
        errs.append(f"{path}: format must be date-time")
    if "contentEncoding" in node and node["contentEncoding"] != "base64":
        errs.append(f"{path}: contentEncoding must be base64")
    if "x-mcr-bound" in node and not re.fullmatch(r"\$defs/variant\.[^/]+/properties/[^/]+", path):
        errs.append(f"{path}: x-mcr-bound is read only on a variant's direct property")
    if "x-mcr-bound" in node and (not isinstance(node["x-mcr-bound"], int) or isinstance(node["x-mcr-bound"], bool)
                                  or node["x-mcr-bound"] <= 0):
        errs.append(f"{path}: x-mcr-bound must be a positive integer")
    if "enum" in node:
        if not isinstance(node["enum"], list) or not all(isinstance(v, str) for v in node["enum"]):
            errs.append(f"{path}: enum must be a list of strings")
        if imp:
            if node.get("x-open-enum") is not True:
                errs.append(f"{path}: an imported enum needs x-open-enum true")
        elif not isinstance(node.get("x-mcr-open"), bool):
            errs.append(f"{path}: an enum needs x-mcr-open true or false")
    if "x-nullable" in node and node["x-nullable"] is not True:
        errs.append(f"{path}: x-nullable must be true")
    if "x-open-enum" in node and (node["x-open-enum"] is not True or "enum" not in node):
        errs.append(f"{path}: x-open-enum must be true, on an enum")
    if "x-enum-labels" in node:
        labels = node["x-enum-labels"]
        if (not isinstance(labels, dict) or not all(isinstance(v, str) for v in labels.values())
                or not isinstance(node.get("enum"), list) or sorted(labels) != sorted(node["enum"])):
            errs.append(f"{path}: x-enum-labels must give a string label to each enum value, and only those")
    if "const" in node and not isinstance(node["const"], str):
        errs.append(f"{path}: const must be a string")
    if "$ref" in node:
        ref = node["$ref"]
        if not isinstance(ref, str) or resolve(schema, ref) is None:
            errs.append(f"{path}: $ref {ref} does not resolve")
    if "required" in node and (not isinstance(node["required"], list)
                               or not all(isinstance(v, str) for v in node["required"])):
        errs.append(f"{path}: required must be a list of strings")
    if "properties" in node:
        props = node["properties"]
        if not isinstance(props, dict):
            errs.append(f"{path}: properties must be an object")
        else:
            for key in sorted(props):
                _node(schema, props[key], f"{path}/properties/{key}", errs)
    if "items" in node:
        _node(schema, node["items"], f"{path}/items", errs)
    if "additionalProperties" in node:
        ap = node["additionalProperties"]
        if ap is True and imp:
            pass  # the contract's open objects: an unknown member is dropped by a reader, never refused
        elif ap is not False:
            _node(schema, ap, f"{path}/additionalProperties", errs)
    if "oneOf" in node:
        if node.get("x-mcr-open"):
            errs.append(f"{path}: a union is closed (0251 AD111); x-mcr-open is read on an enum only")
        arms = node["oneOf"]
        if not isinstance(arms, list) or not arms:
            errs.append(f"{path}: oneOf must be a non-empty list")
        else:
            for i, arm in enumerate(arms):
                target = resolve(schema, arm.get("$ref", "")) if isinstance(arm, dict) else None
                const = type_const(target)
                if not isinstance(arm, dict) or set(arm) != {"$ref"} or not isinstance(const, str):
                    errs.append(f"{path}/oneOf/{i}: an arm must be a $ref to a variant with a const type")


# --- the Go target -----------------------------------------------------------------------------------------------

def camel(text: str) -> str:
    return "".join(part[:1].upper() + part[1:] for part in re.split(r"[^A-Za-z0-9]+", text) if part)


def go_semantics(schema: dict) -> str:
    """internal/event/semantics_gen.go, before gofmt. Deterministic: every iteration is over sorted keys."""
    defs = schema["$defs"]
    variants = {name[len("variant."):]: node for name, node in defs.items() if name.startswith("variant.")}
    lines = [
        f"// Code generated by scripts/wiregen.py from {SCHEMA}. DO NOT EDIT.",
        "",
        "package event",
        "",
        'import "slices"',
        "",
        "// typeSemantics is one event type's delivery, retention class, merge op and",
        "// key, from its variant in the schema",
        "// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD4).",
        "type typeSemantics struct {",
        "control bool",
        "class Class",
        "op string",
        "key string",
        "opWhen []OpWhen",
        "}",
        "",
        "// OpWhen is one conditional op (x-mcr-op-when): while the boolean field is true,",
        "// the event folds as Op instead of the type's own op (row S8).",
        "type OpWhen struct {",
        "Field, Op string",
        "}",
        "",
        "// semantics holds every event type's semantics. A type it does not hold is",
        "// droppable and ClassTelemetry, the zero value. Each entry's comment is its",
        "// variant's description (AD49).",
        "var semantics = map[Type]typeSemantics{",
    ]
    for typ in sorted(variants):
        v = variants[typ]
        for line in textwrap.wrap(" ".join(v["description"].split()), width=100, break_on_hyphens=False,
                                  break_long_words=False):
            lines.append(f"\t// {line}")
        fields = []
        if v["x-mcr-delivery"] == "control":
            fields.append("control: true")
        fields.append(f"class: {CLASSES[v['x-mcr-retention']]}")
        fields.append(f"op: {json.dumps(v['x-mcr-op'])}")
        if v.get("x-mcr-key"):
            fields.append(f"key: {json.dumps(v['x-mcr-key'])}")
        if v.get("x-mcr-op-when"):
            whens = ", ".join(f"{{{json.dumps(f)}, {json.dumps(o)}}}" for f, o in sorted(v["x-mcr-op-when"].items()))
            fields.append(f"opWhen: []OpWhen{{{whens}}}")
        lines.append(f"\t{json.dumps(typ)}: {{{', '.join(fields)}}},")
    lines += [
        "}",
        "",
        "// OpOf returns an event type's merge op and key path (x-mcr-op, x-mcr-key):",
        "// empty for a type the schema does not hold.",
        "func OpOf(t Type) (op, key string) {",
        "s := semantics[t]",
        "return s.op, s.key",
        "}",
        "",
        "// OpWhenOf returns an event type's conditional ops (x-mcr-op-when), sorted by field:",
        "// nil for a type with none.",
        "func OpWhenOf(t Type) []OpWhen {",
        "return slices.Clone(semantics[t].opWhen)",
        "}",
    ]
    bounds = []
    for typ in sorted(variants):
        props = variants[typ].get("properties", {})
        for prop in sorted(props):
            bound = props[prop].get("x-mcr-bound") if isinstance(props[prop], dict) else None
            if bound is not None:
                bounds.append((f"Bound{camel(typ)}{camel(prop)}", typ, prop, bound))
    if bounds:
        lines += ["", "// Bounds from x-mcr-bound, in bytes.", "const ("]
        for name, typ, prop, bound in bounds:
            lines.append(f"// {name} bounds {typ}'s {prop}.")
            lines.append(f"{name} = {bound}")
        lines.append(")")
    return "\n".join(lines) + "\n"


# --- the keyed-state fold (AD2, AD10, AD27; rows K2 and S8) ------------------------------------------------------

# The ops the keyed state folds: a keyed type's op, and any x-mcr-op-when op, must be one of them.
FOLD_OPS = ("remove", "replace", "set", "upsert")


def fold_rules(schema: dict) -> dict:
    """The keyed types and how each folds: {type: (op, key, [(field, op), ...])}. A type is keyed when its op replaces
    a snapshot (replace, set) or merges into the one snapshot (an upsert with no key path). Its key path is one plain
    field name, and every op it can fold as is one the state holds; anything else is refused by type."""
    out = {}
    for name, node in sorted(schema["$defs"].items()):
        if not name.startswith("variant."):
            continue
        typ = name[len("variant."):]
        op, key = node.get("x-mcr-op"), node.get("x-mcr-key", "")
        if not (op in ("replace", "set") or (op == "upsert" and not key)):
            continue
        if any(c in key for c in ".[]"):
            raise GenError(f"{name}: a keyed type's x-mcr-key must be one field name, not {key!r}")
        when = sorted((node.get("x-mcr-op-when") or {}).items())
        for field, wop in when:
            if wop not in FOLD_OPS:
                raise GenError(f"{name}: x-mcr-op-when {field} folds as {wop!r}, which the keyed state does not hold")
        out[typ] = (op, key, when)
    return out


def go_fold(schema: dict) -> str:
    """internal/wire/fold_gen.go, before gofmt: the keyed types' fold rules and the fold's three steps, the key an
    event folds under, the op it folds as and the merge of an upsert. Deterministic."""
    lines = [
        f"// Code generated by scripts/wiregen.py from {SCHEMA}. DO NOT EDIT.",
        "",
        "package wire",
        "",
        'import "github.com/maccavelli/magic-cli-remote/internal/event"',
        "",
        "// foldWhen is one x-mcr-op-when entry: while the boolean field is true, the event folds as op.",
        "type foldWhen struct{ field, op string }",
        "",
        "// foldRule is how one keyed type folds: its x-mcr-op, its x-mcr-key field and its x-mcr-op-when entries.",
        "type foldRule struct {",
        "op, key string",
        "when []foldWhen",
        "}",
        "",
        "// foldRules holds every keyed type: the types whose op replaces a snapshot (replace, set) and the ones that",
        "// merge into a single one (an upsert with no key path) (0251 MADR AD2, AD10, AD27).",
        "var foldRules = map[event.Type]foldRule{",
    ]
    for typ, (op, key, when) in fold_rules(schema).items():
        fields = [f"op: {json.dumps(op)}"]
        if key:
            fields.append(f"key: {json.dumps(key)}")
        if when:
            fields.append("when: []foldWhen{" + ", ".join(f"{{{json.dumps(f)}, {json.dumps(o)}}}" for f, o in when) + "}")
        lines.append(f"{json.dumps(typ)}: {{{', '.join(fields)}}},")
    lines += [
        "}",
        "",
        "// Keyed reports whether t's events fold into the keyed state.",
        "func Keyed(t event.Type) bool {",
        "_, ok := foldRules[t]",
        "return ok",
        "}",
        "",
        "// foldKey is the value of t's key field in obj: empty for a type with no key path, which is one slot per",
        "// session, and for an absent field.",
        "func foldKey(t event.Type, obj map[string]any) string {",
        "key := foldRules[t].key",
        'if key == "" {',
        'return ""',
        "}",
        "s, _ := obj[key].(string)",
        "return s",
        "}",
        "",
        "// foldOp is the op an event folds as: its type's own op, or the op of the first x-mcr-op-when field that is",
        "// true on the event.",
        "func foldOp(t event.Type, obj map[string]any) string {",
        "rule := foldRules[t]",
        "for _, w := range rule.when {",
        "if on, _ := obj[w.field].(bool); on {",
        "return w.op",
        "}",
        "}",
        "return rule.op",
        "}",
        "",
        "// foldMerge is an upsert's snapshot: what is held, with every field the event carries that is not empty",
        "// laid over it. Null, an empty list and an empty object mean absent and keep what is held, as the",
        "// reducers keep a list an event leaves out (row S4b); with nothing held they are left out too.",
        "func foldMerge(held, obj map[string]any) map[string]any {",
        "merged := make(map[string]any, len(held)+len(obj))",
        "for k, v := range held {",
        "merged[k] = v",
        "}",
        "for k, v := range obj {",
        "if !foldEmpty(v) {",
        "merged[k] = v",
        "}",
        "}",
        "return merged",
        "}",
        "",
        "func foldEmpty(v any) bool {",
        "switch x := v.(type) {",
        "case nil:",
        "return true",
        "case []any:",
        "return len(x) == 0",
        "case map[string]any:",
        "return len(x) == 0",
        "}",
        "return false",
        "}",
    ]
    return "\n".join(lines) + "\n"


def dart_fold(schema: dict) -> list:
    """The Dart half of the fold, appended to wire_gen.dart's tables: the same rules and the same three steps."""
    lines = ["", "/// How each keyed type folds: its `x-mcr-op`, `x-mcr-key` field and `x-mcr-op-when` entries (AD2, AD27).",
             "const _foldRules = <String, ({String op, String key, Map<String, String> when})>{"]
    for typ, (op, key, when) in fold_rules(schema).items():
        inner = ", ".join(f"{dart_str(f)}: {dart_str(o)}" for f, o in when)
        lines.append(f"  {dart_str(typ)}: (op: {dart_str(op)}, key: {dart_str(key)}, when: {{{inner}}}),")
    lines += [
        "};",
        "",
        "/// Whether [type]'s events fold into the keyed state (AD10).",
        "bool wireKeyed(String type) => _foldRules.containsKey(type);",
        "",
        "/// The value of [type]'s key field in [event]: empty for a type with no key path, and for an absent field.",
        "String wireFoldKey(String type, Map<String, Object?> event) {",
        "  final key = _foldRules[type]?.key ?? '';",
        "  if (key.isEmpty) return '';",
        "  final v = event[key];",
        "  return v is String ? v : '';",
        "}",
        "",
        "/// The op [event] folds as: its type's own op, or the op of the first `x-mcr-op-when` field that is true.",
        "String? wireFoldOp(String type, Map<String, Object?> event) {",
        "  final rule = _foldRules[type];",
        "  if (rule == null) return null;",
        "  for (final MapEntry(:key, :value) in rule.when.entries) {",
        "    if (event[key] == true) return value;",
        "  }",
        "  return rule.op;",
        "}",
        "",
        "/// An upsert's snapshot: [held] with every field [event] carries that is not empty laid over it. Null, an",
        "/// empty list and an empty object mean absent and keep what is held (row S4b).",
        "Map<String, Object?> wireFoldMerge(Map<String, Object?>? held, Map<String, Object?> event) {",
        "  final merged = <String, Object?>{...?held};",
        "  for (final MapEntry(:key, :value) in event.entries) {",
        "    if (!_wireFoldEmpty(value)) merged[key] = value;",
        "  }",
        "  return merged;",
        "}",
        "",
        "bool _wireFoldEmpty(Object? v) =>",
        "    v == null || (v is List && v.isEmpty) || (v is Map && v.isEmpty);",
    ]
    return lines


# --- the Go validators (AD52) ------------------------------------------------------------------------------------

def native_defs(schema: dict) -> dict:
    """The schema's own defs: every def but an imported contract def, which the generated Go and checkers skip."""
    return {n: d for n, d in schema["$defs"].items() if not n.startswith(IMPORT_PREFIX)}


def checker_name(def_name: str) -> str:
    return "d_" + re.sub(r"[^A-Za-z0-9]", "_", def_name)


def def_ref(ref: str) -> "str | None":
    """The $defs name a $ref names when it points at a whole def, else None."""
    m = re.fullmatch(r"#/\$defs/([^/]+)", ref)
    return m.group(1) if m else None


def go_validators(schema: dict, stamp: "tuple | None" = None) -> str:
    """internal/wire/validate_gen.go, before gofmt: one checker per $defs entry. Deterministic. stamp is the schema's
    (rev, sha256), which becomes SchemaRev and SchemaSHA256 (row NR1). An imported contract def has no checker: the Go
    type is the contract's own (0246-MADR S90)."""
    defs = native_defs(schema)
    lines = [
        f"// Code generated by scripts/wiregen.py from {SCHEMA}. DO NOT EDIT.",
        "",
        "package wire",
        "",
    ]
    if stamp is not None:
        lines += [
            "const (",
            "\t// SchemaRev is the schema's revision: the integer ending its $id",
            "\t// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD98).",
            f"\tSchemaRev = {stamp[0]}",
            "\t// SchemaSHA256 is the SHA-256 of the schema file with CRLF read as LF, in lower-case hex.",
            f'\tSchemaSHA256 = "{stamp[1]}"',
            ")",
            "",
        ]
    lines += [
        "// defCheckers maps each $defs entry to its checker",
        "// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD52).",
        "var defCheckers = map[string]func(*checker, string, any){",
    ]
    for name in sorted(defs):
        lines.append(f"\t{json.dumps(name)}: (*checker).{checker_name(name)},")
    lines.append("}")
    for keyword, (go_name, _) in ENVELOPE_MAPS.items():
        lines += ["", f"// {go_name} maps each envelope type to the def its payload is checked against ({keyword}).",
                  f"var {go_name} = map[string]string{{"]
        lines += [f"\t{json.dumps(t)}: {json.dumps(d)}," for t, d in sorted(envelope_map(defs, keyword).items())]
        lines.append("}")
    for name in sorted(defs):
        lines.append("")
        lines.append(f"// {checker_name(name)} checks {name}.")
        lines.append(f"func (c *checker) {checker_name(name)}(p string, v any) {{")
        lines += _check_def(schema, defs[name])
        lines.append("}")
    return "\n".join(lines) + "\n"


def _check_def(schema: dict, node: dict) -> list:
    if "oneOf" in node:
        out = ["\tm, ok := c.object(p, v)", "\tif !ok {", "\t\treturn", "\t}",
               '\tt, _ := m["type"].(string)', "\tswitch t {"]
        arms = []
        for arm in node["oneOf"]:
            target = def_ref(arm["$ref"])
            arms.append((type_const(schema["$defs"][target]), target))
        for typ, target in sorted(arms):
            out.append(f"\tcase {json.dumps(typ)}:")
            out.append(f"\t\tc.{checker_name(target)}(p, v)")
        out.append("\tdefault:")
        out.append('\t\tc.fail(c.at(p, "type"), "unknown event type")')
        out.append("\t}")
        return out
    props = node.get("properties", {})
    ap = node.get("additionalProperties")
    if not props and ap is None and not node.get("required"):
        return ["\tc.object(p, v)"]
    out = ["\tm, ok := c.object(p, v)", "\tif !ok {", "\t\treturn", "\t}"]
    if node.get("required"):
        keys = ", ".join(json.dumps(k) for k in sorted(node["required"]))
        out.append(f"\tc.required(p, m, {keys})")
    if not props and ap is False:
        # A closed object with no properties (request.Empty, AD85): every key is unknown.
        return out + ["\tfor _, k := range sortedKeys(m) {", "\t\tc.unknown(p, k)", "\t}"]
    out += ["\tfor _, k := range sortedKeys(m) {", "\t\tx := m[k]", "\t\tq := c.at(p, k)", "\t\tswitch k {"]
    for key in sorted(props):
        out.append(f"\t\tcase {json.dumps(key)}:")
        body = _check(schema, props[key], "x", "q", 3, 0)
        out += body or ["\t\t\t_ = x // any JSON value (x-mcr-raw)"]
    out.append("\t\tdefault:")
    if ap is False:
        out.append("\t\t\tc.unknown(p, k)")
    elif isinstance(ap, dict):
        out += _check(schema, ap, "x", "q", 3, 0) or ["\t\t\t_ = x"]
    else:
        out.append("\t\t\t_ = x")
    out += ["\t\t}", "\t\t_ = q", "\t}"]
    return out


def _check(schema: dict, node: dict, x: str, q: str, indent: int, depth: int) -> list:
    """Statements checking value x at path expression q against node."""
    tab = "\t" * indent
    if "$ref" in node:
        target = def_ref(node["$ref"])
        if target is not None:
            return [f"{tab}c.{checker_name(target)}({q}, {x})"]
        merged = dict(resolve(schema, node["$ref"]))
        merged.update({k: v for k, v in node.items() if k != "$ref"})
        return _check(schema, merged, x, q, indent, depth)
    if node.get("x-mcr-raw"):
        return []
    if "const" in node:
        return [f"{tab}c.constant({q}, {x}, {json.dumps(node['const'])})"]
    t = node.get("type")
    if t is None:
        return []
    nullable = isinstance(t, list)
    base = t[0] if nullable else t
    body = _check_type(schema, node, base, x, q, indent + (1 if nullable else 0), depth)
    if nullable:
        return [f"{tab}if {x} != nil {{"] + body + [f"{tab}}}"]
    return body


def _check_type(schema: dict, node: dict, base: str, x: str, q: str, indent: int, depth: int) -> list:
    tab = "\t" * indent
    if base == "string":
        subs = []
        if "enum" in node:
            vals = ", ".join(json.dumps(v) for v in node["enum"])
            subs.append(f"c.enum({q}, s, {'true' if node.get('x-mcr-open') else 'false'}, {vals})")
        if "x-mcr-bound" in node:
            subs.append(f"c.bound({q}, s, {node['x-mcr-bound']})")
        if node.get("format") == "date-time":
            subs.append(f"c.dateTime({q}, s)")
        if node.get("contentEncoding") == "base64":
            subs.append(f"c.base64({q}, s)")
        if not subs:
            return [f"{tab}c.str({q}, {x})"]
        return [f"{tab}if s, ok := c.str({q}, {x}); ok {{"] + [f"{tab}\t{line}" for line in subs] + [f"{tab}}}"]
    if base in ("integer", "number", "boolean"):
        return [f"{tab}c.{base}({q}, {x})"]
    if base == "array":
        a, i, e = f"a{depth}", f"i{depth}", f"e{depth}"
        inner = _check(schema, node.get("items", {}), e, f"c.index({q}, {i})", indent + 2, depth + 1)
        if not inner:
            return [f"{tab}c.array({q}, {x})"]
        return ([f"{tab}if {a}, ok := c.array({q}, {x}); ok {{", f"{tab}\tfor {i}, {e} := range {a} {{"]
                + inner + [f"{tab}\t}}", f"{tab}}}"])
    if base == "object":
        ap = node.get("additionalProperties")
        if not isinstance(ap, dict):
            return [f"{tab}c.object({q}, {x})"]
        mm, kk = f"m{depth}", f"k{depth}"
        inner = _check(schema, ap, f"{mm}[{kk}]", f"c.at({q}, {kk})", indent + 2, depth + 1)
        if not inner:
            return [f"{tab}c.object({q}, {x})"]
        return ([f"{tab}if {mm}, ok := c.object({q}, {x}); ok {{", f"{tab}\tfor _, {kk} := range sortedKeys({mm}) {{"]
                + inner + [f"{tab}\t}}", f"{tab}}}"])
    raise GenError(f"no Go check for type {base}")


# --- Dart validators (AD82, row DV2) -----------------------------------------------------------------------------
#
# The same checks as go_validators, statement for statement, so both languages give the same JSON pointer and the same
# rule text for every violation. The rules live in DART_CHECK_RUNTIME; this emits one checker per $defs entry.

DART_CHECK_RUNTIME = r'''
/// The side a frame is checked on (MADR D7, AD82). On [send], an open enum must
/// still hold a listed value and an unknown event type fails; on [receive], both
/// are accepted, because a newer peer may send them. Go's `wire.Direction`.
enum WireDirection { send, receive }

/// One way a frame breaks the schema: the JSON pointer of the value and the
/// rule it breaks, worded as Go's `wire.Violation` words it (row DV2).
final class WireViolation {
  const WireViolation(this.path, this.rule);

  final String path;
  final String rule;

  @override
  bool operator ==(Object other) =>
      other is WireViolation && other.path == path && other.rule == rule;

  @override
  int get hashCode => Object.hash(path, rule);

  @override
  String toString() => '$path: $rule';
}

/// Checks [v] against the event union, in direction [d]: Go's
/// `wire.ValidateEvent`.
List<WireViolation> wireValidateEvent(Object? v, WireDirection d) {
  final c = _WireChecker(d);
  _checkEvent(c, '', v);
  return c.out;
}

/// Checks [v] against the $defs entry [def], in direction [d]: Go's
/// `wire.Validate`. Null when the schema has no such def.
List<WireViolation>? wireValidate(String def, Object? v, WireDirection d) {
  final check = _wireDefCheckers[def];
  if (check == null) return null;
  final c = _WireChecker(d);
  check(c, '', v);
  return c.out;
}

/// The rules the generated checkers call; each mirrors the method of the same
/// name in internal/wire/validate.go.
final class _WireChecker {
  _WireChecker(this.dir);

  final WireDirection dir;
  final out = <WireViolation>[];

  void fail(String p, String rule) => out.add(WireViolation(p, rule));

  /// Extends a JSON pointer by one key, escaped as RFC 6901 requires.
  String at(String p, String k) =>
      '$p/${k.replaceAll('~', '~0').replaceAll('/', '~1')}';

  String index(String p, int i) => '$p/$i';

  Map<String, Object?>? object(String p, Object? v) {
    if (v is Map<String, Object?>) return v;
    fail(p, 'want an object');
    return null;
  }

  List<Object?>? array(String p, Object? v) {
    if (v is List<Object?>) return v;
    fail(p, 'want an array');
    return null;
  }

  String? str(String p, Object? v) {
    if (v is String) return v;
    fail(p, 'want a string');
    return null;
  }

  void integer(String p, Object? v) {
    final whole = switch (v) {
      final WireNumber n => !n.text.contains(RegExp('[.eE]')),
      int() => true,
      final double d => d.isFinite && d == d.truncateToDouble(),
      _ => false,
    };
    if (!whole) fail(p, 'want an integer');
  }

  void number(String p, Object? v) {
    if (v is! WireNumber && v is! num) fail(p, 'want a number');
  }

  void boolean(String p, Object? v) {
    if (v is! bool) fail(p, 'want a boolean');
  }

  void constant(String p, Object? v, String want) {
    if (v is! String || v != want) fail(p, 'want ${_goQuote(want)}');
  }

  void enumOf(String p, String s, bool open, List<String> values) {
    if (values.contains(s) || (open && dir == WireDirection.receive)) return;
    fail(p, 'not one of the enum');
  }

  /// Go's `len(s)`: the string's UTF-8 length in bytes.
  void bound(String p, String s, int n) {
    var bytes = 0;
    for (final r in s.runes) {
      bytes += r < 0x80 ? 1 : (r < 0x800 ? 2 : (r < 0x10000 ? 3 : 4));
    }
    if (bytes > n) fail(p, 'longer than its bound of $n bytes');
  }

  /// What Go's `time.Parse(time.RFC3339Nano, s)` accepts: a one- or two-digit
  /// hour, a fraction after `.` or `,`, and a zone offset up to 24:60, as its
  /// layout parser allows.
  void dateTime(String p, String s) {
    final m = _goTime.firstMatch(s);
    bool inRange(String? g, int lo, int hi) {
      final n = int.parse(g!);
      return lo <= n && n <= hi;
    }

    final ok = m != null &&
        inRange(m[2], 1, 12) &&
        inRange(m[3], 1, _goDaysIn(int.parse(m[2]!), int.parse(m[1]!))) &&
        inRange(m[4], 0, 23) &&
        inRange(m[5], 0, 59) &&
        inRange(m[6], 0, 59) &&
        (m[7] == null || (inRange(m[8], 0, 24) && inRange(m[9], 0, 60)));
    if (!ok) fail(p, 'not an RFC 3339 date-time');
  }

  /// What Go's `base64.StdEncoding.DecodeString` accepts: padded standard
  /// base64, with CR and LF ignored anywhere.
  void base64(String p, String s) {
    final t = s.replaceAll(RegExp('[\r\n]'), '');
    if (t.length % 4 != 0 || !_goBase64.hasMatch(t)) fail(p, 'not base64');
  }

  void required(String p, Map<String, Object?> m, List<String> keys) {
    for (final k in keys) {
      if (!m.containsKey(k)) fail(at(p, k), 'missing required property');
    }
  }

  void unknown(String p, String k) => fail(at(p, k), 'unknown property');
}

final _goTime = RegExp(
  r'^(\d{4})-(\d{2})-(\d{2})T(\d{1,2}):(\d{2}):(\d{2})(?:[.,]\d+)?'
  r'(?:Z|([+-])(\d{2}):(\d{2}))$',
);

final _goBase64 = RegExp(r'^[A-Za-z0-9+/]*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$');

/// Go's `daysIn`: the proleptic Gregorian calendar, year 0 a leap year.
int _goDaysIn(int month, int year) {
  if (month == 2) {
    final leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
    return leap ? 29 : 28;
  }
  return const [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][month - 1];
}

/// Go's `strconv.Quote` for the text a rule quotes. ASCII is escaped exactly as
/// Go escapes it; of the runes past ASCII, the C1 controls, U+00AD, U+2028,
/// U+2029 and U+FEFF are escaped and the rest kept, which is Go's answer for
/// every assigned printable rune.
String _goQuote(String s) {
  final b = StringBuffer('"');
  for (final r in s.runes) {
    switch (r) {
      case 0x07:
        b.write(r'\a');
      case 0x08:
        b.write(r'\b');
      case 0x0c:
        b.write(r'\f');
      case 0x0a:
        b.write(r'\n');
      case 0x0d:
        b.write(r'\r');
      case 0x09:
        b.write(r'\t');
      case 0x0b:
        b.write(r'\v');
      case 0x22:
        b.write(r'\"');
      case 0x5c:
        b.write(r'\\');
      default:
        if (r < 0x20 || r == 0x7f) {
          b.write(r'\x' + r.toRadixString(16).padLeft(2, '0'));
        } else if ((r >= 0x80 && r < 0xa0) ||
            r == 0xad ||
            r == 0x2028 ||
            r == 0x2029 ||
            r == 0xfeff) {
          b.write(r'\u' + r.toRadixString(16).padLeft(4, '0'));
        } else {
          b.writeCharCode(r);
        }
    }
  }
  b.write('"');
  return b.toString();
}

/// Go's `sortedKeys`: a map's keys in UTF-8 byte order, which is code-point
/// order.
List<String> _goSortedKeys(Map<String, Object?> m) =>
    m.keys.toList()..sort(_goKeyOrder);
'''


def dart_checker_name(def_name: str) -> str:
    return "_check" + "".join(w[:1].upper() + w[1:] for w in re.split(r"[^A-Za-z0-9]+", def_name) if w)


def _dart_used(lines: list, name: str) -> bool:
    """Whether the Dart statements read local name, ignoring string literals."""
    code = re.sub(r"'(?:[^'\\]|\\.)*'", "''", "\n".join(lines))
    return re.search(rf"\b{re.escape(name)}\b", code) is not None


def dart_validators(schema: dict) -> list:
    """The Dart checkers for wire_gen.dart: one per $defs entry, and the public entry points. Deterministic. An
    imported contract def has none (0246-MADR S90): its types are read by their own fromJson."""
    defs = native_defs(schema)
    names: dict = {}
    for name in sorted(defs):
        fn = dart_checker_name(name)
        if fn in names:
            raise GenError(f"$defs/{name} and $defs/{names[fn]} both give the Dart checker {fn}")
        names[fn] = name
    lines = DART_CHECK_RUNTIME.rstrip().split("\n")
    lines += ["", "/// Each $defs entry's checker (AD82).",
              "const _wireDefCheckers = <String, void Function(_WireChecker, String, Object?)>{"]
    lines += [f"  {dart_str(name)}: {dart_checker_name(name)}," for name in sorted(defs)]
    lines.append("};")
    for name in sorted(defs):
        lines += ["", f"/// Checks {name}.",
                  f"void {dart_checker_name(name)}(_WireChecker c, String p, Object? v) {{"]
        lines += _dart_check_def(schema, defs[name])
        lines.append("}")
    return lines


def _dart_check_def(schema: dict, node: dict) -> list:
    if "oneOf" in node:
        out = ["  final m = c.object(p, v);", "  if (m == null) return;",
               "  final t = switch (m['type']) { final String s => s, _ => '' };", "  switch (t) {"]
        arms = []
        for arm in node["oneOf"]:
            target = def_ref(arm["$ref"])
            arms.append((type_const(schema["$defs"][target]), target))
        for typ, target in sorted(arms):
            out += [f"    case {dart_str(typ)}:", f"      {dart_checker_name(target)}(c, p, v);"]
        out.append("    default:")
        out.append("      c.fail(c.at(p, 'type'), 'unknown event type');")
        out.append("  }")
        return out
    props = node.get("properties", {})
    ap = node.get("additionalProperties")
    if not props and ap is None and not node.get("required"):
        return ["  c.object(p, v);"]
    out = ["  final m = c.object(p, v);", "  if (m == null) return;"]
    if node.get("required"):
        keys = ", ".join(dart_str(k) for k in sorted(node["required"]))
        out.append(f"  c.required(p, m, const [{keys}]);")
    if not props and ap is False:
        return out + ["  for (final k in _goSortedKeys(m)) {", "    c.unknown(p, k);", "  }"]
    cases = []
    for key in sorted(props):
        cases.append(f"      case {dart_str(key)}:")
        cases += _dart_check(schema, props[key], "x", "q", 4, 0) or ["        break;"]
    cases.append("      default:")
    if ap is False:
        cases.append("        c.unknown(p, k);")
    elif isinstance(ap, dict):
        cases += _dart_check(schema, ap, "x", "q", 4, 0) or ["        break;"]
    else:
        cases.append("        break;")
    out.append("  for (final k in _goSortedKeys(m)) {")
    if _dart_used(cases, "x"):
        out.append("    final x = m[k];")
    if _dart_used(cases, "q"):
        out.append("    final q = c.at(p, k);")
    return out + ["    switch (k) {"] + cases + ["    }", "  }"]


def _dart_check(schema: dict, node: dict, x: str, q: str, indent: int, depth: int) -> list:
    """Statements checking value x at path expression q against node; _check's Dart twin."""
    tab = "  " * indent
    if "$ref" in node:
        target = def_ref(node["$ref"])
        if target is not None:
            return [f"{tab}{dart_checker_name(target)}(c, {q}, {x});"]
        merged = dict(resolve(schema, node["$ref"]))
        merged.update({k: v for k, v in node.items() if k != "$ref"})
        return _dart_check(schema, merged, x, q, indent, depth)
    if node.get("x-mcr-raw"):
        return []
    if "const" in node:
        return [f"{tab}c.constant({q}, {x}, {dart_str(node['const'])});"]
    t = node.get("type")
    if t is None:
        return []
    nullable = isinstance(t, list)
    base = t[0] if nullable else t
    body = _dart_check_type(schema, node, base, x, q, indent + (1 if nullable else 0), depth)
    if nullable:
        return [f"{tab}if ({x} != null) {{"] + body + [f"{tab}}}"]
    return body


def _dart_check_type(schema: dict, node: dict, base: str, x: str, q: str, indent: int, depth: int) -> list:
    tab = "  " * indent
    if base == "string":
        subs = []
        if "enum" in node:
            vals = ", ".join(dart_str(v) for v in node["enum"])
            subs.append(f"c.enumOf({q}, s, {'true' if node.get('x-mcr-open') else 'false'}, const [{vals}]);")
        if "x-mcr-bound" in node:
            subs.append(f"c.bound({q}, s, {node['x-mcr-bound']});")
        if node.get("format") == "date-time":
            subs.append(f"c.dateTime({q}, s);")
        if node.get("contentEncoding") == "base64":
            subs.append(f"c.base64({q}, s);")
        if not subs:
            return [f"{tab}c.str({q}, {x});"]
        return ([f"{tab}{{", f"{tab}  final s = c.str({q}, {x});", f"{tab}  if (s != null) {{"]
                + [f"{tab}    {line}" for line in subs] + [f"{tab}  }}", f"{tab}}}"])
    if base in ("integer", "number", "boolean"):
        return [f"{tab}c.{base}({q}, {x});"]
    if base == "array":
        a, i, e = f"a{depth}", f"i{depth}", f"e{depth}"
        inner = _dart_check(schema, node.get("items", {}), e, f"c.index({q}, {i})", indent + 3, depth + 1)
        if not inner:
            return [f"{tab}c.array({q}, {x});"]
        return ([f"{tab}{{", f"{tab}  final {a} = c.array({q}, {x});", f"{tab}  if ({a} != null) {{",
                 f"{tab}    for (var {i} = 0; {i} < {a}.length; {i}++) {{", f"{tab}      final {e} = {a}[{i}];"]
                + inner + [f"{tab}    }}", f"{tab}  }}", f"{tab}}}"])
    if base == "object":
        ap = node.get("additionalProperties")
        if not isinstance(ap, dict):
            return [f"{tab}c.object({q}, {x});"]
        mm, kk = f"m{depth}", f"k{depth}"
        inner = _dart_check(schema, ap, f"{mm}[{kk}]", f"c.at({q}, {kk})", indent + 3, depth + 1)
        if not inner:
            return [f"{tab}c.object({q}, {x});"]
        return ([f"{tab}{{", f"{tab}  final {mm} = c.object({q}, {x});", f"{tab}  if ({mm} != null) {{",
                 f"{tab}    for (final {kk} in _goSortedKeys({mm})) {{"]
                + inner + [f"{tab}    }}", f"{tab}  }}", f"{tab}}}"])
    raise GenError(f"no Dart check for type {base}")


# --- required lists from the corpus (AD55) -----------------------------------------------------------------------

def omittable(schema: dict, typ: str, key: str) -> bool:
    """Whether Go may leave key out of a typ frame: x-mcr-omit on the variant's property or on what it refs (AD55)."""
    prop = schema["$defs"].get("variant." + typ, {}).get("properties", {}).get(key)
    while isinstance(prop, dict):
        if "x-mcr-omit" in prop:
            return True
        prop = resolve(schema, prop["$ref"]) if "$ref" in prop else None
    return False


def derive_required(root: Path, schema: dict) -> dict:
    """For each event type in the corpus, the fields Go never omits that every one of its frames holds, sorted.

    The Go tags decide optionality and the corpus confirms presence (AD55 as amended by Amendment S)."""
    present: dict = {}
    count: dict = {}
    for path in sorted((root / CORPUS).glob("*/events.jsonl")):
        for line in path.read_text(encoding="utf-8").splitlines():
            frame = json.loads(line)
            typ = frame["type"]
            count[typ] = count.get(typ, 0) + 1
            for key in frame:
                present.setdefault(typ, {})[key] = present.get(typ, {}).get(key, 0) + 1
    return {typ: sorted(k for k, n in keys.items() if n == count[typ] and not omittable(schema, typ, k))
            for typ, keys in present.items()}


def apply_required(schema: dict, required: dict) -> int:
    """Set each variant's required list from required; a type the corpus lacks gets none. Returns how many."""
    n = 0
    for name, node in schema["$defs"].items():
        if not name.startswith("variant."):
            continue
        req = required.get(name[len("variant."):])
        if req:
            node["required"] = req
            n += 1
        else:
            node.pop("required", None)
    return n


# --- the contract import (0246-MADR D9, S53, S54, S74, S90) ------------------------------------------------------

def canonical(schema: dict) -> str:
    """The schema file's text: the form the committed file already has."""
    return json.dumps(schema, indent=2, sort_keys=True, ensure_ascii=False) + "\n"


def contract_errors(doc) -> list:
    """Every way the contract's own schema leaves D9's list, as messages naming the path: a keyword outside the list
    (oneOf among them) by name, an enum without x-open-enum, a format other than date-time, a $ref that does not
    resolve (row S53)."""
    if not isinstance(doc, dict):
        return ["(contract): the schema is not an object"]
    errs = [f"(contract): keyword {k} is outside the contract's list" for k in sorted(set(doc) - {"$schema", "$id",
                                                                                                    "$defs"})]
    defs = doc.get("$defs")
    if not isinstance(defs, dict) or not defs:
        return errs + ["(contract): $defs is missing"]
    for name in sorted(defs):
        _contract_node(defs, defs[name], f"$defs/{name}", errs)
    return errs


def _contract_node(defs: dict, node, path: str, errs: list) -> None:
    if not isinstance(node, dict):
        errs.append(f"{path}: a schema must be an object")
        return
    for key in sorted(set(node) - CONTRACT_KEYWORDS):
        errs.append(f"{path}: keyword {key} is outside the contract's list")
    if "type" in node and node["type"] not in SIMPLE_TYPES:
        errs.append(f"{path}: type must be one of {', '.join(sorted(SIMPLE_TYPES))}")
    if "format" in node and node["format"] != "date-time":
        errs.append(f"{path}: format must be date-time")
    if "enum" in node:
        if not isinstance(node["enum"], list) or not all(isinstance(v, str) for v in node["enum"]):
            errs.append(f"{path}: enum must be a list of strings")
        if node.get("x-open-enum") is not True:
            errs.append(f"{path}: an enum needs x-open-enum true")
    elif "x-open-enum" in node or "x-enum-labels" in node:
        errs.append(f"{path}: x-open-enum and x-enum-labels belong on an enum")
    if "x-nullable" in node and node["x-nullable"] is not True:
        errs.append(f"{path}: x-nullable must be true")
    if "x-enum-labels" in node:
        labels = node["x-enum-labels"]
        if (not isinstance(labels, dict) or not all(isinstance(v, str) for v in labels.values())
                or sorted(labels) != sorted(node.get("enum") or [])):
            errs.append(f"{path}: x-enum-labels must give a string label to each enum value, and only those")
    if "$ref" in node:
        m = re.fullmatch(r"#/\$defs/([A-Za-z0-9_]+)", node["$ref"]) if isinstance(node["$ref"], str) else None
        if not m or m.group(1) not in defs:
            errs.append(f"{path}: $ref {node['$ref']} does not resolve")
    props = node.get("properties")
    if "properties" in node:
        if not isinstance(props, dict):
            errs.append(f"{path}: properties must be an object")
        else:
            for key in props:
                _contract_node(defs, props[key], f"{path}/properties/{key}", errs)
    if "required" in node and (not isinstance(node["required"], list)
                               or not all(isinstance(v, str) for v in node["required"])):
        errs.append(f"{path}: required must be a list of strings")
    if "items" in node:
        _contract_node(defs, node["items"], f"{path}/items", errs)
    ap = node.get("additionalProperties")
    if isinstance(ap, dict):
        _contract_node(defs, ap, f"{path}/additionalProperties", errs)
    elif "additionalProperties" in node and ap is not True and ap is not False:
        errs.append(f"{path}: additionalProperties must be true, false or a schema")


def _retarget(node):
    """A copy of node with each `#/$defs/N` $ref pointing at the imported `authcontract.N`."""
    if isinstance(node, dict):
        out = {}
        for k, v in node.items():
            if k == "$ref" and isinstance(v, str) and v.startswith("#/$defs/"):
                out[k] = "#/$defs/" + IMPORT_PREFIX + v[len("#/$defs/"):]
            else:
                out[k] = _retarget(v)
        return out
    if isinstance(node, list):
        return [_retarget(v) for v in node]
    return node


def import_defs(doc: dict) -> dict:
    """The contract's $defs as `authcontract.<Name>` defs. Nothing else is added but `x-mcr-order` on an object def,
    the contract's own property order, which OR1 asks of every object def."""
    out = {}
    for name, node in doc["$defs"].items():
        imported = _retarget(node)
        if isinstance(imported.get("properties"), dict):
            imported["x-mcr-order"] = list(node["properties"])
        out[IMPORT_PREFIX + name] = imported
    return out


def apply_import(schema: dict, doc: dict, version: str, schema_version: int) -> dict:
    """schema with its `authcontract.*` defs replaced by the contract's, and the import's facts recorded (row S54)."""
    out = json.loads(json.dumps(schema))
    for name in [n for n in out["$defs"] if n.startswith(IMPORT_PREFIX)]:
        del out["$defs"][name]
    out["$defs"].update(import_defs(doc))
    entry = out["x-mcr-import"][IMPORT_NAME]
    entry["version"] = version
    entry["schema_version"] = schema_version
    return out


def module_download(root: Path, which, run, check: bool = False) -> tuple:
    """The pinned contract module's (version, directory), fetched into the module cache when it is not there:
    `go list -m -f {{.Dir}}` exits 0 with an empty Dir for a module that is required but not extracted, which is
    what CI's Go job holds before anything has downloaded it. The module path is the constant CONTRACT_MODULE, never
    the schema's; its version is go.mod's.

    check (`--check`, 0259-MADR W1 and W2) downloads with GOFLAGS=-mod=readonly and leaves go.sum as it was: a
    download that changed it is put back and refused, because a comparison run writes nothing."""
    exe = which("go")
    if not exe:
        raise GenError("go not found on PATH")
    kwargs = {}
    go_sum = root / "go.sum"
    before = go_sum.read_bytes() if check and go_sum.is_file() else None
    if check:
        flags = (os.environ.get("GOFLAGS", "") + " -mod=readonly").strip()
        kwargs["env"] = {**os.environ, "GOFLAGS": flags}
    proc = run([exe, "mod", "download", "-json", CONTRACT_MODULE], capture_output=True, text=True, check=False,
               cwd=str(root), **kwargs)
    if check:
        after = go_sum.read_bytes() if go_sum.is_file() else None
        if after != before:
            if before is None:
                go_sum.unlink()
            else:
                go_sum.write_bytes(before)
            raise GenError(f"`go mod download -json {CONTRACT_MODULE}` changed go.sum in a check run; it was put back: "
                           "run `go mod download` and commit go.sum")
    try:
        info = json.loads(proc.stdout or "")
    except ValueError:
        info = {}
    if not isinstance(info, dict):
        info = {}
    if proc.returncode != 0 or info.get("Error") or not info.get("Dir") or not info.get("Version"):
        why = info.get("Error") or (proc.stderr or "").strip() or "no Dir in its answer"
        raise GenError(f"`go mod download -json {CONTRACT_MODULE}` failed (exit {proc.returncode}): {why}")
    return info["Version"], Path(info["Dir"])


def committed_import(root: Path, schema: dict) -> tuple:
    """What the Dart check reads instead of the module (owner, 2026-12-08, "Download in wiregen; Dart reads
    committed"): the committed schema as it is, and the Go vector copies as the Dart ones' source. It needs no Go,
    which the Flutter job does not have; the Go check holds the schema and the Go copies against the module."""
    entry = schema["x-mcr-import"][IMPORT_NAME]
    if "version" not in entry or "schema_version" not in entry:
        raise GenError("x-mcr-import has no version: run `make wiregen`")
    base = root / VECTOR_DIRS["go"]
    found = {p.relative_to(base).as_posix(): p.read_bytes().decode("utf-8") for p in sorted(base.rglob("*.json"))} \
        if base.is_dir() else {}
    if not found:
        raise GenError(f"{VECTOR_DIRS['go']}: no vector: run `make wiregen`")
    return schema, {f"{VECTOR_DIRS['dart']}/{rel}": (text, ("dart",)) for rel, text in found.items()}


def contract_schema_version(moddir: Path) -> int:
    """The module's `SchemaVersion` constant, which the schema does not hold."""
    for path in sorted(moddir.glob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        m = re.search(r"^\s*(?:const\s+)?SchemaVersion\s*=\s*(\d+)\s*$", path.read_text(encoding="utf-8"), re.M)
        if m:
            return int(m.group(1))
    raise GenError(f"{moddir}: no SchemaVersion constant")


def contract_vectors(moddir: Path) -> dict:
    """The module's golden vectors, by path under testdata/vectors, their text as it is."""
    base = moddir / "testdata" / "vectors"
    found = {p.relative_to(base).as_posix(): p.read_bytes().decode("utf-8") for p in sorted(base.rglob("*.json"))}
    if not found:
        raise GenError(f"{base}: no vector")
    return found


def prepare_import(root: Path, schema: dict, which, run, committed: bool = False, check: bool = False) -> tuple:
    """The schema as the import leaves it, and the files the import writes: {path: (text, targets)}. A schema that
    declares no import is returned as it is, with no file. committed reads the committed copies and never the module
    (the Dart-only check)."""
    decl = schema.get("x-mcr-import")
    if not decl:
        return schema, {}
    if committed:
        return committed_import(root, schema)
    module = CONTRACT_MODULE
    version, moddir = module_download(root, which, run, check)
    try:
        doc = json.loads((moddir / "authcontract.schema.json").read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise GenError(f"{module}: authcontract.schema.json: {exc}") from exc
    errs = contract_errors(doc)
    if errs:
        raise GenError("\n".join(errs))
    new = apply_import(schema, doc, version, contract_schema_version(moddir))
    files = {SCHEMA: (canonical(new), ("go", "dart"))}
    for rel, text in contract_vectors(moddir).items():
        for target, folder in VECTOR_DIRS.items():
            files[f"{folder}/{rel}"] = (text, (target,))
    return new, files


# --- the rev rule (0251-PLAN, the rule after its phase table; 0246-PLAN P1 and S73) ------------------------------

def _enum_open(node: dict) -> bool:
    return node.get("x-mcr-open") is True or node.get("x-open-enum") is True


def _breaks(old, new, path: str, out: list) -> None:
    """Appends each way new, a node of the current schema, cannot be read by a build of the old one."""
    if not isinstance(old, dict) or not isinstance(new, dict):
        return
    for key in ("$ref", "type", "format", "const", "contentEncoding"):
        if old.get(key) != new.get(key) and (key in old or key in ("type", "format", "const")):
            verb = "added" if key not in old else "changed"
            out.append(f"{path}: {key} {verb} (was {old.get(key)!r}, now {new.get(key)!r})")
    old_bound, new_bound = old.get("x-mcr-bound"), new.get("x-mcr-bound")
    if isinstance(old_bound, int) and isinstance(new_bound, int) and new_bound > old_bound:
        out.append(f"{path}: x-mcr-bound raised from {old_bound} to {new_bound}")
    if "enum" in old and "enum" not in new and not _enum_open(old):
        out.append(f"{path}: a closed enum was dropped")
    if "enum" in new:
        old_values = old.get("enum")
        if old_values is None:
            if not _enum_open(new):
                out.append(f"{path}: a closed enum was added")
        else:
            gone = sorted(set(old_values) - set(new["enum"]))
            added = sorted(set(new["enum"]) - set(old_values))
            if gone:
                out.append(f"{path}: enum value removed or renamed: {', '.join(gone)}")
            if added and not _enum_open(new):
                out.append(f"{path}: value added to a closed enum: {', '.join(added)}")
            if _enum_open(old) and not _enum_open(new):
                out.append(f"{path}: an open enum was closed")
    for name in sorted(set(new.get("required", [])) - set(old.get("required", []))):
        out.append(f"{path}: property {name} added to required")
    old_ap, new_ap = old.get("additionalProperties", True), new.get("additionalProperties", True)
    if new_ap is False and old_ap is not False:
        out.append(f"{path}: additionalProperties narrowed")
    elif isinstance(new_ap, dict) and new_ap and old_ap is True:
        out.append(f"{path}: additionalProperties narrowed from any value to a schema")
    elif isinstance(old_ap, dict) and isinstance(new_ap, dict):
        _breaks(old_ap, new_ap, f"{path}/additionalProperties", out)
    old_props = old.get("properties", {})
    new_props = new.get("properties", {})
    if isinstance(old_props, dict) and isinstance(new_props, dict):
        for key in sorted(old_props):
            if key not in new_props:
                out.append(f"{path}: property {key} removed")
            else:
                _breaks(old_props[key], new_props[key], f"{path}/properties/{key}", out)
    _breaks(old.get("items"), new.get("items"), f"{path}/items", out)
    arms = {a.get("$ref") for a in new.get("oneOf", []) if isinstance(a, dict)}
    for a in old.get("oneOf", []):
        if isinstance(a, dict) and a.get("$ref") not in arms:
            out.append(f"{path}: oneOf arm {a.get('$ref')} removed")
    old_arms = {a.get("$ref") for a in old.get("oneOf", []) if isinstance(a, dict)}
    if "oneOf" in old and new.get("x-mcr-open") is not True:
        for ref in sorted(r for r in arms - old_arms if r):
            out.append(f"{path}: oneOf arm {ref} added to a closed oneOf")


def shape_breaks(old: dict, new: dict) -> list:
    """The changes from old to new that a build of old cannot read, by the rule's list: a def, a property, an enum
    value (or one added to a closed enum), a request or response mapping removed or renamed; a property added to
    required; a type or format changed; additionalProperties narrowed."""
    out: list = []
    old_defs, new_defs = old.get("$defs", {}), new.get("$defs", {})
    for name in sorted(old_defs):
        if name not in new_defs:
            out.append(f"$defs/{name}: def removed or renamed")
        else:
            _breaks(old_defs[name], new_defs[name], f"$defs/{name}", out)
    for keyword in ENVELOPE_MAPS:
        before, after = envelope_map(old_defs, keyword), envelope_map(new_defs, keyword)
        for typ in sorted(before):
            if typ not in after:
                out.append(f"{keyword}: {typ} removed")
            elif after[typ] != before[typ]:
                out.append(f"{keyword}: {typ} moved from {before[typ]} to {after[typ]}")
    return out


def check_rev(parent: bytes, current: bytes) -> list:
    """The refusals for a schema that changed in a way the parent's builds cannot read while its rev did not rise. An
    unchanged hash, or a raised rev, is no refusal; a rev that fell is."""
    old_rev, old_hash = schema_stamp(parent)
    rev, digest = schema_stamp(current)
    if digest == old_hash:
        return []
    if rev < old_rev:
        return [f"rev fell from {old_rev} to {rev}"]
    if rev > old_rev:
        return []
    breaks = shape_breaks(json.loads(parent.decode("utf-8")), json.loads(current.decode("utf-8")))
    return [f"rev stays {rev} but an older build cannot read the schema: {b}" for b in breaks]


# --- formatters --------------------------------------------------------------------------------------------------

def run_formatter(tool: str, argv: list, text: str, run) -> str:
    # UTF-8 both ways, named: without it Popen uses the locale's encoding, the ANSI code page on Windows, and gofmt
    # and dart format refuse the non-ASCII text the generated files carry.
    try:
        proc = run(argv, input=text, capture_output=True, text=True, encoding="utf-8", check=False)
    except OSError as exc:
        raise GenError(f"{tool} could not be run: {exc}") from exc
    if proc.returncode != 0:
        raise GenError(f"{tool} failed (exit {proc.returncode}): {(proc.stderr or '').strip()}")
    return proc.stdout


def goroot_gofmt(which=shutil.which, run=subprocess.run) -> str:
    """The gofmt of the Go that `go version` reports: $(go env GOROOT)/bin/gofmt, never the first gofmt on PATH,
    which Go's toolchain switching does not move (AD41, amended; row G8g)."""
    go = which("go")
    if not go:
        raise GenError("go not found on PATH")
    proc = run([go, "env", "GOROOT"], capture_output=True, text=True, check=False)
    goroot = (proc.stdout or "").strip()
    if proc.returncode != 0 or not goroot:
        raise GenError(f"`go env GOROOT` failed (exit {proc.returncode}): {(proc.stderr or '').strip()}")
    exe = Path(goroot) / "bin" / ("gofmt.exe" if os.name == "nt" else "gofmt")
    if not exe.is_file():
        raise GenError(f"gofmt not found at {exe} (go env GOROOT)")
    return str(exe)


def format_go(text: str, which=shutil.which, run=subprocess.run) -> str:
    return run_formatter("gofmt", [goroot_gofmt(which=which, run=run)], text, run)


def dart_language_version(pubspec: str) -> str:
    """The lower bound of environment.sdk in pubspec.yaml, as major.minor (row G7)."""
    m = re.search(r"^\s+sdk:\s*['\"]?[\^>=\s]*(\d+)\.(\d+)", pubspec, re.M)
    if not m:
        raise GenError(f"{PUBSPEC}: no environment sdk constraint to take a language version from")
    return f"{m.group(1)}.{m.group(2)}"


def format_dart(text: str, language_version: str, which=shutil.which, run=subprocess.run) -> str:
    exe = which("dart")  # finds dart.bat on Windows
    if not exe:
        raise GenError("dart not found on PATH")
    return run_formatter("dart format", [exe, "format", "--language-version", language_version], text, run)


# --- the Dart target (P4: MADR AD62 to AD66) ---------------------------------------------------------------------

DART_WIRE = "apps/mobile/lib/data/protocol/wire_gen.dart"
CI_WORKFLOW = ".github/workflows/ci.yml"

# AD65: each event.Event key and the SessionEvent parameter it fills. Keys SessionEvent does not carry are listed in
# SESSION_EVENT_SKIPPED; the generator fails on a key in neither.
SESSION_EVENT_PARAMS = {
    "type": "type", "session_id": "sessionId", "timestamp": "timestamp", "status": "status", "title": "title",
    "notice_severity": "noticeSeverity", "notice_title": "noticeTitle", "notice_description": "noticeDescription",
    "result_method": "resultMethod", "compaction_id": "compactionId", "compaction_status": "compactionStatus",
    "compaction_summary": "compactionSummary", "compaction_error": "compactionError",
    "compaction_truncated": "compactionTruncated", "plan_id": "planId", "plan_kind": "planKind",
    "plan_content": "planContent", "plan_truncated": "planTruncated", "plan_removed": "planRemoved", "text": "text",
    "tool_id": "toolId", "tool_name": "toolName", "tool_kind": "toolKind", "truncated": "toolTruncated",
    "diffs": "diffs", "error": "error", "error_kind": "errorKind", "retry_at": "retryAt", "limit_scope": "limitScope",
    "limit_window_minutes": "limitWindowMinutes", "limit_provider": "limitProvider", "limit_code": "limitCode",
    "permission_id": "permissionId", "options": "options", "question_id": "questionId", "questions": "questions",
    "allow_decline": "allowDecline", "commands": "commands", "remote_commands": "remoteCommands", "entries": "plan",
    "subagents": "subagents", "approval_group_id": "approvalGroupId", "approvals": "approvals",
    "agent_session_id": "agentSessionId", "stop_reason": "stopReason", "usage": "usage",
    "capabilities": "capabilities", "modes": "modes", "current_mode_id": "currentModeId",
    "collaboration_modes": "collaborationModes", "current_collaboration_mode_id": "currentCollaborationModeId",
    "goal": "goal", "config_options": "configOptions", "attachments": "attachments", "seq": "seq",
    "replay": "replay", "timed_out": "timedOut", "codex": "codex", "native_message_id": "nativeMessageId",
    "native_part_id": "nativePartId", "remove_from_seq": "removeFromSeq", "remove_to_seq": "removeToSeq",
    "replace": "replace", "artifact": "artifact",
}
SESSION_EVENT_SKIPPED = {"approvals_reviewer", "device_id", "option_id", "remove_turns", "steer_message",
                         "title_generated"}
# SessionEvent's int parameters that default to 0 rather than null.
SESSION_EVENT_INT_ZERO = {"seq", "removeFromSeq", "removeToSeq"}
# A nested event def and the hand-written class whose fromJson reads it; the rest drop the "event." prefix.
DART_HAND_CLASS = {"event.Capabilities": "SessionCapabilities", "event.Goal": "SessionGoal",
                   "event.Artifact": "ArtifactInfo", "event.CodexPayload": "CodexEventPayload"}
GO_ZERO_TIME = "0001-01-01T00:00:00Z"
DART_RESERVED = {
    "abstract", "as", "assert", "async", "await", "base", "break", "case", "catch", "class", "const", "continue",
    "covariant", "default", "deferred", "do", "dynamic", "else", "enum", "export", "extends", "extension",
    "external", "factory", "false", "final", "finally", "for", "function", "get", "hide", "if", "implements",
    "import", "in", "interface", "is", "late", "library", "mixin", "new", "null", "of", "on", "operator", "part",
    "required", "rethrow", "return", "sealed", "set", "show", "static", "super", "switch", "sync", "this", "throw",
    "true", "try", "type", "typedef", "var", "void", "when", "while", "with", "yield", "values",
}

DART_RUNTIME = r'''
/// A JSON number, kept as the text received, so it is written back unchanged
/// (AD64, row NT1).
final class WireNumber {
  const WireNumber(this.text);

  final String text;

  /// The value, as `jsonDecode` would give it.
  num get value => int.tryParse(text) ?? double.parse(text);

  @override
  bool operator ==(Object other) => other is WireNumber && other.text == text;

  @override
  int get hashCode => text.hashCode;

  @override
  String toString() => text;
}

/// How deep [wireDecode] nests objects and arrays. Go's frames nest a few
/// levels; deeper text is refused rather than overflowing the stack (AD70).
const wireMaxDepth = 1000;

/// Decodes one JSON text, keeping every number's text and every object's key
/// order (AD64). Throws [FormatException] on text that is not JSON, or that
/// nests deeper than [wireMaxDepth].
Object? wireDecode(String source) {
  final r = _WireReader(source);
  r.space();
  final v = r.value();
  r.space();
  if (r.i != source.length) r.fail('trailing text');
  return v;
}

final class _WireReader {
  _WireReader(this.s);

  final String s;
  int i = 0;
  int depth = 0;

  Never fail(String why) => throw FormatException('wire JSON: $why', s, i);

  /// Reads one object or array, refusing nesting deeper than [wireMaxDepth]
  /// rather than overflowing the stack; the caller falls back (AD70, FB1).
  T nested<T>(T Function() read) {
    if (++depth > wireMaxDepth) fail('nesting deeper than $wireMaxDepth');
    try {
      return read();
    } finally {
      depth--;
    }
  }

  int get _c => i < s.length ? s.codeUnitAt(i) : -1;

  bool _digit() => _c >= 0x30 && _c <= 0x39;

  void space() {
    while (_c == 0x20 || _c == 0x09 || _c == 0x0a || _c == 0x0d) {
      i++;
    }
  }

  Object? value() {
    switch (_c) {
      case 0x7b:
        return nested(object);
      case 0x5b:
        return nested(array);
      case 0x22:
        return string();
      case 0x74:
        return literal('true', true);
      case 0x66:
        return literal('false', false);
      case 0x6e:
        return literal('null', null);
      case -1:
        fail('unexpected end');
      default:
        if (_c == 0x2d || _digit()) return number();
        fail('unexpected character');
    }
  }

  Object? literal(String word, Object? v) {
    if (!s.startsWith(word, i)) fail('bad literal');
    i += word.length;
    return v;
  }

  Map<String, Object?> object() {
    i++;
    final m = <String, Object?>{};
    space();
    if (_c == 0x7d) {
      i++;
      return m;
    }
    while (true) {
      space();
      if (_c != 0x22) fail('expected a key');
      final k = string();
      space();
      if (_c != 0x3a) fail('expected a colon');
      i++;
      space();
      m[k] = value();
      space();
      final c = _c;
      i++;
      if (c == 0x7d) return m;
      if (c != 0x2c) fail('expected a comma or a closing brace');
    }
  }

  List<Object?> array() {
    i++;
    final l = <Object?>[];
    space();
    if (_c == 0x5d) {
      i++;
      return l;
    }
    while (true) {
      space();
      l.add(value());
      space();
      final c = _c;
      i++;
      if (c == 0x5d) return l;
      if (c != 0x2c) fail('expected a comma or a closing bracket');
    }
  }

  String string() {
    i++;
    final b = StringBuffer();
    var start = i;
    while (true) {
      final c = _c;
      if (c == -1) fail('unterminated string');
      if (c == 0x22) {
        b.write(s.substring(start, i));
        i++;
        return b.toString();
      }
      if (c < 0x20) fail('a control character in a string');
      if (c != 0x5c) {
        i++;
        continue;
      }
      b.write(s.substring(start, i));
      i++;
      final e = _c;
      i++;
      switch (e) {
        case 0x22 || 0x5c || 0x2f:
          b.writeCharCode(e);
        case 0x62:
          b.writeCharCode(0x08);
        case 0x66:
          b.writeCharCode(0x0c);
        case 0x6e:
          b.writeCharCode(0x0a);
        case 0x72:
          b.writeCharCode(0x0d);
        case 0x74:
          b.writeCharCode(0x09);
        case 0x75:
          var h = 0;
          for (var n = 0; n < 4; n++) {
            final d = _c;
            final v = d >= 0x30 && d <= 0x39
                ? d - 0x30
                : (d | 0x20) >= 0x61 && (d | 0x20) <= 0x66
                ? (d | 0x20) - 0x57
                : -1;
            if (v < 0) fail('a bad \\u escape');
            h = h * 16 + v;
            i++;
          }
          b.writeCharCode(h);
        default:
          fail('a bad escape');
      }
      start = i;
    }
  }

  WireNumber number() {
    final start = i;
    if (_c == 0x2d) i++;
    if (_c == 0x30) {
      i++;
    } else if (_digit()) {
      while (_digit()) {
        i++;
      }
    } else {
      fail('a bad number');
    }
    if (_c == 0x2e) {
      i++;
      if (!_digit()) fail('a bad number');
      while (_digit()) {
        i++;
      }
    }
    if (_c == 0x65 || _c == 0x45) {
      i++;
      if (_c == 0x2b || _c == 0x2d) i++;
      if (!_digit()) fail('a bad number');
      while (_digit()) {
        i++;
      }
    }
    return WireNumber(s.substring(start, i));
  }
}

/// Encodes [v] as Go's `encoding/json` writes it: map keys in the map's own
/// order, numbers as their kept text, and Go's string escapes (AD64; X5c's
/// Go-wire form, not AD13's hash form).
String wireEncode(Object? v) {
  final b = StringBuffer();
  _write(b, v);
  return b.toString();
}

void _write(StringBuffer b, Object? v) {
  switch (v) {
    case null || WireJsonNull():
      b.write('null');
    case bool():
      b.write(v ? 'true' : 'false');
    case int():
      b.write(v);
    case WireNumber():
      b.write(v.text);
    case String():
      _writeString(b, v);
    case List<Object?>():
      b.writeCharCode(0x5b);
      for (var n = 0; n < v.length; n++) {
        if (n > 0) b.writeCharCode(0x2c);
        _write(b, v[n]);
      }
      b.writeCharCode(0x5d);
    case Map<String, Object?>():
      b.writeCharCode(0x7b);
      var first = true;
      for (final MapEntry(:key, :value) in v.entries) {
        if (!first) b.writeCharCode(0x2c);
        first = false;
        _writeString(b, key);
        b.writeCharCode(0x3a);
        _write(b, value);
      }
      b.writeCharCode(0x7d);
    default:
      throw ArgumentError.value(v, 'v', 'not a wire JSON value');
  }
}

const _hex = '0123456789abcdef';

void _writeString(StringBuffer b, String s) {
  b.writeCharCode(0x22);
  for (var n = 0; n < s.length; n++) {
    final c = s.codeUnitAt(n);
    if (c >= 0xd800 && c <= 0xdbff && n + 1 < s.length) {
      final d = s.codeUnitAt(n + 1);
      if (d >= 0xdc00 && d <= 0xdfff) {
        b.writeCharCode(c);
        b.writeCharCode(d);
        n++;
        continue;
      }
    }
    switch (c) {
      case >= 0xd800 && <= 0xdfff:
        b.write(r'\ufffd');
      case 0x22:
        b.write(r'\"');
      case 0x5c:
        b.write(r'\\');
      case 0x08:
        b.write(r'\b');
      case 0x0c:
        b.write(r'\f');
      case 0x0a:
        b.write(r'\n');
      case 0x0d:
        b.write(r'\r');
      case 0x09:
        b.write(r'\t');
      case < 0x20 || 0x3c || 0x3e || 0x26 || 0x2028 || 0x2029:
        b.write(r'\u');
        b.write(_hex[(c >> 12) & 15]);
        b.write(_hex[(c >> 8) & 15]);
        b.write(_hex[(c >> 4) & 15]);
        b.write(_hex[c & 15]);
      default:
        b.writeCharCode(c);
    }
  }
  b.writeCharCode(0x22);
}

/// [v] with every [WireNumber] turned into the number `jsonDecode` would give,
/// for the hand-written `fromJson` constructors.
Object? wirePlain(Object? v) => switch (v) {
  WireNumber() => v.value,
  WireJsonNull() => null,
  List<Object?>() => [for (final e in v) wirePlain(e)],
  Map<String, Object?>() => <String, dynamic>{
    for (final MapEntry(:key, :value) in v.entries) key: wirePlain(value),
  },
  _ => v,
};

Map<String, dynamic> _plainMap(Map<String, Object?> m) =>
    wirePlain(m)! as Map<String, dynamic>;

String? _str(Object? v) => v is String ? v : null;

bool? _bool(Object? v) => v is bool ? v : null;

int? _int(Object? v) => v is WireNumber ? int.tryParse(v.text) : null;

WireNumber? _num(Object? v) => v is WireNumber ? v : null;

Map<String, Object?>? _obj(Object? v) => v is Map<String, Object?> ? v : null;

List<T>? _list<T extends Object>(Object? v, T? Function(Object?) read) =>
    v is List<Object?> ? [for (final e in v) ?read(e)] : null;

DateTime? _time(String? s) => s == null ? null : DateTime.tryParse(s);

T? _hand<T>(Map<String, Object?>? m, T Function(Map<String, dynamic>) read) =>
    m == null ? null : read(_plainMap(m));

WireEvent? _event(Object? v) => v == null ? null : WireEvent.fromWire(v);

Map<String, T>? _map<T extends Object>(Object? v, T? Function(Object?) read) =>
    v is Map<String, Object?>
    ? {
        for (final MapEntry(:key, :value) in v.entries) key: ?read(value),
      }
    : null;

/// A raw field: [wireJsonNull] when it was sent as JSON null, null when it was
/// not sent at all, so the two are written back as Go writes them (AD64).
Object? _raw(Map<String, Object?> m, String key) =>
    m.containsKey(key) ? (m[key] ?? wireJsonNull) : null;

/// JSON null, received in a raw field (AD64).
final class WireJsonNull {
  const WireJsonNull();
}

/// The one [WireJsonNull].
const wireJsonNull = WireJsonNull();

/// Go's order for map keys: by UTF-8 bytes, which is code-point order (AD63).
int _goKeyOrder(String a, String b) {
  final x = a.runes.iterator;
  final y = b.runes.iterator;
  while (true) {
    final hasX = x.moveNext();
    final hasY = y.moveNext();
    if (!hasX || !hasY) return hasX ? 1 : (hasY ? -1 : 0);
    if (x.current != y.current) return x.current - y.current;
  }
}

/// A value with a wire form (AD77): every generated class, events included.
abstract interface class WireValue {
  /// This value in Go's wire form.
  Map<String, Object?> toWire();
}
'''


def dart_pascal(text: str) -> str:
    return "".join(p[:1].upper() + p[1:] for p in re.split(r"[^A-Za-z0-9]+", text) if p)


def dart_camel(text: str) -> str:
    p = dart_pascal(text)
    name = p[:1].lower() + p[1:]
    if not name or name[0].isdigit():
        name = "v" + p
    return name + "_" if name in DART_RESERVED else name


def dart_def_class(def_name: str) -> str:
    """The Dart class of a def. A relay.* def carries `Relay`, so relay.ErrorPayload and protocol.ErrorPayload do not
    clash (row RL9)."""
    pkg, name = def_name.split(".", 1)
    return "Wire" + ("Relay" if pkg == "relay" else "") + name


def dart_variant_class(typ: str) -> str:
    return "Wire" + dart_pascal(typ) + "Event"


def dart_doc(text: str, indent: str = "") -> list:
    """A /// comment of text, wrapped at 80 columns."""
    out, line = [], ""
    width = 80 - len(indent) - 4
    for word in text.split():
        if line and len(line) + 1 + len(word) > width:
            out.append(f"{indent}/// {line}")
            line = word
        else:
            line = f"{line} {word}" if line else word
    if line:
        out.append(f"{indent}/// {line}")
    return out


class Shape:
    """The Dart shape of one schema value: its kind and, for a list or map, its item's shape (AD64, AD66, AD77)."""

    def __init__(self, schema: dict, node: dict, path: str):
        self.ref = None
        self.item = None
        typ = node.get("type")
        # A list or map item Go can write as null ([T, "null"], or any raw value) is kept as null (AD64).
        self.nullable = (isinstance(typ, list) and "null" in typ) or bool(node.get("x-mcr-raw"))
        self.kind = self._kind(schema, node, path)

    def _kind(self, schema: dict, node: dict, path: str) -> str:
        if node.get("x-mcr-raw"):
            return "raw"
        typ = node.get("type")
        if isinstance(typ, list):
            typ = next((t for t in typ if t != "null"), None)
        if "$ref" in node:
            ref = node["$ref"].split("/")[-1]
            if ref == "event.Event":
                return "event"
            self.ref = ref
            return "ref"
        if typ == "string":
            return "time" if node.get("format") == "date-time" else "string"
        if typ in ("boolean", "integer", "number"):
            return typ
        if typ == "array":
            items = node.get("items", {})
            if items.get("$ref", "").endswith("/event.Event"):
                return "events"
            if "$ref" in items:
                self.ref = items["$ref"].split("/")[-1]
                return "refs"
            if items.get("type") == "string":
                return "strings"
            self.item = Shape(schema, items, path + "/items")
            return "list"
        if typ == "object" and isinstance(node.get("additionalProperties"), dict):
            self.item = Shape(schema, node["additionalProperties"], path + "/additionalProperties")
            return "map"
        raise GenError(f"{path}: the Dart target has no shape for this property yet")

    @property
    def base_type(self) -> str:
        """The Dart type, without the nullable mark."""
        if self.kind in ("list", "map"):
            inner = self.item.item_type()
            return f"List<{inner}>" if self.kind == "list" else f"Map<String, {inner}>"
        return {
            "raw": "Object", "string": "String", "time": "String", "boolean": "bool", "integer": "int",
            "number": "WireNumber", "strings": "List<String>", "event": "WireEvent",
            "events": "List<WireEvent>", "ref": dart_def_class(self.ref or "x.x"),
            "refs": f"List<{dart_def_class(self.ref or 'x.x')}>",
        }[self.kind]

    def read_fn(self) -> str:
        """A function from a decoded value to this shape, or null."""
        if self.kind == "raw":
            return "(v) => v"
        return f"(v) => {self.reader('v')}"

    def item_type(self) -> str:
        """This shape as a list or map item: nullable when Go can write the item as null."""
        return self.base_type + ("?" if self.nullable else "")

    def reader(self, src: str) -> str:
        if self.kind == "list":
            fn = "_listN" if self.item.nullable else "_list"
            return f"{fn}({src}, {self.item.read_fn()})"
        if self.kind == "map":
            fn = "_mapN" if self.item.nullable else "_map"
            return f"{fn}({src}, {self.item.read_fn()})"
        return {
            "raw": src, "string": f"_str({src})", "time": f"_str({src})", "boolean": f"_bool({src})",
            "integer": f"_int({src})", "number": f"_num({src})", "strings": f"_list({src}, _str)",
            "event": f"_event({src})", "events": f"_list({src}, _event)",
            "ref": f"{dart_def_class(self.ref or 'x.x')}.fromWire({src})",
            "refs": f"_list({src}, {dart_def_class(self.ref or 'x.x')}.fromWire)",
        }[self.kind]

    def writer(self, v: str) -> str:
        """The written form of a non-null value v."""
        if self.kind in ("ref", "event"):
            return f"{v}.toWire()"
        if self.kind in ("refs", "events"):
            return f"[for (final e in {v}) e.toWire()]"
        if self.kind == "list":
            return f"[for (final e in {v}) {self.item.item_writer('e')}]"
        if self.kind == "map":
            # Go's encoding/json writes a map's keys sorted by their UTF-8 bytes (AD63).
            return f"{{for (final k in ({v}.keys.toList()..sort(_goKeyOrder))) k: {self.item.item_writer(v + '[k]')}}}"
        return v

    def item_writer(self, v: str) -> str:
        """The written form of a list or map item v, which is null only when the item is nullable."""
        if not self.nullable:
            return self.writer(v + "!") if v.endswith("]") else self.writer(v)
        if self.kind in ("raw", "string", "time", "boolean", "integer", "number", "strings"):
            return v
        return f"switch ({v}) {{ final x? => {self.writer('x')}, null => null }}"

    def zero(self) -> str:
        if self.kind in ("list", "refs", "strings", "events"):
            return "const <Object?>[]"
        if self.kind == "map":
            return "const <String, Object?>{}"
        return {
            "raw": "null", "string": "''", "time": f"'{GO_ZERO_TIME}'", "boolean": "false", "integer": "0",
            "number": "const WireNumber('0')",
            # Go's zero event.Event: the three fields it always writes (AD64).
            "event": f"const <String, Object?>{{'type': '', 'session_id': '', 'timestamp': '{GO_ZERO_TIME}'}}",
            "ref": f"const {dart_def_class(self.ref or 'x.x')}().toWire()",
        }[self.kind]


class DartField:
    """One property of a generated Dart class: its key, Dart name, shape and Go omission."""

    def __init__(self, schema: dict, key: str, node: dict, path: str, enums: dict, enum_owner: str):
        self.key = key
        self.name = dart_camel(key)
        target = node
        if "$ref" in node and "/properties/" in node["$ref"]:
            target = resolve(schema, node["$ref"]) or {}
        merged = dict(target)
        merged.update({k: v for k, v in node.items() if k != "$ref"})
        self.omit = merged.get("x-mcr-omit")
        typ = merged.get("type")
        # [T, "null"] (AD44): Go writes null for it, so a null field is written as null, never as T's zero.
        self.nullable = isinstance(typ, list) and "null" in typ
        self.enum_class = None
        self.shape = Shape(schema, merged, path)
        self.kind = self.shape.kind
        self.ref = self.shape.ref
        if "enum" in merged:
            values = tuple(merged["enum"])
            self.enum_class = enums.setdefault((key, values), "Wire" + enum_owner + dart_pascal(key))

    @property
    def dart_type(self) -> str:
        return self.shape.base_type + "?"

    def reader(self, src: str) -> str:
        if self.kind == "raw":
            # A raw field holding JSON null was sent, and Go writes it back (AD64): kept as [wireJsonNull].
            return f"_raw({src[:src.index('[')]}, {dart_str(self.key)})"
        return self.shape.reader(src)

    def writer(self, v: str) -> str:
        return self.shape.writer(v)

    def nullable_writer(self) -> str:
        """The written value, or null when the field is null, for a null-aware map element."""
        if self.kind in ("raw", "string", "time", "boolean", "integer", "number", "strings"):
            return self.name
        if self.kind in ("ref", "event"):
            return f"{self.name}?.toWire()"
        return f"switch ({self.name}) {{ final v? => {self.writer('v')}, null => null }}"

    def zero(self) -> str:
        return self.shape.zero()

    def entry(self) -> str:
        """The collection element that writes this field in Go's form (AD64)."""
        if self.omit:
            return f"'{self.key}': ?{self.nullable_writer()},"
        if self.nullable:
            return f"'{self.key}': {self.nullable_writer()},"
        if self.kind == "raw":
            return f"'{self.key}': {self.name},"
        if self.kind in ("ref", "refs", "event", "events", "list", "map"):
            return f"'{self.key}': switch ({self.name}) {{ final v? => {self.writer('v')}, null => {self.zero()} }},"
        return f"'{self.key}': {self.name} ?? {self.zero()},"


def dart_class(name: str, fields: list, order: list, doc: str, extends: str = "", typ: str = "") -> list:
    by_key = {f.key: f for f in fields}
    lines = [""] + dart_doc(doc)
    lines.append(f"final class {name} {'extends ' + extends if extends else 'implements WireValue'} {{")
    params = ", ".join(f"this.{f.name}" for f in fields)
    lines.append(f"  const {name}({{{params}}});" if fields else f"  const {name}();")
    lines.append("")
    lines.append(f"  /// Reads a decoded object; null when [v] is not one.")
    lines.append(f"  static {name}? fromWire(Object? v) {{")
    lines.append("    final m = _obj(v);")
    lines.append("    if (m == null) return null;")
    args = ", ".join(f"{f.name}: {f.reader('m[' + dart_str(f.key) + ']')}" for f in fields)
    lines.append(f"    return {name}({args});")
    lines.append("  }")
    if typ:
        lines += ["", "  @override", f"  String get type => {dart_str(typ)};"]
    for f in fields:
        lines += ["", f"  final {f.dart_type} {f.name};"]
        if f.kind == "time":
            lines += ["", f"  /// [{f.name}] as a [DateTime]; null when absent or not a date-time (AD64).",
                      f"  DateTime? get {f.name}Time => _time({f.name});"]
    lines += ["", "  /// This value in Go's wire form, keys in Go's order (AD63, AD64).", "  @override"]
    lines.append("  Map<String, Object?> toWire() => <String, Object?>{")
    for key in order:
        if key == "type" and typ:
            lines.append(f"    'type': {dart_str(typ)},")
        elif key in by_key:
            lines.append("    " + by_key[key].entry())
    lines.append("  };")
    return lines


def dart_str(text: str) -> str:
    return "'" + text.replace("\\", "\\\\").replace("'", "\\'").replace("$", "\\$") + "'"


def session_event_args(typ: str, fields: list, schema: dict) -> list:
    args = [f"type: {dart_str(typ)}"]
    for f in fields:
        if f.key in SESSION_EVENT_SKIPPED:
            continue
        param = SESSION_EVENT_PARAMS[f.key]
        if f.key == "session_id":
            args.append(f"{param}: {f.name} ?? ''")
        elif f.kind == "time":
            args.append(f"{param}: _time({f.name})")
        elif f.kind == "boolean":
            args.append(f"{param}: {f.name} ?? false")
        elif f.kind == "integer":
            args.append(f"{param}: {f.name}" + (" ?? 0" if param in SESSION_EVENT_INT_ZERO else ""))
        elif f.kind == "ref":
            hand = DART_HAND_CLASS.get(f.ref, f.ref.split(".", 1)[1])
            args.append(f"{param}: _hand({f.name}?.toWire(), {hand}.fromJson)")
        elif f.kind == "refs":
            hand = DART_HAND_CLASS.get(f.ref, f.ref.split(".", 1)[1])
            args.append(f"{param}: [for (final e in {f.name} ?? const <{dart_def_class(f.ref)}>[]) "
                        f"{hand}.fromJson(_plainMap(e.toWire()))]")
        elif f.kind == "string":
            args.append(f"{param}: {f.name}")
        else:
            raise GenError(f"$defs/event.Event/properties/{f.key}: no SessionEvent reading for a {f.kind}")
    return args


# Helpers the generated code may call; each is emitted only when it is called, so the file analyzes clean.
DART_OPTIONAL_HELPERS = [
    ("_listN", 'List<T?>? _listN<T extends Object>(Object? v, T? Function(Object?) read) =>\n    v is List<Object?> ? [for (final e in v) read(e)] : null;\n\n'),
    ("_mapN", 'Map<String, T?>? _mapN<T extends Object>(Object? v, T? Function(Object?) read) =>\n    v is Map<String, Object?>\n    ? {for (final MapEntry(:key, :value) in v.entries) key: read(value)}\n    : null;\n\n'),
]


# --- the contract's Dart types (0246-MADR D9, S53, S55) ----------------------------------------------------------

# Helpers the contract classes call; each is emitted only when the generated classes call it.
DART_CONTRACT_HELPERS = [
    ("_acEq", """/// Whether two decoded JSON values are equal by value, which is what the contract types' `==` means.
bool _acEq(Object? a, Object? b) {
  if (a is Map<String, Object?> && b is Map<String, Object?>) {
    if (a.length != b.length) {
      return false;
    }
    for (final MapEntry(:key, :value) in a.entries) {
      if (!b.containsKey(key) || !_acEq(value, b[key])) {
        return false;
      }
    }
    return true;
  }
  if (a is List<Object?> && b is List<Object?>) {
    if (a.length != b.length) {
      return false;
    }
    for (var i = 0; i < a.length; i++) {
      if (!_acEq(a[i], b[i])) {
        return false;
      }
    }
    return true;
  }
  return a == b;
}
"""),
    ("_acHash", """/// A hash of a decoded JSON value that agrees with [_acEq].
int _acHash(Object? v) => switch (v) {
  Map<String, Object?>() => Object.hashAllUnordered([
    for (final MapEntry(:key, :value) in v.entries) Object.hash(key, _acHash(value)),
  ]),
  List<Object?>() => Object.hashAll(v.map(_acHash)),
  _ => v.hashCode,
};
"""),
    ("_acMap", """Map<String, Object?>? _acMap(Object? v) => v is Map<String, Object?> ? v : null;
"""),
    ("_acObj", """T? _acObj<T>(Object? v, T Function(Map<String, Object?>) read) =>
    v is Map<String, Object?> ? read(v) : null;
"""),
    ("_acStr", """String _acStr(Object? v) => v is String ? v : '';
"""),
    ("_acInt", """int _acInt(Object? v) => v is int ? v : (v is num ? v.toInt() : 0);
"""),
    ("_acBool", """bool _acBool(Object? v) => v is bool && v;
"""),
    ("_acBoolN", """bool? _acBoolN(Object? v) => v is bool ? v : null;
"""),
    ("_acList", """List<T> _acList<T>(Object? v, T Function(Object?) read) =>
    v is List<Object?> ? [for (final e in v) read(e)] : <T>[];
"""),
    ("_acStrMap", """Map<String, String> _acStrMap(Object? v) => v is Map<String, Object?>
    ? {
        for (final MapEntry(:key, :value) in v.entries)
          if (value is String) key: value,
      }
    : <String, String>{};
"""),
    ("_acObjMap", """Map<String, Object?> _acObjMap(Object? v) =>
    v is Map<String, Object?> ? Map<String, Object?>.of(v) : <String, Object?>{};
"""),
]

DART_ENUM_RESERVED = {"value", "values", "label", "isKnown", "toJson", "hashCode", "runtimeType", "toString",
                      "noSuchMethod"}


def dart_contract_enum(name: str, node: dict) -> list:
    """An open enum of the contract as an extension type over String: its known values as constants, `values`,
    `isKnown`, and, from x-enum-labels, a `label` that gives the schema's label and an unknown value verbatim."""
    cls = DART_CONTRACT + name
    consts: list = []
    for val in node["enum"]:
        const = dart_camel(val) if val else "none"
        if const in DART_ENUM_RESERVED:
            const += "_"
        if const in [c for c, _ in consts]:
            raise GenError(f"enum {cls}: two values name the constant {const}")
        consts.append((const, val))
    lines = dart_doc(f"The contract's `{name}`: an open enum. A value the pinned contract does not list is kept as "
                     "received, never thrown; [isKnown] says whether it is listed.")
    lines.append(f"extension type const {cls}(String value) {{")
    lines += [f"  static const {c} = {cls}({dart_str(v)});" for c, v in consts]
    lines += ["", "  /// Every value the pinned contract lists.",
              f"  static const values = <{cls}>[{', '.join(c for c, _ in consts)}];", "",
              "  /// Whether the pinned contract lists this value.", "  bool get isKnown => values.contains(this);"]
    if "x-enum-labels" in node:
        lines += ["", "  /// The contract's label for a known value, and an unknown value as it is.",
                  "  String get label => switch (value) {"]
        lines += [f"    {dart_str(v)} => {dart_str(node['x-enum-labels'][v])}," for v in node["enum"]]
        lines += ["    _ => value,", "  };"]
    lines += ["", "  /// The wire form.", "  String toJson() => value;", "}"]
    return lines


class ContractField:
    """One member of an imported object def, with the Dart reading and writing of it."""

    def __init__(self, schema: dict, key: str, node: dict, required: bool, path: str):
        defs = schema["$defs"]
        self.key = key
        self.name = dart_camel(key)
        self.required = required
        self.nullable = node.get("x-nullable") is True
        self.path = path
        self.item = None
        self.kind, self.type = self._shape(defs, node)
        if self.nullable and self.kind not in ("bool", "object"):
            raise GenError(f"{path}: x-nullable on a {self.kind} is not read by the Dart target")

    def _ref(self, defs: dict, ref: str) -> tuple:
        name = ref[len("#/$defs/" + IMPORT_PREFIX):] if ref.startswith("#/$defs/" + IMPORT_PREFIX) else None
        target = defs.get(IMPORT_PREFIX + name) if name else None
        if not target:
            raise GenError(f"{self.path}: $ref {ref} is not an imported def")
        return ("enum" if "enum" in target else "object"), DART_CONTRACT + name

    def _shape(self, defs: dict, node: dict) -> tuple:
        if "$ref" in node:
            return self._ref(defs, node["$ref"])
        typ = node.get("type")
        if typ == "string":
            return "string", "String"
        if typ == "integer":
            return "int", "int"
        if typ == "boolean":
            return "bool", "bool"
        if typ == "array":
            items = node.get("items", {})
            if "$ref" in items:
                kind, cls = self._ref(defs, items["$ref"])
                self.item = (kind, cls)
                return "list", f"List<{cls}>"
            if items.get("type") == "string":
                self.item = ("string", "String")
                return "list", "List<String>"
        if typ == "object":
            ap = node.get("additionalProperties")
            if isinstance(ap, dict) and ap.get("type") == "string":
                return "strmap", "Map<String, String>"
            if isinstance(ap, dict) and not ap:
                return "objmap", "Map<String, Object?>"
        raise GenError(f"{self.path}: a shape the Dart target does not read")

    @property
    def dtype(self) -> str:
        return self.type + ("?" if self.nullable else "")

    def default(self) -> str:
        return {"string": "''", "int": "0", "bool": "false", "list": f"const <{self.item[1] if self.item else ''}>[]",
                "strmap": "const <String, String>{}", "objmap": "const <String, Object?>{}",
                "enum": f"const {self.type}('')"}[self.kind]

    def read(self) -> str:
        j = f"json[{dart_str(self.key)}]"
        if self.kind == "string":
            return f"_acStr({j})"
        if self.kind == "int":
            return f"_acInt({j})"
        if self.kind == "bool":
            return f"_acBoolN({j})" if self.nullable else f"_acBool({j})"
        if self.kind == "enum":
            return f"{self.type}(_acStr({j}))"
        if self.kind == "object":
            return f"_acObj({j}, {self.type}.fromJson)" if self.nullable else \
                f"{self.type}.fromJson(_acMap({j}) ?? const <String, Object?>{{}})"
        if self.kind == "strmap":
            return f"_acStrMap({j})"
        if self.kind == "objmap":
            return f"_acObjMap({j})"
        ik, icls = self.item
        reader = {"string": "_acStr(e)", "enum": f"{icls}(_acStr(e))",
                  "object": f"{icls}.fromJson(_acMap(e) ?? const <String, Object?>{{}})"}[ik]
        return f"_acList({j}, (e) => {reader})"

    def write(self) -> str:
        """The entry of toJson's map, with its condition (MADR D9: required always; x-nullable whenever not null;
        any other optional member only when it is not its zero value)."""
        key, n = dart_str(self.key), self.name
        if self.kind == "enum":
            value = f"{n}.value"
        elif self.kind == "object":
            value = f"{n}.toJson()"
        elif self.kind == "list":
            value = {"string": n, "enum": f"[for (final e in {n}) e.value]",
                     "object": f"[for (final e in {n}) e.toJson()]"}[self.item[0]]
        else:
            value = n
        if self.required:
            return f"{key}: {value},"
        if self.nullable and self.kind == "object":
            return f"if ({n} case final v?) {key}: v.toJson(),"
        if self.nullable:
            return f"if ({n} != null) {key}: {n},"
        cond = {"string": f"{n}.isNotEmpty", "int": f"{n} != 0", "bool": n, "enum": f"{n}.value.isNotEmpty",
                "list": f"{n}.isNotEmpty", "strmap": f"{n}.isNotEmpty", "objmap": f"{n}.isNotEmpty"}.get(self.kind)
        if cond is None:
            raise GenError(f"{self.path}: an optional {self.kind} member has no zero value")
        return f"if ({cond}) {key}: {value},"


def dart_contract_class(schema: dict, name: str, node: dict) -> list:
    cls = DART_CONTRACT + name
    required = set(node.get("required", []))
    fields = [ContractField(schema, k, node["properties"][k], k in required, f"$defs/{IMPORT_PREFIX}{name}/properties/{k}")
              for k in node["x-mcr-order"]]
    lines = dart_doc(f"The contract's `{name}`, read by [{cls}.fromJson] and written by [toJson] by the contract's "
                     "rules: a required member always, a nullable one whenever it is set (`false` included), any "
                     "other only when it is not its zero value. A member this build does not know is dropped.")
    lines += [f"final class {cls} {{", f"  const {cls}({{"]
    for f in fields:
        if f.key == "schema_version":
            lines.append(f"    this.{f.name} = authContractSchemaVersion,")
        elif f.required:
            lines.append(f"    required this.{f.name},")
        elif f.nullable:
            lines.append(f"    this.{f.name},")
        else:
            lines.append(f"    this.{f.name} = {f.default()},")
    lines += ["  });", "", "  /// Reads a decoded JSON object; an absent or mistyped member takes its zero value.",
              f"  factory {cls}.fromJson(Map<String, Object?> json) => {cls}("]
    lines += [f"    {f.name}: {f.read()}," for f in fields]
    lines += ["  );", ""]
    for f in fields:
        lines += [f"  /// The `{f.key}` member.", f"  final {f.dtype} {f.name};", ""]
    lines += ["  /// The wire form.", "  Map<String, Object?> toJson() => <String, Object?>{"]
    lines += [f"    {f.write()}" for f in fields]
    lines += ["  };", "", "  @override", "  bool operator ==(Object other) =>",
              f"      other is {cls} && _acEq(toJson(), other.toJson());", "", "  @override",
              "  int get hashCode => _acHash(toJson());", "}"]
    return lines


def dart_contract(schema: dict) -> list:
    """The Dart types of the imported contract defs, deterministic, sorted by name; empty when nothing is imported."""
    defs = schema["$defs"]
    names = sorted(n[len(IMPORT_PREFIX):] for n in defs if n.startswith(IMPORT_PREFIX))
    if not names:
        return []
    entry = schema["x-mcr-import"][IMPORT_NAME]
    lines = ["", "// The auth contract's types, imported from the schema's `authcontract.*` defs (0246-MADR D9).", ""]
    lines += dart_doc(f"The version of the {IMPORT_NAME} module these types were generated from.")
    lines.append(f"const String authContractVersion = {dart_str(entry['version'])};")
    lines += [""] + dart_doc("The contract's `schema_version`, which a built value carries.")
    lines.append(f"const int authContractSchemaVersion = {entry['schema_version']};")
    body: list = []
    for name in names:
        node = defs[IMPORT_PREFIX + name]
        body.append("")
        body += dart_contract_enum(name, node) if "enum" in node else dart_contract_class(schema, name, node)
    used = "\n".join(body)
    helpers = [h.rstrip() for n, h in DART_CONTRACT_HELPERS if re.search(rf"\b{n}\b", used)]
    # a helper that another helper calls is emitted too, so the order is fixed and the file analyzes clean
    for _ in range(2):
        text = used + "\n".join(helpers)
        helpers = [h.rstrip() for n, h in DART_CONTRACT_HELPERS if re.search(rf"\b{n}\b", text)]
    return lines + [""] + [x for h in helpers for x in (h, "")][:-1] + body


def dart_wire(schema: dict, stamp: "tuple | None" = None) -> str:
    """apps/mobile/lib/data/protocol/wire_gen.dart: the event types, the decoder and the encoders (P4). stamp is the
    schema's (rev, sha256), which becomes wireSchemaRev and wireSchemaSha256 (row NR1)."""
    defs = schema["$defs"]
    event = defs["event.Event"]
    props = set(event["properties"])
    unknown = sorted(props - set(SESSION_EVENT_PARAMS) - SESSION_EVENT_SKIPPED)
    if unknown:
        raise GenError("$defs/event.Event: no SessionEvent parameter or skip entry for " + ", ".join(unknown)
                       + " (AD65)")
    stale = sorted((set(SESSION_EVENT_PARAMS) | SESSION_EVENT_SKIPPED) - props)
    if stale:
        raise GenError("the SessionEvent map names keys event.Event lacks: " + ", ".join(stale) + " (AD65)")
    variants = sorted(n for n in defs if n.startswith("variant."))
    reached: list = []

    def reach(node):
        if isinstance(node, dict):
            ref = node.get("$ref")
            if isinstance(ref, str) and ref.startswith("#/$defs/event.") and "/properties/" not in ref:
                name = ref[len("#/$defs/"):]
                if name not in reached:
                    reached.append(name)
                    reach(defs[name])
            for v in node.values():
                reach(v)
        elif isinstance(node, list):
            for v in node:
                reach(v)

    for v in variants:
        for key, p in defs[v]["properties"].items():
            reach(p)
            if "$ref" in p and "/properties/" in p["$ref"]:
                reach(resolve(schema, p["$ref"]))
    roots = sorted(n for n in defs if n.startswith(("protocol.", "relay.")) and n.endswith("Payload"))
    payload_defs: list = []

    def reach_any(node):
        if isinstance(node, dict):
            ref = node.get("$ref")
            if isinstance(ref, str) and ref.startswith("#/$defs/") and "/properties/" in ref:
                reach_any(resolve(schema, ref))
            elif isinstance(ref, str) and ref.startswith("#/$defs/"):
                name = ref[len("#/$defs/"):]
                if name != "event.Event" and name not in reached and name not in payload_defs:
                    payload_defs.append(name)
                    reach_any(defs[name])
            for v in node.values():
                reach_any(v)
        elif isinstance(node, list):
            for v in node:
                reach_any(v)

    for r in roots:
        if r not in payload_defs:
            payload_defs.append(r)
        reach_any(defs[r])
    # The join plane's envelope is generated too, so the phone builds its `join` frame with it (row RL5). It is no
    # payload root: it has no fixture.
    if "relay.Envelope" in defs and "relay.Envelope" not in payload_defs:
        payload_defs.append("relay.Envelope")
        reach_any(defs["relay.Envelope"])
    names = [dart_def_class(n) for n in reached + payload_defs]
    clash = sorted({n for n in names if names.count(n) > 1})
    if clash:
        raise GenError("two defs share a Dart class name: " + ", ".join(clash))
    enums: dict = {}
    body: list = []
    for name in sorted(reached) + sorted(payload_defs):
        node = defs[name]
        owner = dart_def_class(name)[len("Wire"):]
        fields = [DartField(schema, k, node["properties"][k], f"$defs/{name}/properties/{k}", enums, owner)
                  for k in node["x-mcr-order"]]
        doc = node.get("description") or f"The wire form of Go's {name}."
        body += dart_class(dart_def_class(name), fields, node["x-mcr-order"], doc)
        body.append("}")
    union_cases = []
    for v in variants:
        typ = v[len("variant."):]
        node = defs[v]
        cls = dart_variant_class(typ)
        keys = [k for k in event["x-mcr-order"] if k in node["properties"] and k != "type"]
        fields = [DartField(schema, k, node["properties"][k], f"$defs/{v}/properties/{k}", enums, dart_pascal(typ))
                  for k in keys]
        body += dart_class(cls, fields, event["x-mcr-order"], node.get("description", typ), "WireEvent", typ)
        body += ["", "  @override", "  SessionEvent toSessionEvent() => SessionEvent("]
        body += [f"    {a}," for a in session_event_args(typ, fields, schema)]
        body += ["  );", "}"]
        union_cases.append(f"      {dart_str(typ)} => {cls}.fromWire(m)!,")
    enum_lines = []
    for (key, values), cls in sorted(enums.items(), key=lambda kv: kv[1]):
        enum_lines += [""] + dart_doc(f"The values the schema lists for `{key}`. The enum is open: a value outside "
                                      "them is kept as received (AD66).")
        enum_lines.append(f"abstract final class {cls} {{")
        names = []
        for val in values:
            n = dart_camel(val)
            if n in names:
                raise GenError(f"enum {cls}: two values name the constant {n}")
            names.append(n)
            enum_lines.append(f"  static const {n} = {dart_str(val)};")
        enum_lines.append(f"  static const all = <String>[{', '.join(names)}];")
        enum_lines.append("}")
    head = [
        "// Code generated by scripts/wiregen.py from schema/mcremote-wire.schema.json. DO NOT EDIT.",
        "//",
        "// The wire's event types for the phone, a decoder that keeps number text, Go's",
        "// wire-form encoder and the bridge to today's SessionEvent",
        "// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD62 to AD66).",
        "// Plain Dart: no build_runner and no dependency (AD25, row W9).",
        "",
        "import 'models.dart';",
        DART_RUNTIME.rstrip(),
        "",
        "/// One event on the wire. A type this build does not know is no event: [fromWire]",
        "/// gives null, and the schema check counts the frame (AD111, row CX5).",
        "sealed class WireEvent implements WireValue {",
        "  const WireEvent();",
        "",
        "  /// The event's `type`.",
        "  String get type;",
        "",
        "  /// This event in Go's wire form.",
        "  @override",
        "  Map<String, Object?> toWire();",
        "",
        "  /// Today's [SessionEvent] for this event, as `SessionEvent.fromJson` gives it",
        "  /// (AD65, row D1).",
        "  SessionEvent toSessionEvent();",
        "",
        "  /// Reads a decoded frame; null for anything that is not an object, and for a",
        "  /// type this build does not know.",
        "  static WireEvent? fromWire(Object? v) {",
        "    final m = _obj(v) ?? const <String, Object?>{};",
        "    return switch (_str(m['type']) ?? '') {",
        *union_cases,
        "      _ => null,",
        "    };",
        "  }",
        "",
        "  /// Decodes one frame's text; null as [fromWire] gives it.",
        "  static WireEvent? decode(String text) => fromWire(wireDecode(text));",
        "}",
    ]
    tables = []
    if stamp is not None:
        tables += ["", "/// The schema's revision: the integer ending its `$id` (AD98, row NR1).",
                   f"const int wireSchemaRev = {stamp[0]};", "",
                   "/// SHA-256 of the schema file with CRLF read as LF, in lower-case hex (AD98, row NR1).",
                   f"const String wireSchemaSha256 = {dart_str(stamp[1])};"]
    tables += ["", "/// Each event type's `x-mcr-op`: how a client folds it (AD73, row S4a).",
               "const wireOps = <String, String>{"]
    tables += [f"  {dart_str(v[len('variant.'):])}: {dart_str(defs[v]['x-mcr-op'])}," for v in variants]
    tables += ["};", "", "/// Each keyed event type's `x-mcr-key` (AD73, row S4a).", "const wireKeys = <String, String>{"]
    tables += [f"  {dart_str(v[len('variant.'):])}: {dart_str(defs[v]['x-mcr-key'])}," for v in variants
               if defs[v].get("x-mcr-key")]
    tables += ["};", "", "/// Each type's `x-mcr-op-when`: a boolean field that, while true, changes the fold's op (AD27, row S8).",
               "const wireOpWhen = <String, Map<String, String>>{"]
    for v in variants:
        when = defs[v].get("x-mcr-op-when")
        if when:
            inner = ", ".join(f"{dart_str(f)}: {dart_str(o)}" for f, o in sorted(when.items()))
            tables.append(f"  {dart_str(v[len('variant.'):])}: {{{inner}}},")
    tables += ["};", "", "/// The types a client may batch into one commit: `x-mcr-batch` (AD74, row G5a).",
               "const wireBatchable = <String>{"]
    tables += [f"  {dart_str(v[len('variant.'):])}," for v in variants if defs[v].get("x-mcr-batch")]
    tables += ["};"]
    tables += dart_fold(schema)
    tables += ["", "/// A reader for each protocol payload root, by its schema def (AD77, rows D1 and D5).",
               "const wirePayloadReaders = <String, WireValue? Function(Object?)>{"]
    tables += [f"  {dart_str(r)}: {dart_def_class(r)}.fromWire," for r in roots]
    tables += ["};"]
    for keyword, (_, dart_name) in ENVELOPE_MAPS.items():
        tables += ["", f"/// Each envelope type's payload def (`{keyword}`; AD81, AD85, AD86).",
                   f"const {dart_name} = <String, String>{{"]
        tables += [f"  {dart_str(t)}: {dart_str(d)}," for t, d in sorted(envelope_map(defs, keyword).items())]
        tables += ["};"]
    used = "\n".join(body)
    extra = [h.rstrip() for name, h in DART_OPTIONAL_HELPERS if f"{name}(" in used]
    checks = [""] + dart_validators(schema)
    return "\n".join(head + ([""] + extra if extra else []) + tables + enum_lines + body + dart_contract(schema)
                     + checks) + "\n"


def flutter_pin_problem(root: Path, which, run) -> "str | None":
    """Row DV1 (AD69): the Flutter `flutter --version` names, against ci.yml's FLUTTER_VERSION, or None."""
    try:
        ci = (root / CI_WORKFLOW).read_text(encoding="utf-8")
    except OSError as exc:
        return f"{CI_WORKFLOW}: {exc}"
    want = re.search(r"^\s*FLUTTER_VERSION:\s*[\"']?([0-9][0-9.]*)[\"']?\s*$", ci, re.M)
    if not want:
        return f"{CI_WORKFLOW}: no FLUTTER_VERSION"
    exe = which("flutter")
    if not exe:
        return "flutter not found on PATH"
    proc = run([exe, "--version"], capture_output=True, text=True, check=False)
    # The first line that names the version: Flutter may print a notice above it (AD69).
    have = re.search(r"^Flutter\s+([0-9][0-9.]*)", proc.stdout or "", re.M)
    if not have:
        return f"cannot read a version from `flutter --version` (exit {proc.returncode})"
    if have.group(1) != want.group(1):
        return f"flutter {have.group(1)} differs from {CI_WORKFLOW}'s FLUTTER_VERSION {want.group(1)}"
    return None


# --- targets, writing and checking -------------------------------------------------------------------------------

def outputs(root: Path, schema: dict, go: bool, dart: bool, which, run, extra: "dict | None" = None) -> dict:
    """The files a run writes or checks. extra is prepare_import's {path: (text, targets)}: the schema as imported
    (whose text the stamp is taken from, so the hash is the file's) and the vector copies, each for its target."""
    out = {}
    extra = extra or {}
    schema_bytes = extra[SCHEMA][0].encode("utf-8") if SCHEMA in extra else (root / SCHEMA).read_bytes()
    stamp = schema_stamp(schema_bytes)
    for rel, (text, targets) in sorted(extra.items()):
        if (go and "go" in targets) or (dart and "dart" in targets):
            out[rel] = text
    if go:
        out[GO_SEMANTICS] = format_go(go_semantics(schema), which=which, run=run)
        out[GO_VALIDATE] = format_go(go_validators(schema, stamp), which=which, run=run)
        out[GO_FOLD] = format_go(go_fold(schema), which=which, run=run)
    if dart:
        lang = dart_language_version((root / PUBSPEC).read_text(encoding="utf-8"))
        out[DART_WIRE] = format_dart(dart_wire(schema, stamp), lang, which=which, run=run)
    return out


def stale_vectors(root: Path, files: dict) -> list:
    """The files under a vector copy's folder that the run does not write: a vector the module no longer has."""
    out = []
    for folder in VECTOR_DIRS.values():
        if not any(rel.startswith(folder + "/") for rel in files):
            continue
        base = root / folder
        if base.is_dir():
            out += [p.relative_to(root).as_posix() for p in sorted(base.rglob("*")) if p.is_file()
                    and p.relative_to(root).as_posix() not in files]
    return out


def write_outputs(root: Path, files: dict) -> None:
    for rel in stale_vectors(root, files):
        (root / rel).unlink()
    for rel, text in sorted(files.items()):
        target = root / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(text.encode("utf-8"))  # LF as generated, on every host (AD5, row G7)


def go_version_problem(go_version_output: str, gomod_text: str) -> "str | None":
    """A mismatch in major or minor between `go version` and go.mod's go line (row G8), or None."""
    have = re.search(r"go(\d+)\.(\d+)", go_version_output)
    want = re.search(r"^go\s+(\d+)\.(\d+)(\S*)", gomod_text, re.M)
    if not have or not want:
        return f"cannot compare `{go_version_output.strip()}` with go.mod's go line"
    if have.groups() != want.groups()[:2]:
        found = re.search(r"go\d+\.\d+\S*", go_version_output).group(0)
        return f"go version {found} differs from go.mod's go {want.group(1)}.{want.group(2)}{want.group(3)}"
    return None


def check_outputs(root: Path, files: dict) -> tuple:
    problems = [f"{rel} is not one of the contract's vectors; run `make wiregen`" for rel in stale_vectors(root, files)]
    for rel, fresh in sorted(files.items()):
        target = root / rel
        if not target.exists():
            problems.append(f"{rel} is missing; run `make wiregen`")
            continue
        committed = target.read_bytes()
        if b"\r" in committed:
            problems.append(f"CRLF in {rel}: re-checkout (the repository keeps LF)")
            continue
        if committed != fresh.encode("utf-8"):
            problems.append(f"{rel} differs from a fresh run; run `make wiregen`")
    return len(files), problems


def main(argv=None, *, root=None, which=shutil.which, run=subprocess.run, version=sys.version_info) -> int:
    refusal = check_python(version)
    if refusal:
        print(f"wiregen: {refusal}", file=sys.stderr)
        return 2
    parser = argparse.ArgumentParser(prog="wiregen.py", description=__doc__.split("\n\n")[0])
    parser.add_argument("--check", action="store_true", help="compare with a fresh run instead of writing")
    parser.add_argument("--go", action="store_true", help="the Go target")
    parser.add_argument("--dart", action="store_true", help="the Dart target")
    parser.add_argument("--derive-required", action="store_true",
                        help=f"rewrite the variants' required lists from {CORPUS} (AD55), then stop")
    parser.add_argument("--check-rev", metavar="PARENT_SCHEMA",
                        help="fail when the schema changed since PARENT_SCHEMA (a file) in a way an older build "
                             "cannot read and its rev did not rise, then stop")
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    go, dart = (args.go, args.dart) if (args.go or args.dart) else (True, True)
    root = Path(root) if root else Path(__file__).resolve().parent.parent
    if args.check_rev:
        try:
            problems = check_rev(Path(args.check_rev).read_bytes(), (root / SCHEMA).read_bytes())
        except (OSError, ValueError, GenError) as exc:
            print(f"wiregen: --check-rev: {exc}", file=sys.stderr)
            return 1
        for p in problems:
            print(f"wiregen: {p}", file=sys.stderr)
        if not problems:
            print("wiregen: the schema's rev holds against the parent's")
        return 1 if problems else 0
    try:
        schema = json.loads((root / SCHEMA).read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        print(f"wiregen: {SCHEMA}: {exc}", file=sys.stderr)
        return 1
    if args.derive_required:
        n = apply_required(schema, derive_required(root, schema))
        (root / SCHEMA).write_bytes((json.dumps(schema, indent=2, sort_keys=True, ensure_ascii=False) + "\n").encode("utf-8"))
        print(f"wiregen: {n} variant(s) given a required list; run `make wiregen` next")
        return 0
    errs = validate(schema)
    if errs:
        for e in errs:
            print(f"wiregen: {e}", file=sys.stderr)
        return 1
    try:
        if dart:
            pin = flutter_pin_problem(root, which, run)
            if pin:
                raise GenError(pin)
        schema, extra = prepare_import(root, schema, which, run, committed=args.check and dart and not go,
                                      check=args.check)
        errs = validate(schema) if extra else []
        if errs:
            raise GenError("\n".join(errs))
        files = outputs(root, schema, go, dart, which, run, extra)
        if not args.check:
            write_outputs(root, files)
            print(f"wiregen: wrote {len(files)} file(s)")
            return 0
        problems = []
        if go:
            exe = which("go")
            if not exe:
                raise GenError("go not found on PATH")
            proc = run([exe, "version"], capture_output=True, text=True, check=False)
            gomod = (root / "go.mod").read_text(encoding="utf-8")
            mismatch = go_version_problem(proc.stdout or "", gomod)
            if mismatch:
                problems.append(mismatch)
        count, more = check_outputs(root, files)
        problems += more
    except GenError as exc:
        print(f"wiregen: {exc}", file=sys.stderr)
        return 1
    print(f"wiregen: compared {count} file(s)")
    if count == 0:
        problems.append("compared no files: the target list is empty")
    for p in problems:
        print(f"wiregen: {p}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
