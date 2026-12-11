// Row SD2 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD118): a phone cache entry carries the schema stamp it was written under,
// and an entry with another stamp, or none, is dropped, so the transcript is
// refilled from session.history.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/chat/chat_models.dart';
import 'package:magic_cli_remote/data/chat/transcript_cache.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late Directory tmp;

  setUp(() {
    SharedPreferences.setMockInitialValues({});
    tmp = Directory.systemTemp.createTempSync('tx_cache_stamp_test');
  });

  tearDown(() {
    if (tmp.existsSync()) tmp.deleteSync(recursive: true);
  });

  final transcript = SessionTranscript(
    sessionId: 's1',
    status: 'idle',
    nextSeq: 2,
    items: [ChatItem.user('hi').copyWith(seq: 1)],
  );

  File entryFile() => File('${tmp.path}/transcripts/s1.json');

  test('[SD2] an entry carries the stamp it was written under', () async {
    final cache = TranscriptCache(directory: tmp);
    await cache.save('s1', transcript);
    final payload =
        jsonDecode(entryFile().readAsStringSync()) as Map<String, dynamic>;
    expect(payload[kTranscriptCacheStampKey], wireSchemaSha256);
    final loaded = await cache.load('s1');
    expect(loaded, isNotNull, reason: '[SD2] a stamped entry loads');
    expect(loaded!.items.single.text, 'hi');
  });

  test('[SD2] an entry with another stamp is dropped', () async {
    final cache = TranscriptCache(directory: tmp);
    await cache.save('s1', transcript);
    final payload =
        jsonDecode(entryFile().readAsStringSync()) as Map<String, dynamic>;
    payload[kTranscriptCacheStampKey] = '0' * 64;
    entryFile().writeAsStringSync(jsonEncode(payload));
    expect(
      await cache.load('s1'),
      isNull,
      reason: '[SD2] another schema stamp is a miss',
    );
  });

  test('[SD2] an entry with no stamp is dropped', () async {
    final cache = TranscriptCache(directory: tmp);
    await cache.save('s1', transcript);
    final payload =
        jsonDecode(entryFile().readAsStringSync()) as Map<String, dynamic>;
    payload.remove(kTranscriptCacheStampKey);
    entryFile().writeAsStringSync(jsonEncode(payload));
    expect(
      await cache.load('s1'),
      isNull,
      reason: '[SD2] an entry written before the stamp is a miss',
    );
  });
}
