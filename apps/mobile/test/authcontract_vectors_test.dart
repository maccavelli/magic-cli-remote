// Row S55 and S56 of 0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md:
// the auth contract's golden vectors, copied byte for byte into
// test/fixtures/authcontract/ by scripts/wiregen.py, decode into the generated
// contract types and encode back to an equal JSON value. A member is present
// or absent as in the vector: `answer-confirm-false.json` keeps
// `"confirm":false`, a `paste` step with `secret` false omits it, and
// `expires_at` comes back as the string it arrived as. An unknown value is
// kept and is not known.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

const vectorDir = 'test/fixtures/authcontract';

/// Reads the vector `name` under [dir], decoded as JSON.
Object? read(String dir, String name) =>
    jsonDecode(File('$dir/$name').readAsStringSync());

/// A round trip of one vector through the type its name gives, as JSON.
Object? roundTrip(String name, Object? json) {
  if (name.startsWith('method-')) {
    return AuthContractMethod.fromJson(json! as Map<String, Object?>).toJson();
  }
  if (name.startsWith('step-')) {
    return AuthContractStep.fromJson(json! as Map<String, Object?>).toJson();
  }
  if (name.startsWith('answer-')) {
    return AuthContractAnswer.fromJson(json! as Map<String, Object?>).toJson();
  }
  if (name.startsWith('failure-')) {
    return AuthContractFailure.fromJson(json! as Map<String, Object?>).toJson();
  }
  if (name.startsWith('session-kind-')) {
    return AuthContractSessionKind(json! as String).toJson();
  }
  fail('$name: its name gives no contract type');
}

List<String> vectorNames(String dir) {
  final names =
      Directory(dir)
          .listSync()
          .whereType<File>()
          .map((f) => f.uri.pathSegments.last)
          .where((n) => n.endsWith('.json'))
          .toList()
        ..sort();
  expect(names, isNotEmpty, reason: '$dir holds no vector; run make wiregen');
  return names;
}

void main() {
  test('every vector decodes and encodes back to an equal value', () {
    for (final name in vectorNames(vectorDir)) {
      final json = read(vectorDir, name);
      expect(roundTrip(name, json), equals(json), reason: name);
    }
  });

  test('answer-confirm-false.json keeps confirm false', () {
    final json =
        read(vectorDir, 'answer-confirm-false.json')! as Map<String, Object?>;
    final answer = AuthContractAnswer.fromJson(json);
    expect(answer.confirm, isFalse);
    expect(answer.toJson(), containsPair('confirm', false));
    expect(
      const AuthContractAnswer(seq: 1).toJson().containsKey('confirm'),
      isFalse,
      reason: 'an unset answer omits confirm',
    );
  });

  test('a paste step with secret false omits it, and keeps secret true', () {
    final json = read(vectorDir, 'step-paste.json')! as Map<String, Object?>;
    final step = AuthContractStep.fromJson(json);
    expect(step.secret, isTrue);
    expect(step.toJson(), containsPair('secret', true));
    final plain = AuthContractStep.fromJson({...json, 'secret': false});
    expect(plain.toJson().containsKey('secret'), isFalse);
  });

  test('expires_at comes back as the string it arrived as', () {
    final json =
        read(vectorDir, 'step-show-code.json')! as Map<String, Object?>;
    final step = AuthContractStep.fromJson(json);
    expect(step.expiresAt, json['expires_at']);
    expect(step.toJson()['expires_at'], json['expires_at']);
  });

  test('an unknown value is kept and is not known', () {
    final step = AuthContractStep.fromJson(
      read('$vectorDir/forward', 'step-unknown-kind.json')!
          as Map<String, Object?>,
    );
    expect(step.kind.value, 'a_future_step_kind');
    expect(step.kind.isKnown, isFalse);
    expect(step.toJson()['kind'], 'a_future_step_kind');
    expect(AuthContractStepKind.openUrl.isKnown, isTrue);
    final method = AuthContractMethod.fromJson(
      read('$vectorDir/forward', 'method-unknown-completion.json')!
          as Map<String, Object?>,
    );
    expect(method.completion.isKnown, isFalse);
    expect(method.completion.value, 'a_future_completion');
    final kind = AuthContractSessionKind(
      read('$vectorDir/forward', 'session-kind-unknown.json')! as String,
    );
    expect(kind.isKnown, isFalse);
    expect(kind.label, 'a_future_session_kind', reason: 'verbatim');
  });

  test('a member this build does not know is dropped', () {
    final answer = AuthContractAnswer.fromJson(
      read('$vectorDir/forward', 'answer-unknown-field.json')!
          as Map<String, Object?>,
    );
    expect(answer.toJson().containsKey('a_future_member'), isFalse);
    expect(answer.paste, 'c-EXAMPLE-0073');
  });

  test('the session kinds carry their labels from the schema', () {
    expect(AuthContractSessionKind.chatgptPlan.label, 'ChatGPT plan');
    expect(AuthContractSessionKind.kiloDevice.label, 'Kilo');
    expect(AuthContractPaste.none.value, '');
    expect(AuthContractPaste.none.isKnown, isTrue);
  });

  test('equal values are equal and hash alike', () {
    final json = read(vectorDir, 'step-form.json')! as Map<String, Object?>;
    final a = AuthContractStep.fromJson(json);
    final b = AuthContractStep.fromJson(json);
    expect(a, equals(b));
    expect(a.hashCode, b.hashCode);
    expect(a, isNot(equals(AuthContractStep.fromJson({...json, 'seq': 99}))));
  });
}
