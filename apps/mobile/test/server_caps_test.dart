// Row CR1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD103, AD112, AD131): `ServerCaps` is
// read through the generated `WireCaps`. Today's reader, as it stood before P9, is kept here as the oracle for
// the Go fixtures. The daemon always sends `read_deadline_ms`, `ping_interval_ms`, `history_ring`,
// `max_frame_bytes` and `wire`, so a caps missing one gives null: no number is made up for a field the daemon
// would have sent.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';

import 'support/caps_fixture.dart';

const payloadDir = '../../testdata/wire-payloads';

/// The reader before P9, with its defaults, over the fields a fixture holds.
Map<String, Object?> oracle(Map<String, dynamic> m) {
  int? resumeWindowMs;
  final resume = m['resume'];
  if (resume is Map) resumeWindowMs = (resume['window_ms'] as num?)?.toInt();
  return {
    'protocol': (m['protocol'] as num?)?.toInt(),
    'readDeadlineMs': (m['read_deadline_ms'] as num?)?.toInt() ?? 60000,
    'pingIntervalMs': (m['ping_interval_ms'] as num?)?.toInt() ?? 10000,
    'wsPingResetsDeadline': m['ws_ping_resets_deadline'] == true,
    'historyRing': (m['history_ring'] as num?)?.toInt() ?? 800,
    'historyBudgetBytes': (m['history_budget_bytes'] as num?)?.toInt() ?? 0,
    'maxFrameBytes': (m['max_frame_bytes'] as num?)?.toInt() ?? (1 << 20),
    'tlsResumed': m['tls_resumed'] == true,
    'resumeWindowMs': resumeWindowMs,
    'epoch': m['epoch'] as String?,
    'receipts': m['receipts'] == true,
    'providerAuth': m['provider_auth'] == true,
    'providerAuthTransactions': m['provider_auth_transactions'] == true,
    // Today's CodexSurfaceCaps.tryParse keeps a block of the one version it speaks.
    'codexSurfaceVersion':
        (m['codex_surface'] as Map?)?['version'] == kCodexSurfaceVersion
        ? kCodexSurfaceVersion
        : null,
  };
}

Map<String, Object?> read(ServerCaps c) => {
  'protocol': c.protocol,
  'readDeadlineMs': c.readDeadlineMs,
  'pingIntervalMs': c.pingIntervalMs,
  'wsPingResetsDeadline': c.wsPingResetsDeadline,
  'historyRing': c.historyRing,
  'historyBudgetBytes': c.historyBudgetBytes,
  'maxFrameBytes': c.maxFrameBytes,
  'tlsResumed': c.tlsResumed,
  'resumeWindowMs': c.resumeWindowMs,
  'epoch': c.epoch,
  'receipts': c.receipts,
  'providerAuth': c.providerAuth,
  'providerAuthTransactions': c.providerAuthTransactions,
  'codexSurfaceVersion': c.codexSurface?.version,
};

void main() {
  for (final name in ['AuthOKPayload', 'PairOKPayload']) {
    test('[CR1] protocol.$name.json: every field equals today\'s reader', () {
      final fixture =
          jsonDecode(File('$payloadDir/protocol.$name.json').readAsStringSync())
              as Map<String, dynamic>;
      final caps = fixture['caps'] as Map<String, dynamic>;
      final got = ServerCaps.tryParse(caps);
      expect(got, isNotNull, reason: '[CR1] the fixture\'s caps reads');
      final want = oracle(caps);
      // The fixture carries protocol 2 in its filled form only through its
      // counter, so compare the rest field by field.
      final gotMap = read(got!);
      for (final key in want.keys) {
        expect(gotMap[key], want[key], reason: '[CR1] $name caps.$key');
      }
    });
  }

  test('[CR1] a caps missing an always-sent field gives null', () {
    for (final key in [
      'read_deadline_ms',
      'ping_interval_ms',
      'history_ring',
      'max_frame_bytes',
    ]) {
      expect(
        ServerCaps.tryParse(fullCaps(overrides: {key: null})),
        isNull,
        reason: '[CR1] no $key: null, not a made-up number',
      );
    }
    expect(ServerCaps.tryParse(fullCaps()), isNotNull, reason: '[CR1] control');
  });

  test('[CR1] a caps missing wire gives null', () {
    expect(
      ServerCaps.tryParse(fullCaps(overrides: {'wire': null})),
      isNull,
      reason: '[CR1] wire is always sent',
    );
    for (final half in [
      {'rev': 1},
      {'schema_sha256': 'ab' * 32},
    ]) {
      expect(
        ServerCaps.tryParse(fullCaps(overrides: {'wire': half})),
        isNull,
        reason: '[CR1] a wire missing one of its two fields: $half',
      );
    }
  });

  test('[CR1] wire reads into the caps', () {
    final caps = ServerCaps.tryParse(fullCaps(rev: 9, hash: 'ab' * 32))!;
    expect(caps.wire.rev, 9, reason: '[CR1] wire.rev');
    expect(caps.wire.schemaSha256, 'ab' * 32, reason: '[CR1] wire hash');
  });

  test('[CR1] absent omitempty fields read false, 0 or none', () {
    final caps = ServerCaps.tryParse(fullCaps())!;
    expect(caps.historyBudgetBytes, 0);
    expect(caps.resumeWindowMs, isNull);
    expect(caps.epoch, isNull);
    expect(caps.receipts, isFalse);
    expect(caps.providerAuth, isFalse);
    expect(caps.providerAuthTransactions, isFalse);
    expect(caps.codexSurface, isNull);
  });

  test('[CR1] absent, malformed or v1-shaped input is null', () {
    expect(ServerCaps.tryParse(null), isNull);
    expect(ServerCaps.tryParse('nope'), isNull);
    expect(ServerCaps.tryParse(<String, dynamic>{}), isNull);
    expect(ServerCaps.tryParse(fullCaps(overrides: {'protocol': 1})), isNull);
  });
}
