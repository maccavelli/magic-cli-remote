# Changelog

All notable changes to Magic CLI Remote are recorded here: `mcremote`, `mcrelay`, the installers and service units, and
the phone app built with the same tag. An entry is a change a user, operator or the app can see. Each links the record
that explains it.

The format follows [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/). Versions are this repository's
`vX.Y.Z` tags. This file does not claim Semantic Versioning, which no record in this repository adopts.

## [Unreleased]

### Changed

- The daemon now saves each session's current plans, modes, commands, sub-agents, goal, usage and capabilities in
  `history.json` (`state`), beside the transcript, with the wire schema's revision and hash (`schema_rev`,
  `schema_sha256`). `/clear` empties that state with the transcript. A saved transcript written under another schema,
  or before this change, is not read: on each session's first load the daemon renames its `history.json` to
  `history.<rev>-<hash8>.json.bak` (`history.unstamped.json.bak` for a file with no stamp) in its session directory,
  logs one warning naming both stamps, and the session starts with an empty transcript; its `seq` continues past the
  last one sent. A backup with content is never overwritten: the file takes `history.<rev>-<hash8>.<n>.json.bak`, so a
  rollback and upgrade cycle keeps every file it sets aside. An empty one, left by a crash between claiming the name
  and the rename, is reused. If the rename fails, the file stays, nothing is saved over
  it, and the next load tries again. The renamed files stay on disk for recovery by hand. The phone's cached transcripts
  carry the same hash, and the app drops a cached entry with another hash and refills it from the daemon. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (AD10, AD118, rows K7a, SD1, SD2 and CL1).
- The phone now shows Gobble's turkey icon, tinted to the theme, on the Providers list, the provider detail screen and
  the sign-in sheets, in place of the "GO" monogram. The icon is bundled with the app, so no daemon update is needed.
  The icon sync pins the artwork by its SHA-256 alone, so a Gobble release does not change it. See
  [0179-MADR-gobble-native-acp-provider.md](docs/decisions/0179-MADR-gobble-native-acp-provider.md) (Amendment A12,
  rows I1 to I8).
- Built with go-llmprovider-sdk v1.36.0 and go-tui-lib v2.13.0. The parts of both libraries that `mcremote` and
  `mcrelay` use are unchanged by these releases. See
  [0217-PLAN-update-every-pin-to-its-current-release.md](docs/decisions/0217-PLAN-update-every-pin-to-its-current-release.md)
  (P3l).
- The release build and publish workflows move to go-selfupdate-lib v1.27.0, whose one change, an optional release
  notes file, this repository does not use; the library code in `mcremote` and `mcrelay` is unchanged. See
  [0217-PLAN-update-every-pin-to-its-current-release.md](docs/decisions/0217-PLAN-update-every-pin-to-its-current-release.md)
  (P3m).

### Fixed

- The binaries build with Go 1.27.5 and `golang.org/x/net` v0.64.0, which fix GO-2026-7037, GO-2026-7038,
  GO-2026-7039, GO-2026-7049, GO-2026-7051 and GO-2026-7052 (GO-2026-7051 was reachable from the daemon's HTTP server
  and the ACME cache); `golang.org/x/crypto` moves to v0.60.0, which clears GO-2026-5932. The release build and
  publish workflows move to go-selfupdate-lib v1.26.4. See
  [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](docs/decisions/0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md).

## [v0.28.0] - 2026-12-08

### Added

- The daemon checks each request it receives against the wire schema. A request that does not match is still handled
  exactly as before. The daemon logs at most one warning per request, naming its type and the first field that does
  not match, and at most once a minute for each. Its count of mismatches is bounded, whatever a client sends. A debug
  build (`make debug`) also checks each event it sends, and logs one that does not match as an error. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (AD6, Amendments Y, Z and AA).
