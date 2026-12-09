// Rows V4 and PC1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD6, AD83): in debug and profile builds the phone checks each received
// event and payload, counts violations per type and path, shows one line on
// Recent errors and records the first of each through ErrorRecorder; a release
// build checks nothing; nothing throws.
import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/diagnostics/error_recorder.dart';
import 'package:magic_cli_remote/data/local/settings_store.dart';
import 'package:magic_cli_remote/data/protocol/pair_uri.dart';
import 'package:magic_cli_remote/data/protocol/wire_frames.dart';
import 'package:magic_cli_remote/data/protocol/wire_validation.dart';
import 'package:magic_cli_remote/features/settings/recent_errors_screen.dart';
import 'package:magic_cli_remote/state/app_providers.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// A plan event whose `entries` is a string: one violation at /entries.
const badPlan =
    '{"v":1,"type":"event","payload":{"event":{"type":"plan","session_id":"s",'
    '"timestamp":"2026-01-01T00:00:00Z","entries":"nope"}}}';

/// A session list whose `sessions` is a number: one violation at /sessions.
const badList =
    '{"v":1,"type":"session.list_result","id":"r1","payload":{"sessions":7}}';

const goodPlan =
    '{"v":1,"type":"event","payload":{"event":{"type":"plan","session_id":"s",'
    '"timestamp":"2026-01-01T00:00:00Z","entries":[]}}}';

List<Object> recorded = [];

/// The platform's own HTTP client, past the test binding's mock.
class _RealHttp extends HttpOverrides {}

/// A payload whose every read throws: the check itself fails.
class _ThrowingMap extends MapBase<String, Object?> {
  @override
  Object? operator [](Object? key) => throw StateError('unreadable');
  @override
  void operator []=(String key, Object? value) {}
  @override
  void clear() {}
  @override
  Iterable<String> get keys => throw StateError('unreadable');
  @override
  Object? remove(Object? key) => null;
}

WireValidation counting({bool enabled = true}) =>
    WireValidation(enabled: enabled, recordFirst: recorded.add);

