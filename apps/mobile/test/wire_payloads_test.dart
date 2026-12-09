// Rows D5 and D1 (payload cases) of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD77,
// AD78): every payload fixture Go wrote round-trips through the generated Dart types byte for byte, and
// each hand-written class reads the same values as the generated type. Written by a one-off generator
// from the hand classes' constructors; a hand class that gains a field fails the completeness case.
@TestOn('vm')
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

import 'support/wire_dump.dart';

const payloadDir = '../../testdata/wire-payloads';

/// A value comparable across the two classes: numbers as numbers, times as
/// instants, lists and maps item by item, nested objects by presence.
Object? norm(Object? v) => switch (v) {
  null => null,
  WireNumber() => v.value,
  DateTime() => v.toUtc(),
  String() => DateTime.tryParse(v)?.toUtc() ?? v,
  List<Object?>() => [for (final e in v) norm(e)],
  Map<Object?, Object?>() => {
    for (final MapEntry(:key, :value) in v.entries) key: norm(value),
  },
  bool() || num() => v,
  _ => 'object',
};

Object? at(Object? tree, List<Object> path) {
  var v = tree;
  for (final step in path) {
    v = switch ((v, step)) {
      (final List<Object?> l, final int i) => l[i],
      (final Map<String, Object?> m, final String k) => m[k],
      _ => throw StateError('no $step in the fixture'),
    };
  }
  return v;
}