- A debug or profile build of the phone checks each event and reply it receives against the wire schema. The Recent
  errors screen shows one line with the number of mismatches and the most frequent type and field, kept current while
  the screen is open; the first mismatch of each is also listed there. Nothing is dropped except an event of a type
  the build does not know (see Changed). A release build does not check. See the same record (AD83, AD92).

### Changed

- The phone and the daemon must be built from the same wire schema. The phone sends the schema's revision and hash in
  every `auth` and `pair.claim`; a daemon whose hash differs, or that receives none, refuses with `version_mismatch`
  before it checks the token or spends a pairing code, and its message names both revisions and the side to update
  (the phone, the host, or both). The phone stops reconnecting and shows "Phone and host run different versions" with
  that message. An app built before this change sends no hash and is refused, and shows the daemon's message as its
  generic error: update the app. Recent errors shows each side's revision and the first 8 hex digits of its hash. The
  protocol smoke run (`scripts/smoke-protocol`) sends the hash too. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (AD117, AD125 to AD131).
- mcrelay now checks the first frame on each join-plane endpoint against the wire schema and refuses one that does not
  match with `bad_payload`, a message naming the type, the field and the rule (never a value), and a close. It counts
  refusals (bounded) and logs at most one warning per frame. The phone's `join` frame and the host's `register` and
  `tunnel` frames are built to match. A phone refused on `join` retries once, then stops and shows the message. See
  the same record (AD47, AD119, AD120) and [docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md).
- The phone reads the daemon's limits (`read_deadline_ms`, `ping_interval_ms`, `history_ring`, `max_frame_bytes`) and
  `wire` as always sent. A capability block missing one is not used, where the phone used to substitute its own
  default. See the same record (AD103, AD112, AD131).
- The phone keeps any event of a type it knows when one of the event's fields has an unexpected type: that field is
  left empty and the rest is shown. Before, the whole event was dropped. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (Amendments V and W).
- OpenCode 2.4.4 is now the version the OpenCode provider was checked against, by a new capture of its wire; 2.1.0
  stays the minimum. On 2.4.4 the daemon logs the engine's version instead of a drift warning. See
  [0255-MADR-re-pin-opencode-to-2.4.4.md](docs/decisions/0255-MADR-re-pin-opencode-to-2.4.4.md).
- A gobble permission or question now waits until you answer it. Before, the daemon cancelled it after 120 seconds, and
  gobble was told it was cancelled. `providers.gobble.permission_timeout_seconds` is no longer in the shipped configs or
  the setup seed, and a value set in your file or in `MCREMOTE_PROVIDERS_GOBBLE_PERMISSION_TIMEOUT_SECONDS` is read as
  `0`, with one warning at start naming the key: remove it. Every other provider keeps its timeout. See
  [0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md](docs/decisions/0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md)
  (D18, AR5).
- `question.respond` refuses the pre-0109 ordered `answers` array as `bad_payload`: `answers` is an object keyed by
  question id. The phone has sent only that form. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (AD110, row CX1).
- The phone drops an event of a type it does not know, before it reaches the transcript, and a debug or profile build
  counts it as a mismatch. Before, such an event was passed on and ignored. `plan_kind` outside `items` and `markdown`
  is a mismatch too. The event type and `plan_kind` are closed in the schema; the enums an agent relays stay open. See
  the same record (AD111, AD121, row CX5).
- The daemon loads a saved transcript (`history.json`) without checking its events against the wire schema, and no
  longer warns about one that does not match. See the same record (AD109, row CX2).
- The wire schema's revision is now 2: the schema dropped `x-mcr-legacy`, closed the event union and `plan_kind`, and
  dropped `secret` from the `tunnel` frame. A phone and a daemon built before and after this change refuse each other
  with `version_mismatch`. See the same record (AD98, rows CX1, CX4 and CX5).

### Removed

