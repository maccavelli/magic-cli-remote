// Rows RL3 and RL6 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD50, AD120): the phone
// shows the relay's `bad_payload` refusal of its `join`, retries it once per dial episode, and treats a second
// one in the episode as permanent. A join_ok, or a connect the user starts, begins a new episode.
@TestOn('vm')
library;

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/local/settings_store.dart';
import 'package:magic_cli_remote/data/protocol/pair_uri.dart';
import 'package:magic_cli_remote/data/protocol/transport_policy.dart';
import 'package:magic_cli_remote/data/ws/mc_exception.dart';
import 'package:magic_cli_remote/data/ws/mcremote_client.dart';
import 'package:magic_cli_remote/data/ws/relay_transport.dart';
import 'package:shared_preferences/shared_preferences.dart';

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

const refusalMessage = 'invalid join payload: /payload/host_id: want a string';

/// A join plane that answers each `join`, in order, with the scripted verdict:
/// 'bad_payload' (an error envelope) or 'join_ok' (then it drops the socket, so
/// the inner TLS hop that follows fails).
class _Relay {
  _Relay._(this._server, this.script);

  final HttpServer _server;
  final List<String> script;
  int joins = 0;

  static Future<_Relay> start(List<String> script) async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final relay = _Relay._(server, script);
    server.listen((req) async {
      final ws = await WebSocketTransformer.upgrade(req);
      ws.listen((raw) {
        if (raw is! String) return;
        final env = jsonDecode(raw) as Map<String, dynamic>;
        if (env['type'] != 'join') return;
        final verdict = relay.script[relay.joins++ % relay.script.length];
        if (verdict == 'join_ok') {
          ws.add(
            jsonEncode({
              'v': 1,
              'type': 'join_ok',
              'id': env['id'],
              'payload': {'session_id': 's-${relay.joins}'},
            }),
          );
          unawaited(ws.close());
        } else {
          final code = verdict == 'unauthorized'
              ? 'unauthorized'
              : 'bad_payload';
          ws.add(
            jsonEncode({
              'v': 1,
              'type': 'error',
              'id': env['id'],
              'payload': {'code': code, 'message': refusalMessage},
            }),
          );
        }
      }, onError: (_) {});
    }, onError: (_) {});
    return relay;
  }

  String get base => 'ws://127.0.0.1:${_server.port}';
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

Future<McException> _dial(
  McremoteClient c,
  _Relay relay, {
  required bool userInitiated,
}) async {
  try {
    await c.connect(
      hostInput: 'wss://mcremote.invalid:7531',
      token: 'tok',
      mode: TlsMode.off,
      transport: TransportMode.relay,
      relayUrl: relay.base,
      relayHostId: 'h1',
      enableAutoReconnect: false,
      allowTransportFallback: false,
      userInitiated: userInitiated,
    );
  } on McException catch (e) {
    return e;
  }
  fail('the dial was expected to fail');
}

/// A dial whose failure may be any error: after a join_ok the tunnel fails on
/// the inner hop, not as a refusal.
Future<Object> _dialAny(
  McremoteClient c,
  _Relay relay, {
  required bool userInitiated,
}) async {
  try {
    await c.connect(
      hostInput: 'wss://mcremote.invalid:7531',
      token: 'tok',
      mode: TlsMode.off,
      transport: TransportMode.relay,
      relayUrl: relay.base,
      relayHostId: 'h1',
      enableAutoReconnect: false,
      allowTransportFallback: false,
      userInitiated: userInitiated,
    );
  } catch (e) {
    return e;
  }
  fail('the dial was expected to fail');
}

void main() {
  setUp(() => SharedPreferences.setMockInitialValues({}));

  test('[RL3] the refusal reaches the connection as state error, code and '
      'message', () async {
    final relay = await _Relay.start(['bad_payload']);
    addTearDown(relay.close);
    final c = _client();
    final e = await _dial(c, relay, userInitiated: true);
    expect(e.code, 'bad_payload', reason: '[RL3] code');
    expect(e.message, 'relay join failed: $refusalMessage', reason: '[RL3]');
    expect(c.lastErrorCode, 'bad_payload', reason: '[RL3] lastErrorCode');
    expect(c.lastError, contains('relay join failed: $refusalMessage'));
    expect(c.state, McConnectionState.error, reason: '[RL3] state');
  });

  test('[RL3] the transport throws the refusal with its code', () async {
    final relay = await _Relay.start(['bad_payload']);
    addTearDown(relay.close);
    await expectLater(
      RelayTransport.open(relayBase: relay.base, hostId: 'h1'),
      throwsA(
        isA<McException>()
            .having((e) => e.code, 'code', 'bad_payload')
            .having(
              (e) => e.message,
              'message',
              'relay join failed: $refusalMessage',
            ),
      ),
    );
  });

  test('[RL6] refused twice in one episode: the second is permanent', () async {
    final relay = await _Relay.start(['bad_payload', 'bad_payload']);
    addTearDown(relay.close);
    final c = _client();
    final first = await _dial(c, relay, userInitiated: true);
    expect(first.permanent, isFalse, reason: '[RL6] the first is retried');
    final second = await _dial(c, relay, userInitiated: false);
    expect(second.permanent, isTrue, reason: '[RL6] the second is permanent');
    expect(second.code, 'bad_payload');
    expect(c.lastError, contains('relay join failed: $refusalMessage'));
    expect(c.state, McConnectionState.error);
  });

  test('[RL6] refused once then accepted: a later refusal is a first '
      'again', () async {
    final relay = await _Relay.start(['bad_payload', 'join_ok', 'bad_payload']);
    addTearDown(relay.close);
    final c = _client();
    expect((await _dial(c, relay, userInitiated: true)).permanent, isFalse);
    // The join is accepted; whatever fails after it is not a refusal.
    final accepted = await _dialAny(c, relay, userInitiated: false);
    expect(
      accepted is McException && accepted.code == 'bad_payload',
      isFalse,
      reason: '[RL6] join_ok',
    );
    final third = await _dial(c, relay, userInitiated: false);
    expect(third.code, 'bad_payload');
    expect(
      third.permanent,
      isFalse,
      reason: '[RL6] join_ok reset the episode\'s count',
    );
  });

  test('[RL6] another refusal passes through and is not counted', () async {
    final relay = await _Relay.start(['unauthorized', 'bad_payload']);
    addTearDown(relay.close);
    final c = _client();
    final denied = await _dial(c, relay, userInitiated: true);
    expect(denied.code, 'unauthorized', reason: '[RL6] its own code');
    expect(denied.permanent, isTrue, reason: '[RL6] unauthorized stays so');
    final refused = await _dial(c, relay, userInitiated: false);
    expect(refused.code, 'bad_payload');
    expect(
      refused.permanent,
      isFalse,
      reason: '[RL6] only bad_payload counts toward the retry',
    );
  });

  test('[RL6] refused, user reconnect, refused once: not permanent', () async {
    final relay = await _Relay.start(['bad_payload']);
    addTearDown(relay.close);
    final c = _client();
    expect((await _dial(c, relay, userInitiated: true)).permanent, isFalse);
    final again = await _dial(c, relay, userInitiated: true);
    expect(again.code, 'bad_payload');
    expect(
      again.permanent,
      isFalse,
      reason: '[RL6] a connect the user starts begins a new episode',
    );
  });
}
