# AGENTS.md

## Task tracking

**Use the todowrite tool for every task that spans multiple steps.** Write todos before starting work and mark them `completed` immediately after each item is done — not when the phase is finished.

- Write todos before the first tool call of a new task.
- Update the status in real time; never batch completions.
- Keep exactly one `in_progress` item at a time.
- Mark `completed` only after verification (build, test, lint).
- When the user says "proceed to the next phase", close out the previous phase's todos first, then write the new phase's list.

## Sandbox escalation

When in-scope work needs a path outside the workspace's granted filesystem roots, request a narrowly scoped sandbox escalation immediately. State the command's purpose and the affected path. Do not stop at a sandbox denial when escalation can complete the requested work. Report the exact path and error if escalation is declined or still fails.

## The pre-add rule (Go)

**No Go file is staged until `gofmt`, `golangci-lint` and `govulncheck` are clean.** `git add` is where the tree becomes what will be committed.

```bash
make pre-add-check                    # every tracked Go file
make pre-add-check FILES="a.go b.go"  # just these
./scripts/go-precheck.sh a.go b.go    # same thing, directly
```

`scripts/go-precheck.sh` is the only implementation. `make pre-add-check` and the per-machine agent gates (`~/.global-agent-hooks/`) all call it. There is no git `pre-commit` hook; a `git add` typed in a plain terminal is ungated — `make pre-add-check` is the manual equivalent.

