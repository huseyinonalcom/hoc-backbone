import 'dart:convert';
import 'dart:io';

import 'package:backbone_adapter_dart/describe.dart';
import 'package:backbone_adapter_dart/harvest.dart';
import 'package:backbone_adapter_dart/protocol.dart';
import 'package:backbone_adapter_dart/sdk_path.dart';
import 'package:backbone_adapter_dart/signature_at.dart';
import 'package:path/path.dart' as p;

/// Dart adapter: protocol 2 with the catalog harvest
/// (analyzer-based declarations, references, imports, units, reads).
Future<void> main(List<String> args) async {
  if (args.length == 1 && args.first == '--describe') {
    stdout.writeln(jsonEncode(
        describe(toolchain: _dartToolchain(), immutableRoots: _dartRoots())
            .toJson()));
    exit(0);
  }
  if (args.length == 1 && args.first == 'harvest') {
    exit(await _runHarvest());
  }
  if (args.length == 1 && args.first == 'signatureAt') {
    exit(await _runSignatureAt());
  }
  stderr.writeln('usage: backbone-adapter-dart --describe | harvest | signatureAt');
  exit(2);
}

/// Answers one signatureAt request with the return-type name of the
/// declaration at the position, or an error record.
Future<int> _runSignatureAt() async {
  final SignatureRequest req;
  try {
    final raw = await stdin.transform(utf8.decoder).join();
    req = SignatureRequest.fromJson(jsonDecode(raw) as Map<String, Object?>);
  } catch (e) {
    stderr.writeln('backbone-adapter-dart: cannot read signatureAt request: $e');
    return 1;
  }
  stdout.writeln(jsonEncode((await signatureAt(req)).toJson()));
  return 0;
}

Future<int> _runHarvest() async {
  final String body;
  try {
    body = await stdin.transform(utf8.decoder).join();
  } catch (e) {
    stderr.writeln('backbone-adapter-dart: cannot read harvest request: $e');
    return 1;
  }
  Map<String, Object?> reqJson;
  try {
    reqJson = (jsonDecode(body) as Map).cast<String, Object?>();
  } catch (e) {
    stderr.writeln('backbone-adapter-dart: bad harvest request: $e');
    return 1;
  }
  final req = HarvestRequest.fromJson(reqJson);
  if (reqJson['protocol'] != 2 || reqJson['op'] != 'harvest' || req.language != 'dart') {
    stderr.writeln('backbone-adapter-dart: unsupported harvest request');
    return 1;
  }
  try {
    final records = await harvestDart(req);
    for (final rec in records) {
      stdout.writeln(jsonEncode(rec));
    }
  } catch (e) {
    stderr.writeln('backbone-adapter-dart: harvest failed: $e');
    return 1;
  }
  return 0;
}

Toolchain? _dartToolchain() {
  try {
    final result = Process.runSync('dart', ['--version']);
    final text = '${result.stdout}${result.stderr}'.trim();
    if (text.isNotEmpty) {
      return Toolchain(name: 'dart', version: text.split('\n').first);
    }
  } on ProcessException {
    // No dart executable reachable (compiled binary without the SDK
    // on PATH); Platform.version still identifies the runtime.
  }
  return Toolchain(name: 'dart', version: Platform.version);
}

/// Immutable roots: the Dart SDK directory, fixed by its version.
List<String>? _dartRoots() {
  final sdk = findDartSdkPath();
  return sdk == null ? null : [p.normalize(sdk)];
}
