// Rows NR1, VM1, VM4 and ND1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD98, AD117,
// AD125, AD130): the schema's rev and hash, what the phone offers in `auth` and `pair.claim`, how it treats the
// daemon's `version_mismatch`, and the Recent errors line that shows both sides.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/local/settings_store.dart';
import 'package:magic_cli_remote/data/protocol/pair_uri.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/features/settings/recent_errors_screen.dart';
import 'package:magic_cli_remote/state/app_providers.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'support/caps_fixture.dart';

const schemaFile = '../../schema/mcremote-wire.schema.json';

class _MemorySecureStorage implements FlutterSecureStorage {
  final values = <String, String>{};

  @override
  dynamic noSuchMethod(Invocation invocation) {
    final key = invocation.namedArguments[#key] as String?;
    switch (invocation.memberName) {
      case #read:
        return Future<String?>.value(values[key]);
      case #write:
        final value = invocation.namedArguments[#value] as String?;
        if (value == null) {
          values.remove(key);
        } else {
          values[key!] = value;
        }
        return Future<void>.value();
      case #delete:
        values.remove(key);
        return Future<void>.value();
      default:
        return Future<void>.value();
    }
  }
}

/// A daemon fake that records the `auth` and `pair.claim` payloads and answers
/// each with the scripted type and payload.
class _Daemon {
  _Daemon._(this._server);

  final HttpServer _server;
  final payloads = <String, List<Map<String, dynamic>>>{};
  int upgrades = 0;
  Map<String, Object?> Function(String type) answer = (_) => {};

  static Future<_Daemon> start() async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final d = _Daemon._(server);
    server.listen((req) async {
      final ws = await WebSocketTransformer.upgrade(req);
      d.upgrades++;
      ws.listen((raw) {
        final env = jsonDecode(raw as String) as Map<String, dynamic>;
        final type = env['type'] as String;
        if (type == 'auth' || type == 'pair.claim') {
          (d.payloads[type] ??= []).add(
            Map<String, dynamic>.from(env['payload'] as Map? ?? const {}),
          );
          final reply = d.answer(type);
          ws.add(jsonEncode({'v': 2, 'id': env['id'], ...reply}));
        } else if (type == 'ping') {
          ws.add(jsonEncode({'v': 1, 'type': 'pong', 'id': env['id']}));
        }
      }, onError: (_) {});
    }, onError: (_) {});
    return d;
  }

  String get hostInput => 'ws://127.0.0.1:${_server.port}';
  Future<void> close() => _server.close(force: true);
}

McremoteClient _client() {
  final c = McremoteClient(
    settings: SettingsStore(secure: _MemorySecureStorage()),
  );
  addTearDown(() async {
    await c.disconnect();
    await c.dispose();
  });
  return c;
}

Map<String, Object?> _authOk() => {
  'type': 'auth_ok',
  'payload': {
    'device_id': 'dev-1',
    'device_name': 'test',
    'protocol': 2,
    'caps': fullCaps(),
  },
};

Map<String, Object?> _pairOk() => {
  'type': 'pair_ok',
  'payload': {
    'token': 'tok-1',
    'device_id': 'dev-1',
    'device_name': 'test',
    'protocol': 2,
    'caps': fullCaps(),
  },
};

const _mismatch =
    'version mismatch: phone schema rev 1 (aaaaaaaa), host rev 2 (bbbbbbbb); '
    'update the phone';

void main() {
  // The widget cases below make flutter_test mock every HttpClient with a 400;
  // the daemon fake needs a real socket.
  setUpAll(() => HttpOverrides.global = null);
  setUp(() => SharedPreferences.setMockInitialValues({}));

  test('[NR1] wireSchemaRev and wireSchemaSha256 are the schema file\'s', () {
    final raw = File(schemaFile).readAsStringSync().replaceAll('\r\n', '\n');
    final id = (jsonDecode(raw) as Map<String, dynamic>)[r'$id'] as String;
    expect(wireSchemaRev, int.parse(id.substring(id.lastIndexOf('/') + 1)));
    expect(
      wireSchemaSha256,
      sha256.convert(utf8.encode(raw)).toString(),
      reason: '[NR1] the hash of the LF-normalised schema file',
    );
  });

  group('the offer', () {
    test('[VM1] auth carries wire with the generated rev and hash', () async {
      final d = await _Daemon.start();
      addTearDown(d.close);
      d.answer = (_) => _authOk();
      final c = _client();
      await c.connect(
        hostInput: d.hostInput,
        token: 'tok',
        mode: TlsMode.off,
        allowTransportFallback: false,
      );
      expect(d.payloads['auth']!.single['wire'], {
        'rev': wireSchemaRev,
        'schema_sha256': wireSchemaSha256,
      }, reason: '[VM1] auth wire');
    });

    test(
      '[VM1] pair.claim carries wire with the generated rev and hash',
      () async {
        final d = await _Daemon.start();
        addTearDown(d.close);
        d.answer = (_) => _pairOk();
        final c = _client();
        await c.claimPairCode(
          hostInput: d.hostInput,
          code: 'ABCD-EFGH',
          mode: TlsMode.off,
          allowTransportFallback: false,
        );
        expect(d.payloads['pair.claim']!.single['wire'], {
          'rev': wireSchemaRev,
          'schema_sha256': wireSchemaSha256,
        }, reason: '[VM1] pair.claim wire');
      },
    );
  });

  group('the refusal', () {
    Matcher refused({required String code}) => isA<McException>()
        .having((e) => e.permanent, 'permanent', isTrue)
        .having((e) => e.code, 'code', code);

    test(
      '[VM4] an error refusal of auth is permanent and shows the message',
      () async {
        final d = await _Daemon.start();
        addTearDown(d.close);
        d.answer = (_) => {
          'type': 'error',
          'payload': {'code': 'version_mismatch', 'message': _mismatch},
        };
        final c = _client();
        await expectLater(
          c.connect(
            hostInput: d.hostInput,
            token: 'tok',
            mode: TlsMode.off,
            allowTransportFallback: false,
          ),
          throwsA(refused(code: 'version_mismatch')),
        );
        expect(c.lastErrorCode, 'version_mismatch', reason: '[VM4] code');
        expect(
          c.lastError,
          startsWith('Phone and host run different versions'),
          reason: '[VM4] heading',
        );
        expect(c.lastError, contains(_mismatch), reason: '[VM4] message');
        // Auto-reconnect stopped: no second dial arrives.
        await Future<void>.delayed(const Duration(milliseconds: 2500));
        expect(d.upgrades, 1, reason: '[VM4] auto-reconnect must stop');
      },
    );

    test('[VM4] a pair_error refusal of pair.claim is permanent and shows '
        'the message', () async {
      final d = await _Daemon.start();
      addTearDown(d.close);
      d.answer = (_) => {
        'type': 'pair_error',
        'payload': {'code': 'version_mismatch', 'message': _mismatch},
      };
      final c = _client();
      await expectLater(
        c.claimPairCode(
          hostInput: d.hostInput,
          code: 'ABCD-EFGH',
          mode: TlsMode.off,
          allowTransportFallback: false,
        ),
        throwsA(refused(code: 'version_mismatch')),
      );
      expect(c.lastErrorCode, 'version_mismatch', reason: '[VM4] pair code');
      expect(
        c.lastError,
        startsWith('Phone and host run different versions'),
        reason: '[VM4] pair heading',
      );
      expect(c.lastError, contains(_mismatch), reason: '[VM4] pair message');
    });

    test('[VM4] the code is in both permanent sets', () {
      for (final isPair in [false, true]) {
        final err = handshakeErrorFrom(
          isPair ? 'pair_ok' : 'auth_ok',
          isPair ? 'pair_error' : 'error',
          {'code': 'version_mismatch', 'message': _mismatch},
          isPair: isPair,
        );
        expect(err!.permanent, isTrue, reason: '[VM4] isPair=$isPair');
      }
      expect(isPermanentHandshakeCode('version_mismatch'), isTrue);
    });
  });

  group('the Recent errors line', () {
    Future<void> pump(WidgetTester tester, McremoteClient client) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [mcremoteClientProvider.overrideWithValue(client)],
          child: const MaterialApp(home: RecentErrorsScreen()),
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets(
      '[ND1] shows the host\'s and the phone\'s rev and hash prefix',
      (tester) async {
        final c = _client();
        c.serverCaps = ServerCaps.tryParse(
          fullCaps(rev: 7, hash: 'abcdef0123456789' * 4),
        );
        await pump(tester, c);
        final line = tester.widget<Text>(
          find.descendant(
            of: find.byKey(const Key('wire-version-line')),
            matching: find.byType(Text),
          ),
        );
        expect(
          line.data,
          contains('host rev 7 (abcdef01)'),
          reason: '[ND1] the host\'s rev and hash prefix',
        );
        expect(
          line.data,
          contains(
            'phone rev $wireSchemaRev (${wireSchemaSha256.substring(0, 8)})',
          ),
          reason: '[ND1] the phone\'s rev and hash prefix',
        );
      },
    );

    testWidgets('[ND1] a short hash shows whole', (tester) async {
      final c = _client();
      c.serverCaps = ServerCaps.tryParse(fullCaps(rev: 2, hash: 'abc'));
      await pump(tester, c);
      final line = tester.widget<Text>(
        find.descendant(
          of: find.byKey(const Key('wire-version-line')),
          matching: find.byType(Text),
        ),
      );
      expect(line.data, contains('host rev 2 (abc)'));
    });

    testWidgets('[ND1] reads the host as unknown before a v2 connect', (
      tester,
    ) async {
      await pump(tester, _client());
      final line = tester.widget<Text>(
        find.descendant(
          of: find.byKey(const Key('wire-version-line')),
          matching: find.byType(Text),
        ),
      );
      expect(line.data, contains('host unknown'));
      expect(
        line.data,
        contains('phone rev $wireSchemaRev'),
        reason: '[ND1] the phone side shows with no host',
      );
    });
  });
}