- **gofmt** — plain `gofmt`, not `gofumpt`. `make fmt` formats `cmd` and `internal`.
- **golangci-lint** — v2.15.0, pinned by `scripts/lint.py`, with `.golangci.yml`. Over the packages that hold the staged files, once for each of linux, darwin and windows and once with every opt-in build tag, as `make lint` does over the whole tree. Any finding fails, and a different golangci-lint version is refused. Install it with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`. `.golangci.yml` enables a linter in the phase of [0131-PLAN-replace-golint-with-golangci-lint.md](docs/decisions/0131-PLAN-replace-golint-with-golangci-lint.md) that fixes its findings, so the file is not yet the fleet's whole set.
- **govulncheck** — whole module (~7s). A vulnerability fails; an unreachable vuln DB only warns. `GO_PRECHECK_SKIP_VULN=1` skips one run.

**Dart:** CI runs `dart format --output=none --set-exit-if-changed .` over `apps/mobile`. Format each staged `.dart` file. `make preflight` runs the full mobile set in CI's order: `flutter pub get`, then `dart format`, `flutter analyze` and `flutter test` ([0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md), Amendment C).

Silence from a hook is indistinguishable from success. Probe from this repo:

```bash
printf 'package main\nfunc  X( ){\n}\n' > ztest.go
echo '{"tool_input":{"command":"git add ztest.go"}}' | ~/.global-agent-hooks/pre-add-go.sh; echo "exit=$?"   # want 2
rm ztest.go
```

Agents load hook config at session start. There is nothing to bypass: fix the file.

## Tests

**Windows local gates (0145):** on a Windows host, before push run `make ci-windows`; before tag also `make ci-windows-smoke`; functional paths/pair/doctor → `scripts/acceptance-windows.ps1`. On macOS/Linux those targets skip and exit 0 — use `make preflight`. See `docs/guides/ops-windows-install.md` and MADR/PLAN 0145. No workflow edits without Mac permission.

**Run `make` on Windows from Git Bash, or from PowerShell with `C:\Program Files\Git\usr\bin` on `PATH`.** GNU make needs `sh.exe`. Check: `make -n ci-windows` must show `[ "windows" != "windows" ]`. In PowerShell, `bash` is WSL, not Git Bash.

`make test`, and `make race` / `go test -race ./...` before a commit. Live-tagged tests spend real tokens; run them at acceptance. The live targets are `make live-grok` (its two parts also run alone as `live-grok-discrimination` and `live-grok-rest`), `live-opencode`, `live-kilo`, `live-codex`, `live-codex-turn`, `live-codex-review`, `live-codex-contract`, `live-gobble`, `live-replacefirst` and `live-supervisors`.

**Tests of the Python scripts:** the tests of `scripts/<name>.py` are a `unittest` file `scripts/<name>_test.py`, standard library only, no network and no real tree (fixtures in a temporary directory, the `git` and tool calls patched or passed in). `make test-scripts` runs every such file; `make preflight` and CI's `go` job run it. Write for the oldest `python3` a developer's macOS ships (3.9). A new script's tests follow this and need no registration. The exception is `scripts/wiregen.py`, whose floor is Python 3.12: it refuses an older interpreter with exit 2, which `scripts/wiregen_test.py` pins with a patched version ([0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md), AD3 and AD40).

**Generated code (0251):** `internal/event/semantics_gen.go` is generated from `schema/mcremote-wire.schema.json` by `scripts/wiregen.py`. Do not edit it: change the schema, run `make wiregen`, and commit both. `make wiregen-check-go` (in `make preflight`, CI's `go` job and `make ci-windows`) fails when the committed output differs from a fresh run. An event type's delivery and retention class live in its variant's `x-mcr-delivery` and `x-mcr-retention`, and the reasons particular to that type in its `description`; the reasons common to a group (notices, tool events) stay in `IsControl`'s doc comment. `internal/wire/validate_gen.go` is generated the same way, and so is the phone's `apps/mobile/lib/data/protocol/wire_gen.dart` (the event types, a decoder that keeps number text, Go's wire-form encoder, `toSessionEvent()`, and the `wireOps`, `wireKeys` and `wireBatchable` tables). The hand-written `apps/mobile/lib/data/protocol/wire_frames.dart` beside it decodes each frame with that decoder and reads events through the generated parser for every type the schema knows (0251 P6); an event of a type it does not know is no event: the schema check counts it and the frame is dropped before the reducer (0251 P9r). Separately, `testdata/wire-ops.json` cites a line of `apps/mobile/lib/data/chat/transcript_reducer.dart` for each event type, and `internal/wire`'s S4o test checks that each cited line holds its anchor: after editing the reducer, run `python3 scripts/recite_wire_ops.py`; `make wiregen-check-dart` (in `make preflight`, CI's `flutter` job and `make ci-windows`) checks it and fails on a Flutter other than ci.yml's `FLUTTER_VERSION`. Each object def in the schema carries `x-mcr-order`, its keys in Go's declaration order, which the extraction test checks. On the Windows laptop, `python3 scripts/windows-flutter-path.py <ssh-target>` checks that the Flutter SDK's `bin` is on the user's Path and repairs it if not; through `run-heavy`, name the program in full (`flutter.bat`). The payload fixtures, `testdata/wire-payloads/`, hold one value of each `protocol.*Payload` and `relay.*Payload` type (the join plane's, 0251 P8a), built by a schema-guided filler in `internal/wire/payloads_test.go`; after changing a payload type, run `go test ./internal/wire/ -run TestPayloadFixtures -update-corpus` and commit the result. The wire corpus, `testdata/wire-corpus/`, is written by the producers' own tests: when a producer's frames change, run `go test ./internal/provider/acpagent/ ./internal/provider/gobble/ ./internal/provider/codex/ ./internal/provider/httpagent/ ./internal/session/ -run TestCorpusMatchesProducers -update-corpus` (only these packages define the flag), then `python3 scripts/wiregen.py --derive-required` and `make wiregen`, then `go test ./internal/wire/ -run TestCorpusFold -update-corpus` to rewrite each case's `state.json` (the keyed state the Go fold makes of its `events.jsonl`, 0251 P10; the Dart fold must equal it), and commit the result.

**The auth contract's types (0246 P1).** The schema's `authcontract.*` defs are not edited: `scripts/wiregen.py` imports them from the pinned `github.com/maccavelli/go-llmprovider-sdk/authcontract` module (fetched into the module cache by `go mod download -json`, the module path fixed in the generator and the version go.mod's; the schema's top-level `x-mcr-import` declares it), rewrites them on `make wiregen`, copies the module's golden vectors byte for byte to `internal/protocol/testdata/authcontract/` and `apps/mobile/test/fixtures/authcontract/`, and emits the phone's `AuthContract*` Dart types into `wire_gen.dart`; `make wiregen-check-go` and `make wiregen-check-dart` fail on a hand edit to any of them, and after an SDK pin move the check fails until `make wiregen` is run. The Go check downloads the module; the Dart check reads the committed schema and Go vector copies and runs no Go. It writes no Go struct or alias for an imported def (P2 adds generated checker functions for them): the Go type is `authcontract`'s own, and `TestNoGeneratedAnswerMirror` (`internal/protocol`) holds that. `internal/provider/grok/sdk_boundary_test.go` lists the packages that may import `authcontract`. A change that an older build cannot read raises the schema's `$id` integer in the same commit: run `git show <parent>:schema/mcremote-wire.schema.json > <file>` and then `python3 scripts/wiregen.py --check-rev <file>` before staging (0251's rev rule; 0246 S73). Before asking for a push, `python3 scripts/prepush_guard.py` runs the disclosure guard over the outgoing commits.

**Wire validation in tests (0251 P8).** A payload def's `x-mcr-request` names the request types that carry it, and its `x-mcr-response` the types the daemon sends with it; a request with no payload maps to the hand-written `request.Empty`. `TestRequestTypesMapped` and `TestResponseTypesMapped` (`internal/ws`) fail when a handled or sent type is unmapped, so a new request or reply type needs its keyword and `make wiregen`. In a test binary, every `ws.Server` and `session.Manager` charges a schema violation to the test that built it: call `wiretest.Track(t)` (`internal/wire/wiretest`) before building one, or the constructor panics. That test fails naming each violation, unless it called `wire.ExpectViolations(t)` because it sends an invalid frame on purpose. A violation raised after its test ended prints the test and the violation and exits the test binary with status 1: a panic would be swallowed by the `recover` in `net/http` or `dispatchAsync`. The daemon's count is bounded: an unknown key counts under its parent path, an unmapped request type under `(unmapped)`, and each edge holds at most 256 keys before `(overflow)`; `wire.Count` takes that shaped key. The decision records are linted too: `make markdownlint-records` (in `make preflight`) covers the 0251 records. mcrelay's join plane has the same check on send (0251 P8a, RL8): in a test binary, `relay.WriteEnvelope` (used by the relay and `relayhost`) validates each frame against the schema's `relay.*` defs and exits the test binary with status 1 on an invalid one (`internal/relay/validate.go`, `enforceSend`); `relay.ExpectInvalidSends(t)` opts a test out until it ends. It is process-wide, so it is not for parallel tests.

## Commit messages

**Do not pass a commit message (`-m`, `-M`, `--message`, or `-F`).** A global `prepare-commit-msg` hook fills `.git/COMMIT_EDITMSG`. Run `git commit --no-edit`. A bare `git commit` opens vim and hangs a headless agent. Do not write the subject or body, and do not use `GIT_EDITOR=true`. Grok's always-on copy lives in `~/.grok/rules/git-prepare-commit-msg.md`.

## Web fetching

After a failed `webfetch` tool result, immediately use `curl`. Do not retry `webfetch`.

## MADR and PLAN before mutating work

Rationale: [docs/decisions/0105-MADR-mutating-work-requires-madr-and-plan.md](docs/decisions/0105-MADR-mutating-work-requires-madr-and-plan.md). Per-agent pointers: `.claude/rules/madr-and-plan-skill.md`, `.codex/rules/madr-plan-before-mutating-work.md`, `.grok/rules/madr-plan-before-mutating-work.md`, `.kilo/agent/madr-and-plan-skill.md`, `.opencode/rules.md`.

**This file is the normative copy of the gate.** Those pointers carry the skill name and the gate, and point here. Do not restate this section in them.

On any task that involves documentation work, load both **`madr-and-plan-writing`** and **`documentation-writing`** before the first edit, and follow them. Reload both every time. A copy read earlier in the session is not enough. The names are the filesystem `name:` fields. Verify:

```bash
ls -d ~/.claude/skills/madr-and-plan-writing ~/.claude/skills/documentation-writing && grep '^name:' ~/.claude/skills/madr-and-plan-writing/SKILL.md ~/.claude/skills/documentation-writing/SKILL.md
```

The command outranks the prose. If they disagree, the filesystem is right — fix this section.

**Read-only investigation needs no pair.** Mutating work does. Before the first write, name the `docs/decisions/NNNN-MADR-*` / `docs/decisions/NNNN-PLAN-*` pair being executed, or stop and write one.

Mutating: create, edit, or delete files; stage or commit (except the bootstrap exception); dependency or lockfile changes; CI / config / hook changes; builds or installers that write the tree, `$HOME`, or a live service; generating committed artifacts.

Order: (1) investigate (2) write or amend the MADR (`status: proposed` unless already decided); present; do not implement (3) write or amend the PLAN; present (4) mutate only after explicit approval (`proceed`, `execute the plan`, `do phase N`); stay inside that PLAN (5) out-of-scope discoveries wait: amend, re-approve, continue.

Same topic: amend that number. Greenfield: next unused `NNNN`, new pair, same slug.

Bootstrap exception: authoring `docs/decisions/NNNN-MADR-*`, `docs/decisions/NNNN-PLAN-*`, this section, and the per-agent process rules under `.claude/rules/`, `.codex/rules/`, `.grok/rules/`, `.kilo/agent/` and `.opencode/rules.md` does not require a *prior* pair. Putting source, tests, CI, or product config in that same commit is a violation.

Commits and pushes on a protected branch follow `sysadmin-git-branch-gates`:
per-turn authorization, or a session grant from the owner's own message in this
conversation, within its words. Each tag needs the owner's word in that turn.
Each push that triggers a release or deployment needs the owner's word in that
turn; no session grant covers either. A push to an unprotected branch still
needs the owner's word in that turn.

Record format, naming, numbering, and how to record a deviation: `madr-and-plan-writing`. Docs-tree layout: `documentation-writing`.

### Host identifiers never appear in records

This repository is public. Nothing committed carries a hostname, account name, or absolute path with a real user in it. Use placeholders (`C:\Users\<user>\...`, `<HOST>\<group>`, `<owner-account>`). Redact as you write, including when quoting live evidence.

- When recording an identifier scan in a record or a commit, describe what was scanned for
  ("the local account name", "the hostname domain"); never quote it.
- Pushes to GitHub pass through a global pre-push disclosure guard. Before asking the owner to push,
  and before any push the owner asks for, run the guard itself over the outgoing commits (for another branch, use its name):

  ```bash
  echo "refs/heads/master $(git rev-parse HEAD) refs/heads/master $(git rev-parse origin/master)" |
    python3 ~/.global-git-hooks/github-disclosure.py pre-push origin "$(git remote get-url origin)"
  ```

  Exit 1 is a refusal: do not push; report it as counts by placeholder and by file, and fix it as
  [0171-MADR-redact-published-identifiers-so-pushes-pass-the-disclosure-guard.md](docs/decisions/0171-MADR-redact-published-identifiers-so-pushes-pass-the-disclosure-guard.md)
  does.
- Never bypass it with `--no-verify`.

## File naming

Numbered records live in `docs/decisions/` (MADR, PLAN) and `docs/reports/` (REPORT, GATES); guides are unnumbered in `docs/guides/`. Flutter-companion records live under `apps/mobile/docs/` (same `NNNN` sequence). Filenames carry the kind infix and a zero-padded 4-digit number (`NNNN-MADR-*` / `NNNN-PLAN-*` / `NNNN-REPORT-*` / `NNNN-GATES-*`), unique across the whole repository; a MADR and its PLAN share the number. The next number comes from `scripts/check_records.py --next`; `make check-records` validates links and pairing. Cite records by full filename, never by number alone. When a decision rests on how an external CLI behaves, record the probe evidence in the MADR and pin it with a live-tagged test. Full naming and numbering rules: `madr-and-plan-writing`. Docs-tree layout: `documentation-writing`.
