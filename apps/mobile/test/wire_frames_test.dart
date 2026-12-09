// Rows CS1 to CS4, FB1 and LN1 of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD70, AD71):
// the phone decodes frames with the exact-text decoder, its four event call
// sites read events through sessionEventFromWire, a frame that decoder refuses
// falls back to jsonDecode, and a swapped type never throws on receipt.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/local/settings_store.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/pair_uri.dart';
import 'package:magic_cli_remote/data/protocol/transport_policy.dart';
import 'package:magic_cli_remote/data/protocol/wire_frames.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/data/protocol/wire_validation.dart';
import 'package:magic_cli_remote/data/ws/mcremote_client.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'support/test_certs.dart';

/// A swapped type with a number and a field of the wrong type.
const lenientPlan = {
  'type': 'identified_plan',
  'session_id': 's',
  'timestamp': '2026-01-01T00:00:00Z',
  'seq': 7,
  'plan_id': 'p1',
  'plan_kind': 'markdown',
  'plan_content': 5,
};

const ask = {
  'type': 'permission_request',
  'session_id': 's',
  'timestamp': '2026-01-01T00:00:00Z',
  'seq': 4,
  'status': 'pending',
  'tool_name': 'bash',
  'permission_id': 'perm-1',
};

void expectLenient(SessionEvent e, String row) {
  expect(e.type, 'identified_plan', reason: '[$row] the event arrives');
  expect(e.seq, 7, reason: '[$row] seq read from the exact-text tree');
  expect(e.planId, 'p1', reason: '[$row] the rest of the frame kept');
  expect(e.planContent, isNull, reason: '[$row] the wrong-typed field is null');
}

/// A TLS mcremote listener: answers auth, session.history and
/// session.pending_asks, and can push one event after auth.
class _Daemon {
  _Daemon._(this._server);

  final HttpServer _server;
  Map<String, Object?>? push;
  bool pushBare = false;

  static Future<_Daemon> start() async {
    final ctx = SecurityContext()
      ..useCertificateChainBytes(certA.codeUnits)
      ..usePrivateKeyBytes(keyA.codeUnits);
    final server = await HttpServer.bindSecure('127.0.0.1', 0, ctx);
    final daemon = _Daemon._(server);
    server.listen((req) async {
      final ws = await WebSocketTransformer.upgrade(req);
      void reply(Object? id, String type, Map<String, Object?> payload) =>
          ws.add(
            jsonEncode({'v': 1, 'type': type, 'id': id, 'payload': payload}),
          );
      ws.listen((raw) {
        final env = jsonDecode(raw as String) as Map<String, dynamic>;
        switch (env['type']) {
          case 'auth':
            reply(env['id'], 'auth_ok', {
              'device_id': 'dev-1',
              'device_name': 'test',
            });
            final p = daemon.push;
            if (p != null) {
              ws.add(
                jsonEncode({
                  'v': 1,
                  'type': 'event',
                  'payload': daemon.pushBare ? p : {'event': p},
                }),
              );
            }
          case 'session.history':
            reply(env['id'], 'session.history_result', {
              'events': [lenientPlan],
              'truncated': false,
            });
          case 'session.pending_asks':
            reply(env['id'], 'session.pending_asks_result', {
              'events': [ask],
            });
        }
      }, onError: (_) {});
    }, onError: (_) {});
    return daemon;
  }

  String get hostInput => 'wss://127.0.0.1:${_server.port}';
  Future<void> close() => _server.close(force: true);
}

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
      default:
        return Future<void>.value();
    }
  }
}

