import 'dart:convert';
import 'dart:io';

import 'package:backbone_adapter_dart/protocol.dart';

/// Handshake and stubs for the Dart adapter (§6.4).
/// Harvest reports diagnostics only, and every file is `unsupported: catalog`,
/// once the catalog work in §6.6 and §9.5 is done. This starter does not
/// invoke the analyzer package.
void main(List<String> args) {
  if (args.length == 1 && args.first == '--describe') {
    stdout.writeln(jsonEncode(describe(toolchain: dartToolchain()).toJson()));
    exit(0);
  }
  if (args.length == 1 && args.first == 'harvest') {
    stderr.writeln(
      'backbone-adapter-dart: TODO(§6.5): harvest is not implemented (catalog deferred, §6.6, §9.5)',
    );
    exit(1);
  }
  stderr.writeln('usage: backbone-adapter-dart --describe | harvest');
  exit(2);
}

Toolchain? dartToolchain() {
  try {
    final result = Process.runSync('dart', ['--version']);
    final text = '${result.stdout}${result.stderr}'.trim();
    if (text.isEmpty) {
      return null;
    }
    return Toolchain(name: 'dart', version: text.split('\n').first);
  } on ProcessException {
    return null;
  }
}
