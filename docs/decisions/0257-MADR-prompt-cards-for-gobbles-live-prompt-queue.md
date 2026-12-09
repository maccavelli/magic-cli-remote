---
status: accepted
date: 2026-12-08
decision-makers: Project Owner
consulted: "gobble-cli `docs/decisions/0086-MADR-live-prompt-queue-for-everything-that-asks-the-user.md` (accepted 2026-12-08; its AD7 R-M1 to R-M7, AD10 GA1 to GA9, AD2, AD3, AD11, BD10, BD11) and its PLAN, read-only at gobble-cli `9557a58`; gobble-cli `acpserver/question.go:14-145` (the eight options and `_meta.gobble` of a tool call's question), read-only; this repository at `eaeb0d65` (master), read-only; acp-go-sdk2 `v1.38.0` `types_gen.go` from the module cache; 0251, 0246, 0179 and 0249 of this repository, read where cited"
informed: "the cross-repository coordinator, which relayed the owner's words and gobble's record"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Prompt cards on the phone for gobble's live prompt queue, carried agent-neutrally

Plan: [0257-PLAN-prompt-cards-for-gobbles-live-prompt-queue.md](0257-PLAN-prompt-cards-for-gobbles-live-prompt-queue.md).

**Accepted 2026-12-08.** The owner's ruling, quoted exactly: "Accept; build P1 when free (Recommended)", after two record passes (the first
draft; Amendment A, which recorded the rulings of OQ1 to OQ6, R10, L10 and U26 and the missing-case review's rows)
and a delta confirmation that approved Amendment A with two fixes (L11's tests, X9's premise), applied. The decision
is the state table under Decision Outcome with Amendment A's rows: 128 rows, none open. The PLAN is approved; its P1
builds when the tree is free. Text below that reads "the record is `proposed`" or "stays `proposed`" is kept as
written then.