void main() {
  group('the facade', () {
    test('[LN1] a swapped type with a wrong-typed field does not throw', () {
      final line = jsonEncode(lenientPlan);
      final plain = jsonDecode(line) as Map<String, dynamic>;
      expect(
        () => SessionEvent.fromJson(plain),
        throwsA(isA<TypeError>()),
        reason: '[LN1] the hand parser threw on it, and the frame was lost',
      );
      expectLenient(sessionEventFromWire(wireDecode(line), plain)!, 'LN1');
    });

    test('[SW1] every known type is read by the generated parser', () {
      final line = jsonEncode({...ask, 'tool_name': 5});
      final plain = jsonDecode(line) as Map<String, dynamic>;
      expect(
        () => SessionEvent.fromJson(plain),
        throwsA(isA<TypeError>()),
        reason: '[SW1] the hand parser throws on it',
      );
      final e = sessionEventFromWire(wireDecode(line), plain)!;
      expect(e.permissionId, 'perm-1', reason: '[SW1] read, and kept');
      expect(e.toolName, isNull, reason: '[SW1] the wrong-typed field null');
      expect(e.seq, 4, reason: '[SW1]');
    });

    test(
      '[CX5] a type outside wireOps is no event, with a tree or without',
      () {
        const line =
            '{"type":"future_event","session_id":"s","seq":2,"text":"t"}';
        final plain = jsonDecode(line) as Map<String, dynamic>;
        expect(
          sessionEventFromWire(wireDecode(line), plain),
          isNull,
          reason: '[CX5] dropped before the reducer',
        );
        expect(
          sessionEventFromWire(null, plain),
          isNull,
          reason: '[CX5] dropped when the exact-text decoder refused the frame',
        );
      },
    );

    test('[CX5] a dropped unknown type is counted as a Receive violation', () {
      const text =
          '{"v":1,"type":"event","payload":{"event":{"type":"future_event","session_id":"s","seq":2}}}';
      final validation = WireValidation(enabled: true);
      validation.observe(decodeFrame(text));
      expect(validation.total, 1, reason: '[CX5] counted once');
      expect(
        validation.counts.keys.single.toString(),
        'future_event /type',
        reason: '[CX5] by type and path',
      );
    });

    test(
      '[FB1] a frame the exact-text decoder refuses falls back to jsonDecode',
      () {
        const text =
            '{"v":1,"type":"event","payload":{"event":{"type":"plan","session_id":"s","seq":3}}}';
        final frame = decodeFrame(
          text,
          wire: (_) => throw const FormatException('refused'),
        );
        expect(frame.wire, isNull, reason: '[FB1] no exact-text tree');
        expect(frame.map['type'], 'event', reason: '[FB1] the jsonDecode map');
        final ev = sessionEventFromWire(
          null,
          (frame.map['payload'] as Map<String, dynamic>)['event']
              as Map<String, dynamic>,
        );
        expect(ev!.seq, 3, reason: '[FB1] read by SessionEvent.fromJson');
      },
    );

    test(
      '[FB1] an envelope with no tree, or no object payload, has no wirePayload',
      () {
        final map = {
          'v': 1,
          'type': 'event',
          'payload': <String, dynamic>{'a': 1},
        };
        expect(
          Envelope.fromJson(map).wirePayload,
          isNull,
          reason: '[FB1] no tree',
        );
        final listPayload = decodeFrame('{"v":1,"type":"x","payload":[1]}');
        expect(
          Envelope.fromJson(
            listPayload.map,
            wire: listPayload.wire,
          ).wirePayload,
          isNull,
          reason: '[FB1] a payload that is not an object',
        );
        final ok = decodeFrame('{"v":1,"type":"x","payload":{"n":1}}');
        expect(Envelope.fromJson(ok.map, wire: ok.wire).wirePayload, {
          'n': const WireNumber('1'),
        }, reason: '[CS1] the payload tree');
      },
    );

    test('[FB1] a frame nested deeper than the decoder reads falls back', () {
      final deep =
          '{"v":1,"type":"x","payload":{"a":${'[' * 5000}${']' * 5000}}}';
      final frame = decodeFrame(deep);
      expect(frame.wire, isNull, reason: '[FB1] refused, not a stack overflow');
      expect(frame.map['type'], 'x', reason: '[FB1] read by jsonDecode');
    });

    test('[FB1] a frame that is not an object is refused', () {
      expect(() => decodeFrame('[1]'), throwsFormatException, reason: '[FB1]');
    });

    test('[FB1] a frame both decoders refuse still throws, as today', () {
      expect(
        () => decodeFrame('{not json'),
        throwsFormatException,
        reason: '[FB1]',
      );
    });

    test(
      '[CS1] decodeFrame keeps the exact-text tree beside the plain map',
      () {
        final frame = decodeFrame(
          '{"v":1,"type":"event","payload":{"n":2.50}}',
        );
        expect(
          ((frame.wire! as Map)['payload'] as Map)['n'],
          const WireNumber('2.50'),
        );
        expect(
          (frame.map['payload'] as Map)['n'],
          2.5,
          reason: '[CS1] the plain form',
        );
      },
    );
  });

  group('the call sites', () {
    late _Daemon daemon;

    setUp(() async {
      SharedPreferences.setMockInitialValues({});
      daemon = await _Daemon.start();
    });

    tearDown(() => daemon.close());

    Future<McremoteClient> connect() async {
      final client = McremoteClient(
        settings: SettingsStore(secure: _MemorySecureStorage()),
      );
      addTearDown(() async {
        await client.disconnect();
        await client.dispose();
      });
      await client.connect(
        hostInput: daemon.hostInput,
        token: 'tok',
        fingerprint: fpA,
        mode: TlsMode.selfsigned,
        transport: TransportMode.mesh,
        enableAutoReconnect: false,
        allowTransportFallback: false,
      );
      return client;
    }

    test('[CS1] a live event is read from the exact-text tree', () async {
      daemon.push = lenientPlan;
      final before = wireTreeReads;
      final client = McremoteClient(
        settings: SettingsStore(secure: _MemorySecureStorage()),
      );
      addTearDown(() async {
        await client.disconnect();
        await client.dispose();
      });
      final first = client.events.first;
      await client.connect(
        hostInput: daemon.hostInput,
        token: 'tok',
        fingerprint: fpA,
        mode: TlsMode.selfsigned,
        transport: TransportMode.mesh,
        enableAutoReconnect: false,
        allowTransportFallback: false,
      );
      expectLenient(await first.timeout(const Duration(seconds: 10)), 'CS1');
      expect(
        wireTreeReads,
        before + 1,
        reason: '[CS1] through sessionEventFromWire',
      );
    });

    test(
      '[CS1] a live event sent as the payload itself is read from the tree',
      () async {
        daemon.push = lenientPlan;
        daemon.pushBare = true;
        final before = wireTreeReads;
        final client = McremoteClient(
          settings: SettingsStore(secure: _MemorySecureStorage()),
        );
        addTearDown(() async {
          await client.disconnect();
          await client.dispose();
        });
        final first = client.events.first;
        await client.connect(
          hostInput: daemon.hostInput,
          token: 'tok',
          fingerprint: fpA,
          mode: TlsMode.selfsigned,
          transport: TransportMode.mesh,
          enableAutoReconnect: false,
          allowTransportFallback: false,
        );
        expectLenient(await first.timeout(const Duration(seconds: 10)), 'CS1');
        expect(
          wireTreeReads,
          before + 1,
          reason: '[CS1] the bare payload is the tree',
        );
      },
    );

    test('[CS2] a history page is read from the exact-text tree', () async {
      final client = await connect();
      final before = wireTreeReads;
      final events = await client.sessionHistory('s');
      expect(events, hasLength(1), reason: '[CS2]');
      expectLenient(events.single, 'CS2');
      expect(
        wireTreeReads,
        before + 1,
        reason: '[CS2] through sessionEventFromWire',
      );
    });

    test(
      '[CS3] an earlier history page is read from the exact-text tree',
      () async {
        final client = await connect();
        final before = wireTreeReads;
        final page = await client.sessionHistoryNewest('s', beforeSeq: 9);
        expect(page.events, hasLength(1), reason: '[CS3]');
        expectLenient(page.events.single, 'CS3');
        expect(
          wireTreeReads,
          before + 1,
          reason: '[CS3] through sessionEventFromWire',
        );
      },
    );

    test('[CS4] pending asks are read from the exact-text tree', () async {
      final client = await connect();
      final before = wireTreeReads;
      final asks = await client.pendingAsks();
      expect(asks, hasLength(1), reason: '[CS4]');
      expect(asks.single.seq, 4, reason: '[CS4]');
      expect(
        wireTreeReads,
        before + 1,
        reason: '[CS4] through sessionEventFromWire',
      );
    });
  });
}
