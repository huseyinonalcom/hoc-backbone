// Smoke test for the Dart adapter: --describe shape and one
// harvest round trip over a temp Dart project. Plain script (no
// package:test dependency): exit 0 on pass, 1 with messages on
// failure. Run from adapters/dart after `dart pub get`:
//   dart test/smoke.dart
import 'dart:convert';
import 'dart:io';

Future<void> main() async {
  final failures = <String>[];
  void check(bool ok, String label) {
    if (!ok) failures.add(label);
  }

  final adapterRoot =
      File.fromUri(Platform.script).parent.parent.uri.toFilePath();
  final bin = '$adapterRoot/bin/backbone_adapter_dart.dart';

  final pubGet = await Process.run('dart', ['pub', 'get'],
      workingDirectory: adapterRoot);
  check(pubGet.exitCode == 0, 'dart pub get in adapter: ${pubGet.stderr}');

  // --describe shape.
  final desc = await Process.run('dart', [bin, '--describe']);
  check(desc.exitCode == 0, '--describe exit ${desc.exitCode}: ${desc.stderr}');
  Object? decoded;
  try {
    decoded = jsonDecode(desc.stdout as String);
  } catch (e) {
    failures.add('--describe output is not JSON: $e');
  }
  if (decoded is Map<String, Object?>) {
    check(decoded['adapter'] == 'backbone-adapter-dart',
        'describe adapter: ${decoded['adapter']}');
    check(decoded['protocol'] == 2, 'describe protocol: ${decoded['protocol']}');
    check(decoded['language'] == 'dart',
        'describe language: ${decoded['language']}');
  }

  // Harvest round trip over a tiny fixture project.
  Directory? fixture;
  try {
    fixture = await Directory.systemTemp.createTemp('backbone-dart-smoke-');
    await File('${fixture.path}/pubspec.yaml').writeAsString(
        "name: fixture\nenvironment:\n  sdk: '>=3.0.0 <4.0.0'\n");
    final lib = Directory('${fixture.path}/lib')..createSync();
    await File('${lib.path}/a.dart').writeAsString(
        'int helper() => 1;\nint run() => helper();\n');
    final fixturePubGet = await Process.run('dart', ['pub', 'get'],
        workingDirectory: fixture.path);
    check(fixturePubGet.exitCode == 0,
        'dart pub get in fixture: ${fixturePubGet.stderr}');

    final request = jsonEncode({
      'protocol': 2,
      'op': 'harvest',
      'repoRoot': fixture.path,
      'language': 'dart',
      'scope': ['lib/a.dart'],
      'emit': ['lib/a.dart'],
      'settings': <String, Object?>{},
    });
    final proc = await Process.start('dart', [bin, 'harvest'],
        workingDirectory: fixture.path);
    proc.stdin.write('$request\n');
    await proc.stdin.close();
    final out = await proc.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .toList()
        .timeout(const Duration(minutes: 2));
    final code = await proc.exitCode;
    check(code == 0, 'harvest exit $code');

    var sawFile = false;
    var sawEnd = false;
    final declNames = <String>{};
    for (final line in out) {
      if (line.trim().isEmpty) continue;
      final rec = jsonDecode(line) as Map<String, Object?>;
      if (rec['record'] == 'file' && rec['path'] == 'lib/a.dart') {
        sawFile = true;
        for (final d in (rec['declarations'] as List? ?? const [])) {
          declNames.add((d as Map)['name'] as String? ?? '');
        }
      }
      if (rec['record'] == 'end') sawEnd = true;
    }
    check(sawFile, 'harvest emits file record for lib/a.dart');
    check(declNames.contains('helper'),
        'harvest declares helper (got $declNames)');
    check(declNames.contains('run'), 'harvest declares run (got $declNames)');
    check(sawEnd, 'harvest emits end record');
  } catch (e) {
    failures.add('harvest round trip failed: $e');
  } finally {
    await fixture?.delete(recursive: true);
  }

  if (failures.isEmpty) {
    stdout.writeln('smoke: ok');
    exit(0);
  }
  for (final f in failures) {
    stderr.writeln('FAIL: $f');
  }
  exit(1);
}
