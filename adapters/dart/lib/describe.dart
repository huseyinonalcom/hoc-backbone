/// Hand-written describe payload assembly for this adapter. The
/// wire types in protocol.dart are generated from
/// schema/adapter-protocol.schema.json; this helper only fills in
/// this adapter's own identity values.
import 'protocol.dart';

Describe describe({Toolchain? toolchain, List<String>? immutableRoots}) {
  return Describe(
    adapter: 'backbone-adapter-dart',
    adapterVersion: '0.0.2', // Root VERSION file is the SoT; scripts/check-versions.mjs enforces.
    protocol: protocolVersion,
    language: 'dart',
    toolchain: toolchain,
    immutableRoots: immutableRoots,
  );
}