**Proposed 2026-12-08.** Four rows are open (OQ1 to OQ4, under More Information); the record stays `proposed` until
the owner rules them and accepts it. *(2026-12-08, Amendment A, at the end: the owner ruled OQ1 to OQ4, two new cases
(OQ5, OQ6) and three review findings; no row is open. Text above that the amendment changes is annotated in place;
where the two differ, the amendment holds. The path rows P1 to P12 are renamed Q1 to Q12, so they do not read as the
PLAN's phases. The record stays `proposed` until the owner accepts it.)*

## Context and Problem Statement

gobble now orders, batches and journals everything it asks a person, in one queue per root session
(gobble-cli `0086-MADR-live-prompt-queue-for-everything-that-asks-the-user.md`, accepted 2026-12-08). A client that
offers `clientCapabilities._meta.gobble.promptQueue` gets every waiting prompt at once, each a standard ACP request
carrying `_meta.gobble.prompt` (its id, kind, priority, order, seq, attempt, batching, title, tool call id, its asker's
`origin` and its `batch`). Decisions arrive as ACP elicitation forms; a minion's permissions and decisions surface
through its root, tagged with the minion. A client that does not offer gets one standard request at a time. gobble's
record names this repository's follow-up and its requirements (its AD7, R-M1 to R-M7). This record decides how
Magic offers the queue, how gobble's metadata reaches the phone without `acpagent` naming gobble, and how the phone
draws permissions and decisions as cards.

### The owner's words

Relayed by the coordinator, quoted exactly as gobble's 0086 Amendment A records them:

> for magic-cli-remote i want all possible additional functionality via the API, and enhanced prompt support on the
> phone app so it surfaces a chip in the UI with question(s) or permission ask(s) so the user can select their
> response from the options. if the user response is other, there should be a text input field on the bottom of the
> chip the user can type into, which will get sent back via session chat to gobble

Then:

> in the phone app, these would be a popup card with the 3 options presented and a select "button" to allow the user
> to choose which.

Later:

> optimizing the phone app to support cards for permissions and decisions prompts with multiple choice capabilities
> and for decisions the 4, other field, with a text input on the card that gets passed back to the session

And the owner's ruling on gobble's AD11, quoted with its label: **"Inside the answer, shown in chat (Recommended)"**:
the "Other…" text rides inside the answer (the form's `other` property), and the phone shows it in the transcript as
the user's reply. On time: "for both permissions prompts and decision questions, there should be no timeout applied,
they should pause work until the user selects." The coordinator's brief adds: no backward-compatibility engineering;
plain ACP agents keep today's UI.

### What gobble requires of this record (its AD7) and exposes (its AD10)

* **R-M1** offer `_meta.gobble.promptQueue` and read every member AD10 lists, outside the neutral package; **R-M2** a
  chip with each ask's options selectable, a batch as one chip with each ask; **R-M3** a permission as a card with the
  eight choices and an optional reason after a Reject; **R-M4** a decision as a popup card with the three options, the
  recommended first, a select button, and "Other…" with a text field at the bottom; **R-M5** the text sent in the
  answer and shown in the session chat as the user's words; **R-M6** no timeout on a gobble prompt; **R-M7** the asker,
  root or minion, by name, from `origin`.
* **GA1** `promptQueue` both ways, answered only when offered; **GA2** `_meta.gobble.prompt`'s item members; **GA3**
  `origin {session, depth, agent, description}`; **GA4** `batch {id, index, size}`; **GA5** a permission's
  `_meta.gobble` `title`, `saves`, `hides`, `rule`, `limit`; **GA6** a Reject's reason in the response's
  `_meta.gobble.feedback`; **GA7** a decision's "Other…" text in the form's `other` property; **GA8**
  `acpext.PromptQueueSchema()` and `acpext/testdata/prompt_order.vectors.json`; **GA9** every waiting prompt is sent.
* A decision form (gobble AD2, BD1): `choice`, a required string with `oneOf` of the three options and
  `{const: "other", title: "Other…"}`, its `default` the recommended option (always first); then `other`, an optional
  string. A tool call's permission offers up to eight options, ids `allow_once`, `allow_session`, `allow_project`,
  `allow_always`, `reject_once`, `reject_session`, `reject_project`, `reject_always` (gobble-cli
  `acpserver/question.go:17-30`, `:56-85`). gobble ships the members in `acpext/v0.8.0` or the next free minor tag
  (its D21).

### What this repository does today [observed at `eaeb0d65`]

* **Permissions.** `RequestPermission` (`internal/provider/acpagent/session.go:2642-2699`) gives each request a uuid,
  copies the options' id, name and kind, the tool title and a 400-rune detail, ignores the request's `_meta`, and
  waits in `awaitDecision` (`:2712-2806`), which arms `PermissionTimeout` when it is above zero (`:2752-2757`) and on
  expiry answers cancelled with a notice and `timed_out` (`:2784-2800`). The answer is an option id or cancelled; the
  response carries no `_meta` (`:2695-2698`). `RespondPermission` (`:1291-1314`) takes any option id. `Cancel`
  (`:1256-1289`) and `Close` (`:1451-1508`) answer every waiter cancelled; `Close` then sends `session/close`
  (`closeAgentSession`, `:1432-1449`).
* **Forms.** `CreateElicitation` (`internal/provider/acpagent/elicitation.go:41-117`) maps a session-scoped form to a
  `question_request`; a form carrying `_meta` is drawn, with a debug-logged decline (`:60-62`; `declineUpdate`,
  `session.go:2277-2297`). A `oneOf` string becomes a choice (`:220-224`), a plain string a text field (`:230-233`),
  `default` is kept (`:251-253`), the agent's property order is kept (`:168`). `awaitQuestion`
  (`internal/provider/acpagent/extensions.go:124-197`) arms the same `PermissionTimeout` (`:152-157`, `:180-193`).
* **gobble's Spec.** `internal/provider/gobble/gobble.go:43-49` (client capabilities, no `_meta`), `:64-105` (the
  Spec); `KnownGoodVersion` `0.12.0` (`:25`). `internal/provider/gobble/section.go:26` sets
  `PermissionTimeoutSeconds: 120`. `go.mod:15` pins `gobble-cli/acpext v0.6.0`; `go.mod:11` acp-go-sdk2 `v1.38.0`.
* **The neutrality test.** `TestNoProviderIsNamedInAcpagent` (`internal/provider/acpagent/neutral_test.go:16-57`)
  fails on `gobble` anywhere in `acpagent`'s Go files, comments and tests included. A Spec already reads vendor
  `_meta` through hooks: `MetaHandlers` (`internal/provider/acpagent/acpagent.go:211-215`), `InitializeMeta`
  (`:263-264`), and `ClientCapabilities` (`:222-227`), whose honesty check skips `_meta` (`:1472-1474`).
* **The wire.** `event.PermissionOption` (`internal/event/event.go:282-287`), `event.QuestionItem` (`:291-326`, with
  `custom`, `default`, `optional`), the permission and question fields of `event.Event` (`:701-720`), `TimedOut`
  (`:656-658`), `event.Capabilities` (`:549-584`); `protocol.PermissionRespondPayload` (`option_id`, `cancelled`) and
  `protocol.QuestionRespondPayload` (`internal/protocol/messages.go:1310-1316`, `:1345-1351`); `handlePermissionRespond`
  (`internal/ws/server.go:1733-1746`). The schema's variants: `variant.permission_request`
  (`schema/mcremote-wire.schema.json:6332`), `variant.permission_resolved` (`:6383`), `variant.question_request`
  (`:6468`), `variant.question_resolved` (`:6519`), each `additionalProperties: false`; `$id` ends in `/1` (`:7241`).
  `session.pending_asks` returns every live pending ask the device may see (`internal/session/manager.go:1928-1959`).
* **The phone.** One map per kind per session; `pendingPermission` and `pendingQuestion` are `.values.first`
  (`apps/mobile/lib/data/chat/chat_models.dart:730-743`). `chat_screen.dart` shows permissions first, one bottom sheet
  at a time (`_maybeShowPermission`, `:2319-2358`; `_showPermissionSheet`, `:1929`), then questions
  (`_maybeShowQuestion`, `:2166-2199`; `_showQuestionSheet`, `:2201-2295`, with Cancel and Decline). The reducer adds a
  system line per request (`transcript_reducer.dart:384-404`, `:426-446`) and clears every pending ask at a turn's end
  (`:489-496`). A permission notification has inline Allow and Deny (`notification_service.dart:254-331`).
* **The wire's rules.** A phone and a daemon whose schema hashes differ refuse each other at connect
  (`0251-MADR-an-optional-schema-standard-for-the-phone-wire.md`, AD117, AD125). Any phase that changes the schema in a
  way an older build cannot read raises `SchemaRev` in its own commit; a new optional property, def or type does not
  count; `python3 scripts/wiregen.py --check-rev <parent schema>` checks it (0251's PLAN, the dated rule after its
  phase table; built by `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md` P1).

## Decision Drivers

* The owner's words above, and gobble's R-M1 to R-M7.
* `acpagent` stays agent-neutral (`0208-MADR-make-the-provider-layer-agent-neutral.md` D2); only
  `internal/provider/gobble` imports acpext (`0179-MADR-gobble-native-acp-provider.md` D12 item 10).
* Every answer stays a standard ACP response (gobble's option A): Magic adds nothing gobble must parse but the reason's
  `_meta.gobble.feedback`.
* Plain ACP agents, and every other provider, keep today's frames and today's UI.
* No backward-compatibility engineering: the schema hash already pairs a phone with its daemon.
* Testable red first, with a plant per row, on the three hosts.

## Considered Options

The wire:

* **W-a. Agent-neutral fields, filled by Spec hooks.** New optional members on the existing events and requests; the
  gobble package reads `_meta.gobble.*` and returns neutral values; `acpagent` copies them.
* **W-b. Pass the vendor `_meta` through raw.** The events carry an `agent_meta` object; the phone reads gobble's
  members.
* **W-c. A gobble event family.** `gobble_prompt` events and `gobble_prompt.respond` requests from
  `internal/provider/gobble`, beside the permission and question flows.

The phone:

* **U-a. A chip and popup cards.** A chip above the composer holds the session's waiting prompts; each prompt is a
  popup card with selectable options and a Select button.
* **U-b. Today's bottom sheets, enriched.** The grid, the decision layout and the reason field inside today's sheets;
  no chip.
* **U-c. Cards inline in the transcript.** Each prompt is a card in the chat stream, answered in place.

## Decision Outcome

Chosen: "W-a" and "U-a", because W-a keeps `acpagent` neutral and the phone ignorant of gobble while carrying every
member gobble exposes, and U-a is the owner's chip and popup card. W-b moves gobble's parsing into the phone and past
the schema's validation; W-c duplicates the answer paths, the pending maps, `session.pending_asks` and the
notifications for one agent. U-b has no chip and no queue view; U-c scrolls a waiting card away under streaming text.

### The wire (W-a)

* **D1. `prompt` on `permission_request` and `question_request`.** A new optional object, `event.PromptInfo`:
  * `ask_id`: the agent's own id for the prompt, stable across its re-asks (at most 64 characters);
  * `kind`: `permission` or `decision` (an open enum);
  * `topic`: the agent's own word for what is asked, for an icon (open; gobble's `kind`: `permission`, `plan_exit`,
    `grant`, `consent`, `trust`, `question`);
  * `priority`: `urgent`, `high`, `normal` or `low` (an open enum), for a badge;
  * `rank`: an array of integers; a session's waiting prompts are presented in ascending `rank`, compared
    lexicographically, a shorter array before a longer one it prefixes, prompts with no `rank` after every ranked one,
    ties in arrival order;
  * `attempt`: 1, and one more each time the agent asks the same `ask_id` again;
  * `batch`: `{id, index, size}`, `index` below `size`, `size` 1 to 16;
  * `asker`: `{name, detail, depth, session}`: the asking agent's name (empty for the root), its description, its
    depth (0 the root, 1 or 2 a minion), its session id;
  * `full_title` (at most 2000 characters), `always_saves` (at most 16 patterns of at most 256 characters each),
    `hides_tool`, `rule` and `note` (each at most 512 characters): a permission's details.

  *(2026-12-08, Amendment A: `kind` and `priority` carry `x-mcr-open: true`, as 0251's agent-relayed enums do, row
  W11.)*
* **D2. `scope` on a permission option.** `event.PermissionOption` gains `scope`: `once`, `session`, `project` or
  `global` (an open enum), set by the hook (D7). *(2026-12-08, Amendment A: `x-mcr-open: true`, W11; the hook is
  D8's.)*
* **D3. A decision's layout on its choice field.** `event.QuestionItem` gains `recommended` (an option id),
  `other_option` (the option id that opens a free-text field) and `other_field` (the id of the item that text fills).
* **D4. A Reject's reason.** `permission_request` gains `reason_allowed` (true when the agent takes a reason with a
  reject); `permission.respond` gains `reason` (at most 2000 characters). A reason is refused `bad_payload` with an
  allow option, on a prompt without `reason_allowed`, or over its bound; whitespace alone is no reason.
  *(2026-12-08, Amendment A: the bound is the agent's, from the hook, in bytes, M17.)*
* **D5. The user's typed words in the transcript.** `permission_resolved` and `question_resolved` gain `reply_text`:
  the reason sent with a reject, or the text of a decision answered with its `other_option`. Never a `secret` field's
  value. It lives in history with the event (both are anchors), so every device and every replay shows it.
* **D6. The capability.** `event.Capabilities` gains `prompt_queue`, true when the session's agent answered the
  prompt-queue offer. The phone draws cards only for such a session.
* **D7. Option ids are checked.** `permission.respond` naming an option the request did not offer is refused
  `permission_failed` ("unknown option"), and the prompt stays pending, for every ACP agent.

### The daemon's mapping

* **D8. Neutral hooks in `acpagent`.** `Spec.PromptInfo`, given the request's `_meta` and what the request is (a
  permission with its option ids and title, or a form with its fields), returns the prompt's `event.PromptInfo`, the
  options' scopes, a decision's layout (choice field, other option, other field, recommended option), a title to show,
  and the `_meta` keys it consumed. `Spec.RejectReasonMeta`, given a reason, returns the response's `_meta`; its
  presence sets `reason_allowed`. `Spec.InitializeMeta` is also given the agent capabilities' `_meta`, and
  `InitializeInfo` gains `PromptQueue`, which sets D6. A Spec with none of these behaves as today. A consumed key is
  not declined; any other `_meta` key still is (debug log).
* **D9. gobble's Spec** (`internal/provider/gobble`, through acpext's types):
  * offers `_meta.gobble.promptQueue: true` in its client capabilities, and reads gobble's answer from
    `agentCapabilities._meta.gobble.promptQueue`; absent, false or malformed is no queue;
  * maps `_meta.gobble.prompt`: `id` to `ask_id`; `kind` `question` to `decision`, every other kind to `permission`,
    the word kept as `topic`; `priority` to `priority`; `rank` `[p, depth, order, seq]` with `p` 0 for `urgent` to 3
    for `low`, an unknown priority ranked `normal` (gobble's S7); `attempt`; `batch`; `origin` to `asker`. Each member
    is decoded on its own: a member that does not decode takes its default and is declined once
    (`prompt_meta.<member>`); a batch with `index >= size` or `size` outside 1 to 16 is dropped; depth is clamped to 0
    to 2, `order` and `seq` below 0 to 0, `attempt` below 1 to 1; strings are cut to D1's bounds with an ellipsis;
  * maps a tool call's `_meta.gobble` (GA5): `title` to `full_title`, `saves` to `always_saves`, `hides` to
    `hides_tool`, `rule` to `rule` as `<rule> (<from>)`, `limit`, `onceOnly` or `repeated` to `note`;
  * sets each option's `scope` from its id: `*_once` once, `*_session` session, `*_project` project, `*_always`
    global; an id it does not know gets none; *(2026-12-08, Amendment A: only on a prompt of `topic` `permission`
    without `_meta.gobble.repeated`; a repeated call's options get none and draw as a list, U27)*
  * *(2026-12-08, Amendment A, N10:)* uses `_meta.gobble.prompt`'s `title` as the subject only when the ACP request
    names none; does not carry its `toolCallId`, which repeats the request's own tool call id (`tool_id`);
  * marks a decision's layout only on gobble's shape: kind `question`, a required `oneOf` field holding the const
    `other`, and an optional plain-string field named `other`; `recommended` is the choice's `default`;
  * drops a minion title's leading `[<agent>]` and the space after it when `<agent>` is the asker's name (gobble's R48
    prefix), since the card names the asker;
  * answers a reason as `{"gobble": {"feedback": <reason>}}` on the permission response (GA6).

### The phone (U-a)

* **D10. The chip.** In a session with `prompt_queue`, while any prompt waits, a chip sits above the composer:
  "N prompts need you", one icon per waiting prompt by `kind` and `topic` (up to five, then "+k"), and the head
  prompt's asker. It replaces the "Waiting for …" line for that session. A tap opens the card of the head prompt.
  When a card opens on its own is OQ1. *(2026-12-08, Amendment A: the head card opens on its own, AR1; the chip
  groups its icons by batch, U26.)*
* **D11. The card.** A popup card over the chat, one prompt at a time: a header "Permission · i of N" or
  "Decision · i of N" (N the session's waiting prompts, in `rank` order), the asker ("Agent" for the root, else its
  name and description), a priority badge for `urgent` and `high`, an "Asked again" badge when `attempt` is 2 or more;
  then the subject (the title), the body (`full_title`, else today's detail), the options, and a Select button.
  Previous and Next move between waiting prompts and answer nothing. Closing the card (back, the close button, a tap
  outside) answers nothing: every prompt stays waiting, and the chip stays. Text from the agent is shown as plain
  text, never as Markdown or links. *(2026-12-08, Amendment A: the counter is "j of n" within the head prompt's
  batch, U26. A Details view of the diff or raw input, gobble's DD2, is out of scope, X9.)*
* **D12. A permission card.** When every option carries a `scope`, a grid of two rows (Allow, Reject) and four columns
  (Once, Session, Project, Everywhere), fixed cells; a cell the request does not offer is blank and disabled. Otherwise
  (gobble's `plan_exit`, `grant`, `consent`, `trust`, a repeated call's two options) a list of the options. Under the
  grid: "“Always” saves: <patterns>", the `hides_tool` note, the rule and the note. A tap selects a cell or row;
  Select answers it. An allow-always choice keeps today's confirmation dialog. A selected Reject, when
  `reason_allowed`, opens a "Why? (optional)" field at the card's bottom; its text goes as `reason`.
  *(2026-12-08, Amendment A: the confirmation is for every allow cell of kind `allow_always`, the Session, Project and
  Everywhere columns, its text naming the scope (U19); a reason typed and then left by choosing an allow is dropped
  (U24); the grid needs every option to carry a `scope`, which D9 sets only on an unrepeated tool call (U27).)*
* **D13. A decision card.** The three options as a single-choice list, the `recommended` one badged "Recommended" and
  selected when the card opens; then "Other…". Choosing "Other…" opens a text field at the card's bottom, focused, taking at
  most 2000 characters; Select stays disabled while that text is empty. Select sends `{<choice>: [<option>]}`, or
  `{<choice>: [<other_option>], <other_field>: [<text>]}`; text typed and then left behind by choosing another option
  is not sent. "Decline" is a secondary action when the form allows decline. A recommended option that is not first
  is badged where it is; options are never reordered.
* **D14. The user's words.** A `reply_text` is drawn as the user's own reply bubble, "You → <asker>", once per
  prompt, from a live event and from history alike.
* **D15. Order and arrivals.** The card shows the head of the session's waiting prompts by `rank`, permissions and
  decisions in one order. A prompt that arrives while a card is shown updates N and the chip, and never replaces the
  card. A prompt resolved elsewhere (another device, the agent's withdrawal, a turn's end) closes its card with
  "Answered on another device" or "Withdrawn: <title>", and the next waiting prompt's card shows. After an answer the
  next waiting prompt's card shows; after the last, the chip goes.
* **D16. Accessibility.** The card is a dialog labelled "<kind> i of N from <asker>"; options are a radio group with
  their selected state; grid cells carry the option's full name; focus goes to the card's title when it opens, then
  asker, title, body, options, field, Select; tap targets are at least 48 by 48 dp; at a text scale of 1.3 or more, or
  when the grid's cells do not fit the width, the grid becomes a list of the options; Allow and Reject differ by label
  and icon, not colour alone; an arrival is announced ("N prompts need you").
* **D17. Notifications.** As today, one per prompt; a minion's title names it ("Approval needed (<asker>): …"). Inline
  Allow answers the allow-once option chosen by kind, inline Deny the reject-once option, with no reason; a decision
  has no inline action. *(2026-12-08, Amendment A: Deny's reject-once rule holds in a `prompt_queue` session only;
  every other session's Deny is today's.)*

### Time and lifecycle

* **D18. No timeout for gobble.** `providers.gobble.permission_timeout_seconds` defaults to 0, and a non-zero value is
  refused at config load, naming the key and this record. No other provider changes. *(2026-12-08, Amendment A:
  superseded by AR5: a non-zero value is read as 0 with one start-up warning; the seed and the example configs drop
  the key.)*
* **D19. Lifecycle.** A phone Stop cancels the turn as today: Magic answers its waiters cancelled and sends
  `session/cancel`; every card closes. A user's close or delete answers cancelled and closes the session as today, so
  gobble settles those prompts cancelled and never re-asks them. When gobble dies, the phone sees each prompt
  resolved cancelled; after the session is loaded again, gobble re-asks its open prompts at the next prompt that runs
  its model, under new request ids and the same `ask_id` with `attempt` raised, which the card shows as "Asked again".
  A daemon shutdown is OQ3 *(2026-12-08, Amendment A: left open for gobble, AR3, L11)*. gobble's withdrawal of one prompt (`$/cancel_request`: its asker cancelled, a saved rule
  covering it, its root's grant) ends that request's context, which resolves it cancelled with no device id.
* **D20. The wire's revision.** Every change above is a new optional property, so `SchemaRev` does not rise and
  `--check-rev` passes; the schema hash changes, so the daemon and the phone of a release carry it together.
  *(2026-12-08, Amendment A: superseded by R10, P2 raises `SchemaRev` anyway, after 0246's P6; the release is 0251's
  last schema-changing one, AR6.)*

### State table

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| O1 | The owner's words on magic-cli-remote (quoted above) | This record: D1 to D20 | none (scope) | none | decided |
| O2 | The owner's AD11 ruling, "Inside the answer, shown in chat (Recommended)" | The text rides in the answer (D3, D4); shown as the user's reply (D5, D14) | as W5, U18 | as theirs | decided |
| O3 | The owner's time ruling (quoted above) | D18 | as T1, T2, L8 | as theirs | decided |
| O4 | No backward-compatibility engineering (the brief) | No flag, no dual path: the schema hash pairs phone and daemon (D20) | as W7, Q12 | as theirs | decided |
| O5 | Plain ACP agents keep today's UI (the brief) | Cards only with `prompt_queue` (D6, D10) | as Q2, Q3 | as theirs | decided |
| W1 | A gobble permission or form with `_meta.gobble.prompt` | Its event carries `prompt` (D1) | `TestPromptInfoHookFillsEvents` (new, `acpagent`, a `vendor.a` Spec); `TestWireSchemaMatchesGoTypes` (extended) | `RequestPermission` drops `prompt` from the event | decided |
| W2 | A tool call's eight options | Each carries its `scope` (D2, D9) | `TestGobbleOptionScopes` (new, `gobble`) | `allow_project` mapped to `session` | decided |
| W3 | gobble's decision form | `recommended`, `other_option`, `other_field` on the choice item (D3, D9) | `TestGobbleDecisionLayout` (new) | `other_field` set to the choice field's id | decided |
| W4 | A reject with a reason on a prompt with `reason_allowed` | The agent's response carries the hook's `_meta`; gobble's is `_meta.gobble.feedback` (D4, D9) | `TestRejectReasonReachesAgent` (new, `acpagent`); `TestGobbleRejectReasonMeta` (new) | the reason not passed to the response | decided |
| W5 | A reject with a reason, and a decision answered "Other…" with text | `reply_text` on the resolved event; none for any other answer (D5) | `TestReasonReplyText`, `TestDecisionReplyText` (new, `acpagent`) | `reply_text` filled from the choice field | decided |
| W6 | gobble's answer to the offer | `prompt_queue` true on `session_capabilities` (D6) | `TestGobblePromptQueueAnswerSetsCapability` (new) | the capability set from the offer, not the answer | decided |
| W7 | The schema after this record's phases | *(2026-12-08, Amendment A: superseded by R10.)* New optional properties only; `SchemaRev` unchanged; `--check-rev` exits 0; one release carries daemon and phone (D20) | the gate `python3 scripts/wiregen.py --check-rev <parent schema>` in each wire phase | `prompt` added to `variant.permission_request`'s `required`: the check fails | decided |
| W8 | Frames of every producer but gobble | Byte-identical: no `prompt`, `scope`, `reason_allowed` or `reply_text` | `TestCorpusMatchesProducers` (existing, the non-gobble corpora unchanged) | `acpagent` emits `prompt: {}` with no hook | decided |
| W9 | Oversized members (a 5000-rune title, 40 saved patterns, a 1000-rune description) | Cut to D1's bounds with an ellipsis | `TestGobblePromptInfoFromMeta/oversized` (new) | the cut removed | decided |
| N1 | `acpagent` after this record | Names no provider | `TestNoProviderIsNamedInAcpagent` (existing) | the string `_meta.gobble` in `acpagent/session.go` | decided |
| N2 | A Spec with no hooks | No `prompt`, no `reason_allowed`, `_meta` ignored as today (D8) | `TestNoPromptInfoWithoutHook` (new) | a default hook that reads `_meta.*.prompt` | decided |
| N3 | gobble's `initialize` | Its client capabilities carry `_meta.gobble.promptQueue: true`; no other Spec's do; the honesty check unchanged | `TestGobbleOffersPromptQueue` (new); `CheckClientCapabilities`'s tests (existing) | the offer dropped | decided |
| N4 | gobble's answer absent, false, or malformed (`"yes"`, an object) | No `prompt_queue`; that session keeps today's sheets | `TestGobblePromptQueueAnswerSetsCapability/absent`, `…/false`, `…/malformed` | a malformed answer taken as true | decided |
| N5 | A `_meta` key the hook consumed, beside another key | The consumed key is not declined; the other still is | `TestPromptMetaKeyNotDeclined` (new) | every `_meta` declined as before | decided |
| N6 | `rank` for gobble's order | `[p, depth, order, seq]` agrees with every pair of acpext's `prompt_order.vectors.json` | `TestGobbleRankAgreesWithAcpextVectors` (new) | the `seq` comparison reversed | decided |
| N7 | A minion's title `[reviewer] Run command` with asker `reviewer` | Shown as `Run command`; a prefix naming another agent is kept | `TestGobbleTitlePrefixStripped` (new) | the prefix kept | decided |
| N8 | Imports of acpext | Only `internal/provider/gobble` (0179 D12 item 10) | `TestOnlyThisPackageImportsAcpext` (`internal/provider/gobble/gobble_test.go:384`) | acpext imported in `acpagent` | decided |
| N9 | The fixtures recaptured from the queue release | Every `_meta.gobble.prompt` decodes strictly through acpext and encodes back to the same JSON (0179 D12 item 9) | `TestGobbleFixturePromptFramesDecode` (new) | an unknown member accepted | decided |
| M1 | No `_meta.gobble.prompt` on a request in a `prompt_queue` session | `prompt` with `kind` from the event type only, no `rank`: drawn as a card, after every ranked prompt | `TestGobblePromptInfoFromMeta/absent` | the request dropped | decided |
| M2 | A member of the wrong type (`order: "2"`, `origin: []`) | That member's default; the rest kept; one debug decline | `…/wrong_type` | the whole member discarded | decided |
| M3 | An unknown `priority` or `kind` | `priority` kept as sent, ranked `normal`; `kind` from the event type, the word kept as `topic` | `…/unknown_words` | an unknown priority ranked `urgent` | decided |
| M4 | `batch` with `index >= size`, or `size` 0 or 17 | No `batch` | `…/bad_batch` | the batch kept | decided |
| M5 | Depth 5 or -1, `order` or `seq` below 0, `attempt` 0 | Clamped as D9 says | `…/out_of_range` | a negative depth copied | decided |
| M6 | A form not of gobble's decision shape (no `other` const, or no `other` field, or `other` required) | No decision layout; drawn as a card listing today's fields | `TestGobbleDecisionLayout/other_shapes` | the layout set on any two-field form | decided |
| M7 | A decision whose recommended option is not first | Badged where it is; options in the order sent (D13) | `decision_card_test.dart` `recommended_not_first` (new) | the phone moves it first | decided |
| M8 | `reason` over 2000 characters | `bad_payload`; the prompt stays pending | `TestPermissionRespondReasonBounds` (new, `internal/ws`) | the bound at 20000 | decided |
| M9 | `reason` with an allow option | `bad_payload` "reason is only for a reject" | `TestReasonRefusedOnAllowOption` (new) | the reason sent with the allow | decided |
| M10 | `reason` on a prompt without `reason_allowed` | `bad_payload` | `TestReasonRefusedWithoutHook` (new) | the reason dropped silently | decided |
| M11 | `permission.respond` with an option the request did not offer | `permission_failed` "unknown option"; pending (D7) | `TestUnknownOptionIDRefused` (new, `acpagent`) | the id passed to the agent | decided |
| M12 | "Other…" chosen with empty text | The phone keeps Select disabled; the daemon, sent `other` with empty text by another client, passes it and sets no `reply_text` | `decision_card_test.dart` `other_empty_disabled`; `TestDecisionReplyText/empty` | Select enabled on empty text | decided |
| M13 | A reason or "Other…" text of whitespace only | No reason, no `reply_text` | `TestReasonReplyText/whitespace` | whitespace sent as the reason | decided |
| M14 | A choice answered with two values | Refused as today ("takes one answer"); pending | `TestElicitationRefusesABadAnswerAndKeepsTheForm` (`internal/provider/acpagent/elicitation_test.go:225`, a guard) | the first value taken | decided |
| M15 | Two waiting prompts with one `ask_id` (a re-ask while the old request is still held) | Both shown, each keyed by its own request id; answering one leaves the other | `prompt_queue_order_test.dart` `same_ask_id` (new) | prompts keyed by `ask_id` | decided |
| M16 | "Other…" text longer than 2000 characters | The field stops at 2000 characters (D13) | `decision_card_test.dart` `other_bound` (new) | no bound on the field | decided |
| Q1 | gobble answered the offer | Cards; one order across kinds by `rank` (D15) | `prompt_queue_order_test.dart` (new) | permissions drawn before decisions | decided |
| Q2 | gobble did not answer the offer (a release before the queue) | Today's sheets; still no timeout (D18) | `prompt_cards_gate_test.dart` (new, sheet case); N4's tests | cards without `prompt_queue` | decided |
| Q3 | grok, opencode and any plain ACP agent | Today's sheets and frames | W8's test; the existing sheet tests | as W8 | decided |
| Q4 | codex, kilo and the HTTP agents | Unchanged | the `internal/provider/codex`, `kilo` and `httpagent` suites (guards) | none: no code path changes | decided |
| Q5 | The phone offline while prompts wait | They wait (D18); on reconnect `session.pending_asks` returns them with `prompt`; the chip is rebuilt | `TestPendingAsksCarryPromptInfo` (new, `internal/session`); `prompt_card_flow_test.dart` `reconnect` | `PendingAsks` strips `prompt` | decided |
| Q6 | Through the relay | No change: the tunnel carries the frames opaquely | `internal/relay/e2e_test.go` (guards) | none: no relay code changes | decided |
| Q7 | Two phones; one answers | The other's card closes "Answered on another device"; N updates | `prompt_card_flow_test.dart` `other_device` | the card kept | decided |
| Q8 | Two phones answer the same prompt | The second gets `permission_failed`; it says "Already answered", not a failure | `…/already_answered` | the failure toast shown | decided |
| Q9 | A prompt in a session whose screen is not open | A notification as today; the chip and card on opening | `…/other_session` | the chip built only from events seen while the screen is open | decided |
| Q10 | `always_approve` set | Answered at once as today; no card | the auto-approve tests (guards) | none: unchanged path | decided |
| Q11 | A directed release with prompts waiting | Shown to its target only (`0256-MADR-send-a-directed-release-only-to-its-target.md`) | `TestPendingAsksFollowAudience` (existing) | none: a guard | decided |
| Q12 | A phone and a daemon on different schemas | `version_mismatch` at connect (0251 AD117) | `TestVersionMismatchRefused` (existing) | none: a guard | decided |
| U1 | Prompts waiting in a `prompt_queue` session | D10's chip | `prompt_chip_test.dart` (new) | the count of permissions only | decided |
| U2 | When a card opens without a tap | OQ1 *(2026-12-08, Amendment A: AR1.)* | as AR1 | as AR1 | decided |
| U3 | The order of waiting prompts | By `rank`, lexicographic; no `rank` last; ties by arrival (D1) | `prompt_queue_order_test.dart` | the comparison reversed | decided |
| U4 | Previous and Next | Move between waiting prompts; answer nothing (D11) | `prompt_card_flow_test.dart` `pager` | Next answers cancelled | decided |
| U5 | A prompt arrives while a card is shown | N and the chip update; the card stays (D15) | `…/arrival_while_shown` | the card replaced | decided |
| U6 | The shown prompt is resolved elsewhere or withdrawn | The card closes with D15's words; the next shows | `…/withdrawn_while_shown` | the card kept and Select sent | decided |
| U7 | An answer, and the last answer | The next waiting card; after the last, no chip | `…/advance` | the card closes with prompts left | decided |
| U8 | A tool call's permission, and one with some options absent | D12's grid; blank, disabled cells | `permission_card_test.dart` `grid`, `grid_partial` (new) | the cells packed left | decided |
| U9 | Options with no `scope` | A list (D12) | `…/list` | the grid drawn for them | decided |
| U10 | `always_saves`, `hides_tool`, `rule`, `note`, `full_title` | Drawn as D12 says | `…/details` | the saves line dropped | decided |
| U11 | Reject selected with `reason_allowed` | "Why? (optional)" at the bottom; its text sent as `reason`; empty sends none | `…/reject_reason` | the field shown for an allow | decided |
| U12 | A decision | D13's card, "Recommended" selected at open | `decision_card_test.dart` `layout` (new) | "Other…" listed first | decided |
| U13 | "Other…" chosen | A focused field at the bottom; Select sends both fields | `…/other_text` | the text sent under the choice field | decided |
| U14 | "Decline" | `declined` sent | `…/decline` | the decline sent as cancelled | decided |
| U15 | A minion's prompt | Its name and description; "Agent" for the root | `decision_card_test.dart` `asker`; *(2026-12-08, Amendment A: and `permission_card_test.dart` `asker`)* | a minion shown as "Agent" | decided |
| U16 | `attempt` 2 | "Asked again" | `…/asked_again` | the badge on attempt 1 | decided |
| U17 | `priority` `urgent` or `high` | A badge; none for `normal` or `low` | `…/priority_badge` | a badge for `normal` | decided |
| U18 | A `reply_text`, live and replayed | One user reply bubble per prompt (D14) | `prompt_reply_bubble_test.dart` (new) | a second bubble on replay | decided |
| U19 | An allow-always cell | Today's confirmation dialog first *(2026-12-08, Amendment A: every `allow_always` cell, Session, Project and Everywhere, the dialog naming the scope)* | `permission_card_test.dart` `always_confirm` | the dialog skipped | decided |
| U20 | The composer while prompts wait | Blocked as today; Stop still works | `permission_loop_test.dart` (existing) | none: unchanged | decided |
| U21 | Several alike permissions waiting | OQ2 *(2026-12-08, Amendment A: AR2.)* | as AR2 | as AR2 | decided |
| U22 | The card closed by back, its close button, or a tap outside | Nothing sent; every prompt waits; the chip stays (D11) | `prompt_card_flow_test.dart` `close_leaves_waiting` | close sends cancelled | decided |
| U23 | Agent text with Markdown or a link | Plain text (D11) | `…/plain_text` | the text drawn as Markdown | decided |
| A1 | Screen-reader labels | D16's labels and radio state | `prompt_card_a11y_test.dart` `semantics` (new) | a cell labelled "Session" only | decided |
| A2 | Focus on open | The title first, then D16's order | `…/focus_order` | focus on Select | decided |
| A3 | Tap targets | At least 48 by 48 dp | `…/tap_targets` (`androidTapTargetGuideline`) | 32 dp cells | decided |
| A4 | Text scale 2.0, and a narrow width | The grid becomes a list | `…/large_text`, `…/narrow` | the grid kept and clipped | decided |
| A5 | Allow against Reject | Label and icon differ; text contrast meets the guideline | `…/contrast` (`textContrastGuideline`) | the label removed, colour left | decided |
| A6 | An arrival | Announced, "N prompts need you" | `…/announce` | no announcement | decided |
| L1 | The phone's Stop with prompts waiting | Answered cancelled, `session/cancel` sent, every card closes (D19) | `TestCancelResolvesQueuedPrompts` (new, `acpagent`); `prompt_card_flow_test.dart` `stop` | the cards kept | decided |
| L2 | A user's close or delete | Answered cancelled, then `session/close`; no re-ask (D19) | `TestCloseUnblocksPendingPermission` (`session_test.go:130`), `TestCloseSendsSessionClose` and `TestCloseClosesAPendingPermissionCard` (`lifecycle_test.go:131`, `:222`), guards | none: unchanged | decided |
| L3 | gobble dies with prompts open, then a load and a prompt | Resolved cancelled on the phone; re-asked with the same `ask_id` and `attempt` 2 (D19) | `TestGobbleReaskCarriesAttempt` (new, `gobble`, on `acptest`) | `attempt` dropped | decided |
| L4 | A daemon shutdown or restart with gobble prompts open | OQ3 *(2026-12-08, Amendment A: AR3, L11.)* | as AR3 | as AR3 | decided |
| L5 | gobble withdraws one prompt | Resolved cancelled, no device id; its card closes (D19, U6) | `TestWithdrawnPromptResolvesCancelled` (new) | the withdrawal ignored | decided |
| L6 | The phone's answer fails (socket lost, an error) | The prompt stays pending; its card returns on reconnect | `prompt_card_flow_test.dart` `respond_failed` | the prompt cleared before success | decided |
| L7 | `turn_complete` or `error` | Pending prompts cleared on the phone as today | `apps/mobile/test/transcript_reducer_test.dart` (guards) | none: unchanged | decided |
| L8 | A gobble prompt left 24 hours | Still pending and answerable; no `timed_out` | `TestGobblePromptWaitsWithoutTimeout` (new, a fake clock) | a 120 s timer armed | decided |
| L9 | A cold start with a cached transcript holding pending prompts | Only those `session.pending_asks` returns are shown | `prompt_card_flow_test.dart` `cold_start` | the cached prompts shown | decided |
| T1 | gobble's default | `permission_timeout_seconds` 0 (D18) | `TestGobbleDefaultWaitsForever` (new) | the default 120 | decided |
| T2 | A non-zero `providers.gobble.permission_timeout_seconds` | *(2026-12-08, Amendment A: superseded by AR5.)* Config load refused, naming the key and this record | `TestGobbleSectionRefusesPermissionTimeout` (new) | the value accepted | decided |
| T3 | Every other provider's timeout | Unchanged | their section tests (guards) | none | decided |
| NT1 | A notification for a gobble prompt | D17 | `prompt_notification_test.dart` (new) | inline Allow mapped to an allow-always option; *(2026-12-08, Amendment A: inline Deny mapped to `reject_always`)* | decided |
| R1 | 0251's rule for `SchemaRev` | Applied as W7 | as W7 | as W7 | decided |
| R2 | Where this record's phases sit against 0251's remaining phases and 0246 | OQ4 *(2026-12-08, Amendment A: AR4.)* | none: an entry gate | none | decided |
| R3 | 0246's P4 adds sign-in hooks to the same Spec and `acpagent` | Separate fields; whichever phase lands second re-grounds the other's lines | none: an entry gate | none | decided |
| R4 | 0179 D13: an acpext bump | `v0.6.0` to the queue's tag, fixtures recaptured from the gobble release that carries the queue, `KnownGoodVersion` raised to it | as N9 | as N9 | decided |
| R5 | 0179 D14 gate 3 | That release pins this repository's acp-go-sdk2 tag | none: an entry gate | none | decided |
| R6 | 0249 R8: adopting new acpext members is a record of its own | This record, for the prompt members | none | none | decided |
| R7 | `0191-MADR-answer-agent-elicitation-forms-on-the-phone.md` D2 and D4 | `QuestionItem` gains three optional members; other agents' forms unchanged | as W3, W8 | as theirs | decided |
| R8 | A signed permission receipt (`0077-MADR-signed-receipts-permission-handoffs.md`) | Attests the option, never the reason | `TestReceiptOmitsReason` (new, `internal/session`) | the reason put in the Statement | decided |
| R9 | The release carrying this record's schema, once 0251's P10 is built | *(2026-12-08, Amendment A: restated by AR6: one set-aside in all, shared with 0251's last.)* Each session's `history.json` of the old hash is set aside on first load and its transcript starts empty (0251 AD118, case SD); nothing of this record's changes that | 0251's case SD tests (guards) | none: 0251's rule | decided |
| X1 | gobble's spec mode (its I16, BD12) | Out of scope: Magic advertises no `subagents` capability, so gobble never uses it here | none | none | out of scope |
| X2 | gobble's "Other… (reply in chat)" for a client without forms (its BD8, DD1) | Out of scope: Magic advertises `elicitation.form` | none | none | out of scope |
| X3 | Cards for agents without the prompt queue | Out of scope: O5 | none | none | out of scope |
| X4 | Re-ranking or re-prioritising from the phone | Out of scope: gobble offers no client re-rank (its Q4, QR1) | none | none | out of scope |
| X5 | Sign-in elicitations | Out of scope: 0246 | none | none | out of scope |
| X6 | Validating frames against `acpext.PromptQueueSchema()` | Out of scope: it needs a JSON Schema library, a new dependency; N9's strict decode holds the shape | none | none | out of scope |
| X7 | gobble's `batching` member | Not carried: `batch` already groups what the phone draws | none | none | out of scope |
| X8 | A prompt answered on a CLI while shown on the phone | Unreachable: gobble's session writer lock refuses a second gobble process on the session, and Magic has no host-side client that answers | none | none | out of scope |

Rows: 110. Decided 98; out of scope 8 (X1 to X8); open 4: U2, U21, L4 and R2, which point at OQ1 to OQ4. The
record is `proposed`. *(2026-12-08, Amendment A: recounted at its end; none open.)* Rows W9, N7, M7, M12, M13, M15, M16, Q9, U22, U23, A4's narrow case, L6, L9, R8, R9 and X8 were
added by the review's question "which case is missing?", asked twice (More Information).

### Consequences

* Good, because every member gobble exposes reaches the phone, through fields any agent may fill.
* Good, because the phone shows the agent's order, the asker, and the user's typed words, and waits as long as gobble.
* Good, because every other provider's frames and UI are unchanged.
* Neutral, because a session with the queue and one without draw prompts differently.
* Bad, because the schema hash changes, so this needs a phone and daemon release together, and, once 0251's P10 is
  built, that release sets aside every session's older `history.json` (R9).
* Bad, because two Spec hooks and an `InitializeMeta` signature change widen `acpagent`'s surface.

### Confirmation

The PLAN's phases: every decided row's test red at its base or from its plant; every plant caught by its own row's
test; `--check-rev`, `wiregen-check-go` and `wiregen-check-dart` passing; the three full gates and Flutter;
`code-reviewer` within two passes; the owner's live run on a phone (the PLAN's P4).

## Pros and Cons of the Options

### W-a. Agent-neutral fields, filled by Spec hooks

* Good, because `acpagent` and the phone stay neutral, and the schema validates every member.
* Good, because any agent can fill the same fields.
* Bad, because the members are renamed once, in the gobble package.

### W-b. Pass the vendor `_meta` through raw

* Good, because no mapping.
* Bad, because the phone parses gobble's members, which the schema cannot validate.
* Bad, because a gobble change becomes a phone change.

### W-c. A gobble event family

* Good, because the shape is gobble's exactly.
* Bad, because the answer paths, pending maps, `session.pending_asks`, receipts and notifications are duplicated.

### U-a. A chip and popup cards

* Good, because it is the owner's chip and popup card, and holds the whole queue in view.
* Bad, because a closed-but-waiting state is new to the phone.

### U-b. Today's sheets, enriched

* Good, because the least new UI.
* Bad, because no chip and no queue view; the owner asked for both.

### U-c. Cards inline in the transcript

* Good, because the prompt sits in the conversation's context.
* Bad, because the card scrolls away under streaming text, and a batch is spread over the transcript.

## More Information

### Open cases

*(2026-12-08, Amendment A: all four ruled, each its recommended option, rows AR1 to AR4; the options below are
history.)*

Each: three options, the recommended first, each with its cost.

* **OQ1. When a card opens without a tap (U2).**
  1. *(Recommended)* Auto-open the head card when the chat is in front and no card is open; closing leaves all waiting. Cost: a popup interrupts reading.
  2. Chip only; a card opens on a tap. Cost: a prompt can sit unseen while the agent waits.
  3. No popup: cards inline in the transcript, answered in place. Cost: cards scroll away; a batch is spread out.
* **OQ2. "Approve all K once" (U21).**
  1. *(Recommended)* As gobble's CLI (its BD9): two or more waiting with the same tool and `always_saves` get "Approve all K once", each answered allow-once. Cost: one more control and its rule.
  2. Alike by tool name alone. Cost: one tap approves different commands of one tool.
  3. No such control. Cost: K taps for K alike prompts.
* **OQ3. A daemon shutdown or restart with gobble prompts open (L4).**
  1. *(Recommended)* At shutdown only, end a queue session's connection without answering its prompts or sending `session/close`, so gobble keeps them open and re-asks after a load. Cost: a second teardown path; 0179 A3's close wait is skipped there.
  2. Today's teardown everywhere: answered cancelled, then `session/close`. Cost: gobble's durability never spans a daemon restart.
  3. Option 2, plus a notice after restart listing what was asked and lost. Cost: the user re-asks by hand.
* **OQ4. Where the build sits against 0251's remaining phases and 0246 (R2).**
  1. *(Recommended)* P1 (no timeout, no schema) as soon as approved; P2 onward once 0251's PLAN is complete, serialised with 0246's P2 to P7 phase by phase. Cost: the cards wait for 0251's sixteen phases.
  2. Everything once 0251's PLAN is complete. Cost: gobble prompts keep timing out at 120 s until then.
  3. Everything right after 0251's P9r, ahead of its P10 to P25. Cost: 0251's P17 and P20 re-ground over these fields; 0246 waits longer.

### Which case is missing?

Asked of the first draft. Found and added: oversized members (W9); a minion's title prefix duplicating the asker
(N7); a recommended option not first (M7); "Other…" with empty text, and whitespace (M12, M13); a prompt in a
session whose screen is closed (Q9); what closing a card means (U22); agent text styled as UI (U23); a narrow screen
(A4); a failed answer (L6); a cold start's cached pending prompts (L9); the receipt and the reason (R8); the history a
schema change sets aside under 0251's case SD (R9); and the CLI case, unreachable (X8). Asked again of the second
draft: a re-ask whose old request is still held (M15), and the bound on the "Other…" text (M16). Also checked and found held by rows already: a directed release (Q11), a schema mismatch
(Q12), a turn's end (L7), auto-approval (Q10), a re-sent request of the same id (the reducer adopts it, today's
behaviour), and more than sixteen waiting prompts (several batches; N counts all).

### Records this changes

* **0251** (`0251-MADR-an-optional-schema-standard-for-the-phone-wire.md`): its `SchemaRev` rule is applied (W7); its
  remaining phases and this record's order are OQ4. If this record lands before 0251's P17, the new members join
  `event.go` by hand and P17 generates them; after, the schema alone changes. The corpus and payload fixtures are
  rewritten by the commands AGENTS.md names.
* **0246** (`0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`): shares the gobble
  Spec, `acpagent/elicitation.go` and the schema (R3); its P1's `--check-rev` is an entry gate; its P6 raises
  `SchemaRev`, this record does not. *(2026-12-08, Amendment A: this record's P2 raises it too, after 0246's P6,
  R10.)*
* **0179** (`0179-MADR-gobble-native-acp-provider.md`): D13's bump and recapture (R4), D14 gate 3 (R5), D12 item 9
  extended (N9). D15 lists gobble's native surface as its own record; the prompt queue is that surface's first part.
* **0249** (`0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md`): R8's "a record of its own" for
  new acpext members (R6); its capture driver records the new fixtures.
* **0191** and **0077**: R7, R8. `0101-MADR-android-agent-alert-delivery.md` (under `apps/mobile/docs/decisions/`):
  its timed-out notice never fires for gobble (L8).

### Evidence index

| Claim | Source |
| --- | --- |
| gobble's requirements and members | gobble-cli `9557a58` `docs/decisions/0086-MADR-live-prompt-queue-for-everything-that-asks-the-user.md`: D21, AD2, AD3, AD7, AD10, AD11, AD12, BD1, BD6, BD7, BD10, BD11, BD12, rows GA1 to GA9 |
| gobble's options and `_meta.gobble` | gobble-cli `acpserver/question.go:14-30`, `:56-85`, `:91-145` |
| Permissions | `internal/provider/acpagent/session.go:1256-1314`, `:1432-1508`, `:2642-2806` |
| Forms | `internal/provider/acpagent/elicitation.go:41-117`, `:168`, `:220-233`, `:251-253`; `extensions.go:124-197` |
| Hooks and honesty | `internal/provider/acpagent/acpagent.go:211-227`, `:263-264`, `:1472-1474`; `neutral_test.go:16-57` |
| gobble's Spec | `internal/provider/gobble/gobble.go:25`, `:43-49`, `:64-105`; `section.go:26`; `go.mod:11`, `:15` |
| The wire | `internal/event/event.go:282-326`, `:549-584`, `:656-658`, `:701-720`; `internal/protocol/messages.go:1310-1316`, `:1345-1351`; `internal/ws/server.go:1733-1746`; `internal/session/manager.go:1928-1959`; `schema/mcremote-wire.schema.json:6332`, `:6383`, `:6468`, `:6519`, `:7241` |
| The phone | `apps/mobile/lib/data/chat/chat_models.dart:730-743`; `apps/mobile/lib/features/chat/chat_screen.dart:1929`, `:2166-2358`; `apps/mobile/lib/data/chat/transcript_reducer.dart:384-446`, `:489-496`; `apps/mobile/lib/data/notifications/notification_service.dart:254-331` |
| The SDK's `_meta` members | acp-go-sdk2 `v1.38.0` `types_gen.go`: `AgentCapabilities.Meta` (`:77`), `ClientCapabilities.Meta` (`:1638`), `RequestPermissionRequest.Meta` (`:12594`), `RequestPermissionResponse.Meta` (`:12671`) |
| The rev rule | `0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md`, the dated rule after its phase table |

## Amendment A, 2026-12-08 (record pass 2): the owner's rulings and the missing-case review

**Why.** A missing-case review of the first pass found two blockers (OQ5: T2 would stop every existing daemon; OQ6:
R9's set-aside of history is avoidable) and further cases; the owner ruled OQ1 to OQ6 and three findings on
2026-12-08, relayed by the coordinator. Text above that this amendment changes is annotated in place; where the two
differ, this amendment holds. The path rows P1 to P12 are renamed Q1 to Q12 (no other change to them). The record
stays `proposed` until the owner accepts it.

### The owner's rulings

AskUserQuestion, 2026-12-08, each label quoted exactly.

| Ruled | Label | Decides |
| --- | --- | --- |
| OQ1 | **"Auto-open the head card (Recommended)"** | AR1; U2 |
| OQ2 | **"Same rule as gobble's CLI (Recommended)"** | AR2; U21 |
| OQ3 | **"Leave them open at shutdown (Recommended)"** | AR3; L4 |
| OQ4 | **"P1 now; rest after 0251 (Recommended)"** | AR4; R2 |
| OQ5 | **"Accept it, treat as 0, warn (Recommended)"** | AR5; supersedes T2 and D18's refusal |
| OQ6 | **"Same release as 0251's last (Recommended)"** | AR6; restates R9 |
| R10 | **"Raise the rev anyway (Recommended)"** | R10; supersedes W7 and D20's "does not rise" |
| L10 | **"Pause while any ask waits (Recommended)"** | L10 |
| U26 | **"'j of n' + grouped chip (Recommended)"** | U26; amends D10's icons and D11's counter |

### New and restated rows

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| AR1 | OQ1: when a card opens without a tap | "Auto-open the head card (Recommended)": the head card opens on its own when the chat screen is in front and no card is open; closing it leaves every prompt waiting; a tap on the chip reopens it | `prompt_card_flow_test.dart` `auto_open`, `no_auto_open_over_open_card` | the card opened only on a tap | decided |
| AR2 | OQ2: several alike permissions waiting | "Same rule as gobble's CLI (Recommended)": two or more waiting with the same tool and the same `always_saves` patterns add "Approve all K once", which answers each with its allow-once option, one `permission.respond` each | `permission_card_test.dart` `approve_all_alike`, `not_alike`, `one_alone` | alike by tool name alone | decided |
| AR3 | OQ3: a daemon shutdown or restart with prompts open in a `prompt_queue` session | "Leave them open at shutdown (Recommended)": at shutdown only, the session's connection ends without answering its prompts and without `session/close`, so gobble keeps them open and re-asks after a load; 0179 A3's close wait is skipped on that path; a user's close or delete stays L2's; a session without the queue closes as today | `TestShutdownLeavesQueuedPromptsOpen` (new, `acpagent`, a `vendor.a` Spec: no answer and no `session/close` reach the agent; a session without the queue gets both) | `session/close` sent at shutdown | decided |
| AR4 | OQ4: where the build sits | "P1 now; rest after 0251 (Recommended)": P1 once approved; P2 onward once 0251's PLAN is complete, serialised with 0246's P2 to P7 one phase at a time | none: the PLAN's gates G5, G8 | none | decided |
| AR5 | OQ5: the setup seed writes `providers.gobble.permission_timeout_seconds: 120` (`internal/cli/service/defaults_mcremote.yaml:73`), so T2's refusal would stop every existing daemon | "Accept it, treat as 0, warn (Recommended)": for gobble any value of the key, from the file or the environment, is read as 0, with one warning at start naming the key and this record; the key leaves the seed and the example configs | `TestGobbleTimeoutReadAsZeroWithOneWarning` (new, `gobble`; file and environment cases, two sessions, one warning); `TestSeedHasNoGobbleTimeout` (new, `internal/cli/service`) | the value honoured; a warning per session | decided |
| AR6 | OQ6: R9's set-aside of history is avoidable | "Same release as 0251's last (Recommended)": P2 and P3 ship in the same release as 0251's last schema-changing phase, so each session's history is set aside once in all, not twice | none: the PLAN's release gate G7 | none | decided |
| R10 | Whether P2 raises `SchemaRev` | "Raise the rev anyway (Recommended)": P2 raises `SchemaRev` in its own commit, after 0246's P6 raises it, so a refusal between an older and a newer build names the side to update (0251 AD125) | `TestPromptQueueRaisedSchemaRev` (new, `internal/wire`, against the parent commit's rev); E5's `--check-rev` | the rev left unchanged | decided |
| L10 | A turn that waits on a permission or a question | "Pause while any ask waits (Recommended)": the stall watchdog (`internal/provider/acpagent/session.go:888-921`) sends no "Still waiting" notice while any permission or question of the session is pending, for every ACP agent; quiet time counts again from the last answer | `TestStallWatchPausesWhileAskPending` (new, `acpagent`: a permission pending for three thresholds, no notice; after its answer, a notice only after a full threshold) | the watchdog ignores pending asks | decided |
| U26 | The counter and the chip when prompts come in batches | "'j of n' + grouped chip (Recommended)": the card's counter is "j of n" within the head prompt's batch (n its members still waiting, j its place by `rank`; a prompt with no batch is "1 of 1"); the chip shows one group of icons per batch, and the total | `prompt_card_flow_test.dart` `batch_counter`; `prompt_chip_test.dart` `grouped` | the counter over every waiting prompt; the chip flat | decided |
| U24 | "Why?" typed, then an Allow cell picked | The reason is dropped and the allow sent alone, as D13 drops "Other…" text left behind | `permission_card_test.dart` `reason_dropped_on_allow` | the reason sent with the allow | decided |
| U25 | An "always" answer covers other waiting prompts | gobble withdraws them (its BD5); each card closes as U6 says; a late Select on one shows "Already answered" | `prompt_card_flow_test.dart` `swept_after_always` | the late Select shows a failure | decided |
| U27 | A repeated call's options, and any `topic` but `permission` | A list, never the grid: D9 sets no `scope` on them | `permission_card_test.dart` `repeated_list`; `TestGobbleOptionScopes/repeated` | the grid drawn for a repeated call | decided |
| Q13 | A phone that attaches after the session was created | It learns `prompt_queue` from `session_capabilities` (`internal/event/event.go:75-79`) as delivered to it, and draws cards | `TestSessionCapabilitiesReachLateDevice` (new, `internal/ws`); `prompt_card_flow_test.dart` `late_attach` | `prompt_queue` sent only live at create | decided |
| M17 | The bounds of a reason and of "Other…" text | P0 reads gobble's bounds: a reason's 2048 bytes (gobble-cli `acpserver/rules.go:53`, cut at `question.go:187`) and the "Other…" text's; the hook supplies them; the wire carries them (`reason_max_bytes` on `permission_request`, `max_bytes` on the text item, both optional); the phone's fields stop there and the daemon refuses more (`bad_payload`), so `reply_text` never shows text the model did not get; for gobble this replaces D4's, M8's and M16's 2000 characters | `TestGobbleBoundsFromHook` (new); `permission_card_test.dart` `reason_bytes`; `decision_card_test.dart` `other_bytes` | the 2000-character bound kept: a 2000-character CJK reason, 6000 bytes, accepted and cut by gobble | decided |
| N10 | `_meta.gobble.prompt`'s `title` and `toolCallId` (GA2) | `title` is the subject only when the ACP request names none; `toolCallId` is not carried, repeating `tool_id` (D9) | `TestGobblePromptTitleFallback` (new) | the title ignored when the request names none | decided |
| W11 | The new enums | `kind`, `priority` and `scope` carry `x-mcr-open: true` | `TestOpenEnumsAreAgentRelayed` (0251's S7, extended) | `scope` left closed | decided |
| L11 | Found by this amendment's question: the phone and history after AR3's shutdown | Each open prompt is still resolved on the wire, `cancelled` with no device id, though gobble is not answered, so no replay shows a pending prompt that can never be answered | `TestShutdownResolvesPromptsOnTheWire` (new, `acpagent`: the resolved event is emitted, and no permission or elicitation response reaches the agent); `TestShutdownSavesResolvedPrompts` (new, `internal/session`: the resolved event is in `history.json` before the daemon exits) | no resolved event at shutdown; and, separately, the waiter answered cancelled to the agent | decided |
| X9 | A Details view of the diff or raw input on the card (gobble's DD2) | Out of scope: neither is on the wire today, and the tool call's own card in the transcript shows its content; a follow-up record. *(Premise unverified: the PLAN's P0 confirms from the recaptured fixture that gobble sends the tool call's diff before it asks; if it does not, an edit permission shows only the path, and P0 stops with that as a missing row for the owner.)* | none: P0's check | none | out of scope |

Rows annotated in place: U2, U21, L4 and R2 (decided by AR1 to AR4); T2 (superseded by AR5); W7 (superseded by R10);
R9 (restated by AR6); N8, M14, Q4, Q6, L2 and L7 (their guard tests named); U15 (a second test); U19 (the scopes
that confirm); NT1 (a Deny plant). Decisions annotated in place: D1, D2, D4, D9, D10, D11, D12, D17, D18, D19, D20.

### Which case is missing? (on this amendment's changes only)

Found and added: the wire and history after AR3's shutdown (L11). Checked and held: AR5's key set through the
environment (in AR5's test); a hotfix release between 0251's last phase and P3 (barred by G7); an "Approve all" tap
racing a withdrawal of one of the K (each answer independent; U25 and Q8 hold the late one); a prompt with no batch
under U26 ("1 of 1"); AR3 against an idle restart (`RestartSessionsWhenIdle` restarts only idle sessions, which hold
no prompt); L10 for agents other than gobble (the same pause; their asks wait under their own timeouts).

Rows after this amendment: 128. Decided 119, two of them superseded and kept for history (T2, W7); out of scope 9
(X1 to X9); open 0. The record stays `proposed` until the owner accepts it.

### Further evidence

| Claim | Source |
| --- | --- |
| AR5 | `internal/cli/service/defaults_mcremote.yaml:71-73` |
| L10 | `internal/provider/acpagent/session.go:888-921` |
| Q13 | `internal/event/event.go:75-79` |
| M17 | gobble-cli `acpserver/rules.go:52-53`; `acpserver/question.go:187`; `acpserver/grants.go:140` |
| N8's guard | `internal/provider/gobble/gobble_test.go:384` |
| M14's and L2's guards | `internal/provider/acpagent/elicitation_test.go:225`; `session_test.go:130`; `lifecycle_test.go:131`, `:222` |

## Amendment B, 2026-12-08 (P0): X9 superseded, and L8's clock seam

**Why.** P0's premise check (Amendment A, X9) found that gobble sends no diff before it asks. gobble's `session/request_permission`
carries the call's title, its `rawInput` (the call's arguments) and `_meta.gobble`; the diff exists only in a finished call's
`tool.Result` and goes out as content of the terminal `tool_call_update` (gobble-cli `acpserver/prompt.go:185-193` for the start,
`:286-299` for the diff, `acpserver/question.go:172-178` for the ask, `tool/builtin/edit.go:77`; the same at the v0.12.0 tag; the
0.12.0 fixture holds no permission to read, its `meta.json` says none was asked). The owner ruled on 2026-12-08, quoted exactly:
**"Carry rawInput; show as details (Recommended)"**, and on L8's missing clock, **"Add a clock seam"**. X9 is superseded by the rows
below; the state table above is annotated, not rewritten. The record stays `accepted`: both rulings are the owner's, and each row
below is decided.

### Rows

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| X9 | A Details view of the diff or raw input on the card | Superseded by RI1 to RI9. gobble's edit arguments (`rawInput`) hold the old and new text; the diff itself is not on the wire before the answer, and stays out of scope | none | none | superseded |
| RI1 | A permission request whose ACP `toolCall.rawInput` is a JSON object, from an agent whose Spec opted in (RI8) | `permission_request` gains optional `raw_input`: the object's compact JSON text, agent-neutral (`acpagent` copies the request's own member; no hook, no provider named) | `TestPermissionRawInputCarried` (new, `acpagent`, a `vendor.a` Spec); `TestWireSchemaMatchesGoTypes` (extended) | `raw_input` dropped in `RequestPermission` | decided |
| RI2 | `rawInput` whose compact text exceeds 16384 bytes | `raw_input` is the first 16384 bytes cut on a rune boundary, and `raw_input_cut` is true. The daemon enforces the bytes (it cuts); the schema's `maxLength` counts characters, so it bounds `raw_input` at 16384 characters, a ceiling no cut text exceeds (a character is at least one byte); `TestWireSchemaMatchesGoTypes` checks the member's bound. The cut text is shown as text, never parsed as JSON (a cut object is not valid JSON, and the phone does not try) | `TestPermissionRawInputCarried/oversize` (new: a 20000-byte object and a 6000-rune CJK string, each cut at or below 16384 bytes on a rune boundary, `raw_input_cut` true); `permission_card_test.dart` `details_cut` (the cut text drawn verbatim) | the cut removed; the bytes counted as characters (a CJK input accepted at 18000 bytes) | decided |
| RI3 | `rawInput` that is not an object (a string, an array, a number) | Carried as its compact JSON text, the same member; the phone shows it as text | `…/non_object` (new) | a non-object dropped | decided |
| RI4 | No `rawInput`, or JSON `null` | No `raw_input`; no Details toggle | `…/absent` (new); `permission_card_test.dart` `details_absent` | a toggle drawn with nothing behind it | decided |
| RI5 | A permission card whose prompt has `raw_input` | A "Details" toggle, closed at open, which shows the text as plain text (never Markdown or links, U23), monospaced, scrolling, with the "cut" mark when `raw_input_cut` | `permission_card_test.dart` `details_toggle`, `details_cut` (new) | the details shown open at card open; the cut mark dropped | decided |
| RI6 | *(restated by RI8)* An ACP agent that has not opted in (grok, opencode, any plain agent) sends `rawInput` | Its frames and history are unchanged: no `raw_input`, today's sheet, no Details; W8 stands unamended (byte-identical frames) | `TestCorpusMatchesProducers` (existing, unchanged); `prompt_cards_gate_test.dart` `no_details_in_sheet` (new) | `raw_input` emitted for every agent | decided |
| RI7 | A notification, a signed receipt and `question_request` | None carries `raw_input` (the receipt attests the option, R8; a notification holds the title) | `TestReceiptOmitsRawInput` (new, `internal/session`); `prompt_notification_test.dart` (extended) | `raw_input` put in the Statement | decided |
| AL8 | L8 needs a clock moved 24 hours and `acpagent` has none (`time.NewTimer` at `session.go:2754` and `extensions.go:154`) | `acpagent.Config` gains an optional `NewTimer func(time.Duration) Timer` (`Timer{C, Stop}`), defaulting to `time.NewTimer`; both ask waits arm their timer through it; no product code sets it | `TestGobblePromptWaitsWithoutTimeout` (a fake clock moved 24 h, with its 120 s control); `TestConfigNewTimerArmsTheAsksTimer` (new, `acpagent`) | the seam ignored, `time.NewTimer` called directly | decided |
| RI8 | Which agents carry `raw_input`. Owner, 2026-12-08, quoted exactly: **"Only agents that opt in (Recommended)"** | `raw_input` is carried only when the agent's Spec sets a neutral flag (`Spec.CarryRawInput`; gobble's Spec sets it); every other agent's frames and history are unchanged, which keeps `acpagent`'s rule that no raw `rawInput` JSON enters the event stream beyond the 120-character `in:` summary (`session.go:3125-3166`) and the audit's exclusion (`:2578-2581`) for them | `TestPermissionRawInputOnlyWhenOptedIn` (new, `acpagent`: a `vendor.a` Spec with the flag carries it, one without does not); `TestCorpusMatchesProducers` (the non-gobble corpora unchanged); `TestGobbleCarriesRawInput` (new, `gobble`) | the flag ignored (every agent carries it); the flag not set by gobble | decided |
| RI9 | Where `raw_input` lives. Owner, 2026-12-08, quoted exactly: **"Live only, never stored (Recommended)"** | `raw_input` is on the live `permission_request` event and in `session.pending_asks` only; it is stripped from the stored anchor (the daemon's `history.json`) and from the phone's transcript cache, and is absent on replay and after a cold start. A prompt still pending after a reconnect gets it from `session.pending_asks`; one answered or withdrawn has none to show | `TestStoredPermissionRequestHoldsNoRawInput` (new, `internal/session`: the event in `history.json` and in a replay has none, `pending_asks` has it); `transcript_cache_test.dart` `no_raw_input_stored` (new: the cache holds none); `permission_card_test.dart` `details_after_replay_absent` | the member persisted | decided |
| A7 | The Details toggle for a screen reader and a large text scale | The toggle has a label ("Details") and an expanded state (`Semantics.expanded`); its text is readable by a screen reader and follows the text scale (2.0 scrolls, never clips); its tap target is at least 48 by 48 dp | `prompt_card_a11y_test.dart` `details` (new: semantics label and expanded state, text at scale 2.0, tap target) | the toggle unlabelled, the text clipped at scale 2.0 | decided |

Rows annotated in place: X9 (superseded), L8 (its clock is AL8's), RI1, RI2 and RI6 (restated by RI8 and RI9, in this amendment). W8 stands. Rows after
this amendment: 139. Decided 130, two of them superseded and kept for history (T2, W7); X9 superseded; out of scope 8 (X1 to X8); open 0.

### Which case is missing? (on this amendment's changes only)

Found and added: the other agents' frames (RI6), the notification and receipt (RI7), absent and null (RI4). Checked and held: a
secret inside `rawInput` (the phone is the owner's own device and history is the owner's; the bound and RI7 are the controls; the
phone only renders it); a minion's ask (its `rawInput` is the same ACP member); a re-ask (a new request carries its own `rawInput`).

### Further evidence

| Claim | Source |
| --- | --- |
| X9's premise fails | gobble-cli `acpserver/prompt.go:185-193`, `:286-299`; `acpserver/question.go:172-178`; `tool/builtin/edit.go:77`, `write.go:37`; `internal/provider/gobble/testdata/wire/0.12.0/meta.json` ("no permission was asked") |
| AL8 | `internal/provider/acpagent/session.go:2753-2757`; `internal/provider/acpagent/extensions.go:153-157` |
