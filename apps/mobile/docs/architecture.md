# Architecture

Magic CLI Remote is the Flutter companion for the `mcremote` daemon. Android is
the shipped product APK. Linux desktop is the development target. iOS builds
and runs on the simulator.

The daemon owns providers, sessions, TLS, and pairing. This app is a WebSocket
client: it authenticates with a device token, drives session lifecycle, and
renders the live turn.

## Platforms

| Target | Role |
| :--- | :--- |
| Android | Product APK. Pairing, chat, permissions, notifications, secure storage. |
| Linux desktop | Local UI and protocol testing without an emulator. |
| iOS | Simulator builds. Same Dart codebase; platform plugins differ. |

Flutter pin: **3.47.9**, CI's `FLUTTER_VERSION` in `.github/workflows/ci.yml`,
with the Dart it ships. `flutter pub get` must not change `pubspec.lock`.

## Connection

The phone selects the path (mesh, relay, or LAN). Pairing is an 8-character
code (five minutes), a QR (`mcremote://pair?…`), or a stored `mcr_…` token.
Invalid or revoked tokens clear and prompt re-pair.

The control plane is `GET /v1/ws`. The app probes `GET /healthz` to choose the
path, and never calls `GET /v1/hello`. Android and iOS refuse cleartext `ws://`
in every build mode; only the Linux desktop target may use it. Foreground
resume reconnects when credentials are still active.

## What the app drives

- Session list and create, with the providers the daemon reports ready
  (gobble, grok, opencode, codex, kilo, fake)
- Model catalog, thinking levels, session modes (including auto-approve when
  offered)
- Live chat: thoughts, tools, assistant text, questions
- In-session transcript with daemon-history replay and a bounded phone cache
- Permission sheet → `permission.respond`
- Cancel in-flight turn
- Settings and notifications

Sessions are owned by the pairing device. Protocol and daemon layout live in
the root tree: [docs/architecture.md](../../../docs/architecture.md),
[protocol-v2.md](../../../docs/guides/protocol-v2.md).

## Source layout

```text
apps/mobile/
  lib/data/      wire models and the WebSocket client
  lib/state/     Riverpod
  lib/features/  pairing, sessions, chat, settings
  lib/theme/     Material 3
  docs/          this tree
```

`lib/data/protocol/wire_gen.dart` is generated from the repository's `schema/mcremote-wire.schema.json` by
`scripts/wiregen.py`; do not edit it. Run `make wiregen` from the repository root with the Flutter that CI pins. It
holds the wire's event types, `toSessionEvent()`, and the op, key and batch tables. The app reads the
event types it knows through it, by way of the hand-written `lib/data/protocol/wire_frames.dart`; an unknown type
is dropped before the reducer, counted by the schema check (a frame the exact-text decoder refused still goes through
`SessionEvent.fromJson`). A `diagnostics_changed` event raises the session's `diagnosticsChangedSeq`,
and an open diagnostics sheet reloads its report when that rises. `test/wire_gen_parity_test.dart` and
`test/wire_corpus_test.dart` check the two paths agree over the wire corpus. The payload types in it are not read
by the app yet; `test/wire_payloads_test.dart` checks them against the Go-written fixtures and the hand-written
classes. `test/transcript_cache_seq_test.dart` holds the cache's `nextSeq` repair. Each transcript-cache entry
carries the wire schema's hash (`schemaSha256`); an entry with another hash, or none, is dropped on load and the
transcript is refilled from `session.history` (`test/transcript_cache_stamp_test.dart`). `lib/data/protocol/wire_state.dart`
holds the session's keyed state around the fold the generator emits into `wire_gen.dart` (`wireKeyed`, `wireFoldKey`,
`wireFoldOp`, `wireFoldMerge`); `test/wire_corpus_test.dart` and `test/wire_fold_vectors_test.dart` check it against the
Go fold's `state.json` files and `testdata/wire-fold-vectors.json`; the app does not use it yet
([0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](../../../docs/decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)).

CI builds the Android APK with JDK 25 (`actions/setup-java`, Temurin). `scripts/build-apk.sh`
uses `JAVA_HOME` when it is set and otherwise defaults to the Linux path
`/usr/lib/jvm/java-17-openjdk-amd64`; `make apk` sets no `JAVA_HOME` of its own. The bytecode
stays Java 17 (0168), set in `android/app/build.gradle.kts`.
