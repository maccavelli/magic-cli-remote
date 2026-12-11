// Rows X5c, D5 (Dart) and NT1 of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD63, AD64):
// every corpus frame, decoded by the generated parser and written back with the
// Go-wire-form encoder, equals the bytes Go wrote; numbers keep their text.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/chat/chat_models.dart';
import 'package:magic_cli_remote/data/chat/transcript_reducer.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/wire_frames.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/data/protocol/wire_state.dart';

import 'support/wire_dump.dart';

const corpusDir = '../../testdata/wire-corpus';

void main() {
  final cases = Directory(corpusDir).listSync().whereType<Directory>().toList()
    ..sort((a, b) => a.path.compareTo(b.path));

  test('[X5c] the corpus is there to round-trip', () {
    expect(cases.length, greaterThan(20), reason: '[X5c] read $corpusDir');
  });

  test('[D2] dumpTranscript compares every SessionTranscript field', () {
    expect(
      dumpTranscript(const SessionTranscript(sessionId: 's')).keys.toSet(),
      constructorParams('lib/data/chat/chat_models.dart', 'SessionTranscript'),
      reason: '[D2] a new field must be compared',
    );
  });

  for (final c in cases) {
    final name = c.uri.pathSegments.reversed.skip(1).first;
    test('[D2] $name: the swap folds to the same transcript', () {
      final lines = File(
        '${c.path}/events.jsonl',
      ).readAsLinesSync().where((l) => l.isNotEmpty).toList();
      final sessionId =
          (jsonDecode(lines.first) as Map<String, dynamic>)['session_id']
              as String;
      var hand = SessionTranscript(sessionId: sessionId);
      var swapped = SessionTranscript(sessionId: sessionId);
      for (final line in lines) {
        final plain = jsonDecode(line) as Map<String, dynamic>;
        hand = applySessionEvent(hand, SessionEvent.fromJson(plain));
        swapped = applySessionEvent(
          swapped,
          sessionEventFromWire(wireDecode(line), plain)!,
        );
      }
      expect(
        dumpTranscript(swapped),
        dumpTranscript(hand),
        reason: '[D2] $name',
      );
    });
  }

  // Row K2: the Dart fold of every case is byte-identical to the state.json
  // the Go fold wrote (internal/wire TestCorpusFold). A case whose events carry
  // plan_removed also checks row S8.
  for (final c in cases) {
    final name = c.uri.pathSegments.reversed.skip(1).first;
    test('[K2,S8] $name: the fold equals state.json byte for byte', () {
      final lines = File(
        '${c.path}/events.jsonl',
      ).readAsLinesSync().where((l) => l.isNotEmpty);
      final want = File('${c.path}/state.json').readAsStringSync();
      expect('${wireFoldLines(lines).doc()}\n', want, reason: '[K2,S8] $name');
    });
  }

  for (final c in cases) {
    final name = c.uri.pathSegments.reversed.skip(1).first;
    test('[X5c,D5] $name: each frame round-trips byte for byte', () {
      final lines = File('${c.path}/events.jsonl').readAsLinesSync();
      for (final (i, line) in lines.indexed) {
        if (line.isEmpty) continue;
        final ev = WireEvent.decode(line);
        expect(
          ev,
          isNotNull,
          reason: '[X5c,D5] $name:${i + 1} is a known type',
        );
        expect(
          wireEncode(ev!.toWire()),
          line,
          reason: '[X5c,D5] $name:${i + 1}',
        );
      }
    });
  }

  test('[NT1] every number keeps its text', () {
    for (final (used, cost, amount) in const [
      ('9007199254740993', '0.1', '1e-7'),
      ('0', '1e+21', '-0'),
      ('1', '0.0012358900000000001', '0.1'),
      ('2', '2.50', '1E+2'),
      ('3', '9007199254740993', '9007199254740993'),
    ]) {
      final line =
          '{"type":"usage_update","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
          '"usage":{"used":$used,"size":0,"cost_usd":$cost,"session_cost":{"amount":$amount,"currency":"USD"}}}';
      final ev = WireEvent.decode(line) as WireUsageUpdateEvent;
      expect(ev.usage!.costUsd!.text, cost, reason: '[NT1] cost_usd');
      expect(
        ev.usage!.sessionCost!.amount!.text,
        amount,
        reason: '[NT1] amount',
      );
      expect(wireEncode(ev.toWire()), line, reason: '[NT1] $line');
    }
  });

  test('[X5c] Go string escapes are written as Go writes them', () {
    const line =
        '{"type":"notice","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        r'"text":"\u003ca\u003e \u0026 \u2028\u2029 \b\f\n\r\t \u0001 \" \\ é 😀"}';
    final ev = WireEvent.decode(line)!;
    expect(wireEncode(ev.toWire()), line, reason: '[X5c] escapes');
  });

  test(
    '[X5c] a lone surrogate is written as U+FFFD, as Go writes invalid UTF-8',
    () {
      const line =
          '{"type":"notice","session_id":"s","timestamp":"2026-01-01T00:00:00Z","text":"a\\ud800b"}';
      final ev = WireEvent.decode(line)!;
      expect(
        wireEncode(ev.toWire()),
        '{"type":"notice","session_id":"s","timestamp":"2026-01-01T00:00:00Z","text":"a\\ufffdb"}',
        reason: '[X5c] lone surrogate',
      );
    },
  );

  test(
    '[NT1] the decoder reads every JSON form and the encoder writes it back',
    () {
      final v = wireDecode(
        r' { "a" : [ null , true , false , { } , [ ] , "\/\u00E9\u00e9" , -0.5e-3 ] } ',
      );
      expect(
        wireEncode(v),
        '{"a":[null,true,false,{},[],"/'
        '\u00e9\u00e9'
        '",-0.5e-3]}',
        reason: '[NT1] spacing dropped, the escapes read, the number kept',
      );
      expect(
        const WireNumber('1.0'),
        const WireNumber('1.0'),
        reason: '[NT1] equal by text',
      );
      expect(
        const WireNumber('1.0'),
        isNot(const WireNumber('1')),
        reason: '[NT1] not by value',
      );
      expect(
        {const WireNumber('2'): 1}[const WireNumber('2')],
        1,
        reason: '[NT1] hashes by text',
      );
      expect(
        const WireNumber('2.50').toString(),
        '2.50',
        reason: '[NT1] prints its text',
      );
      expect(
        const WireNumber('2.50').value,
        2.5,
        reason: '[NT1] the value jsonDecode gives',
      );
      expect(
        () => wireEncode(Object()),
        throwsArgumentError,
        reason: '[NT1] not a wire value',
      );
    },
  );

  test(
    '[D4] a frame that is not an object reads as no event of its own type',
    () {
      for (final cls in [
        WirePlanEntry.fromWire,
        WireUsage.fromWire,
        WirePlanEvent.fromWire,
      ]) {
        expect(cls('x'), isNull, reason: '[D4] a string is not an object');
      }
    },
  );

  test('[X5c] a pointer field holding 0 is written, as Go writes it (AD64)', () {
    for (final line in const [
      '{"type":"usage_update","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
          '"usage":{"used":0,"size":0,"cost_usd":0}}',
      '{"type":"question_request","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
          '"question_id":"q","questions":[{"id":"n","kind":"number","min":0,"max":0,'
          '"min_length":0,"max_length":0,"min_items":0,"max_items":0}]}',
    ]) {
      expect(
        wireEncode(WireEvent.decode(line)!.toWire()),
        line,
        reason: '[X5c] $line',
      );
    }
  });

  test('[NT1] text that is not JSON is refused', () {
    for (final bad in [
      '',
      '@',
      '"\\u00zz"',
      '[1,]',
      '{"a":1,}',
      'nul',

      '{"a":01}',
      '{"a":1.}',
      '{"a":-}',
      '{"a":"\\x"}',
      '{"a":1} x',
      '{"a"1}',
    ]) {
      expect(
        () => wireDecode(bad),
        throwsFormatException,
        reason: '[NT1] $bad',
      );
    }
  });
}
