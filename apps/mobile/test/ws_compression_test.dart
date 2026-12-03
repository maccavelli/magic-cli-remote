// Rows D6 and N13a of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md:
// the phone's WebSocket dial offers permessage-deflate, both directly
// (mcremote_client.dart, the mesh dial) and on the inner dial through the relay.
// A local TLS daemon records the Sec-WebSocket-Extensions header of each upgrade.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/local/settings_store.dart';
import 'package:magic_cli_remote/data/protocol/pair_uri.dart';
import 'package:magic_cli_remote/data/protocol/transport_policy.dart';
import 'package:magic_cli_remote/data/ws/mcremote_client.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'support/test_certs.dart';

/// A TLS mcremote listener that answers auth and records each upgrade's
/// extension offer.
class _Daemon {
  _Daemon._(this._server);

  final HttpServer _server;
  final offers = <String?>[];

  static Future<_Daemon> start() async {
    final ctx = SecurityContext()
      ..useCertificateChainBytes(certA.codeUnits)
      ..usePrivateKeyBytes(keyA.codeUnits);
    final server = await HttpServer.bindSecure('127.0.0.1', 0, ctx);
    final daemon = _Daemon._(server);
    server.listen((req) async {
      daemon.offers.add(req.headers.value('sec-websocket-extensions'));
      final ws = await WebSocketTransformer.upgrade(req);
      ws.listen((raw) {
        final env = jsonDecode(raw as String) as Map<String, dynamic>;
        if (env['type'] != 'auth') return;
        ws.add(
          jsonEncode({
            'v': 1,
            'type': 'auth_ok',
            'id': env['id'],
            'payload': {'device_id': 'dev-1', 'device_name': 'test'},
          }),
        );
      }, onError: (_) {});
    }, onError: (_) {});
    return daemon;
  }

  int get port => _server.port;
  String get hostInput => 'wss://127.0.0.1:$port';
  Future<void> close() => _server.close(force: true);
}

/// A relay that joins, then splices the phone's inner bytes to the daemon.
class _Relay {
  _Relay._(this._server);

  final HttpServer _server;

  static Future<_Relay> start({required int daemonPort}) async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((req) async {
      final ws = await WebSocketTransformer.upgrade(req);
      Socket? upstream;
      ws.listen(
        (frame) async {
          if (frame is String) {
            final env = jsonDecode(frame) as Map<String, dynamic>;
            if (env['type'] != 'join') return;
            final sock = await Socket.connect(
              InternetAddress.loopbackIPv4,
              daemonPort,
            );
            upstream = sock;
            sock.listen(
              ws.add,
              onDone: () => ws.close(),
              onError: (_) => ws.close(),
              cancelOnError: true,
            );
            ws.add(jsonEncode({'v': 1, 'type': 'join_ok', 'id': env['id']}));
            return;
          }
          upstream?.add(frame as List<int>);
        },
        onDone: () => upstream?.destroy(),
        onError: (_) => upstream?.destroy(),
        cancelOnError: true,
      );
    }, onError: (_) {});
    return _Relay._(server);
  }

  String get base => 'ws://127.0.0.1:${_server.port}';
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
  late _Daemon daemon;

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    daemon = await _Daemon.start();
  });

  tearDown(() => daemon.close());

  McremoteClient newClient() {
    final client = McremoteClient(
      settings: SettingsStore(secure: _MemorySecureStorage()),
    );
    addTearDown(() async {
      await client.disconnect();
      await client.dispose();
    });
    return client;
  }

  test('[D6] the direct dial offers permessage-deflate', () async {
    final client = newClient();
    await client.connect(
      hostInput: daemon.hostInput,
      token: 'tok',
      fingerprint: fpA,
      mode: TlsMode.selfsigned,
      transport: TransportMode.mesh,
      enableAutoReconnect: false,
      allowTransportFallback: false,
    );
    expect(
      client.state,
      McConnectionState.connected,
      reason: '[D6] the dial completes',
    );
    expect(daemon.offers, hasLength(1), reason: '[D6] one upgrade');
    expect(
      daemon.offers.single,
      contains('permessage-deflate'),
      reason: '[D6] the offer',
    );
  });

  test(
    '[N13a] the inner dial through the relay offers permessage-deflate',
    () async {
      final relay = await _Relay.start(daemonPort: daemon.port);
      addTearDown(relay.close);
      final client = newClient();
      await client.connect(
        hostInput: daemon.hostInput,
        token: 'tok',
        fingerprint: fpA,
        mode: TlsMode.selfsigned,
        transport: TransportMode.relay,
        relayUrl: relay.base,
        relayHostId: 'mac-host',
        enableAutoReconnect: false,
        allowTransportFallback: false,
      );
      expect(
        client.state,
        McConnectionState.connected,
        reason: '[N13a] the dial completes',
      );
      expect(
        client.activeTransport,
        TransportMode.relay,
        reason: '[N13a] through the relay',
      );
      expect(daemon.offers, hasLength(1), reason: '[N13a] one inner upgrade');
      expect(
        daemon.offers.single,
        contains('permessage-deflate'),
        reason: '[N13a] the inner offer',
      );
    },
  );
}