- mcrelay no longer accepts the host's registration secret on `/v1/tunnel`: the `allow_legacy_tunnel_secret` setting,
  `--allow-legacy-tunnel-secret` and `MCRELAY_ALLOW_LEGACY_TUNNEL_SECRET` are gone, and a `tunnel` frame that carries
  `secret` is refused as `bad_payload`. A host claims a tunnel with the token from its `dial`; a host that gets a
  `dial` with no `tunnel_token` does not open the tunnel and logs once, naming the missing token. Remove the setting
  from your config and environment (an old value there is ignored). A service unit whose `ExecStart` still passes
  `--allow-legacy-tunnel-secret` no longer starts `mcrelay serve` (an unknown flag): remove the flag. See the same record (AD113, row CX4) and
  [docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md).

### Fixed

- The phone's grok and kilo device sign-in through gobble ended "gobble printed no device code within 30s" on gobble
  0.7.0 and later, because the daemon read a line shape those versions no longer print. It now reads gobble's method and
  step lines, shows the code gobble prints, and ends when gobble has stored the sign-in or fails, with gobble's reason.
  A key write gobble refuses now says why, where before it said only "exit status 1". See
  [0179-MADR-gobble-native-acp-provider.md](docs/decisions/0179-MADR-gobble-native-acp-provider.md), amendment A11.
- A session released to one device no longer reaches other paired devices. Before, its live output, terminal output,
  pending questions and resume state went to every device, and any device could read its history or take it over by
  sending it a prompt or resuming it by its id. Now only the device it was released to sees it; any other device is
  refused with `session_forbidden`. A session released to no device in particular still reaches every device. The
  first request that takes over a released session now counts as a claim, as `session.claim` does. Revoking the device
  a session was released to opens the release to every device. `pair revoke` and `pair prune` still return at once, and
  a re-pair's reply does not wait either; the release opens moments later, once nothing else holds the session. A
  daemon that was stopped at the time does this when it next starts. So does one that is stopping and cannot finish
  within 5 seconds, and one that hears the revocation after it has begun stopping. A daemon that cannot read its device list, or cannot list its stored sessions, leaves the releases it
  cannot check as they are, logs a warning, and tries again at its next start. See
  [0256-MADR-send-a-directed-release-only-to-its-target.md](docs/decisions/0256-MADR-send-a-directed-release-only-to-its-target.md).
- The list of resumable agent sessions (`agent_sessions.list`) now shows a device only the sessions it may see. Before,
  every device saw every agent session's title, preview and folder, including sessions owned by another device and
  sessions released to another device. Sessions owned by another device, and sessions released to a different device,
  no longer appear in the list. A daemon that cannot list its stored sessions now refuses the request with
  `agent_sessions_list_failed` instead of showing them all. See
  [0256-MADR-send-a-directed-release-only-to-its-target.md](docs/decisions/0256-MADR-send-a-directed-release-only-to-its-target.md),
  Amendment C.
- On OpenCode 2.4.4 the phone's model picker shows each model by its own name. 2.4.4 names a model
  "provider / model", and the daemon removed only the older "provider/" form, so labels read like
  "OpenCode Zen / DeepSeek V4.1 Flash Free" under the vendor's own heading. See
  [0255-MADR-re-pin-opencode-to-2.4.4.md](docs/decisions/0255-MADR-re-pin-opencode-to-2.4.4.md) (F2).
- On OpenCode 2.4.4 an OpenCode sign-in from the phone, and its list of providers, work the first time. 2.4.4 answers
  an empty provider list for about two seconds after it starts serving a project, where 2.2.3 waited; in that window
  the daemon refused a sign-in with "opencode has no provider" and showed no providers. It now reads the list again
  until it fills, for up to ten seconds from its first empty answer. See
  [0255-MADR-re-pin-opencode-to-2.4.4.md](docs/decisions/0255-MADR-re-pin-opencode-to-2.4.4.md) (F12).
