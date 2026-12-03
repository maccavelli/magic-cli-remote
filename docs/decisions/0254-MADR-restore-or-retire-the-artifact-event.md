---
status: accepted
date: 2026-12-02
decision-makers: Project Owner
consulted: "0112-MADR-opencode-1.18.21-surface-parity.md A3; 0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md D11 (added at P9) and its PLAN's P7 and P9; 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md Amendment P (AD59, rows W23 and S6x) and its PLAN's 2026-12-02 deviation entry; this repository at 6cd60e5e (master), read-only; git history of the artifact producer (3b0f8405, f47b530d); OpenCode's source at 2204311ec6 (2.4.1) and tag v2.2.2; kilocode's source at 6d09546fb0; the codex source checkout, read-only"
informed: "the cross-repository coordinator; the 0251 builder, whose S6t test and AD59 this record changes"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Restore or retire the `artifact` event

Plan: [0254-PLAN-restore-or-retire-the-artifact-event.md](0254-PLAN-restore-or-retire-the-artifact-event.md).

## Context and Problem Statement

The phone wire declares an `artifact` event type, but nothing in the daemon
builds one. 0251 P3 found this on 2026-12-02 (commit `6cd60e5e`), when its
corpus test needed a real producer's frame of every type. The owner ruled,
quoted exactly: **"Exempt it now, plus a separate record to restore or retire it
(Recommended)"**. Option text: "S6t names the exemption; a new record decides
whether OpenCode's producer comes back or the type is removed."
[0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
records that ruling as Amendment P (AD59, rows W23 and S6x). This is the
separate record. It decides, on the evidence below, whether `artifact` gets a
producer again or leaves the wire.

### What exists today, at `6cd60e5e`

* **The type.** `internal/event/event.go:88-92` declares `TypeArtifact`, and
  `:175` lists it in `Types()`. The body is `event.Artifact`
  (`event.go:457-480`: filename, MIME, bytes, an https URL or inline base64
  data, `truncated`), with `MaxArtifactInlineBytes = 524288` (`:482-483`) and
  the `Event.Artifact` field (`:805-806`). `retention.go:164-166` counts its
  bytes.
* **The schema and generated code.** `schema/mcremote-wire.schema.json:12`
  (the variant in `oneOf`), `:138` (`event.Artifact`), `:399-402`
  (`Event.artifact`) and `:4197-4232` (`variant.artifact`: delivery `control`,
  op `point`, retention `content`). Generated from it:
  `internal/event/semantics_gen.go:33-38` and
  `internal/wire/validate_gen.go:10, 155, 205-206, 307-308, 575-576,
  4633-4662`.
* **No producer.** No non-test Go file assigns `TypeArtifact` or builds an
  `event.Artifact`. `MaxArtifactInlineBytes` is referenced by nothing but its
  declaration.
* **The exemption.** `internal/wire/corpus_test.go:22-25` exempts `artifact`
  with the reason "no producer (MADR 0112 A3's OpenCode FilePart and
  tool-attachment path is absent)", and `:226-228` requires exactly one
  exemption.

### History: the producer existed, and 0214 removed it

