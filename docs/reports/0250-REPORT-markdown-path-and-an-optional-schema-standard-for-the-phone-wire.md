# A markdown plan's path, and an optional schema standard for the phone wire

Observed 2026-11-29, at this repository's `master` `5ace3995` with the uncommitted 0249 work, `acp-go-sdk2` `v1.38.0`
(`0e11912`), `gobble-cli` `main` `4749f8f`, `web_socket_channel` 3.0.3 from the pub cache, and the ACP spec's
[Agent Plan](https://agentclientprotocol.com/protocol/v1/agent-plan) page. **This report decides nothing.** It answers
the owner's question on AQ1, assesses what the phone does with plans today, designs an optional JSON Schema standard
for the daemon-to-phone wire, and lays out options. Where it recommends, it says so.

The owner's words, relayed by the coordinator on 2026-11-29, quoted exactly:

> "i am leaning toward option 3, why do you recommend option 1? pros vs cons, explain. also assess this functionality
> and get creative, and see if we can take this opportunity to enhance and improve it, implement a json schema and
> standard as optional, so we can optimize magic-cli-remote and the phone app transports. be innovative. be creative."

**Numbering.** This report takes the next free number, 0250 (`scripts/check_records.py --next`), not 0249's: its topic,
the whole phone wire, is broader than the pin bump. The slug avoids the words `plan` and `madr`, because
`.markdownlint-cli2.jsonc` excludes any filename that contains them from its globs.

Paths are repository-relative unless marked `<gitrepos>/acp-go-sdk2` (the SDK checkout) or the phone app
(`apps/mobile`). `file:N` is a line and `file:N-M` a range.

Associated records:

- [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](../decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md),
  Amendment A, AQ1 (uncommitted at this writing);
- [0192-MADR-show-an-agents-identified-plans-on-the-phone.md](../decisions/0192-MADR-show-an-agents-identified-plans-on-the-phone.md);
- [0217-MADR-update-every-pin-to-its-current-release.md](../decisions/0217-MADR-update-every-pin-to-its-current-release.md) D5;
- [0068-MADR-protocol-v2-reconnect-resilient-transport.md](../decisions/0068-MADR-protocol-v2-reconnect-resilient-transport.md);
- [0138-MADR-overhaul-provider-surfaces-and-turn-path.md](../decisions/0138-MADR-overhaul-provider-surfaces-and-turn-path.md) F16;
- [0024-MADR-stream-coalescing.md](../decisions/0024-MADR-stream-coalescing.md);
- the guides [protocol-v1.md](../guides/protocol-v1.md) and [protocol-v2.md](../guides/protocol-v2.md).

## 1. Summary

**Option 1 versus option 3.** Recommend option 1 *for 0249*, and option 3's value in a record of its own straight after.
The disagreement is smaller than it looks. Option 3 is right that the path is worth keeping. But option 3 *as AQ1 words
it*, `plan_uri` set to `file://` plus the raw absolute path, is the wrong shape to ship in v0.27.0:

- it puts a raw host path on the wire, where the two newest phone surfaces strip them (§2.2, E6);
- it gives a field with the dead `file` kind's meaning to the `markdown` kind;
- the phone can do nothing with the path beyond showing it;
- it is new phone behaviour inside a pin bump, which 0217 D5 forbids.

Shipping it means replacing it one release later. Option 1 clears the dead kind now. The follow-up record carries a
redacted display path (`plan_path`) and the features that make a path useful on a phone (§2.5).

**Today's plan functionality** (§3) works for what it was built for, but three gaps lose plans outright, and the UX does
not scale past one plan:

- the phone's cache stores no plan;
- a cold open reads only the newest 200 events;
- retention evicts the *current* plan snapshot with the superseded ones.

**The design** (§4), in five lines:

1. One JSON Schema 2020-12 file is the wire's source. A stdlib Python generator emits Go and Dart types, plus the
   semantic tables written by hand today (`IsControl`, `ClassOf`, merge rules), from `x-mcr-*` keywords.
2. The schema is optional at run time: a `wire` offer on `auth` negotiates named features on top of protocol v2. A peer
   that offers nothing gets today's bytes exactly.
3. Keyed snapshots (plans, commands, config, sub-agents) become a keyframe plus self-verifying deltas. On the measured
   fixture, deltas cut uncompressed plan bytes by 77% and deflated, interleaved bytes by 58%. Binary framing is
   rejected: CBOR is 4% *larger* than JSON once deflated.
4. History pages carry a materialized `state` keyframe, and retention evicts superseded snapshots first. A cold or
   resumed phone always has the current plans, and `history.json` stays full events.
5. A shared golden corpus runs in both Go and Dart, with Go fuzzing of the delta law and plants per row. ACP's schema is
   projected, not copied, and acp-go-sdk2's generator conventions are adopted, not imported.

## 2. Option 1 versus option 3

### 2.1 What changed upstream

- acp-go-sdk2 v1.37.0 removed `PlanUpdateContentFile`. A file plan is now a `markdown` plan with an optional `path`
  (`<gitrepos>/acp-go-sdk2/types_gen.go:11199-11216`). The doc comment reads: "A supplied path MUST be absolute.
  'content' is the plan to display whether or not 'path' is set. Clients can use 'path' to open the file."
- The ACP spec agrees. Clients display `content` "whether or not they can reach the file", and the page defines no
  `file` type.
- The SDK checks `path` on receipt with the host's `filepath.IsAbs`
  (`<gitrepos>/acp-go-sdk2/types_gen.go:11250-11268`, `connection.go:3298-3309`). Sends use the portable rule
  (`connection.go:284-317`).
- Magic's inbound hook returns the SDK's verdict unchanged (`internal/provider/acpagent/session.go:680-691`). So a
  `plan_update` whose path is relative, or is a Windows path on a POSIX daemon, is **refused whole**: content and all.
  Magic only counts it and tells the user at turn end (MADR 0207 D13). This holds under every AQ1 option.
- No agent Magic runs sends identified plans:
  - gobble-cli `4749f8f` has no `PlanUpdate` or `PlanMarkdown` code;
  - grok's captures hold none (0192, "Who would send one"), and no wire fixture in this tree does.

### 2.2 The evidence each option rests on

| # | Fact | Evidence |
| --- | --- | --- |
| E1 | The `file` kind is unreachable after the bump: `{"type":"file"}` decodes into `Unknown` | 0249 Amendment A; `plans.go:40-42` stops building |
| E2 | The phone cannot open a host file; a file plan is shown and copied, never fetched | `protocol-v1.md:2353-2354`; `plan_document_panel.dart:93-130` |
| E3 | The phone already receives absolute host paths: session `cwd` and tool diff paths | `protocol-v1.md:1313`; `internal/provider/acpagent/session.go:3118` |
| E4 | The newer surfaces strip absolute paths: "Upstream absolute paths are stripped from every response" | `protocol-v1.md:1734-1735` (workspace); `protocol-v2.md:124-126` (codex doctor) |
| E5 | Committed fixtures and goldens must carry placeholders, not real paths | `AGENTS.md:93`; `identified_plans_test.dart:265` already writes `%3Cuser%3E` |
| E6 | A daemon at v0.26 can still send `plan_kind: file` if an agent sends a file plan, and a `history.json` written by v0.26 would replay one | `event.go:333`; `protocol-v1.md:926-931` |
| E7 | The phone draws only `items`, `markdown` and `file`; any other kind draws nothing | `chat_screen.dart:219-223` |
| E8 | A new phone behaviour is a record of its own, not part of a pin bump | 0217 D5; 0249 AQ1 option 3's own cost line |
| E9 | No phone ACP provider offers a workspace read, so the phone cannot read the file through Magic either | `acpagent/host.go:145-147`; only a test wires `ReadWorkspace` |

### 2.3 Pros and cons

**Option 1: show the content, ignore the path, remove the `file` kind end to end.**

- Good, because the wire loses a kind nothing can produce (E1), and dead Go, Dart and protocol text goes with it (the sites
  0249 AQ1 lists, and rows BR3 to BR5 in §6).
- Good, because no host path is added to the wire, so no redaction rule is needed in a pin bump (E4, E5).
- Good, because it follows the owner's no-compatibility rule: no shim keeps a kind alive for no sender.
- Good, because it matches ACP: content is the plan.
- Bad, because the agent's `path` is discarded, so the phone cannot say where the plan lives until a later record.
- Bad, because the Flutter gates join 0249's build.
- Neutral, because a new phone behind a v0.26 daemon, or replaying a v0.26 `history.json`, draws nothing for a `file`
  plan (E6, E7). No agent ever sent one, so no saved session is known to hold one.

**Option 3: show the content and carry the path as `plan_uri` (`file://` plus the path) on the `markdown` event.**

- Good, because nothing the agent sent is lost.
- Good, because the phone can show a location and copy it, as the `file` panel does today.
- Bad, because it adds a raw absolute host path to a new field, against the direction of E4. The runtime exposure is
  not new (E3), but each new field needs its own placeholder discipline in goldens (E5).
- Bad, because `plan_uri` keeps the `file` kind's meaning on another kind. A phone must then branch on both
  `plan_kind` and URI presence, and the `file://` wrapping adds percent-encoding (`filePlanPath`,
  `plan_document_panel.dart:118-130`) for no gain.
- Bad, because the path is display-only (E2, E9). ACP's "open the file" is an IDE affordance; on a phone there is
  nothing to open it with.
- Bad, because it cannot rescue the failure that matters most, a refused plan (§2.1): the SDK drops the plan before
  Magic sees it.
- Bad, because it is new behaviour in a pin bump (E8). Either 0249 grows a second subject, or v0.27.0 waits.
- Bad, because the shape is a stopgap. The design in §2.5 would replace `plan_uri` with `plan_path` one release later:
  churn in the wire, the protocol doc, both models and their tests.

**Option 2: change only `plans.go`.** For completeness: it keeps dead wire and dead phone code, and keeps `plan_uri`
documented for a kind nothing sends.

### 2.4 Why option 1 is recommended for 0249

Option 1 is the only option that both finishes the bump and leaves no field the next record has to undo. The owner's
lean, keeping the path, is right, and §2.5 keeps it. The difference is where and in what shape:

- **In 0249:** the dead kind goes; `markdown` with a `path` shows its content, and the path is dropped.
- **In the next record:** a redacted `plan_path`, plus what makes a path worth having on a phone.

If the owner wants the path in v0.27.0 itself, option B in §6 does that and states its cost.

### 2.5 Getting option 3's value safely

A new record, *show where a markdown plan lives, without host paths* (§5, record M1). Its parts:

**A display path, computed lexically by the daemon.** The daemon never reads, stats or resolves the file: 0192's driver
that "the daemon must not read them on the agent's say-so" stands. The daemon cleans the path (`filepath.Clean`) and
tries each rule in turn:

| The path is under | The phone gets `plan_path` | and `plan_path_root` |
| --- | --- | --- |
| the session's `cwd` | `docs/PLAN.md` (`filepath.Rel`, forward slashes) | `workspace` |
| another ACP session root (`additionalDirectories`) | `<root base name>/rel/path` | `root` |
| the daemon user's home | `~/notes/PLAN.md` | `home` |
| anywhere else | the base name only, `PLAN.md` | `outside` |

- A `Rel` result that starts with `..` falls through to the next rule.
- Windows paths are handled by the daemon's own `filepath`, so a Windows daemon shows `docs/PLAN.md` too.
- The field is bounded (512 bytes) and marked for redaction in the schema (§4.2, `x-mcr-redact`), so a generated test
  asserts that no golden carries an absolute path in it.
- It is additive: an old phone ignores an unknown key, so it needs no negotiation.

**What the phone does with it.**

- It shows `plan_path` under the plan's title, with a copy action. This is today's `file` panel row
  (`plan_document_panel.dart:93-115`), kept for the `markdown` kind.
- It titles the plan from its first Markdown heading, falling back to `plan_id`. Today the panel heading is
  `Plan: <plan_id>` (`plan_document_panel.dart:8`), and an ID is a machine name.
- It derives progress from GFM task boxes (`- [ ]` / `- [x]`) and draws the progress bar `WorkItemsPanel` already draws
  (`work_items_panel.dart:53-72`). Today a Markdown plan's subtitle is the fixed text "Markdown plan"
  (`plan_document_panel.dart:56`).
- It opens the plan full screen. Today the plan is held in a 220-pixel box (`plan_document_panel.dart:58-60`).

**Diffs between plan updates, at no wire cost.** Each `plan_update` restates the whole plan (ACP: "The complete plan
as Markdown, not just the text that changed"). So the phone keeps the previous revision per `plan_id` in memory and
computes a line diff (Myers). The panel then shows "2 lines changed" and
highlights them, and an items plan shows each status transition.

**Plan history.** The phone keeps the last 20 revisions per plan, in memory and in the transcript cache. Older
revisions are already in the daemon's ring as full snapshots (MADR 0192 D3), and §4.6 keeps them reachable.

**Linking the agent's edits to its plan.** When a tool call's diff names the same absolute file as a plan's `path`, the
daemon sets `plan_id` on that tool event. The phone then shows "edited plan *Refactor*" on the tool card. The
comparison happens on the daemon, so no path crosses the wire for it.

**Getting the rest of a cut plan.** Today a plan over 32 KiB is cut, and the phone can only say so
(`plan_document_panel.dart:76-83`). A `session.plan_content {plan_id}` request, the twin of `session.tool_output`
(`protocol-v1.md:827-843`, MADR 0208 D11), would return the whole content. The daemon would keep the uncut text up to
a larger bound (256 KiB, `workspace.read`'s).

**"Open on host": not recommended.** A phone-triggered open of an agent-named path through the host's default handler
is a code-execution path: a `.command`, `.desktop` or `.lnk` "plan" would run. The owner is also usually away from that
host, which is the point of the app. If wanted anyway, the only shape this report would put forward:

- an operator-configured editor command (`plans.open_command`), never the OS default handler;
- `.md` files under the workspace only;
- the phone confirms each time, and the daemon logs it.

That is a record of its own, and it is not in the recommended path.

## 3. Today's plan functionality

### 3.1 What the phone shows

| Wire | Phone state | Drawn as | Evidence |
| --- | --- | --- | --- |
| `plan` (entries, replaced whole) | `SessionTranscript.plan` | `WorkItemsPanel` "Todos": progress bar, "n done, m remaining · current task", collapsed list, max 220 px | `transcript_reducer.dart:72-94`; `work_items_panel.dart:49-137` |
| `identified_plan`, `items` | `identifiedPlans[id]` | `WorkItemsPanel` titled `Plan: <id>` | `chat_screen.dart:219-221` |
| `identified_plan`, `markdown` | same | `ExpansionTile` "Markdown plan", collapsed, Markdown rendered in 220 px; images as alt text; links inert; "cut short at 32 KiB" | `plan_document_panel.dart:44-91` |
| `identified_plan`, `file` | same | base name, full path, copy button | `plan_document_panel.dart:93-130` |
| `identified_plan`, `plan_removed` | key dropped | panel gone; an unknown ID is a no-op, as ACP requires | `transcript_reducer.dart:1152-1163` |

All plans stack above the composer in first-seen order (`chat_screen.dart:202-225`). Both event types are must-deliver
(`event.go:239-244`), batched in the phone's 32 ms window (`transcripts_notifier.dart:56-71`), and in the `progress`
retention class (`retention.go:88-96`).

### 3.2 Gaps: where plans are lost

- **G1. The phone cache stores no plan.** `TranscriptCache._save` writes items, status, modes, collaboration modes
  and goal (`transcript_cache.dart:326-340`). After a process death with the daemon unreachable, the reopened chat has
  no plans, and the hydrate path's own comment says so (`transcripts_notifier.dart:351-356`).
- **G2. A cold open reads only the newest page.** The synchronizer fetches the newest 200 events
  (`session_synchronizer.dart:156-167`; `kHistoryFetchLimit`, `chat_models.dart:75`). A turn is about 22 events
  (`scripts/gen-transcript-fixture.py:22-27`), so a plan last updated ten turns ago is not in the page. The panel is
  empty on reopen, though the daemon still holds the plan.
- **G3. Retention can evict the current plan.** Eviction runs class by class, oldest first (`manager.go:371-409`), and
  every plan snapshot is `progress` (`retention.go:88-96`). Under budget pressure, the newest snapshot of a live plan
  goes before any assistant text, though only the *superseded* snapshots are redundant.
- **G4. A refused plan is lost whole** (§2.1). The user gets a count, not the plan.
- **G5. No negotiation could gate a change of meaning.** 0192's Amendment 1 had to invent a new event type because
  "there is no client feature negotiation that could gate new fields". Every future change of meaning on this wire
  faces the same wall (§4.3).

### 3.3 UX pain

- **U1. Machine titles.** `Plan: <plan_id>` (`plan_document_panel.dart:8`).
- **U2. A Markdown plan shows no progress**, only the fixed text "Markdown plan" (`plan_document_panel.dart:56`).
- **U3. Vertical space.** Each plan is a full-width row above the composer (`chat_screen.dart:205-225`). With the
  stable plan and two identified plans, three rows sit permanently between the transcript and the keyboard.
- **U4. Updates are silent.** Nothing marks which plan changed, or what changed in it.
- **U5. The reading box is small.** A 32 KiB plan scrolls inside 220 px (`plan_document_panel.dart:58-60`), with no
  full-screen view.
- **U6. A cut plan is a dead end** (`plan_document_panel.dart:76-83`), unlike a cut tool output, which the phone can
  fetch whole (`protocol-v1.md:827-843`).

What M1 (§2.5) does about them: U1 by the heading title, U2 by the task-box progress bar, U4 by the revision diff, U5
by the full-screen view, and U6 by `session.plan_content`. U3 needs one collapsible "Plans (3)" header holding every
plan when there is more than one; that belongs in M1 too. G1 to G3 are record M2's.

## 4. An optional JSON Schema standard for the phone wire

### 4.1 Why a schema, and why now

- **The wire is written twice, by hand.**
  - Go: `internal/event/event.go` (911 lines; one 44-field flat `Event`) and `internal/protocol/messages.go` (1,399
    lines).
  - Dart: `apps/mobile/lib/data/protocol/models.dart` (3,208 lines, 73 hand-written `fromJson` factories;
    `SessionEvent.fromJson` at `:3048`).
  - Nothing ties the two sides together but `TestEventTypesAreDocumented`, which ties Go to the guide's prose
    (`internal/protocol/doc_coverage_test.go:44`).
- **Semantics live in prose and switch statements.**
  - The replace-versus-merge asymmetry between `plan` and `session_mode` is a warning paragraph
    (`protocol-v1.md:2322-2325`).
  - Delivery and retention are two hand-kept switches (`event.go:204-274`, `retention.go:57-117`), and the phone's
    batchable set is a third (`transcripts_notifier.dart:56-71`).
- **Silent shape failures have happened.** A `history.json` holding a bare array "is accepted by every JSON tool and
  *silently discarded*" (MADR 0141 F3, quoted at `scripts/gen-transcript-fixture.py:13-14`).
- **Duplication costs real bytes.**
  - `available_commands` was 44.1% of stored transcript bytes at 5,120 B each (0138 F16).
  - The two in the gobble 0.4.0 fixture are identical, 2,048 B each as phone events (§4.5).
  - Stable plan events average 716 B (`internal/session/history_fixture_test.go:45`).
- **There is a working precedent for one source read by both languages.** `internal/protocol/op_timeouts.json` is
  read by Go and by the Dart test (`apps/mobile/test/op_timeout_ladder_test.dart:18-22`).

### 4.2 One source, two languages

**Layout.**

| Path | What |
| --- | --- |
| `schema/mcremote-wire.schema.json` | JSON Schema 2020-12; `$id` carries a revision number |
| `tools/wiregen.py` | stdlib Python 3.12 generator; runs `gofmt` and `dart format` on its output through argument lists |
| `internal/wire/types_gen.go` | Go types, validators, and the semantic tables |
| `apps/mobile/lib/data/protocol/wire_gen.dart` | Dart types, `fromJson`/`toJson`, validators, and the same tables |
| `testdata/wire-corpus/` | the shared golden corpus (§4.7) |

**Semantics as keywords.** JSON Schema allows `x-` keywords. The generator reads them, so the hand-kept switches
become generated tables that cannot drift:

| Keyword | Values | Replaces |
| --- | --- | --- |
| `x-mcr-merge` | `replace`, `replace-by-key:<field>`, `upsert:<field>`, `absent-keeps` | the prose rules (`protocol-v1.md:2316-2325`) and the reducers' guesses |
| `x-mcr-delivery` | `control`, `droppable` | `event.IsControl` (`event.go:204-274`) |
| `x-mcr-retention` | `anchor`, `content`, `progress`, `telemetry`, `superseded-first` | `event.ClassOf` (`retention.go:57-117`) |
| `x-mcr-feature` | a feature id (§4.3) | nothing today: the "since" of a field or variant |
| `x-mcr-redact` | `display-path`, `secret` | ad hoc rules (`protocol-v1.md:1734-1735`) |
| `x-mcr-bound` | bytes | constants such as `maxPlanContent` (`plans.go:22-24`) |

An excerpt, for the identified plan as §2.5 and §4.5 would shape it:

```json
{
  "$defs": {
    "IdentifiedPlanEvent": {
      "type": "object",
      "required": ["type", "session_id", "plan_id"],
      "properties": {
        "type": {"const": "identified_plan"},
        "plan_id": {"type": "string", "maxLength": 256},
        "plan_kind": {"type": "string", "enum": ["items", "markdown"], "x-mcr-open": true},
        "entries": {"type": "array", "items": {"$ref": "#/$defs/PlanEntry"}},
        "plan_content": {"type": "string", "x-mcr-bound": 32768},
        "plan_path": {"type": "string", "maxLength": 512, "x-mcr-redact": "display-path", "x-mcr-feature": "plan_path"},
        "base_seq": {"type": "integer", "x-mcr-feature": "delta.keyed"},
        "delta": {"$ref": "#/$defs/KeyedDelta", "x-mcr-feature": "delta.keyed"}
      },
      "x-mcr-merge": "replace-by-key:plan_id",
      "x-mcr-delivery": "control",
      "x-mcr-retention": "superseded-first"
    }
  }
}
```

**Generator choice.** A purpose-built generator, about 1,500 lines of stdlib Python, covers the subset the wire uses:

- objects, `oneOf` with a `const` discriminator, open and closed enums;
- arrays, maps and `$ref`;
- the `x-mcr-*` keywords.

It is Python under the owner's tooling rule. Off-the-shelf generators (quicktype and the like) produce neither Go and
Dart that match this tree's conventions nor the semantic tables.

**Migration order: extract first, then flip.**

1. A Go test reflects `event.Event`'s tags and doc comments into the schema and fails when the committed schema
   differs. Only the semantic keywords are hand-written.
2. Dart is generated from that schema, one class at a time, behind the existing `SessionEvent` facade. Each swap is a
   no-behaviour change proven by the corpus.
3. Once every type is generated, the schema becomes the source and Go is generated too. Per-type `required` sets then
   replace today's all-optional flat struct.

No step changes a byte on the wire.

### 4.3 Capability and version negotiation

The schema is a build-time source on both sides. What is optional is its *run-time* features. They ride the v2
negotiation that already exists (`protocol-v2.md:20-37`; `AuthPayload.Protocols` and `CodexSurfaceVersion`,
`internal/protocol/messages.go:199-206`).

```json
{"type": "auth", "payload": {"token": "mcr_…", "protocols": [1, 2],
  "wire": {"schema": "mcremote-wire", "rev": 12, "features": ["keyframe", "delta.keyed", "plan_path"]}}}
```

```json
"caps": {"protocol": 2, "wire": {"rev": 12, "schema_sha256": "<hex>", "features": ["keyframe", "delta.keyed"]}}
```

- **Features, not versions.** The answer is the intersection. A feature is enabled per connection, so one phone can
  take deltas while another does not.
- **Absent means today, byte for byte.** This is the 0068 U1 rule (`protocol-v2.md:241-247`), kept as a golden test per
  feature.
- **Only changes of meaning need a feature.** An additive field like `plan_path` does not: Dart reads only known keys,
  and caps already tolerate unknown keys (`protocol-v2.md:110`). Deltas do. An old phone reading an items delta, which
  carries no `entries`, would apply ACP's rule and *empty the plan* (`protocol-v1.md:2349-2350`). That is exactly the
  0192 Amendment 1 trap.
- **Fan-out cost.** Event frames are marshalled once and shared (`protocol-v2.md:43-45`). With features, the daemon
  marshals once per distinct feature set among a session's recipients: one set for one phone.
- **The relay needs nothing.** It splices TLS bytes opaquely (`relay_transport.dart:45-52`; `protocol-v2.md:249-252`).
- **The lockstep alternative.** The owner is the only user, so a daemon could instead require the phone's `rev` and
  answer `upgrade_required`. It is simpler, but the APK ships only on a tag (`ci.yml:637`, via 0249 Amendment A), so
  every daemon update would lock the phone out until the next tag. 0192 Amendment 1 already called a newer daemon with
  an older phone "a normal case". Negotiation is recommended.

### 4.4 Validation at the edges

- **The daemon, inbound:** every client request is validated against its generated validator before dispatch. Requests
  are small, and `bad_payload` already exists.
- **The daemon, outbound:** validated in tests and in `make debug` builds, not in release. A generated validator per
  event type runs in the session manager's `emit`, and a violation is a test failure.
- **The phone, inbound:** validated in debug and profile builds. A violation is counted and shown in diagnostics, like
  the SDK's `RefusedMessages`, and never crashes a release build.
- **Open on receipt, closed on send.** An unknown enum value received is kept; one sent is an error. That is
  acp-go-sdk2's rule (`connection.go:300-317`), and it keeps a newer daemon readable by an older phone.
- **Stored data:** `history.json` and the phone cache are validated on load. A shape failure is reported by name
  instead of read as empty (MADR 0141 F3).

### 4.5 Efficiency, measured

Measured with `measure_wire.py` (in the session scratch directory, §7). The items plan has 8 entries walked to
completion one status at a time: 17 updates, ACP's full replacement each time. "40 KiB between" puts 40 KiB of real
fixture traffic from the gobble 0.4.0 capture between plan frames, so deflate's 32 KiB window has rolled over. That is
the normal case in a tool-heavy turn. Deflate is RFC 7692's: raw deflate, sync flush, tail stripped, with context
takeover, as the daemon negotiates (`internal/ws/server.go:569-572`).

**Items plan, frame bytes over 17 updates** (the first frame is always a full keyframe):

| Encoding | Mean | Total | vs today |
| --- | --- | --- | --- |
| Full JSON, today | 1,001 | 17,024 | — |
| Full JSON, deflate, back to back | 48 | 821 | −95% |
| Full JSON, deflate, 40 KiB between | 395 | 6,713 | −61% |
| Full JSON, deflate, no context takeover | 432 | 7,342 | −57% |
| JSON Patch (RFC 6902) delta | 337 | 5,728 | −66% |
| JSON Patch delta, deflate, 40 KiB between | 205 | 3,487 | −80% |
| Positional delta | 278 | 4,720 | −72% |
| Positional delta, deflate, 40 KiB between | 180 | 3,054 | −82% |
| Positional delta, compact header | 160 | 2,720 | −84% |
| Positional delta, compact header, deflate, 40 KiB between | 104 | 1,774 | −90% |
| Full CBOR | 867 | 14,746 | −13% |
| Full CBOR, deflate, 40 KiB between | 411 | 6,994 | −59% |

**Markdown plan, 2,465 B of content, 11 updates, one box checked per update:**

| Encoding | Mean | Total |
| --- | --- | --- |
| Full JSON, today | 2,743 | 30,173 |
| Full JSON, deflate, back to back | 91 | 998 |
| Full JSON, deflate, 40 KiB between | 547 | 6,014 |
| Line-splice delta | 558 | 6,138 |
| Line-splice delta, deflate, 40 KiB between | 261 | 2,872 |

**What the numbers say.**

- **Deflate already does most of the wire work when updates come back to back** (−95%). Context takeover makes a
  repeated snapshot nearly free while it is still in the 32 KiB window. In a tool-heavy turn the window rolls over, and
  full snapshots cost 395 B (items) and 547 B (Markdown) each.
- **Steady-state deltas** (frames 2 onward) cut the interleaved, deflated cost per update:
  - items: from about 395 B to about 166 B, −58%;
  - Markdown: from about 547 B to about 226 B, −59%.
- **Uncompressed bytes matter more than wire bytes.** The daemon's ring, `history.json` and the 512 KiB history page
  budget (`protocol-v1.md:887-890`) all hold raw JSON. There an items update falls from 1,001 B to about 233 B, −77%,
  and a ring entry also pays the ~720 B struct header (`retention.go:119-126`).
- **The header dominates a delta.** A positional delta frame is about 233 B, of which the change itself is about 10 B.
  The envelope, the 36-character session ID, the RFC 3339 nanosecond timestamp and the key names are the rest. A
  compact header brings it to about 108 B raw and 85 B deflated. That needs three things:
  - a per-connection session alias, declared once;
  - epoch milliseconds for the timestamp;
  - short keys from the generated table.
- **Binary framing is not worth it.** CBOR is 13% smaller raw, but 4% *larger* than JSON once deflated (6,994 B against
  6,713 B). It would also cost the wire capture tools (`scripts/capture-wire`, `internal/wirecap`), readable goldens
  and a third-party Dart dependency.
- **Replay.** The newest 200-event page holds about nine turns. With a plan updated once a turn, that is 9 × 1,008 B
  of snapshots, against one 1,008 B keyframe.
- **Duplicates.** The two `available_commands` events in the gobble fixture are byte-identical command lists (2,048 B
  each; 782 B deflated with 40 KiB between). A keyed delta with an empty change, or the `superseded-first` class,
  removes the second entirely.

**The delta design.**

- **Keyed snapshots only:** `identified_plan`, `plan`, `subagents`, `approval_summary`, `available_commands`,
  `remote_commands`, `session_config`. That is every type whose schema says `replace` or `replace-by-key`.
  Transcripts already stream as increments, and chunks are coalesced (MADR 0024, `chunkbuf`).
- **A delta names its base:** `base_seq` is the `seq` of the snapshot it applies to, on this connection.
- **Self-verifying:** each delta carries `state_hash`, eight hex digits of the SHA-256 of the canonical JSON of the
  resulting snapshot, which costs about 25 B. On a mismatch or an unknown base, the phone asks `session.state` for a
  keyframe of that key. A divergence heals in one round trip instead of persisting.
- **The first frame per key after connect or resume is always a keyframe.** The daemon tracks the keys it has sent per
  connection.
- **Item ops are positional**, the cheapest measured form. Markdown ops are line splices `[at, delete, [insert…]]`.
  JSON Patch costs 21% more than positional raw and 14% more deflated, so it is not chosen.

**Batching and compression.**

- **Batching:** text is already coalesced on the daemon (`chunkbuf`, MADR 0024) and batched for 32 ms on the phone
  (`transcripts_notifier.dart:56-71`). An `events` frame carrying several events saves only per-frame WebSocket and
  sync-flush overhead (about 6 to 18 B a frame), so it is worth it only for resume bursts, where `history_result`
  already batches.
- **Compression:** keep permessage-deflate. It is on in the daemon (`server.go:571`). The phone's dial passes no
  compression argument (`mcremote_client.dart:1155-1162`; `web_socket_channel` 3.0.3 `io.dart:44-49`), so it takes
  `dart:io`'s default, compression enabled. That default is read from the API, not measured on a live connection;
  record M3's first row checks it. zstd would need a native plugin in Dart for a gain deflate mostly already gives.

### 4.6 Resumable replay and saved sessions

- **A `state` keyframe on history pages** (feature `keyframe`). `session.history_result` gains `state`: the session's
  materialized keyed state as of the page's first event. That covers plans and their order, modes, config, commands,
  remote commands, sub-agents, goal, usage and capabilities.
  - The daemon computes it with the same generated fold the phone runs, and the corpus proves the two folds agree.
  - This closes G2: a cold open always has the current plans.
  - A new `session.state` request returns the same document alone. Deltas use it to heal.
- **A `superseded-first` retention class** closes G3. A keyed snapshot that a newer snapshot of the same key replaces
  is evicted before telemetry, while the current snapshot ranks as content. Removals stay anchors, as tombstones are
  (`retention.go:67-70`).
- **`history.json` stays full events.** The durable transcript (`protocol-v1.md:926-931`) never stores a delta, so an
  older daemon or tool reads it as today. The container gains `schema_rev`, which is additive. A v0.26 file's `file`
  plans decode as an open-enum kind the phone does not draw (E7).
- **The phone cache stores plans** (closes G1): stable, identified and their order, plus the revision ring of §2.5.
- **Resume** (v2 P4, `protocol-v2.md:206-221`) is unchanged. After a resume, the first frame per key is a keyframe.

### 4.7 Test strategy

- **A shared golden corpus**, `testdata/wire-corpus/<case>/`. Each case holds:
  - `events.jsonl`, the input frames;
  - `state.json`, the expected fold;
  - `deltas.jsonl`, the expected delta frames, where the case has them.

  A Go test and a Dart test each run every case, and the two must agree byte for byte. The op-timeout ladder is the
  precedent (`op_timeout_ladder_test.dart:18-22`).
- **Schema conformance:** every corpus frame validates against the schema, in both languages' generated validators.
- **Round trip:** Go marshal, Dart parse, Dart serialize, Go parse gives the same value.
- **The delta law, fuzzed in Go:** `apply(a, diff(a, b)) == b`, and `state_hash` matches, for arbitrary entry lists and
  Markdown, with `FuzzKeyedDelta`. Decoder fuzzing feeds malformed frames and expects no panic, bounded memory, and a
  keyframe request. The Dart side replays the fuzz corpus's minimized inputs.
- **The negotiation matrix:** old and new phone against old and new daemon, per feature. With a feature absent, the
  frames are byte-identical to today's goldens.
- **Redaction:** no field marked `x-mcr-redact` holds an absolute path in any corpus output, and corpus files follow
  the placeholder rule (`AGENTS.md:93`).
- **Plants:** each record row has one production plant caught only by its own test (the program's rule). For example,
  the generator dropping `x-mcr-merge` on `identified_plan` must fail the fold golden. This repository has no
  `tools/plant.py` yet (`tools/` holds only `vendor-icons`), so the first record adds one or names its plant method.

### 4.8 How it relates to ACP's schema and acp-go-sdk2's generator

- **A projection, not a copy.** ACP's schema (`<gitrepos>/acp-go-sdk2/schema/schema.json`, draft 2020-12, 301,771 B,
  version 1.35.0) is agent-facing JSON-RPC. The phone wire is provider-neutral: codex, OpenCode, Kilo and grok all map
  onto it. Shared shapes such as `PlanEntry` are projected, and a pin test fails when ACP's shape moves, as
  `TestPlanUpdateContentVariantsArePinned` does today (0192 D6).
- **Conventions adopted:**
  - an `Unknown` arm on every union (`types_gen.go:19591-19593`);
  - open on receipt, closed on send (`connection.go:300-317`);
  - separate validation rules for sending and receiving (the portable and host absolute-path rules,
    `connection.go:284-317`);
  - capability-gated variants, ACP's equivalent of wire features: a tool call's `session` content is refused unless
    the client advertised `subagents` (`gates_test.go:531-535`).
- **Code not imported.** The generator lives in `cmd/generate/internal/*`, so it cannot be imported. Its model is ACP's
  protocol table (`model.ACP`), and it emits only Go (`types_gen.go` is 878,729 B from that schema). Exporting its
  loader, or adding a Dart target, would be acp-go-sdk2's own record: a follow-up there, not a dependency here.

## 5. Risks, migration and phasing

### 5.1 Small records

| # | Title | Scope | Depends on |
| --- | --- | --- | --- |
| A | 0249 Amendment B: AQ1 ruled | Option 1 (§6 rows); 0249 stays a pin bump | — |
| M1 | Show where a markdown plan lives, without host paths | `plan_path` (lexical, §2.5); heading titles; task-box progress; full-screen view; revision diff; one "Plans (n)" header; tool edits linked to plans; `session.plan_content` | A |
| M2 | Keep the current plans through eviction, cold open and process death | `superseded-first` retention; plans in the phone cache; history `state` keyframe and `session.state` | A |
| M3 | One wire schema for daemon and phone, extracted from Go | schema extracted by a Go test; `tools/wiregen.py`; Dart generated class by class; the shared corpus; validation at the edges; checks the compression default; no wire change | — |
| M4 | Negotiate wire features | the `wire` offer and caps; per-feature goldens; fan-out per feature set | M3 |
| M5 | Send keyed snapshots as self-verifying deltas | positional and line-splice deltas; `state_hash`; heal via `session.state`; plans first, then commands and config | M2, M4 |
| M6 | Compact headers (optional) | session alias, epoch-ms time, short keys; behind a feature | M4; only if M5's measurements on real traffic justify it |

Binary framing is not proposed (§4.5). "Open on host" is not proposed (§2.5).

### 5.2 Risks

| Risk | Mitigation |
| --- | --- |
| The generator becomes a second product to maintain | Subset-only, stdlib, its own tests. Extraction-first means Go stays the truth until the flip |
| Churn across 73 Dart factories | Class-by-class swaps behind `SessionEvent`; the corpus proves each swap changes nothing |
| Daemon and phone deltas diverge | `state_hash` on every delta; keyframe on mismatch; the delta law fuzzed |
| Two code paths forever, with and without features | The no-feature path is the keyframe path, which deltas need anyway |
| Fan-out encodes once per feature set | One phone is one set. Measure in M4 before claiming more |
| ACP's plan shapes move again | The pin test fails first (0192 D6); the schema projects, so one mapping changes |
| A relative-path plan is refused whole (G4) | A separate ruling: Magic's inbound hook *may* accept that one violation and drop the path, "a message the ACP standard forbids, which the application then answers for" (`connection.go:952-965`). Not taken here |
| Lockstep would be simpler | Rejected in §4.3: the APK ships only on a tag |
| The measurements are synthetic in shape | Sizes are anchored to the measured 716 B plan mean and the real fixture; M3's first row re-measures on a local real `history.json`, which is never committed (`history_fixture_test.go:24-27`) |

## 6. Options for the owner

**A. Recommended: option 1 in 0249, then M1 and M2, then the schema (M3 to M5) when wanted.**

- 0249 ships v0.27.0 with the dead kind removed.
- M1 gives option 3's value in a safe shape, and M2 stops plans disappearing.
- The schema work follows, starting with extraction, which changes nothing on the wire.
- Cost: 0249 gains the removals in rows BR3 to BR5 below, their tests, and the Flutter gates. M1 and M2 are each a medium Go and
  Dart change. M3 is large but behaviour-free, and M4 and M5 are medium.

**B. Option 3 as AQ1 words it, in 0249.**

- `plan_uri` set to `file://` plus the path on the `markdown` event, shown and copied.
- Cost:
  - 0249 is re-scoped, against 0217 D5, and the release waits for it;
  - a raw absolute path goes into a new field;
  - M1 later replaces `plan_uri` with `plan_path`, so the wire, the guide and both models change twice;
  - the gaps G1 to G3 stay.

**C. Schema first.**

- 0249 takes option 2, the minimum. One record then does schema, negotiation, deltas and `plan_path` together.
- Cost: the largest single change and the longest wait for any visible plan improvement. Dead `file` code stays
  meanwhile, and one record carries several decisions, which makes a third build pass likelier.

**Rows for the recommended first step** (0249 Amendment B, if the owner rules option 1):

| Row | Input or state | Outcome | Test |
| --- | --- | --- | --- |
| BR1 | Owner ruling on AQ1: option 1 | AR3 and AR5 closed as below | — |
| BR2 | A `markdown` plan with `path` | Same event as without `path`: kind `markdown`, `plan_content` from `content`. The path is not carried or logged | New subtest of `TestIdentifiedPlanUpdates` (`plans_test.go:71`): equal to the no-path event. Plant: copy `path` into the event |
| BR3 | `event.PlanKindFile`, `Event.PlanURI` | Removed; `retention.go:149` stops counting `PlanURI` | `TestPlanEventsEncoding` (`event_test.go:168-208`): the "file plan" case and the `PlanKindFile` check removed; `go build ./...` |
| BR4 | `plan_uri` in `protocol-v1.md:2353-2354` and the `file` bullet | Removed. The guide says a `markdown` plan's file path is not carried | `make check-records`; `TestEventTypesAreDocumented` (unchanged) |
| BR5 | The phone's file panel and `planUri` (`plan_document_panel.dart:31`, `:93-130`; `chat_screen.dart:222`; `models.dart:2881`, `:3125`; `chat_models.dart:596`, `:604`; `transcript_reducer.dart:1171`, `:1185`) | Removed. A `file` kind from an old daemon draws nothing (E7) | `identified_plans_test.dart`: the file test (`:245-278`) replaced by "an unknown kind draws no panel". Plant: draw a panel for any non-`items` kind |
| BR6 | A plan with `"type":"file"` | AD3 as written: declined as `plan_update.file` | AR4's test (unchanged) |

## 7. Method and evidence

- **The measurement script** is `measure_wire.py`, in this session's scratch directory, `<scratch>/mcr-plans/`. Run it
  with `python3 -I measure_wire.py <repository root>`. It is stdlib only and deterministic, and it writes the tables
  above. It is not committed. Under the owner's rule that a script worth running twice belongs in the repository, M3
  would add it as `scripts/measure_wire.py`.
- **Inputs:**
  - the plan sequences are built in the event's exact field order (`event.go:651-808`);
  - the filler and the `available_commands` frames come from
    `internal/provider/gobble/testdata/wire/0.4.0/frames.jsonl`.
- **Deflate** is Python's zlib at level 9, an upper bound on what deflate gains. If the daemon's library compresses
  less, the case for deltas only gets stronger.
- **Not measured:** live traffic, and the phone's negotiated extension. No live run was made, and no stored transcript
  was read.