- A tool that an ACP agent (gobble, grok, OpenCode and any other ACP engine) reports as running now shows its spinner
  on the phone. The daemon used to pass ACP's `in_progress` status through unchanged, which is outside the protocol's
  `tool_status` vocabulary, and the phone shows a spinner only for `running` or `pending`. It now sends `running`. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (Amendment Q).
- A Codex goal now shows the tokens it has used. The daemon read the usage from `tokenUsage`, but Codex's
  `ThreadGoal` sends it as `tokensUsed`, so the phone always showed 0. A goal without a token budget still sends no
  budget. See
  [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (Amendment S).
- An image that an ACP agent's tool returns, for example OpenCode's `read` tool on a PNG, shows on the phone as an
  artifact again; the tool card itself still reads `[image]`. The daemon had sent no artifacts since v0.25.0, when
  OpenCode's 1.x dialect was removed and nothing read images from ACP. An image too large to carry, or not valid,
  shows as a card marked "content unavailable". See
  [0254-MADR-restore-or-retire-the-artifact-event.md](docs/decisions/0254-MADR-restore-or-retire-the-artifact-event.md)
  (option A).

## [v0.27.0] - 2026-11-30

### Changed

- gobble 0.12.0 is now the supported minimum, and the version the gobble provider was checked against, by a new
  capture of its wire. Another gobble still starts, with a warning; an older one may not be read fully: before 0.7.0
  its error and retry kinds are spelled differently, and before 0.4.0 it shows no compaction progress. See
  [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md).
- An engine that exits while the daemon is starting it is now reported with how it ended, for example "kilo server
  exited during startup (exit status 1)", where the message gave no status. The daemon now logs a warning if its admin
  socket ends with an error during shutdown, and mcrelay if its HTTP server does; and a failed close of a receipt file
  is reported instead of being dropped, with the log line "receipt: appended, but closing its file failed" (the receipt is
  in the chain; any other failure still logs "receipt: append failed"). See
  [0131-PLAN-replace-golint-with-golangci-lint.md](docs/decisions/0131-PLAN-replace-golint-with-golangci-lint.md).
- A command whose output could not be written now exits non-zero instead of exiting 0. This covers what a script sends to a
  file or a pipe, or shows once: `setup-service --print-only` and `--refresh --print-only` (mcremote and mcrelay), `receipts
  show`, `receipts verify` (a broken chain still fails with "chain broken at line N", with the failed write added to it; the exit status is 1 either way, so a
  script tells a broken chain from an unprintable result by the error text),
  `auth recovery status`, and the token and pairing URI of `pair create` and the code and URI of `pair code`. When the pairing token or code
  was already minted, the error says so and says what is true of it: a token stays valid until it is revoked and cannot be
  shown again (`mcremote pair revoke <id>`), a code stays valid until it expires or is used. See
  [0131-PLAN-replace-golint-with-golangci-lint.md](docs/decisions/0131-PLAN-replace-golint-with-golangci-lint.md).
- Example addresses in `--help` output, the phone's Host field hint and the guides were replaced with placeholders. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- Built with the current sibling libraries: acp-go-sdk2 v1.38.0, go-llmprovider-sdk v1.35.2, go-selfupdate-lib v1.26.3
  (and its release workflows at that tag), go-tui-lib v2.12.1 and gobble's `acpext` v0.6.0. gobble's error and retry
  words now follow gobble 0.7.0 and later. See
  [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md)
  and, for go-llmprovider-sdk v1.35.2,
  [0217-PLAN-update-every-pin-to-its-current-release.md](docs/decisions/0217-PLAN-update-every-pin-to-its-current-release.md)
  (P3k).
- An ACP agent's plan held in a file is no longer shown as a file path. ACP schema 1.35.0 dropped that plan shape, so
  an agent's `file` plan is declined, and the `identified_plan` event no longer has a `file` kind or a `plan_uri`. A
  Markdown plan is shown from its text, whether or not it names a file; one whose file path is not absolute on the
  daemon's host is refused. The phone draws no panel for a plan kind it does not know, including a `file` plan from an
  older daemon or in a saved history. See
  [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md).

### Removed

- `linux/arm64` is no longer a release target. The `mcremote-linux-arm64` and `mcrelay-linux-arm64` binaries are not
  published, and v0.26.0 is the last release that carries them. An installed linux/arm64 copy keeps running the version
  it has but stops updating: `update` fails with "unsupported platform" before downloading anything. The installer
  refuses linux/arm64, naming the platforms the release ships. The native `Go (linux/arm64)` CI leg is gone, and
  `make live-supervisors` now refuses an arm64 container, so it runs on a linux/amd64 host. windows/arm64 stays
  unpublished, as before. See
  [0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md](docs/decisions/0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md).

### Fixed

- A gobble rate-limit failure that names no limit scope again reaches the phone with gobble's provider, code, the
  provider's own words and the reset time, instead of only what the error text says. gobble 0.7.0 and later spell the
  kind `rate_limited`, which mcremote did not recognise. See
  [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md).
- The README no longer lists `_MAX_RETRIES` among the short `MCREMOTE_TLS_ROUTE53_*` names. Only the full name
  `MCREMOTE_TLS_LETSENCRYPT_ROUTE53_MAX_RETRIES` works; the short spelling was silently ignored. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The mcrelay guide now says what the daemon does. A config file with any group or other permission bit is refused at
  load, not only a world-readable one, and a symlinked config path is normally refused too. `tls.mode: off` on a
  non-loopback bind is refused unless `--allow-plaintext` is given, instead of only warning. The hardware-validation
  runbook now tells an operator to expect a suspended socket to linger at most `limits.ws_read_deadline_seconds`
  (default 120 seconds), and sooner, about 45 seconds, when TCP keepalive sees the phone stop, not "within 60
  seconds"; and `resumed` is a field of the auth reply the phone receives, so it is looked for in the phone's log, not
  in the daemon's auth logs. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The protocol guide matches the daemon. `agent_sessions.list` is served by codex only: the ACP providers (grok, gobble,
  OpenCode) answer `unsupported` and kilo answers `agent_sessions_list_failed`. No provider emits `diagnostics_changed`,
  so a client must not wait for it. Kilo's live `session.diff` events are not turned into a notice; pull the diff with
  `session.diff`. `session.fork`, `session.revert`, `session.unrevert` and `session.diff` are listed per provider (fork:
  gobble, grok, codex, kilo; revert and unrevert: OpenCode, kilo, fake; diff: OpenCode, kilo, codex, fake), where the
  guide called them OpenCode features. An oversize `name` on `session.create` is cut to 256 bytes, not rejected with
  `bad_payload`, and the `aggregate` example no longer shows zero counts, which the daemon omits. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The configuration guide says how gobble picks its upstream. A session authenticates the first upstream, in gobble's
  order, that `gobble auth status --json` reports as usable with no reason, unless `providers.gobble.auth_method_id`
  pins one. A stored credential that carries a reason (gobble 0.5.0 gives one to an OAuth entry of an upstream with no
  login) is skipped, where the guide said the first upstream with a stored credential. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The Headscale guide creates pre-auth keys with the numeric user ID (`--user <user-id>`, from `headscale users list`),
  which v0.29 requires; the guide had passed a user name. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The phone app's README and architecture guide match the app. The profiling guide link resolves. The connect screen has
  **Paste URI / code / token**, not a host and token "under Advanced". The button is **Sign out**, not "Logout
  (Disconnect)". `make apk` writes only `app-release.apk`; `scripts/build-apk.sh` also copies it to `dist/`. Android and
  iOS refuse cleartext `ws://` in every build mode, and the app does not call `GET /v1/hello`. The emulator guide uses
  the key `listen.host: tailscale`, not `listen: tailscale`. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).
