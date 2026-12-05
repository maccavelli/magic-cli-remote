// Row DV2 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD82): the generated Dart validators agree with Go's, path for path and
// rule for rule. Both languages are held to the same committed expectations:
// each frame of testdata/wire-invalid/ must give exactly the violations its
// file lists, in order, and every corpus line and payload fixture must give
// none on send. internal/wire's TestInvalidFramesViolate is the Go half.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

const invalidDir = '../../testdata/wire-invalid';
const corpusDir = '../../testdata/wire-corpus';
const payloadDir = '../../testdata/wire-payloads';

/// Every rule Go words, by its fixed prefix; each must be shown by a frame.
const ruleKinds = [
  'want an object',
  'want an array',
  'want a string',
  'want an integer',
  'want a number',
  'want a boolean',
  'want "',
  'not one of the enum',
  'longer than its bound of ',
  'not an RFC 3339 date-time',
  'not base64',
  'missing required property',
  'unknown property',
  'unknown event type "',
];

List<File> jsonFiles(String dir) =>
    Directory(dir)
        .listSync()
        .whereType<File>()
        .where((f) => f.path.endsWith('.json'))
        .toList()
      ..sort((a, b) => a.path.compareTo(b.path));

void main() {
  test(
    '[DV2] each invalid frame gives exactly the violations its file lists',
    () {
      final files = jsonFiles(invalidDir);
      expect(
        files.length,
        greaterThanOrEqualTo(ruleKinds.length),
        reason: '$invalidDir is not being read',
      );
      final shown = <String>{};
      for (final f in files) {
        final spec = wireDecode(f.readAsStringSync())! as Map<String, Object?>;
        final dir = switch (spec['direction']) {
          'send' => WireDirection.send,
          'receive' => WireDirection.receive,
          final d => fail('${f.path}: direction $d'),
        };
        final want = [
          for (final w
              in (spec['violations']! as List<Object?>)
                  .cast<Map<String, Object?>>())
            WireViolation(w['path']! as String, w['rule']! as String),
        ];
        for (final w in want) {
          shown.addAll(ruleKinds.where(w.rule.startsWith));
        }
        final got = wireValidate(spec['def']! as String, spec['frame'], dir);
        expect(
          got,
          want,
          reason: '${f.path} (${spec['def']}, ${spec['direction']})',
        );
      }
      expect(
        ruleKinds.where((k) => !shown.contains(k)),
        isEmpty,
        reason: 'rules no frame in $invalidDir shows',
      );
    },
  );

  test('[DV2] every corpus line validates on send, as in Go', () {
    var n = 0;
    for (final c in Directory(corpusDir).listSync().whereType<Directory>()) {
      final lines = File('${c.path}/events.jsonl').readAsLinesSync();
      for (final (i, line) in lines.indexed) {
        if (line.isEmpty) continue;
        expect(
          wireValidateEvent(wireDecode(line), WireDirection.send),
          isEmpty,
          reason: '${c.path}:${i + 1}',
        );
        n++;
      }
    }
    expect(
      n,
      greaterThanOrEqualTo(100),
      reason: '$corpusDir is not being read',
    );
  });

  test('[DV2] every payload fixture validates on send, as in Go', () {
    for (final dir in [payloadDir, '$payloadDir/zero']) {
      final files = jsonFiles(dir);
      expect(
        files.length,
        greaterThanOrEqualTo(80),
        reason: '$dir is not being read',
      );
      for (final f in files) {
        final def = f.uri.pathSegments.last.replaceFirst(
          RegExp(r'\.json$'),
          '',
        );
        final got = wireValidate(
          def,
          wireDecode(f.readAsStringSync()),
          WireDirection.send,
        );
        expect(got, isNotNull, reason: '${f.path}: no def $def');
        expect(got, isEmpty, reason: f.path);
      }
    }
  });

  test('[DV2] an unknown def is null, not a throw', () {
    expect(
      wireValidate('no.SuchDef', const <String, Object?>{}, WireDirection.send),
      isNull,
    );
  });

  test('[DV2] values from jsonDecode are checked as Go checks float64', () {
    // The phone may hold a frame jsonDecode read: a whole double is an integer,
    // as Go's float64 arm says, and a fraction is not.
    for (final amount in ['3', '2.5']) {
      expect(
        wireValidate(
          'event.SessionCost',
          jsonDecode('{"amount": $amount}'),
          WireDirection.send,
        ),
        isEmpty,
        reason: 'amount $amount',
      );
    }
    expect(
      wireValidate(
        'provider.TerminalOutput',
        jsonDecode('{"sequence": 2}'),
        WireDirection.send,
      ),
      isEmpty,
    );
    final whole = jsonDecode('{"sequence": 2.0}');
    final part = jsonDecode('{"sequence": 2.5}');
    expect(
      wireValidate('provider.TerminalOutput', whole, WireDirection.send),
      isEmpty,
    );
    expect(wireValidate('provider.TerminalOutput', part, WireDirection.send), [
      const WireViolation('/sequence', 'want an integer'),
    ]);
  });
}
