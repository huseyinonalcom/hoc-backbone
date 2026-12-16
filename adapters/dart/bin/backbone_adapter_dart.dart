import 'dart:convert';
import 'dart:io';

import 'package:backbone_adapter_dart/describe.dart';
import 'package:backbone_adapter_dart/harvest.dart';
import 'package:backbone_adapter_dart/protocol.dart';
import 'package:path/path.dart' as p;

/// Dart adapter (§6.4–§6.6): protocol 2 with the §9.5 catalog harvest
/// (analyzer-based declarations, references, imports, units, reads).
Future<void> main(List<String> args) async {
  if (args.length == 1 && args.first == '--describe') {
    stdout.writeln(jsonEncode(
        describe(toolchain: dartToolchain(), immutableRoots: dartRoots())
            .toJson()));
    exit(0);
  }
  if (args.length == 1 && args.first == 'harvest') {
    exit(await runHarvest());
  }
  if (args.length == 1 && args.first == 'signatureAt') {
    exit(await runSignatureAt());
  }
  stderr.writeln('usage: backbone-adapter-dart --describe | harvest | signatureAt');
  exit(2);
}

/// Dart defines no tracked types (§7.5), so signatureAt always
/// answers with an unsupported error record.
Future<int> runSignatureAt() async {
  try {
    await stdin.transform(utf8.decoder).join();
  } catch (e) {
    stderr.writeln('backbone-adapter-dart: cannot read signatureAt request: $e');
    return 1;
  }
  stdout.writeln(jsonEncode(const SignatureRecord(error: 'dart defines no tracked types (§7.5)').toJson()));
  return 0;
}

Future<int> runHarvest() async {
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

Toolchain? dartToolchain() {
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
List<String>? dartRoots() {
  final sdk = findDartSdkPath();
  return sdk == null ? null : [p.normalize(sdk)];
}
