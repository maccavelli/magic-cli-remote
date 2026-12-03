#!/usr/bin/env python3
"""Generate code from schema/mcremote-wire.schema.json, the phone wire's schema.

Decided by docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (D4, AD3 to AD5, AD31, AD36,
AD40, AD41, AD43, AD44, AD49). Python 3.12 or later, standard library only.

Usage:
  python3 scripts/wiregen.py [--go] [--dart]           write the generated files
  python3 scripts/wiregen.py --check [--go] [--dart]   compare them with a fresh run

With neither --go nor --dart, both targets. Targets today:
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
PUBSPEC = "apps/mobile/pubspec.yaml"
CORPUS = "testdata/wire-corpus"

SIMPLE_TYPES = {"object", "array", "string", "integer", "number", "boolean", "null"}
OPS = ("append", "upsert", "replace", "remove", "set", "point", "status")
DELIVERY = ("control", "droppable")
CLASSES = {"anchor": "ClassAnchor", "content": "ClassContent", "progress": "ClassProgress",
           "telemetry": "ClassTelemetry"}
MCR_KEYWORDS = {"x-mcr-op", "x-mcr-op-when", "x-mcr-key", "x-mcr-delivery", "x-mcr-retention", "x-mcr-batch",
                "x-mcr-bound", "x-mcr-open", "x-mcr-omit", "x-mcr-raw", "x-mcr-legacy", "x-mcr-redact",
                "x-mcr-feature", "x-mcr-go-only"}
NODE_KEYWORDS = {"type", "properties", "items", "additionalProperties", "format", "contentEncoding", "$ref", "enum",
                 "const", "oneOf", "description", "required"} | MCR_KEYWORDS
TOP_KEYWORDS = {"$schema", "$id", "title", "description", "$defs"}


class GenError(Exception):
    """A failure the generator reports by name and exits 1 on."""


def check_python(version: tuple) -> "str | None":
    """The refusal for an interpreter below the floor (row PY1), or None."""
    if tuple(version[:2]) < MIN_PYTHON:
        return f"wiregen needs Python 3.12 or later; this is {version[0]}.{version[1]}"
    return None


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
    defs = schema.get("$defs")
    if not isinstance(defs, dict):
        return errs + ["(root): $defs is missing"]
    for name in sorted(defs):
        node = defs[name]
        path = f"$defs/{name}"
        _node(schema, node, path, errs)
        if name.startswith("variant."):
            _variant(node, name[len("variant."):], path, errs)
    return errs


def type_const(node) -> "str | None":
    """A variant's properties/type/const, or None when any level is missing or not an object."""
    props = node.get("properties") if isinstance(node, dict) else None
    typ = props.get("type") if isinstance(props, dict) else None
    const = typ.get("const") if isinstance(typ, dict) else None
    return const if isinstance(const, str) else None


def _variant(node: dict, typ: str, path: str, errs: list) -> None:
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
    if "x-mcr-batch" in node and not isinstance(node["x-mcr-batch"], bool):
        errs.append(f"{path}: x-mcr-batch must be true or false")
    const = type_const(node)
    if const != typ:
        errs.append(f"{path}: properties/type must be {{\"const\": {json.dumps(typ)}}}")


def _node(schema: dict, node, path: str, errs: list) -> None:
    if not isinstance(node, dict):
        errs.append(f"{path}: a schema must be an object")
        return
    for key in sorted(node):
        if key.startswith("x-mcr-") and key not in MCR_KEYWORDS:
            errs.append(f"{path}: unknown keyword {key}")
        elif key not in NODE_KEYWORDS:
            errs.append(f"{path}: keyword {key} is outside the subset")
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
        if not isinstance(node.get("x-mcr-open"), bool):
            errs.append(f"{path}: an enum needs x-mcr-open true or false")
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
        if ap is not False:
            _node(schema, ap, f"{path}/additionalProperties", errs)
    if "x-mcr-legacy" in node:
        legacy = node["x-mcr-legacy"]
        if not isinstance(legacy, list) or not legacy:
            errs.append(f"{path}: x-mcr-legacy must be a list of schemas")
        else:
            for i, alt in enumerate(legacy):
                _node(schema, alt, f"{path}/x-mcr-legacy/{i}", errs)
    if "oneOf" in node:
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
        "// typeSemantics is one event type's delivery, retention class, merge op and",
        "// key, from its variant in the schema",
        "// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD4).",
        "type typeSemantics struct {",
        "control bool",
        "class Class",
        "op string",
        "key string",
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


# --- the Go validators (AD52) ------------------------------------------------------------------------------------

def checker_name(def_name: str) -> str:
    return "d_" + re.sub(r"[^A-Za-z0-9]", "_", def_name)


def def_ref(ref: str) -> "str | None":
    """The $defs name a $ref names when it points at a whole def, else None."""
    m = re.fullmatch(r"#/\$defs/([^/]+)", ref)
    return m.group(1) if m else None


def go_validators(schema: dict) -> str:
    """internal/wire/validate_gen.go, before gofmt: one checker per $defs entry. Deterministic."""
    defs = schema["$defs"]
    lines = [
        f"// Code generated by scripts/wiregen.py from {SCHEMA}. DO NOT EDIT.",
        "",
        "package wire",
        "",
        "// defCheckers maps each $defs entry to its checker",
        "// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD52).",
        "var defCheckers = map[string]func(*checker, string, any){",
    ]
    for name in sorted(defs):
        lines.append(f"\t{json.dumps(name)}: (*checker).{checker_name(name)},")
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
        if node.get("x-mcr-open"):
            out.append("\t\tc.unknownType(p, t)")
        else:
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
    if "x-mcr-legacy" in node:
        main = {k: v for k, v in node.items() if k != "x-mcr-legacy"}
        alts = [main] + list(node["x-mcr-legacy"])
        out = [f"{tab}c.either({q}, {x},"]
        for alt in alts:
            out.append(f"{tab}\tfunc(c *checker) {{")
            out += _check(schema, alt, x, q, indent + 2, depth + 1) or [f"{tab}\t\t_ = c"]
            out.append(f"{tab}\t}},")
        out.append(f"{tab})")
        return out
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


# --- formatters --------------------------------------------------------------------------------------------------

def run_formatter(tool: str, argv: list, text: str, run) -> str:
    try:
        proc = run(argv, input=text, capture_output=True, text=True, check=False)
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


# --- targets, writing and checking -------------------------------------------------------------------------------

def outputs(root: Path, schema: dict, go: bool, dart: bool, which, run) -> dict:
    out = {}
    if go:
        out[GO_SEMANTICS] = format_go(go_semantics(schema), which=which, run=run)
        out[GO_VALIDATE] = format_go(go_validators(schema), which=which, run=run)
    if dart:
        pass  # the first Dart target arrives in P4 (row G6d)
    return out


def write_outputs(root: Path, files: dict) -> None:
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
    problems = []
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
    try:
        args = parser.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    go, dart = (args.go, args.dart) if (args.go or args.dart) else (True, True)
    root = Path(root) if root else Path(__file__).resolve().parent.parent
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
        files = outputs(root, schema, go, dart, which, run)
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