void main() {
  setUp(() => recorded = []);

  test('[PC1] violations are counted per type and path', () {
    final v = counting();
    v.observe(decodeFrame(badPlan));
    v.observe(decodeFrame(badPlan));
    v.observe(decodeFrame(badList));
    v.observe(decodeFrame(goodPlan));
    expect(v.total, 3);
    expect(v.counts, {
      const WireViolationKey('plan', '/entries'): 2,
      const WireViolationKey('session.list_result', '/sessions'): 1,
    });
  });

  test(
    '[PC1] the summary names the total and the most frequent type and path',
    () {
      final v = counting();
      expect(v.summary, isNull);
      v.observe(decodeFrame(badList));
      v.observe(decodeFrame(badPlan));
      v.observe(decodeFrame(badPlan));
      expect(v.summary, '3 wire violations; most often plan /entries (2)');
    },
  );

  test('[PC1] the first violation of each type and path is recorded once', () {
    final v = counting();
    v.observe(decodeFrame(badPlan));
    v.observe(decodeFrame(badPlan));
    v.observe(decodeFrame(badList));
    expect(recorded.map((e) => e.toString()), [
      'wire violation in plan at /entries: want an array',
      'wire violation in session.list_result at /sessions: want an array',
    ]);
    expect(recorded.first, isA<WireViolationError>());
  });

  test('[V4] a release build checks nothing', () {
    final v = counting(enabled: false);
    v.observe(decodeFrame(badPlan));
    expect(v.total, 0);
    expect(v.summary, isNull);
    expect(recorded, isEmpty);
    expect(WireValidation.buildChecks(debug: false, profile: false), isFalse);
    expect(WireValidation.buildChecks(debug: true, profile: false), isTrue);
    expect(WireValidation.buildChecks(debug: false, profile: true), isTrue);
  });

  test('[V4] a violation never throws, whatever the frame holds', () {
    final v = counting();
    for (final text in [
      '{"v":1,"type":"event"}',
      '{"v":1,"type":"event","payload":7}',
      '{"v":1,"type":"event","payload":{"event":[1]}}',
      '{"v":1,"type":"session.list_result","payload":"x"}',
      '{"v":1,"type":"no.such_type","payload":{"a":1}}',
      '{"v":1,"type":"ok"}',
      '{"v":1,"type":"ok","payload":null}',
      '{"v":1,"type":7,"payload":{"a":1}}',
    ]) {
      expect(() => v.observe(decodeFrame(text)), returnsNormally, reason: text);
    }
    v.observe(DecodedFrame(const {'type': 'event'}, null));
    // Event payload 7 is not an object (EventPayload), and an event that is an
    // array is not one either (the union, under the envelope type, since it
    // names no type of its own); session.list_result "x" is not an object. An
    // absent or null payload, an unknown type, a type that is not a string and
    // a frame with no exact-text tree are not checked.
    expect(v.counts, {
      const WireViolationKey('event', ''): 2,
      const WireViolationKey('session.list_result', ''): 1,
    });
  });

  test('[PC1] on a tie the summary names the first type and path', () {
    final v = counting();
    v.observe(decodeFrame(badList));
    v.observe(decodeFrame(badPlan));
    expect(v.summary, '2 wire violations; most often plan /entries (1)');
  });

  test(
    '[PC3] listeners hear a frame that adds to the count, not a clean one',
    () {
      final v = counting();
      addTearDown(v.dispose);
      var heard = 0;
      v.addListener(() => heard++);
      v.observe(decodeFrame(goodPlan));
      expect(heard, 0);
      v.observe(decodeFrame(badPlan));
      expect(heard, 1);
    },
  );

  test('[V4] a check that throws never reaches the frame', () {
    final printed = <String?>[];
    final saved = debugPrint;
    debugPrint = (message, {wrapWidth}) => printed.add(message);
    addTearDown(() => debugPrint = saved);
    final v = counting();
    final frame = DecodedFrame(const {}, {
      'type': 'event',
      'payload': _ThrowingMap(),
    });
    expect(() => v.observe(frame), returnsNormally);
    expect(printed, ['mcremote: wire check failed: Bad state: unreadable']);
    expect(v.total, 0);
  });

  test('[PC2] a recorder that throws costs only its own record', () {
    final printed = <String?>[];
    final saved = debugPrint;
    debugPrint = (message, {wrapWidth}) => printed.add(message);
    addTearDown(() => debugPrint = saved);
    final v = WireValidation(
      enabled: true,
      recordFirst: (_) => throw StateError('diary full'),
    );
    // Two violations in one frame: /entries and /session_id.
    const twoBad =
        '{"v":1,"type":"event","payload":{"event":{"type":"plan","session_id":5,'
        '"timestamp":"2026-01-01T00:00:00Z","entries":"nope"}}}';
    expect(() => v.observe(decodeFrame(twoBad)), returnsNormally);
    expect(v.counts, {
      const WireViolationKey('plan', '/entries'): 1,
      const WireViolationKey('plan', '/session_id'): 1,
    });
    expect(printed, [
      'mcremote: wire violation not recorded: Bad state: diary full',
      'mcremote: wire violation not recorded: Bad state: diary full',
    ]);
  });

  test(
    '[V4] an unknown envelope type is accepted on receipt; an unknown event type is counted (CX5)',
    () {
      final v = counting();
      v.observe(
        decodeFrame('{"v":1,"type":"from.the_future","payload":{"a":1}}'),
      );
      expect(v.total, 0, reason: 'an envelope type the map lacks: unchecked');
      v.observe(
        decodeFrame(
          '{"v":1,"type":"event","payload":{"event":{"type":"from_the_future"}}}',
        ),
      );
      expect(v.counts, {
        const WireViolationKey('from_the_future', '/type'): 1,
      }, reason: '[CX5] the event union is closed on receipt');
    },
  );

  test(
    '[V4] an extra key beside the event is counted under the envelope type',
    () {
      final v = counting();
      v.observe(
        decodeFrame(
          '{"v":1,"type":"event","payload":{"extra":1,"event":{"type":"plan",'
          '"session_id":"s","timestamp":"2026-01-01T00:00:00Z"}}}',
        ),
      );
      expect(v.counts, {const WireViolationKey('event', '/extra'): 1});
    },
  );

  group('Recent errors', () {
    setUp(() => SharedPreferences.setMockInitialValues({}));

    Future<void> pump(WidgetTester tester, WireValidation v) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            settingsStoreProvider.overrideWithValue(SettingsStore()),
            wireValidationProvider.overrideWithValue(v),
          ],
          child: const MaterialApp(home: RecentErrorsScreen()),
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('[PC1] one line shows the count when there are violations', (
      tester,
    ) async {
      final v = counting();
      v.observe(decodeFrame(badPlan));
      await pump(tester, v);
      expect(find.byKey(const Key('wire-violations-line')), findsOneWidget);
      expect(
        find.text('1 wire violation; most often plan /entries (1)'),
        findsOneWidget,
      );
      expect(find.byKey(const Key('recent-errors-empty')), findsOneWidget);
    });

    testWidgets('[PC1] no line when nothing was counted', (tester) async {
      await pump(tester, counting());
      expect(find.byKey(const Key('wire-violations-line')), findsNothing);
    });

    testWidgets('[PC3] the line follows the count while the screen is open', (
      tester,
    ) async {
      final v = counting();
      await pump(tester, v);
      expect(find.byKey(const Key('wire-violations-line')), findsNothing);
      v.observe(decodeFrame(badPlan));
      await tester.pump();
      expect(
        find.text('1 wire violation; most often plan /entries (1)'),
        findsOneWidget,
      );
      v.observe(decodeFrame(badPlan));
      await tester.pump();
      expect(
        find.text('2 wire violations; most often plan /entries (2)'),
        findsOneWidget,
      );
    });
  });

  test('[V4] the client checks what it receives', () async {
    SharedPreferences.setMockInitialValues({});
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    unawaited(
      server.forEach((request) async {
        final socket = await WebSocketTransformer.upgrade(request);
        socket.listen((raw) {
          final req = jsonDecode(raw as String) as Map<String, dynamic>;
          if (req['type'] == 'auth') {
            socket.add(
              jsonEncode({
                'v': 1,
                'type': 'auth_ok',
                'id': req['id'],
                'payload': {'device_id': 'dev', 'device_name': 'dev'},
              }),
            );
            socket.add(badPlan);
          }
        });
      }),
    );
    final v = counting();
    final client = McremoteClient(wireValidation: v);
    addTearDown(() async {
      await client.disconnect();
      await server.close(force: true);
    });
    // The widget tests above install a mock HTTP client for the whole file;
    // this one needs the real loopback WebSocket.
    await HttpOverrides.runWithHttpOverrides(() async {
      await client.connect(
        hostInput:
            'ws://${InternetAddress.loopbackIPv4.address}:${server.port}',
        token: 'mcr_dev',
        mode: TlsMode.off,
      );
      for (var i = 0; i < 100 && v.total == 0; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 10));
      }
    }, _RealHttp());
    expect(v.counts[const WireViolationKey('plan', '/entries')], 1);
  });

  test(
    '[CX5] the client drops an event of an unknown type and counts it',
    () async {
      SharedPreferences.setMockInitialValues({});
      const unknown =
          '{"v":1,"type":"event","payload":{"event":{"type":"from_the_future","session_id":"s"}}}';
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      unawaited(
        server.forEach((request) async {
          final socket = await WebSocketTransformer.upgrade(request);
          socket.listen((raw) {
            final req = jsonDecode(raw as String) as Map<String, dynamic>;
            if (req['type'] == 'auth') {
              socket.add(
                jsonEncode({
                  'v': 1,
                  'type': 'auth_ok',
                  'id': req['id'],
                  'payload': {'device_id': 'dev', 'device_name': 'dev'},
                }),
              );
              socket.add(unknown);
              socket.add(goodPlan);
            }
          });
        }),
      );
      final v = counting();
      final client = McremoteClient(wireValidation: v);
      final seen = <String>[];
      final sub = client.events.listen((e) => seen.add(e.type));
      addTearDown(() async {
        await sub.cancel();
        await client.disconnect();
        await server.close(force: true);
      });
      await HttpOverrides.runWithHttpOverrides(() async {
        await client.connect(
          hostInput:
              'ws://${InternetAddress.loopbackIPv4.address}:${server.port}',
          token: 'mcr_dev',
          mode: TlsMode.off,
        );
        for (var i = 0; i < 100 && seen.isEmpty; i++) {
          await Future<void>.delayed(const Duration(milliseconds: 10));
        }
      }, _RealHttp());
      expect(seen, ['plan'], reason: '[CX5] only the known event arrives');
      expect(v.counts[const WireViolationKey('from_the_future', '/type')], 1);
    },
  );

  test('[PC1] the app records through ErrorRecorder', () async {
    SharedPreferences.setMockInitialValues({});
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final v = container.read(wireValidationProvider);
    v.observe(decodeFrame(badPlan));
    v.observe(decodeFrame(badPlan));
    await Future<void>.delayed(Duration.zero);
    final got = await container.read(errorRecorderProvider).recent();
    expect(got.map((e) => e.message), [
      'wire violation in plan at /entries: want an array',
    ]);
    expect(got.single.source, ErrorSource.app);
  });

  test('[PC1] the app client counts into the counter Recent errors reads', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    expect(
      container.read(mcremoteClientProvider).debugWireValidation,
      same(container.read(wireValidationProvider)),
    );
  });
}