- The CI build log for a release without Android signing secrets now prints the path
  `apps/mobile/docs/guides/ops-android-signing.md`, which exists, in place of the old `docs/guides/` path. See
  [0248-PLAN-bring-the-docs-current-and-keep-them-so.md](docs/decisions/0248-PLAN-bring-the-docs-current-and-keep-them-so.md).

## [v0.26.0] - 2026-11-12

### Added

- The gobble provider. `mcremote` runs `gobble acp` for each gobble session and registers `gobble` beside the other
  providers. It is enabled by default and lists as not ready when the `gobble` executable is missing. Settings are the
  `providers.gobble.*` keys and the `MCREMOTE_PROVIDERS_GOBBLE_*` variables, and the example configs carry a commented
  block. gobble 0.4.0 is the supported minimum. The phone writes an API key through gobble's own CLI, never on a
  command line. Device sign-in from the phone is offered for the grok and kilo upstreams only, and the daemon gives up
  on a gobble that prints no device code within 30 seconds. An upstream that gobble reports with a reason (gobble
  0.5.0 does so for an OAuth entry of an upstream with no login) shows as not configured. `make live-gobble` is an opt-in live test.
  See [0179-MADR-gobble-native-acp-provider.md](docs/decisions/0179-MADR-gobble-native-acp-provider.md) and
  [0179-PLAN-gobble-native-acp-provider.md](docs/decisions/0179-PLAN-gobble-native-acp-provider.md).