* **Added** in `3b0f8405` (2026-08-25, "feat(chat): support assistant artifacts
  …"), implementing 0112 A3 on the OpenCode 1.x HTTP dialect:
  `internal/provider/opencode/artifact.go` (`artifactFrom`, https-only URL
  validation, strict bounded base64 decoding, `artifactPartID` =
  tool part id + `#<index>`) and `parts.go:160-161, 196-209`, which turned an
  assistant `FilePart` and each completed tool's `state.attachments` entry into
  an `artifact` event.
* **Removed** in `f47b530d` (2026-11-04, "feat(opencode): replace 1.x HTTP
  dialect with v2 ACP control plane"), at
  [0214-PLAN-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md](0214-PLAN-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md)
  P7, which deleted the 22-file 1.x dialect, `artifact.go` among them. Nothing
  replaced it, because the v2 provider runs on `acpagent` and nothing there
  reads artifacts.
* **Named as a drop** at 0214 P9 (PLAN P9 Deviation 1; MADR D11, "Added at
  P9"): "the v2 provider emits no `artifact` event. 1.x read them from
  `FilePart`s and completed tools' attachments, and nothing reads them from
  ACP". *Owner: "Name them in P9".* D11 adds: "Restoring any of them takes a
  record of its own." This is that record for artifacts.
* `docs/guides/protocol-v1.md:1790-1794` already says "No provider emits it
  today".

### What OpenCode v2 sends today

OpenCode's source was read at tag `v2.2.2` and at `2204311ec6` (2.4.1). The
provider's `KnownGoodVersion` is 2.2.3 (`internal/provider/opencode/version.go:10`),
and the relevant code is the same in both.

* **Assistant `FilePart`s are gone.** v2's assistant content is text, reasoning
  or tool only (`packages/schema/src/session-message.ts:205`, both versions).
  The ACP replay of an assistant message emits nothing else
  (`packages/cli/src/acp/replay.ts:60-75`). Only user messages carry files.
* **Tool attachments survive as ACP image blocks.** A tool's output is text or
  `file` content (`packages/schema/src/tool.ts:118-126`). The `read` tool
  returns an image or PDF as a `file` with a `data:` URI
  (`packages/core/src/tool/plugin/read.ts:373-381`), and MCP tools do the same
  for media (`packages/core/src/tool/mcp.ts:158-160`). The ACP layer's
  `completedToolUpdate` and `errorToolUpdate` put each `data:image/*` file
  into the `tool_call_update` as `{"type":"content","content":{"type":"image",
  "mimeType":…,"data":…}}` and drop every other file type
  (`packages/cli/src/acp/tool.ts:100-125, 151-157`). So OpenCode v2 sends
  images, on completed and on failed tool updates, and no other file kind.
* **Magic flattens them to text.** `acpagent`'s `contentText`
  (`internal/provider/acpagent/session.go:3002-3020`) turns an image block
  into the literal `[image]`, which `toolText` (`:3131-3140`) puts in the
  tool card. The image's bytes are dropped. The same function turns an image
  in an `agent_message_chunk` into `[image]` assistant text (`:2007`), a
  resource into `[resource]` and a resource link into its name.
* No recorded OpenCode frame holds an image block: `git grep` finds no
  `"type":"image"` under `internal/provider/opencode/testdata` (the control
  pattern `"type":"text"` matches 26 lines of
  `testdata/wire/2.2.3/frames.jsonl`). The claim above rests on source
  reading, not on a probe of the 2.2.3 binary; the PLAN's P0 probes it.
  *(Amendment A, 2026-12-03: no host had 2.2.3; the owner upgraded every host
  to 2.4.4, and the probe and the live pin run against 2.4.4.)*

### The phone today

The Flutter client still has the whole 0112 A3 surface, and all of it is
unreachable in production since `f47b530d`:

* `apps/mobile/lib/data/protocol/models.dart:2136-2192` (`ArtifactInfo`),
  `:2820, 2838-2839, 3187-3193` (`SessionEvent.artifact`);
* `apps/mobile/lib/data/chat/chat_models.dart:117, 189, 302-303, 425, 451,
  489-491, 554-560` (`ChatItemKind.artifact`, the cache form without bytes);
* `apps/mobile/lib/data/chat/transcript_reducer.dart:224-225, 588-616`
  (reduced by native identity, so a re-sent artifact replaces its row);
* `apps/mobile/lib/features/chat/chat_bubble.dart:286-287, 1768-1879`
  (`_ArtifactCard`: inline image preview, metadata card, an Open button only
  for an untruncated https URL);
* `apps/mobile/lib/features/chat/chat_screen.dart:7, 136-156`
  (`openArtifactUrl`, which re-checks https; it is the file's only use of
  `url_launcher`, which `device_flow_sheet.dart` also uses);
* `apps/mobile/test/artifact_render_test.dart` (389 lines, 19 tests; 17 are
  about artifacts and two, at `:227-250`, test the transcript cache's unknown
  kind and `retryAt`).

None of it is broken. It is dead only because no event reaches it.

### Other agents

* **grok and gobble** run on `acpagent` (`internal/provider/grok/grok.go:2,
  15`; `internal/provider/gobble/gobble.go:11`), so any `acpagent` mapping
  reaches them too. Whether grok's agent sends image or resource blocks was
  not established: the grok-build checkout is client-side and dated
  2026-09-29, and a bounded search found no outbound image emission.
* **kilo** is a 1.x-lineage HTTP dialect. Its engine still has `FilePart` and
  `ToolStateCompleted` (`internal/provider/kilo/testdata/kilo-spike-7.4.20/openapi-schema-names.txt:192, 422`),
  and kilocode's `read` and `webfetch` tools still return attachments
  (`packages/opencode/src/tool/read.ts:336`, `webfetch.ts:120`,
  `session/processor.ts:288`). Magic's kilo provider reads only text,
  reasoning and tool parts, and never decodes `state.attachments`
  (`internal/provider/kilo/session.go:229-243, 490-493`). The deleted 1.x
  code is the nearest model for a kilo producer.
* **codex** has `imageGeneration` (a base64 `result` and a `saved_path`) and
  `imageView` (a local path) thread items
  (`codex-rs/protocol/src/items.rs:436-446`;
  `codex-rs/app-server-protocol/src/protocol/v2/item.rs:500-505`). Magic shows
  them as tool rows titled "image generation" and "image view", with no image
  (`internal/provider/codex/items.go:33-36, 321-324`). `imageView`'s local
  path would need the daemon to read a host file, which `event.Artifact`'s
  contract ("the daemon never fetches") does not cover.
* **httpagent** has no file-part path.

### What retiring would remove

| Place | Lines |
| --- | --- |
| schema | `schema/mcremote-wire.schema.json:11-13, 138-167, 399-402, 4197-4232` |
| event | `internal/event/event.go:88-92, 175, 457-483, 805-806`; `retention.go:164-166` |
| generated Go | `internal/event/semantics_gen.go:33-38`; `internal/wire/validate_gen.go` (the lines listed above), by `make wiregen` |
| wire tests and data | `internal/wire/corpus_test.go:22-25, 226-228`; `testdata/wire-ops.json:15-19`; `testdata/wire-semantics-p1.json:12-15` |
| phone | the files and lines under "The phone today"; any Dart that 0251 P4 or P5 has generated by then |
| docs | `docs/guides/protocol-v1.md:1788-1820` (the section) and `:1942` (the type list `TestEventTypesAreDocumented` reads) |

## Decision Drivers

* **Use the evidence, not the 1.x design.** OpenCode v2 still sends images
  from tools; it no longer sends assistant files.
* **No dead surface.** A type with no producer is a contract nobody keeps: the
  corpus cannot check it, and the phone code has gone untested against real
  frames since 2026-11-04.
* **Agent-neutral by construction.** OpenCode, grok and gobble share
  `acpagent`; a mapping there should not need a per-agent switch.
* **The daemon never fetches.** An artifact carries inline bytes or a
  forwarded https link, never a host path.
* **The frame budget.** Every outbound frame is at most 1 MiB
  (`internal/ws/server.go:3645`).
* **Least churn beside 0251.** 0251's builder is generating the same schema,
  Go and Dart types; whatever this record does lands around that work.

## Considered Options

* **A. Restore OpenCode's producer as ACP tool images, in `acpagent`.** An
  image block in a `tool_call` or `tool_call_update`'s content becomes an
  `artifact` event. Nothing else changes.
* **B. A, plus message images and ACP resources.** Also map an image in an
  `agent_message_chunk`, an embedded `resource` (blob or text) and a
  `resource_link` (https forwarded; anything else as metadata only), in
  tool content and in messages.
* **C. Retire the type.** Remove `artifact` from the schema, `event`, the
  generated code, the phone and the docs.
* **D. Restore on kilo instead (or as well).** Port the deleted 1.x
  `artifact.go` to the kilo dialect's `FilePart`s and tool attachments.

## Decision Outcome

Chosen option: **"A. Restore OpenCode's producer as ACP tool images, in
`acpagent`"**, because it is the one path the evidence shows a fleet agent
still uses, the phone needs no change to show it, the code to validate and
bound the payload already exists in history (`f47b530d^`), and it lifts
0251's exemption with a real producer's frame instead of deleting a working
client surface. B adds four mappings no fleet agent is shown to send. C
throws away a tested phone surface while OpenCode's images stay `[image]`.
D is a sound follow-up, not a substitute: kilo is not the provider 0112 A3
and the exemption name.

The owner chose it on 2026-12-02 (R1). Options B and C stay recorded as
considered options, not chosen.

### Owner rulings, 2026-12-02

Relayed by the coordinator, each quoted exactly with its option text.

| # | Question | Ruling | Option text | Effect |
| :--- | :--- | :--- | :--- | :--- |
| R1 | Q1, restore or retire | "Restore from ACP tool images (Recommended)" | "One new Go file ported from the deleted producer, ~18 tests, one live pin; no phone change; 0251's exemption goes away." | option A; B and C not chosen |
| R2 | Q2, order against 0251 | "After 0251's current phase commits, before its P16 (Recommended)" | "0254's builder writes 0251's amendment lifting the exemption; no file conflicts." | the PLAN's build gate: after 0251 P4 commits, before 0251 P16; rows A19, A25 |
| R3 | Q3, proof on the pinned binary | "A probe first, plus a committed live pin on this Mac (Recommended)" | "Two free-model prompts against the pinned binary." | PLAN P0's probe; row A21 |
| R4 | Q4, kilo and codex | "Note both as follow-ups (Recommended)" | "0254 stays small; each gets its own record when wanted." | rows A26, A27 out of scope; "Follow-ups, out of scope" below |

### Decisions inside option A

* **AD1. Where.** A new `internal/provider/acpagent/artifact.go`, ported from
  `f47b530d^:internal/provider/opencode/artifact.go`: `artifactFromImage`
  takes an ACP `ImageContent` (base64 `data`, `mimeType`, optional `uri`)
  instead of a data URL. `SessionUpdate`'s `ToolCall` and `ToolCallUpdate`
  cases (`session.go:2043-2081`) emit the tool event first, then one
  `artifact` event per image block, in content order.
* **AD2. Identity.** `native_message_id` is the tool call id;
  `native_part_id` is the tool call id + `#` + the block's ordinal among the
  image blocks of that content list. That is 1.x's scheme with ACP's id, and
  it is stable across a re-sent update and across `session/load` replay, so
  the phone's reducer replaces the row instead of adding one. The ordinal
  counts images only, so text blocks that come and go do not renumber them.
* **AD3. Payload.** `data` is decoded strictly (`base64.StdEncoding.Strict()`,
  as 1.x). Up to `MaxArtifactInlineBytes` decoded, it is carried as canonical
  base64 with `bytes` set. Over the bound, malformed, or empty: `truncated`,
  no data, `bytes` 0. With no `data`, an https `uri` with no userinfo and at
  most 2048 bytes is forwarded as `url`; any other `uri` (file, http, data,
  userinfo) leaves the artifact `truncated`. When both are present, `data`
  wins.
* **AD4. Metadata.** `mime` is the block's `mimeType`, trimmed and clipped to
  128 bytes on a rune boundary, whatever its family (the phone previews only
  `image/*`). `filename` is the base name of the `uri`'s path when there is
  one, clipped to 256 bytes, else empty (the phone shows "File"). A `file:`
  URI's directories never reach the wire.
* **AD5. Status.** An image on a failed tool update is an artifact too.
  OpenCode v2 keeps images on `errorToolUpdate`, and ACP ties no attachment to
  a status. (1.x had none on failure because its schema had none.)
* **AD6. The tool card is unchanged.** `toolText` still writes `[image]` for
  the block, so the card says where the image came from and existing tool-text
  tests stand.
* **AD7. Scope of blocks.** Only image blocks in tool content. Audio,
  `resource`, `resource_link` and every block in `agent_message_chunk`,
  `agent_thought_chunk` and `user_message_chunk` keep today's text mapping
  (option B's ground).
* **AD8. Every `acpagent` agent.** No Spec switch: grok and gobble get the
  mapping when their agents send image blocks.
* **AD9. The exemption.** The 0254 build adds an `acpagent-artifact` corpus
  case (provenance `input`, source OpenCode's `completedToolUpdate`), empties
  `corpus_test.go`'s `exempt` map and changes its count assertion to zero, so
  S6t then covers `artifact` like every other type and S6, S6v and S6r check
  its frames. 0251's MADR gets an amendment that marks AD59 and row S6x as
  superseded by this record. It is built after 0251 P4 commits and before
  0251 P16, and the 0254 builder writes that amendment (R2).
* **AD10. Docs.** `protocol-v1.md`'s Artifacts section says what produces the
  event now; the schema's `variant.artifact` description and the
  `TypeArtifact` comment say "an image block in an ACP tool call's content";
  0214's MADR D11 artifacts entry is annotated "restored by 0254"; the
  CHANGELOG records it.

### Consequences

* Good, because an image a tool reads or an MCP server returns (a browser
  screenshot, say) reaches the phone as a preview instead of `[image]`.
* Good, because 0251's S6t has no exemptions, and the schema's `artifact`
  variant is checked against a producer's frames like every other.
* Good, because the phone code that exists is exercised again, with no change
  to it.
* Neutral, because the 512 KiB inline bound is unchanged: a larger image (many
  screenshots) arrives as a metadata card marked "content unavailable". Raising
  it is bounded by the 1 MiB frame and is not proposed.
* Bad, because the history ring holds up to ~700 KB per artifact; retention
  already counts it (`retention.go:164-166`) and evicts by class.
* Bad, because the claim that 2.2.3 sends the block is source-read until P0's
  probe and the live pin (row A21) confirm it.

### Confirmation

* Every decided row of option A's state table passes its test, and each new
  test is seen failing on its plant on a scratch copy.
* `TestCorpusCoversEveryType` passes with an empty exemption map.
* `make wiregen-check-go`, `make check-records` and `make markdownlint-docs`
  pass; `make preflight` passes on a fleet host.
* The live pin passes on the macOS host against OpenCode `KnownGoodVersion`.

### State table, option A (chosen)

Status: `decided` (with the outcome and the test that pins it), `out of scope`
(with the reason), or `open`. Tests are new unless marked. Plants are run on a
scratch copy.

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| A1 | `tool_call_update` content holds one image block, `image/png`, valid base64, decoded size ≤ 512 KiB | after the `tool_call_update` event, one `artifact` event on the same session: `data` canonical, `bytes` = decoded size, `mime`, identity per AD2 | `TestToolImageBecomesArtifact` | remove the emit | decided |
| A2 | the initial `tool_call` carries an image block | as A1 | `TestToolCallImageBecomesArtifact` | map only `ToolCallUpdate` | decided |
| A3 | the same tool update arrives again with the same image | an `artifact` with the same identity (the phone replaces; its reducer test "a re-sent artifact replaces rather than duplicating" stands) | `TestResentToolImageKeepsIdentity` | number images by a session counter | decided |
| A4 | two image blocks in one content list, with a text block between | two artifacts, `#0` and `#1`, in order | `TestTwoToolImagesAreTwoArtifacts` | index by content position | decided |
| A5 | decoded size exactly 524288, and 524289 | the first carried; the second `truncated`, no data, `bytes` 0 | `TestToolImageInlineBound` | compare with `>=` | decided |
| A6 | non-canonical or malformed base64; empty `data` with no `uri` | `truncated`, metadata kept | `TestMalformedToolImageIsTruncated` | decode with the lenient decoder | decided |
| A7 | no `data`; `uri` is https, no userinfo, ≤ 2048 bytes | `url` set, not `truncated` | `TestToolImageHTTPSURIForwarded` | drop the URL branch | decided |
| A8 | no `data`; `uri` is `file:`, `http:`, `data:`, carries userinfo, or exceeds 2048 bytes | `truncated`, no `url`; `filename` is the base name only | `TestToolImageUnsafeURIIsTruncated` (table) | accept `http` | decided |
| A9 | both `data` and `uri` | `data` carried, `url` empty | `TestToolImageDataWinsOverURI` | prefer `uri` | decided |
| A10 | `mimeType` empty or not `image/*` | artifact with that `mime` (clipped); the phone shows a metadata card (existing phone test "a non-image renders a metadata card without a preview") | `TestToolImageMIMEIsCarriedAsGiven` | require `image/` | decided |
| A11 | `mimeType` over 128 bytes or `uri` base name over 256 bytes, multi-byte runes at the cut | clipped on a rune boundary | `TestArtifactMetadataIsClipped` | cut at the byte | decided |
| A12 | the tool update's status is `failed` | the image is still an artifact (AD5) | `TestFailedToolImageBecomesArtifact` | skip non-completed | decided |
| A13 | the tool card's text for an image block | still `[image]` (AD6) | `TestToolTextKeepsImagePlaceholder` | drop the placeholder | decided |
| A14 | `session/load` replays a completed tool update with an image | same identity as live; the event carries the replay flag tool events carry | `TestReplayedToolImageMatchesLiveIdentity` | key replay by a fresh id | decided |
| A15 | audio, `resource` or `resource_link` in tool content; any block in a message, thought or user chunk | no artifact; text mapping unchanged (AD7) | `TestOnlyToolImagesBecomeArtifacts` (table) | map `resource` | decided |
| A16 | the artifact event's fields | only those `variant.artifact` allows (no `tool_id`); the generated validator accepts it | `TestArtifactEventMatchesSchema` (runs `wire` validation on the emitted frame) | set `ToolID` | decided |
| A17 | an artifact at the inline bound, marshalled as an outbound frame | under `maxOutboundFrameBytes` (1 MiB) | `TestMaxArtifactFitsOutboundFrame` (`internal/ws`) | raise the bound to 1 MiB | decided |
| A18 | debug logging while an image update is handled | no log record contains the base64 payload | `TestArtifactPayloadNeverLogged` | log `Data` at debug | decided |
| A19 | the wire corpus | an `acpagent-artifact` case exists; `exempt` is empty; S6t fails if `artifact` has no frame | `TestCorpusCoversEveryType` (existing, amended), `TestCorpusMatchesProducers` (existing) | delete the case's `events.jsonl` | decided |
| A20 | 0251's schema checks on the new frames | S6, S6v and S6r pass; `--derive-required` may add `required` to `variant.artifact` | `TestCorpusAndGoldensValidate`, `TestCorpusRoundTrip`, `TestRequiredFromCorpus` (existing, `internal/wire/corpus_test.go:78, 94, 127`) | flip `bytes` to a string in a scratch corpus copy | decided |
| A21 | live OpenCode ~~`KnownGoodVersion`~~ v2.4.4, the release on every host (Amendment A), reads a committed 1×1 PNG with its `read` tool | an `artifact` with `mime` `image/png` whose `data` decodes to the fixture | `TestLiveV2ReadImageEmitsArtifact` (`live` tag, macOS host) | disable the mapping | decided (R3) |
| A22 | the phone | ~~no change~~ no hand-written phone change; the generated doc comment follows the schema (Amendment B); `artifact_render_test.dart` (existing) passes | `flutter test test/artifact_render_test.dart`; `make wiregen-check-dart` | none: existing tests, no new assertion | decided |
| A23 | grok and gobble | same mapping, no switch (AD8) | covered by A1 (no Spec) | none | decided |
| A24 | `protocol-v1.md`, the schema description, `TypeArtifact`'s comment, 0214 D11, CHANGELOG | say what produces the event (AD10); `TestEventTypesAreDocumented` (existing) passes | review; `make check-records`; `make markdownlint-docs` | none | decided |
| A25 | 0251's AD59 and S6x | superseded by this record through a 0251 amendment | `make check-records` | none | decided (R2) |
| A26 | kilo `FilePart`s and tool attachments | not mapped | — | — | out of scope: option D, a follow-up (R4) |
| A27 | codex `imageGeneration` / `imageView` | not mapped | — | — | out of scope: a follow-up (R4); `imageView` needs a host read the contract forbids |
| A28 | images over 512 KiB | metadata only (A5) | — | — | out of scope: raising the bound is its own decision, capped by the 1 MiB frame |
| A29 | OpenCode PDFs and other non-image files from tools | none reach ACP (`tool.ts:151-157` drops them) | — | — | out of scope: upstream drops them |

### State table, option B (rows added to A's; not chosen, R1)

Kept as the considered option's analysis. Nothing here is built.

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| B1 | an image block in `agent_message_chunk` | an artifact with `native_message_id` = the chunk's message id and `native_part_id` = id + `#img<n>`; no `[image]` in the assistant text; no identity when the chunk has no message id (appends) | `TestMessageImageBecomesArtifact` | keep the text | decided if B |
| B2 | an embedded `resource` with `blob` | an artifact with `data` (bounded as AD3), `mime` from the resource | `TestResourceBlobBecomesArtifact` | drop blobs | decided if B |
| B3 | an embedded `resource` with `text` | an artifact with the text base64-encoded as `data`, `mime` `text/plain` when absent | `TestResourceTextBecomesArtifact` | carry raw text | decided if B |
| B4 | a `resource_link` | https: `url`; any other scheme: `truncated` with the name; the text mapping keeps the name | `TestResourceLinkBecomesArtifact` | forward `file:` | decided if B |
| B5 | the same blocks in `agent_thought_chunk` and `user_message_chunk` | no artifact | `TestThoughtAndUserBlocksMakeNoArtifact` | map thoughts | decided if B |

### State table, option C (instead of A's; not chosen, R1)

Kept as the considered option's analysis. Nothing here is built.

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| C1 | `event.Types()` and the schema | no `artifact`; `semantics_gen.go` and `validate_gen.go` regenerated | `make wiregen-check-go`; `TestEventTypesAreDocumented` (existing) | leave the variant in the schema | decided if C |
| C2 | `event.Event` | no `Artifact` field, no `MaxArtifactInlineBytes`; `retention.go` counts no artifact bytes | build | none: the compiler | decided if C |
| C3 | S6t's exemptions | the `exempt` map and its count check are removed; every type must have a frame | `TestCorpusCoversEveryType` (amended) | re-add an exemption for `plan` | decided if C |
| C4 | `protocol-v1.md` | the Artifacts section and the list entry go | `TestEventTypesAreDocumented` | leave `artifact` in the list | decided if C |
| C5 | the phone receives an `artifact` event (an older daemon) | ignored by the reducer's default branch | `unknown event type is ignored` (new, in the reducer tests) | throw on unknown | decided if C |
| C6 | a cached transcript row of kind `artifact` | falls back to `system` with its text (the filename) | existing "an unknown cached kind falls back to system rather than throwing" | none | decided if C |
| C7 | `artifact_render_test.dart` | deleted; its two cache tests move to the cache test file | `flutter test` | none | decided if C |
| C8 | `chat_screen.dart`'s `url_launcher` import | removed with `openArtifactUrl`; the dependency stays for `device_flow_sheet.dart` | `flutter analyze` | none | decided if C |
| C9 | `testdata/wire-ops.json`, `testdata/wire-semantics-p1.json` | `artifact` entries removed (`wire-ops.json` cites `transcript_reducer.dart:224`) | `TestWireOpsCitationsHold`, `TestSemanticsFreezeMatchesSwitches` (existing, `internal/wire/semantics_test.go:183, 101`) | leave the `wire-ops.json` entry | decided if C |
| C10 | 0112 A3's artifact half; 0214 D11 | annotated: retired by this record | `make check-records` | none | decided if C |

## Pros and Cons of the Options

### A. Restore OpenCode's producer as ACP tool images, in `acpagent`

* Good, because it maps the one artifact path OpenCode v2 still has
  (`tool.ts:100-125`).
* Good, because the phone needs no change and its 17 artifact tests already
  pin the client side.
* Good, because the validation code is a port of reviewed 1.x code.
* Good, because it lifts S6t's exemption with a producer's frame.
* Neutral, because grok and gobble get it with no switch, whether or not
  their agents send images.
* Bad, because the 2.2.3 claim needs a live probe, and the live pin spends a
  prompt.
* Bad, because it must be sequenced around 0251's in-flight work.

### B. A, plus message images and ACP resources

* Good, because any ACP agent's files reach the phone, not only tool images.
* Bad, because no fleet agent is shown to send these blocks on the agent side:
  OpenCode sends them only when replaying the user's own prompt
  (`replay.ts:44-55`).
* Bad, because it changes assistant text for every ACP agent (no more
  `[image]` / `[resource]` inline) on no evidence.
* Bad, because five more rows to build and pin.

### C. Retire the type

* Good, because the wire loses a type with no producer and S6t loses its
  exemption.
* Bad, because it deletes a working, tested phone surface (~600 lines with
  tests) that A could feed today.
* Bad, because OpenCode's tool images stay `[image]`.
* Bad, because it touches the schema, `event.go` and the Dart model while
  0251 is generating them.
* Bad, because a later restore re-adds all of it.

### D. Restore on kilo

* Good, because kilo still sends 1.x-shaped `FilePart`s and attachments, and
  the deleted code fits them closely.
* Bad, because it leaves OpenCode, the provider 0112 A3 and the exemption name,
  without artifacts.
* Bad, because no kilo or `httpagent` non-test code sets `NativePartID`
  today (`httpagent/session.go:1124` sets only a user message's
  `NativeMessageID`), and AD2-style replay deduplication needs both.

## More Information

### Missing-cases review (the drafter's own pass, 2026-12-02)

Checked against option A, and closed in its table: re-sent and replayed
updates (A3, A14); ordinal stability (A4); the exact inline bound (A5);
malformed, empty and non-canonical data (A6); every URI scheme and userinfo
(A7, A8); both `data` and `uri` (A9); non-image and empty MIME (A10);
multi-byte truncation (A11); failed tools (A12); the tool card (A13); blocks
outside tool content (A15); schema conformance with
`additionalProperties: false` (A16); the 1 MiB frame (A17); logs (A18); the
corpus and validators (A19, A20); the pinned binary (A21); the phone (A22);
other ACP agents (A23); docs (A24); 0251's records (A25). Left out of scope
with reasons: kilo, codex, large images, non-image files (A26 to A29).
Concurrency and cancellation need no row: artifacts go through the same
`emit` (`session.go:1574`), from the same `SessionUpdate` call, right after
the tool event they ride with, so they inherit its ordering, its replay flag
(`prepareEvent`, `:1767-1777`) and its handling after a cancel. No row is open.
The four owner decisions below were ruled on 2026-12-02 (R1 to R4).

### Owner decisions as put (ruled 2026-12-02)

Each had three options, the recommended one first. The owner took the
recommended option each time; the rulings are rows R1 to R4 under Decision
Outcome.

* **Q1. Restore or retire.**
  1. *Option A, ACP tool images in `acpagent` (recommended).* Cost: one Go
     file (~150 lines, ported) and ~18 tests, one corpus case, one live pin, a
     0251 amendment; no phone change.
  2. *Option B.* Cost: A plus five rows, and assistant text changes for every
     ACP agent on no evidence.
  3. *Option C, retire.* Cost: ~15 files and ~600 lines removed across schema,
     Go, generated code, Dart and docs, beside 0251's generators; the feature is
     gone.
* **Q2. Order against 0251.**
  1. *After 0251's in-flight phase is committed, and before 0251 P16 moves
     `acpagent` to typed constructors; P0 re-grounds every cited line, and the
     0254 builder writes 0251's amendment (recommended).* Cost: waits for the
     0251 builder's current phase.
  2. *Fold it into 0251 as a phase.* Cost: grows an already long record, and
     contradicts the ruling's "separate record".
  3. *Build now, beside 0251's builder.* Cost: both edit
     `internal/wire/corpus_test.go`, `testdata/wire-corpus/` and the schema
     at once.
* **Q3. Proof against the pinned binary.**
  1. *A P0 probe on the macOS host with the free model, then the live pin A21
     (recommended).* Cost: two free-model prompts; one live-tagged test.
  2. *Source evidence only; the corpus case stays `input`.* Cost: nothing; the
     2.2.3 behaviour stays unproven.
  3. *The P0 probe only, no committed pin.* Cost: one prompt; a later OpenCode
     change goes unnoticed.
* **Q4. kilo and codex.**
  1. *Name both as follow-ups; no record now (recommended).* Cost: none; their
     images stay unmapped.
  2. *Open a kilo record now (port 1.x `artifact.go`, add native identity).*
     Cost: a second pair, and kilo's identity work.
  3. *Add kilo to this PLAN as a phase.* Cost: widens this record beyond the
     ruling's OpenCode question.

### Follow-ups, out of scope

The owner ruled (R4) that kilo and codex are follow-ups, each with its own
record when wanted.

* **A kilo artifact producer (A26).** kilo's engine still sends `FilePart`s and
  completed tools' `attachments` (kilocode's `tool/read.ts:336`,
  `tool/webfetch.ts:120`, `session/processor.ts:288`); Magic's kilo provider
  reads neither (`internal/provider/kilo/session.go:229-243, 490-493`). The
  deleted `f47b530d^:internal/provider/opencode/artifact.go` is the model, and
  kilo's events need a native part identity first.
* **codex `imageGeneration` as an artifact (A27).** The item carries a base64
  `result` and a `saved_path` (`codex-rs/protocol/src/items.rs:436-446`);
  Magic shows it as a tool row with no image
  (`internal/provider/codex/items.go:321-324`). `imageView` names a host path
  and would need the daemon to read a file, which `event.Artifact`'s contract
  rules out.
* A larger inline bound, or a fetch-by-reference design (A28).

### Amendment A, 2026-12-03: probe and pin against OpenCode 2.4.4 (PLAN Deviation 1)

P0 found no host with `KnownGoodVersion` 2.2.3 (this Mac v2.4.1, the Linux
host v2.3.2, the Windows laptop v2.4.3). The owner's answer, quoted exactly:
"i upgraded opencode across the hosts to v2.4.4. i also synched the local repo
in gitrepos. probe and pin against 2.4.4."

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| R5 | the release P0 probes and A21 pins | OpenCode v2.4.4, verified with `opencode --version` on all three hosts on 2026-12-03 (the two remote hosts through `run-on-host`) | A21 | as A21 | decided |
| R6 | `KnownGoodVersion` (`internal/provider/opencode/version.go:10`, 2.2.3) | unchanged. It names the release whose recording is `testdata/wire/2.2.3` (read by `acp_frames_test.go:55`), and seven offline test files in `internal/provider/opencode/` cite or embed 2.2.3 answers; a differing engine only logs a warning (`internal/provider/acpagent/version.go:41-55`). The live pin runs the `opencode` on `PATH` and requires only `v2.`, as every v2 live helper does (`live_v2_gates_test.go:120-126`), so it pins 2.4.4 without moving the constant. Moving it is a re-recording of its own | — | — | ~~decided (drafter); flagged to the owner~~ superseded by R8 (Amendment C) |

### Amendment B, 2026-12-03: the generated Dart doc comment (PLAN Deviation 2)

0251 P4 made `scripts/wiregen.py` emit each variant's `description` as a Dart
doc comment, so AD10's description change regenerates
`apps/mobile/lib/data/protocol/wire_gen.dart`. The owner's ruling, quoted
exactly: "Allow the generated doc-comment change; reword the row to 'no
hand-written phone change' (Recommended)". Option text: "Checked by the Dart
drift check; two-line amendment."

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| R7 | the phone tree after P1 | no hand-written phone change; the generated doc comment in `wire_gen.dart` follows the schema (A22 as reworded) | `make wiregen-check-dart` | none: the existing drift check | decided |

### Amendment C, 2026-12-03: the pin moves first; the source re-read at v2.4.4 (PLAN Deviation 3)

Two owner answers, quoted exactly. On R6: **"Move it under its own record
before 0254 continues"**. On the upstream checkout (PLAN Deviation 3): **"i
cloned the correct repo, check again"**. The checkout's origin is now
`anomalyco/opencode`, with tag `v2.4.4` at `5b84793fac`.

The image path, re-read there at `v2.4.4` (read-only, `git show`), is what
this MADR's Context cites, unchanged:

* `packages/cli/src/acp/tool.ts`: `completedToolUpdate` at `:100`, its images
  at `:111` and `content: [...primary, ...images]` at `:120`;
  `errorToolUpdate` at `:127`, `content: [...toolContent(…), …]` at `:143`;
  `toolContent` at `:151`, keeping only `data:image/*` at `:155`. The file is
  byte-identical between `v2.2.3` and `v2.4.4`.
* `packages/schema/src/session-message.ts:205`: assistant content is still
  text, reasoning or tool. `packages/schema/src/tool.ts:124, 131`: a tool's
  `FileContent` and `Content`.
* `packages/core/src/tool/plugin/read.ts:386` (the `read` tool's `data:` URI)
  and `packages/core/src/tool/mcp.ts:160` (an MCP tool's media).
* `packages/cli/src/acp/replay.ts:60`: replay emits no assistant file part.

The installed 2.4.4 binary's bundled code, read earlier with `strings`, agrees
(PLAN Deviation 3).

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| R8 | `KnownGoodVersion` | moves from 2.2.3 to 2.4.4 under [0255-MADR-re-pin-opencode-to-2.4.4.md](0255-MADR-re-pin-opencode-to-2.4.4.md); this record's P0 resumes only after that record's last phase commits | 0255's rows | — | decided (owner) |
| R9 | the 2.4.4 source evidence | the file:line list above; the bundle evidence kept | review | — | decided |

### Amendment D, 2026-12-03: two cases the code review found (PLAN Deviation 5)

The owner's rulings, quoted exactly with their option text:

1. "Record it as out of scope, with that reason (Recommended)". "No agent we drive does it; revisit if one
   does."
2. "Emit no artifact when the tool call has no id (Recommended)". "One row, a test and a deliberate break;
   the tool card still shows [image]."

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| A30 | a tool call or update whose id is empty, with an image block | no artifact; the tool event still carries `[image]` | `TestToolImageWithoutIDMakesNoArtifact` (new) | remove the empty-id guard | decided (owner) |
| A31 | a later update of one tool call with fewer image blocks than before | the earlier rows stay; nothing removes them | — | — | out of scope (owner): no agent Magic drives does it (OpenCode 2.4.4 sends images only on the completed or failed update); revisit if one does |
