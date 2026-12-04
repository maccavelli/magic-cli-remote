// Row D5 (payload cases) of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD63, AD64; the P7 review): the shapes the uniform payload fixtures do not
// exercise. Written by hand.
@TestOn('vm')
library;

import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

String roundTrip(String def, Map<String, Object?> frame) {
  final v = wirePayloadReaders[def]!(wireDecode(jsonEncode(frame)))!;
  return wireEncode(v.toWire());
}

void main() {
  test('[D5] a null map value is written back as null, as Go writes it', () {
    final out = roundTrip('protocol.CodexExecutionWritePayload', {
      'env': {'A': null, 'B': 'b'},
    });
    expect(
      out,
      contains(jsonEncode({'A': null, 'B': 'b'})),
      reason: '[D5] env',
    );
  });

  test(
    '[D5] a raw field sent as JSON null is written back; an absent one is not',
    () {
      final sent = roundTrip('protocol.PermissionReceiptRequestPayload', {
        'statement': null,
      });
      expect(sent, contains('"statement":null'), reason: '[D5] sent as null');
      final absent = WirePermissionReceiptRequestPayload.fromWire(
        wireDecode('{"session_id":"s"}'),
      )!;
      expect(absent.statement, isNull, reason: '[D5] not sent');
    },
  );

  test('[D5] map keys follow Go\'s byte order, not UTF-16 order', () {
    final high = String.fromCharCode(0xE000);
    final emoji = String.fromCharCode(0x1F600);
    final out = roundTrip('protocol.QuestionRespondPayload', {
      'session_id': 's',
      'question_id': 'q',
      'answers': {
        emoji: ['2'],
        high: ['1'],
      },
    });
    expect(
      out.indexOf(high) < out.indexOf(emoji),
      isTrue,
      reason: '[D5] U+E000 sorts before U+1F600 in UTF-8',
    );
  });

  test('[D5] a key that is a prefix of another sorts first, as in Go', () {
    final out = roundTrip('protocol.QuestionRespondPayload', {
      'session_id': 's',
      'question_id': 'q',
      'answers': {
        'ab': ['2'],
        'a': ['1'],
        'b': ['3'],
      },
    });
    expect(
      out,
      contains('{"a":["1"],"ab":["2"],"b":["3"]}'),
      reason: '[D5] a < ab < b',
    );
  });

  test('[D5] the JSON-null marker of a raw field is written as null', () {
    expect(
      wireEncode({'a': wireJsonNull}),
      '{"a":null}',
      reason: '[D5] encoded as null',
    );
    expect(wirePlain(wireJsonNull), isNull, reason: '[D5] plain null');
  });
}
