// Row NS1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md: a
// cached transcript's `nextSeq` is repaired on load. That is corruption
// repair, not age: the cache's golden fixtures went with row CX3.
@TestOn('vm')
library;

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/chat/transcript_cache.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

const sid = 's';

/// The stamp every entry carries (row SD2); an entry without it is dropped.
const stamp = '"schemaSha256":"$wireSchemaSha256"';

void main() {
  group('[NS1] nextSeq on load', () {
    int? load(String nextSeq) => decodeTranscriptCachePayload((
      '{"sessionId":"s",$stamp,"status":"idle"$nextSeq,"items":[],"modes":[{"id":"a","name":"A"}]}',
      sid,
    ))?.nextSeq;

    test('[NS1] a stored 0 stays 0', () {
      expect(load(',"nextSeq":0'), 0, reason: '[NS1] stored 0');
    });

    test('[NS1] a value not above the highest item seq is rebuilt', () {
      int? withItems(String nextSeq) => decodeTranscriptCachePayload((
        '{"sessionId":"s",$stamp,"status":"idle","nextSeq":$nextSeq,"items":[{"kind":"system","seq":0,"text":"a"},{"kind":"system","seq":2,"text":"b"}]}',
        sid,
      ))?.nextSeq;
      expect(withItems('0'), 3, reason: '[NS1] 0 with items');
      expect(withItems('2'), 3, reason: '[NS1] equal to the highest');
      expect(withItems('7'), 7, reason: '[NS1] above the highest is kept');
    });

    test('[NS1] a missing or negative value is rebuilt from the items', () {
      expect(load(''), 1, reason: '[NS1] missing');
      expect(load(',"nextSeq":-3'), 1, reason: '[NS1] negative');
    });
  });
}
