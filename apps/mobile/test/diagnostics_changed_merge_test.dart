// Row DC1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD45): the reducer folds a `diagnostics_changed` frame into the session's
// `diagnosticsChangedSeq`, never lowering it and drawing no transcript row, and
// an open diagnostics sheet for that session reloads its report once when it
// rises. A frame for another session, or one whose seq is equal or lower,
// changes nothing and reloads nothing.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/features/chat/diagnostics_sheet.dart';
import 'package:magic_cli_remote/state/app_providers.dart';
import 'package:magic_cli_remote/state/transcripts_notifier.dart';

SessionEvent changed(String sessionId, int seq) =>
    SessionEvent(type: 'diagnostics_changed', sessionId: sessionId, seq: seq);

class _DiagClient extends McremoteClient {
  int loads = 0;

  @override
  Future<List<SessionEvent>> sessionHistory(
    String sessionId, {
    int limit = kHistoryFetchLimit,
  }) async => const [];

  @override
  Future<SessionDiagnostics> sessionDiagnostics(String sessionId) async {
    loads++;
    return SessionDiagnostics();
  }
}

void main() {
  group('[DC1] the reducer', () {
    const empty = SessionTranscript(sessionId: 's1');

    test('[DC1] a frame for the session takes its seq and draws no row', () {
      final t = applySessionEvent(empty, changed('s1', 5));
      expect(t.diagnosticsChangedSeq, 5, reason: '[DC1] the seq taken');
      expect(t.items, isEmpty, reason: '[DC1] no transcript row');
    });

    test('[DC1] an equal or lower seq changes nothing', () {
      final t = applySessionEvent(empty, changed('s1', 5));
      expect(
        identical(applySessionEvent(t, changed('s1', 5)), t),
        isTrue,
        reason: '[DC1] equal',
      );
      expect(
        identical(applySessionEvent(t, changed('s1', 3)), t),
        isTrue,
        reason: '[DC1] lower',
      );
    });

    test('[DC1] a frame for another session changes nothing', () {
      expect(
        identical(applySessionEvent(empty, changed('s2', 9)), empty),
        isTrue,
        reason: '[DC1]',
      );
    });
  });

  group('[DC1] the diagnostics sheet', () {
    late _DiagClient client;
    late ProviderContainer container;

    Future<void> pumpSheet(WidgetTester tester) async {
      client = _DiagClient();
      await tester.pumpWidget(
        ProviderScope(
          overrides: [mcremoteClientProvider.overrideWithValue(client)],
          child: const MaterialApp(
            home: Scaffold(body: DiagnosticsSheet(sessionId: 's1')),
          ),
        ),
      );
      await tester.pumpAndSettle();
      container = ProviderScope.containerOf(
        tester.element(find.byType(DiagnosticsSheet)),
      );
    }

    Future<void> send(WidgetTester tester, SessionEvent ev) async {
      container.read(transcriptsProvider.notifier).debugOnEvent(ev);
      await tester.pumpAndSettle();
    }

    testWidgets(
      '[DC1] an open sheet reloads once when its session\'s seq rises',
      (tester) async {
        await pumpSheet(tester);
        expect(client.loads, 1, reason: '[DC1] the first load, on open');
        await send(tester, changed('s1', 5));
        expect(client.loads, 2, reason: '[DC1] one reload');
      },
    );

    testWidgets('[DC1] an equal or lower seq reloads nothing', (tester) async {
      await pumpSheet(tester);
      await send(tester, changed('s1', 5));
      await send(tester, changed('s1', 5));
      await send(tester, changed('s1', 4));
      expect(client.loads, 2, reason: '[DC1] only the rise reloaded');
    });

    testWidgets('[DC1] another session\'s frame reloads nothing', (
      tester,
    ) async {
      await pumpSheet(tester);
      await send(tester, changed('s2', 7));
      expect(client.loads, 1, reason: '[DC1] not this session');
    });
  });
}