- Usage-limit detail. An `error` event for a quota or rate limit can carry `limit_scope`, `limit_window_minutes`,
  `limit_provider` and `limit_code`, and the provider's own words with the time the limit lifts. The phone titles the
  card by what was hit ("5-hour limit reached", "Out of credits"), names the upstream, and says when a credits limit
  does not reset by itself. codex reports whichever of its two windows is full, and a notice when one reaches 90 percent.
  gobble's structured error data fills the same fields. Older clients ignore the new members. See
  [0243-MADR-show-exactly-which-usage-limit-an-agent-hit-and-when-it-lifts.md](docs/decisions/0243-MADR-show-exactly-which-usage-limit-an-agent-hit-and-when-it-lifts.md).
- A provider's `auth` block says when the agent cannot switch its active upstream (`upstream_switch_unsupported`). The
  daemon refuses `provider.set_active_upstream` for such an agent with `unsupported`, and the phone hides the "Active
  upstream" control. An older daemon never sends the member, so an older phone keeps the control. See
  [0244-MADR-tell-the-phone-when-an-agent-cannot-switch-its-active-upstream.md](docs/decisions/0244-MADR-tell-the-phone-when-an-agent-cannot-switch-its-active-upstream.md).
- The host's credential backup state on provider status (`backup_state`, `recovery_available`), and a "Credential
  backup" row on the phone's provider screen. It shows whether a backup can be restored with `mcremote auth-recovery`
  on the host. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- Five error codes for sign-in outcomes that used to arrive as `credential_failed`: `provider_auth_busy`,
  `credential_conflict`, `unsupported_backend`, `recovery_required` and `too_many_sign_ins`. A device-flow result also
  carries `state` and `retryable`. The phone's sign-in sheet words each state separately and shows a retry hint when a
  retry can work. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- A device code now expires when its provider says it does (15 minutes for codex, 600 seconds for grok). The flow ends
  as `expired`, not `cancelled`, and the result reports `expires_in`. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).

### Changed

