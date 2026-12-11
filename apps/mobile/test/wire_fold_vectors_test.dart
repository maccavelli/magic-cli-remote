// Row K2 (and S8) of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// for the fold the generator emits into wire_gen.dart: every shared vector in
// testdata/wire-fold-vectors.json folds to the state document the Go fold wrote
// (internal/wire TestFoldVectors), byte for byte, the first-upsert case included.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_state.dart';

void main() {
  final file = File('../../testdata/wire-fold-vectors.json');
  final cases =
      (jsonDecode(file.readAsStringSync()) as Map<String, dynamic>)['cases']
          as List<dynamic>;

  test('[K2] the vectors are there to fold', () {
    expect(cases.length, greaterThanOrEqualTo(8), reason: '[K2] read $file');
  });

  for (final c in cases.cast<Map<String, dynamic>>()) {
    test('[K2,S8] ${c['name']}', () {
      final lines = (c['events'] as List<dynamic>).cast<String>();
      expect(
        wireFoldLines(lines).doc(),
        c['doc'] as String,
        reason: '[K2,S8] ${c['name']}',
      );
    });
  }
}
