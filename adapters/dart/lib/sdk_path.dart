import 'dart:io' as io;

import 'package:path/path.dart' as p;

/// Finds the Dart SDK root for the analyzer. Under the Dart VM the
/// resolved executable sits in the SDK's bin/ directory; in a
/// compiled executable it points at the adapter binary instead, so
/// also check DART_SDK and the `dart` executable on PATH. The SDK
/// root is an ancestor of any of those candidates.
String? findDartSdkPath() {
  bool looksLikeSdk(String root) =>
      io.File('$root/lib/_internal/sdk_library_metadata/lib/libraries.dart')
          .existsSync();
  String? sdkFromCandidate(String candidate) {
    var dir = io.File(candidate).parent;
    for (var i = 0; i < 4; i++) {
      if (looksLikeSdk(dir.path)) return dir.path;
      // Flutter layouts nest the SDK at bin/cache/dart-sdk.
      for (final sub in const ['bin/cache/dart-sdk', 'cache/dart-sdk']) {
        final nested = p.join(dir.path, sub);
        if (looksLikeSdk(nested)) return nested;
      }
      dir = dir.parent;
    }
    return null;
  }

  // A vendored SDK beside the compiled adapter wins, so release
  // trees run without a Dart SDK installed on the machine.
  final exeDir = io.Directory(io.Platform.resolvedExecutable).parent.path;
  final sibling = p.join(exeDir, 'dart-sdk');
  if (looksLikeSdk(sibling)) return sibling;
  final env = io.Platform.environment['DART_SDK'];
  if (env != null && env.isNotEmpty && looksLikeSdk(env)) return env;
  final fromExe = sdkFromCandidate(io.Platform.resolvedExecutable);
  if (fromExe != null) return fromExe;
  try {
    final finder = io.Platform.isWindows ? 'where' : 'which';
    final result = io.Process.runSync(finder, ['dart']);
    if (result.exitCode == 0) {
      for (final line in result.stdout.toString().split('\n')) {
        final candidate = line.trim();
        if (candidate.isEmpty) continue;
        final sdk = sdkFromCandidate(candidate);
        if (sdk != null) return sdk;
      }
    }
  } catch (_) {
    // Fall through to the manual PATH scan.
  }
  // `where`/`which` miss extensionless shims (for example FVM's dart
  // script), so also scan PATH entries directly.
  final pathEnv = io.Platform.environment['PATH'];
  if (pathEnv != null) {
    for (final entry in pathEnv.split(io.Platform.isWindows ? ';' : ':')) {
      if (entry.trim().isEmpty) continue;
      for (final name in const ['dart', 'dart.exe', 'dart.bat']) {
        final candidate = io.File(p.join(entry.trim(), name));
        if (!candidate.existsSync()) continue;
        final sdk = sdkFromCandidate(candidate.path);
        if (sdk != null) return sdk;
      }
    }
  }
  return null;
}