void main() {
  final files =
      Directory(payloadDir)
          .listSync()
          .whereType<File>()
          .where((f) => f.path.endsWith('.json'))
          .toList()
        ..sort((a, b) => a.path.compareTo(b.path));

  test('[D5] every payload root has a fixture and a reader', () {
    final defs = {
      for (final f in files)
        f.uri.pathSegments.last.replaceFirst(RegExp(r'\.json$'), ''),
    };
    expect(
      defs,
      wirePayloadReaders.keys.toSet(),
      reason: '[D5] one fixture per root',
    );
    expect(
      defs,
      hasLength(89),
      reason: '[D5] the record counts 89 (84 protocol, 5 relay)',
    );
  });

  test('[D5] a map is written with its keys sorted, as Go writes it', () {
    const text =
        '{"session_id":"s","question_id":"q","answers":{"b":["2"],"a":["1"]}}';
    final v = WireQuestionRespondPayload.fromWire(wireDecode(text))!;
    expect(
      wireEncode(v.toWire()),
      '{"session_id":"s","question_id":"q","answers":{"a":["1"],"b":["2"]}}',
      reason: '[D5] sorted keys',
    );
  });

  test('[CX1] the ordered answers list has no reader: answers is keyed only', () {
    const text =
        '{"session_id":"s","question_id":"q","answers":[["x"],["y","z"]]}';
    final v = WireQuestionRespondPayload.fromWire(wireDecode(text))!;
    expect(v.answers, isNull, reason: '[CX1] a list is not a keyed map');
    const keyed =
        '{"session_id":"s","question_id":"q","answers":{"a":["x"],"b":["y","z"]}}';
    expect(WireQuestionRespondPayload.fromWire(wireDecode(keyed))!.answers, {
      'a': ['x'],
      'b': ['y', 'z'],
    }, reason: '[CX1] the keyed form');
  });

  final zeros =
      Directory('$payloadDir/zero')
          .listSync()
          .whereType<File>()
          .where((f) => f.path.endsWith('.json'))
          .toList()
        ..sort((a, b) => a.path.compareTo(b.path));

  test('[D5] every payload root has a zero-value fixture', () {
    expect(zeros, hasLength(89), reason: '[D5] one zero fixture per root');
  });

  for (final f in zeros) {
    final def = f.uri.pathSegments.last.replaceFirst(RegExp(r'\.json$'), '');
    test('[D5] zero $def round-trips byte for byte', () {
      final text = f.readAsStringSync();
      final value = wirePayloadReaders[def]!(wireDecode(text));
      expect(value, isNotNull, reason: '[D5] zero $def reads');
      expect(
        '${wireEncode(value!.toWire())}\n',
        text,
        reason: '[D5] zero $def',
      );
    });
  }

  for (final f in files) {
    final def = f.uri.pathSegments.last.replaceFirst(RegExp(r'\.json$'), '');
    test('[D5] $def round-trips byte for byte', () {
      final text = f.readAsStringSync();
      final value = wirePayloadReaders[def]!(wireDecode(text));
      expect(value, isNotNull, reason: '[D5] $def reads');
      expect('${wireEncode(value!.toWire())}\n', text, reason: '[D5] $def');
    });
  }

  test(
    '[D1] AgentSessionMeta reads what WireAgentSessionMeta reads (protocol.AgentSessionsResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.AgentSessionsResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['sessions', 0]);
      final g = WireAgentSessionMeta.fromWire(sub)!;
      final h = AgentSessionMeta.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(norm(h.id), norm(g.id), reason: '[D1] AgentSessionMeta.id');
      expect(norm(h.cwd), norm(g.cwd), reason: '[D1] AgentSessionMeta.cwd');
      expect(
        norm(h.title),
        norm(g.title),
        reason: '[D1] AgentSessionMeta.title',
      );
      expect(
        norm(h.updatedAt),
        norm(g.updatedAt),
        reason: '[D1] AgentSessionMeta.updatedAt',
      );
      expect(
        norm(h.modelId),
        norm(g.modelId),
        reason: '[D1] AgentSessionMeta.modelId',
      );
      expect(
        norm(h.thinkingLevel),
        norm(g.thinkingLevel),
        reason: '[D1] AgentSessionMeta.thinkingLevel',
      );
      expect(
        norm(h.agent),
        norm(g.agent),
        reason: '[D1] AgentSessionMeta.agent',
      );
      expect(
        norm(h.aggregate),
        norm(g.aggregate),
        reason: '[D1] AgentSessionMeta.aggregate',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'AgentSessionMeta'),
        {
          'id',
          'cwd',
          'title',
          'updatedAt',
          'modelId',
          'thinkingLevel',
          'agent',
          'aggregate',
        },
        reason:
            '[D1] AgentSessionMeta: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] AgentSessionUsage reads what WireAgentSessionUsage reads (protocol.AgentSessionsResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.AgentSessionsResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['sessions', 0, 'aggregate']);
      final g = WireAgentSessionUsage.fromWire(sub)!;
      final h = AgentSessionUsage.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(
        norm(h.input),
        norm(g.input),
        reason: '[D1] AgentSessionUsage.input',
      );
      expect(
        norm(h.output),
        norm(g.output),
        reason: '[D1] AgentSessionUsage.output',
      );
      expect(
        norm(h.reasoning),
        norm(g.reasoning),
        reason: '[D1] AgentSessionUsage.reasoning',
      );
      expect(
        norm(h.cacheRead),
        norm(g.cacheRead),
        reason: '[D1] AgentSessionUsage.cacheRead',
      );
      expect(
        norm(h.cacheWrite),
        norm(g.cacheWrite),
        reason: '[D1] AgentSessionUsage.cacheWrite',
      );
      expect(
        norm(h.costUsd),
        norm(g.costUsd),
        reason: '[D1] AgentSessionUsage.costUsd',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'AgentSessionUsage'),
        {'input', 'output', 'reasoning', 'cacheRead', 'cacheWrite', 'costUsd'},
        reason:
            '[D1] AgentSessionUsage: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] DeviceInfo reads what WireDeviceInfo reads (protocol.DevicesListResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.DevicesListResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['devices', 0]);
      final g = WireDeviceInfo.fromWire(sub)!;
      final h = DeviceInfo.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(
        norm(h.deviceId),
        norm(g.deviceId),
        reason: '[D1] DeviceInfo.deviceId',
      );
      expect(norm(h.name), norm(g.name), reason: '[D1] DeviceInfo.name');
      expect(norm(h.isSelf), norm(g.self), reason: '[D1] DeviceInfo.isSelf');
      expect(
        constructorParams('lib/data/protocol/models.dart', 'DeviceInfo'),
        {'deviceId', 'name', 'isSelf'},
        reason:
            '[D1] DeviceInfo: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] FormatterInfo reads what WireFormatterInfo reads (protocol.SessionDiagnosticsResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.SessionDiagnosticsResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['diagnostics', 'formatters', 0]);
      final g = WireFormatterInfo.fromWire(sub)!;
      final h = FormatterInfo.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.name), norm(g.name), reason: '[D1] FormatterInfo.name');
      expect(
        norm(h.enabled),
        norm(g.enabled),
        reason: '[D1] FormatterInfo.enabled',
      );
      expect(
        norm(h.extensions),
        norm(g.extensions),
        reason: '[D1] FormatterInfo.extensions',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'FormatterInfo'),
        {'name', 'enabled', 'extensions'},
        reason:
            '[D1] FormatterInfo: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] ProjectMeta reads what WireProjectMeta reads (protocol.ProjectsResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.ProjectsResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['projects', 0]);
      final g = WireProjectMeta.fromWire(sub)!;
      final h = ProjectMeta.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.id), norm(g.id), reason: '[D1] ProjectMeta.id');
      expect(norm(h.name), norm(g.name), reason: '[D1] ProjectMeta.name');
      expect(
        norm(h.worktree),
        norm(g.worktree),
        reason: '[D1] ProjectMeta.worktree',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'ProjectMeta'),
        {'id', 'name', 'worktree'},
        reason:
            '[D1] ProjectMeta: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] SkillInfo reads what WireSkillInfo reads (protocol.SessionDiagnosticsResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.SessionDiagnosticsResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['diagnostics', 'skills', 0]);
      final g = WireSkillInfo.fromWire(sub)!;
      final h = SkillInfo.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.name), norm(g.name), reason: '[D1] SkillInfo.name');
      expect(
        norm(h.description),
        norm(g.description),
        reason: '[D1] SkillInfo.description',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'SkillInfo'),
        {'name', 'description'},
        reason:
            '[D1] SkillInfo: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] WorkspaceEntry reads what WireWorkspaceEntry reads (protocol.WorkspaceListResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.WorkspaceListResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['entries', 0]);
      final g = WireWorkspaceEntry.fromWire(sub)!;
      final h = WorkspaceEntry.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(norm(h.name), norm(g.name), reason: '[D1] WorkspaceEntry.name');
      expect(norm(h.path), norm(g.path), reason: '[D1] WorkspaceEntry.path');
      expect(norm(h.dir), norm(g.dir), reason: '[D1] WorkspaceEntry.dir');
      expect(
        norm(h.ignored),
        norm(g.ignored),
        reason: '[D1] WorkspaceEntry.ignored',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'WorkspaceEntry'),
        {'name', 'path', 'dir', 'ignored'},
        reason:
            '[D1] WorkspaceEntry: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] WorkspaceMatch reads what WireWorkspaceMatch reads (protocol.WorkspaceSearchResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.WorkspaceSearchResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['matches', 0]);
      final g = WireWorkspaceMatch.fromWire(sub)!;
      final h = WorkspaceMatch.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(norm(h.path), norm(g.path), reason: '[D1] WorkspaceMatch.path');
      expect(norm(h.line), norm(g.line), reason: '[D1] WorkspaceMatch.line');
      expect(
        norm(h.column),
        norm(g.column),
        reason: '[D1] WorkspaceMatch.column',
      );
      expect(norm(h.text), norm(g.text), reason: '[D1] WorkspaceMatch.text');
      expect(
        constructorParams('lib/data/protocol/models.dart', 'WorkspaceMatch'),
        {'path', 'line', 'column', 'text'},
        reason:
            '[D1] WorkspaceMatch: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] AuthInput reads what WireAuthInputPayload reads (protocol.AuthInputPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.AuthInputPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireAuthInputPayload.fromWire(sub)!;
      final h = AuthInput.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.key), norm(g.key), reason: '[D1] AuthInput.key');
      expect(norm(h.type), norm(g.type_), reason: '[D1] AuthInput.type');
      expect(
        norm(h.message),
        norm(g.message),
        reason: '[D1] AuthInput.message',
      );
      expect(
        norm(h.options),
        norm(g.options),
        reason: '[D1] AuthInput.options',
      );
      expect(
        norm(h.placeholder),
        norm(g.placeholder),
        reason: '[D1] AuthInput.placeholder',
      );
      expect(
        norm(h.required),
        norm(g.required_),
        reason: '[D1] AuthInput.required',
      );
      expect(norm(h.when), norm(g.when_), reason: '[D1] AuthInput.when');
      expect(
        constructorParams('lib/data/protocol/models.dart', 'AuthInput'),
        {
          'key',
          'type',
          'message',
          'options',
          'placeholder',
          'required',
          'when',
        },
        reason:
            '[D1] AuthInput: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] AuthInputOption reads what WireAuthInputOptionPayload reads (protocol.AuthInputOptionPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.AuthInputOptionPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireAuthInputOptionPayload.fromWire(sub)!;
      final h = AuthInputOption.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(
        norm(h.value),
        norm(g.value),
        reason: '[D1] AuthInputOption.value',
      );
      expect(
        norm(h.label),
        norm(g.label),
        reason: '[D1] AuthInputOption.label',
      );
      expect(norm(h.hint), norm(g.hint), reason: '[D1] AuthInputOption.hint');
      expect(
        constructorParams('lib/data/protocol/models.dart', 'AuthInputOption'),
        {'value', 'label', 'hint'},
        reason:
            '[D1] AuthInputOption: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] AuthMethod reads what WireAuthMethodPayload reads (protocol.AuthMethodPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.AuthMethodPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireAuthMethodPayload.fromWire(sub)!;
      final h = AuthMethod.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.id), norm(g.id), reason: '[D1] AuthMethod.id');
      expect(norm(h.type), norm(g.type_), reason: '[D1] AuthMethod.type');
      expect(norm(h.label), norm(g.label), reason: '[D1] AuthMethod.label');
      expect(norm(h.inputs), norm(g.inputs), reason: '[D1] AuthMethod.inputs');
      expect(
        norm(h.available),
        norm(g.available),
        reason: '[D1] AuthMethod.available',
      );
      expect(norm(h.reason), norm(g.reason), reason: '[D1] AuthMethod.reason');
      expect(
        norm(h.configured),
        norm(g.configured),
        reason: '[D1] AuthMethod.configured',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'AuthMethod'),
        {
          'id',
          'type',
          'label',
          'inputs',
          'available',
          'reason',
          'configured',
          'configuredKnown',
        },
        reason:
            '[D1] AuthMethod: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] CodexTerminalOutput reads what WireTerminalOutput reads (protocol.CodexExecutionReadResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.CodexExecutionReadResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), ['output', 0]);
      final g = WireTerminalOutput.fromWire(sub)!;
      final h = CodexTerminalOutput.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(
        norm(h.terminalId),
        norm(g.terminalId),
        reason: '[D1] CodexTerminalOutput.terminalId',
      );
      expect(
        norm(h.sequence),
        norm(g.sequence),
        reason: '[D1] CodexTerminalOutput.sequence',
      );
      expect(
        norm(h.stream),
        norm(g.stream),
        reason: '[D1] CodexTerminalOutput.stream',
      );
      expect(
        norm(h.dataBase64),
        norm(g.data),
        reason: '[D1] CodexTerminalOutput.dataBase64',
      );
      expect(
        norm(h.capReached),
        norm(g.capReached),
        reason: '[D1] CodexTerminalOutput.capReached',
      );
      expect(
        constructorParams(
          'lib/data/protocol/models.dart',
          'CodexTerminalOutput',
        ),
        {'terminalId', 'sequence', 'stream', 'dataBase64', 'capReached'},
        reason:
            '[D1] CodexTerminalOutput: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] ProviderInfo reads what WireProviderInfoPayload reads (protocol.ProviderInfoPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.ProviderInfoPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireProviderInfoPayload.fromWire(sub)!;
      final h = ProviderInfo.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.id), norm(g.id), reason: '[D1] ProviderInfo.id');
      expect(norm(h.ready), norm(g.ready), reason: '[D1] ProviderInfo.ready');
      expect(norm(h.auth), norm(g.auth), reason: '[D1] ProviderInfo.auth');
      expect(
        norm(h.prewarm),
        norm(g.prewarm),
        reason: '[D1] ProviderInfo.prewarm',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'ProviderInfo'),
        {'id', 'ready', 'auth', 'prewarm'},
        reason:
            '[D1] ProviderInfo: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] SessionDiffResult reads what WireSessionDiffResultPayload reads (protocol.SessionDiffResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.SessionDiffResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireSessionDiffResultPayload.fromWire(sub)!;
      final h = SessionDiffResult.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(
        norm(h.sessionId),
        norm(g.sessionId),
        reason: '[D1] SessionDiffResult.sessionId',
      );
      expect(
        norm(h.summary),
        norm(g.summary),
        reason: '[D1] SessionDiffResult.summary',
      );
      expect(
        norm(h.baseSha),
        norm(g.baseSha),
        reason: '[D1] SessionDiffResult.baseSha',
      );
      expect(
        norm(h.scope),
        norm(g.scope),
        reason: '[D1] SessionDiffResult.scope',
      );
      expect(
        norm(h.truncated),
        norm(g.truncated),
        reason: '[D1] SessionDiffResult.truncated',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'SessionDiffResult'),
        {'sessionId', 'summary', 'baseSha', 'scope', 'truncated'},
        reason:
            '[D1] SessionDiffResult: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] UpstreamAuth reads what WireUpstreamAuthPayload reads (protocol.UpstreamAuthPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.UpstreamAuthPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireUpstreamAuthPayload.fromWire(sub)!;
      final h = UpstreamAuth.fromJson(wirePlain(sub)! as Map<String, dynamic>);
      expect(norm(h.id), norm(g.id), reason: '[D1] UpstreamAuth.id');
      expect(
        norm(h.status),
        norm(g.status),
        reason: '[D1] UpstreamAuth.status',
      );
      expect(norm(h.label), norm(g.label), reason: '[D1] UpstreamAuth.label');
      expect(
        norm(h.methods),
        norm(g.methods),
        reason: '[D1] UpstreamAuth.methods',
      );
      expect(
        constructorParams('lib/data/protocol/models.dart', 'UpstreamAuth'),
        {'id', 'status', 'label', 'methods'},
        reason:
            '[D1] UpstreamAuth: a new field must be compared or named as skipped',
      );
    },
  );

  test(
    '[D1] WorkspaceSearchResult reads what WireWorkspaceSearchResultPayload reads (protocol.WorkspaceSearchResultPayload.json)',
    () {
      final text = File(
        '$payloadDir/protocol.WorkspaceSearchResultPayload.json',
      ).readAsStringSync();
      final sub = at(wireDecode(text), []);
      final g = WireWorkspaceSearchResultPayload.fromWire(sub)!;
      final h = WorkspaceSearchResult.fromJson(
        wirePlain(sub)! as Map<String, dynamic>,
      );
      expect(
        norm(h.kind),
        norm(g.kind),
        reason: '[D1] WorkspaceSearchResult.kind',
      );
      expect(
        norm(h.matches),
        norm(g.matches),
        reason: '[D1] WorkspaceSearchResult.matches',
      );
      expect(
        norm(h.cap),
        norm(g.cap),
        reason: '[D1] WorkspaceSearchResult.cap',
      );
      expect(
        norm(h.truncated),
        norm(g.truncated),
        reason: '[D1] WorkspaceSearchResult.truncated',
      );
      expect(
        constructorParams(
          'lib/data/protocol/models.dart',
          'WorkspaceSearchResult',
        ),
        {'kind', 'matches', 'cap', 'truncated'},
        reason:
            '[D1] WorkspaceSearchResult: a new field must be compared or named as skipped',
      );
    },
  );
}
