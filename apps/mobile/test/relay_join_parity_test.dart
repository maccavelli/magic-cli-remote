// Row RL5 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD48, AD120): the `join` frame the
// phone sends is built with the generated encoder and is byte-identical to the frame it hand-built before, keys
// in that order. The golden is the one the relay's own test validates (internal/relay/testdata/join.json).
@TestOn('vm')
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/data/ws/relay_transport.dart';

const golden = '../../internal/relay/testdata/join.json';

void main() {
  test('[RL5] the join frame equals the golden byte for byte', () {
    final want = File(golden).readAsStringSync().trimRight();
    expect(want, contains('"HOST_ID"'));
    expect(
      relayJoinFrame('HOST_ID'),
      want,
      reason: '[RL5] keys in v, type, id, payload order',
    );
  });

  test('[RL5] the generated envelope writes id before payload', () {
    final env = WireRelayEnvelope(
      v: 1,
      type_: 'join',
      id: 'join-1',
      payload: const WireRelayJoinPayload(hostId: 'h').toWire(),
    );
    expect(
      wireEncode(env.toWire()),
      startsWith('{"v":1,"type":"join","id":"join-1","payload":'),
    );
  });
}