- Catalog sign-in methods for the kilo and opencode providers are named `<upstream>:<label slug>`, not
  `<upstream>:<index>`, so a method keeps its id when the catalog reorders. An id in the old index form is refused as
  unsupported. Every `oauth` entry in a catalog is offered as device sign-in, and the label-based guess at browser
  sign-in is gone. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- The error text of `mcremote update` and `mcrelay update` names `selfupdate:` once, not twice, wherever a refusal wraps
  an error of the update library. A refused confirmation, run without a terminal and without `--yes`, read
  `update failed: selfupdate: mcremote: selfupdate: pass --yes to apply without prompting: selfupdate: confirmation required`
  and now reads `update failed: selfupdate: mcremote: pass --yes to apply without prompting: confirmation required`. The
  same holds for the other refusals, such as "replacing a local build requires --force" and "target ... is outside
  allowed roots". The words after the prefix are unchanged, but anything that matches the old stderr line whole no
  longer matches. The library's own notes also list reworded text for the symlink refusal and a few others. See
  [0217-MADR-update-every-pin-to-its-current-release.md](docs/decisions/0217-MADR-update-every-pin-to-its-current-release.md).

### Fixed

- The shipped mcrelay user unit (`deploy/systemd/mcrelay.user.service`) no longer sets `PrivateDevices` or
  `RestrictNamespaces`. On a host that restricts user namespaces, as stock Ubuntu 24.04 and later does, the old unit
  restarted in a loop with `status=218/CAPABILITIES`. Both user units also drop the `GOCACHE` and `GOTMPDIR` overrides
  under `/cache`, which broke agents' Go commands where `/cache` is not writable, and gain `USER`, `LOGNAME`,
  `XDG_STATE_HOME` and `XDG_RUNTIME_DIR` to match the templates. If you copied an older unit, delete those lines or
  replace the file with `mcrelay setup-service --force`; the steps are in
  [docs/guides/ops-mcrelay.md](docs/guides/ops-mcrelay.md). See
  [0240-MADR-make-the-shipped-user-units-match-the-templates-and-gate-them.md](docs/decisions/0240-MADR-make-the-shipped-user-units-match-the-templates-and-gate-them.md).
- The error codes `session_cancel_timeout` and `not_found` reached the wire without being registered. Both are now in
  the registered set and documented in `protocol-v1.md`. See
  [0241-MADR-register-every-sent-error-code.md](docs/decisions/0241-MADR-register-every-sent-error-code.md).
- A grok `auth.json` that exists but holds no credential no longer reads as signed in. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- Signing codex out, or writing its key, from the phone now goes through the credential coordinator. The revoke runs
  against a private copy of the credential, where it used to find no token in the daemon's home after the logout was
  recorded. See [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- A data race, and a send on a closed channel, in the update stream of a device sign-in that finished while an update
  was still being forwarded. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- The binaries build with Go 1.27.4, which fixes GO-2026-6859, a `net/http` HTTP/1 server crash that `govulncheck`
  reported as reachable from this module. See
  [0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md](docs/decisions/0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md).

### Removed

- The `confirm_destructive` member of `provider.start_auth`. The phone no longer sends it, and the protocol guide says
  `confirm_required` now covers only codex thread deletions and unsandboxed execution actions. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).
- The `keyring_managed` error code and its phone text, which nothing produced; codex's older device sign-in; and the
  phone's codex sign-out confirmation dialog. codex's owned device flow is the only codex device sign-in. See
  [0074-MADR-remote-provider-auth-from-phone.md](docs/decisions/0074-MADR-remote-provider-auth-from-phone.md).

## Older releases

This file starts at v0.26.0. For earlier releases, see this repository's
[releases](https://github.com/maccavelli/magic-cli-remote/releases) and
[tags](https://github.com/maccavelli/magic-cli-remote/tags), and its records, indexed in
[docs/README.md](docs/README.md).

[Unreleased]: https://github.com/maccavelli/magic-cli-remote/compare/v0.28.0...HEAD
[v0.28.0]: https://github.com/maccavelli/magic-cli-remote/compare/v0.27.0...v0.28.0
[v0.27.0]: https://github.com/maccavelli/magic-cli-remote/compare/v0.26.0...v0.27.0
[v0.26.0]: https://github.com/maccavelli/magic-cli-remote/releases/tag/v0.26.0
