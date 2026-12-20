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
        'int helper() => 1;\nint run() => helper();\n'
        'class Input {\n  Input(this.id);\n  final String id;\n  int? count;\n'
        '  static int shared = 0;\n  String _secret = "";\n}\n');
    String? inputFields;
    final fixturePubGet = await Process.run('dart', ['pub', 'get'],
        workingDirectory: fixture.path);
    check(fixturePubGet.exitCode == 0,
        'dart pub get in fixture: ${fixturePubGet.stderr}');

    // Harvests lib/a.dart and returns its declaration names, or null
    // when no file record for it arrived.
    Future<Set<String>?> harvestA(String label,
        [List<Map<String, String>>? overlays]) async {
      final request = jsonEncode({
        'protocol': 2,
        'op': 'harvest',
        'repoRoot': fixture!.path,
        'language': 'dart',
        'scope': ['lib/a.dart'],
        'emit': ['lib/a.dart'],
        'settings': <String, Object?>{},
        if (overlays != null) 'overlays': overlays,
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
      check(code == 0, '$label: harvest exit $code');

      Set<String>? declNames;
      var sawEnd = false;
      for (final line in out) {
        if (line.trim().isEmpty) continue;
        final rec = jsonDecode(line) as Map<String, Object?>;
        if (rec['record'] == 'file' && rec['path'] == 'lib/a.dart') {
          declNames ??= <String>{};
          for (final d in (rec['declarations'] as List? ?? const [])) {
            declNames.add((d as Map)['name'] as String? ?? '');
            if (d['name'] == 'Input') inputFields = jsonEncode(d['fields']);
          }
        }
        if (rec['record'] == 'end') sawEnd = true;
      }
      check(declNames != null, '$label: file record for lib/a.dart');
      check(sawEnd, '$label: end record');
      return declNames;
    }

    final disk = await harvestA('disk') ?? const <String>{};
    check(disk.contains('helper'), 'disk: declares helper (got $disk)');
    check(disk.contains('run'), 'disk: declares run (got $disk)');
    check(!disk.contains('extra'), 'disk: no extra (got $disk)');
    check(
        inputFields ==
            '[{"name":"id","type":"String"},{"name":"count","optional":true,"type":"int?"}]',
        'disk: Input fields (got $inputFields)');

    // An unsaved buffer adds a function that is not on disk.
    final overlaid = await harvestA('overlay', [
      {
        'path': 'lib/a.dart',
        'text': 'int helper() => 1;\nint run() => helper();\nint extra() => 2;\n',
      },
    ]) ?? const <String>{};
    check(overlaid.contains('extra'),
        'overlay: declares extra from the buffer (got $overlaid)');
    check(overlaid.contains('run'), 'overlay: declares run (got $overlaid)');

    // Tracked types: a binding initialised by a call returning a
    // tracked type is a node whose props are the call's arguments.
    await File('${lib.path}/n.dart').writeAsString(
        "import 'a.dart';\n"
        'class Node {\n'
        '  Node({this.label, this.children = const []});\n'
        '  final String? label;\n'
        '  final List<Node> children;\n'
        '}\n'
        'Node node({String? label, List<Node> children = const [], int Function()? onTap}) =>\n'
        '    Node(label: label, children: children);\n'
        "const greeting = 'hi';\n"
        "final tree = node(label: greeting, children: [node(label: 'leaf', onTap: () => helper())]);\n");
    final trackedProc = await Process.start('dart', [bin, 'harvest'],
        workingDirectory: fixture.path);
    trackedProc.stdin.write('${jsonEncode({
      'protocol': 2,
      'op': 'harvest',
      'repoRoot': fixture.path,
      'language': 'dart',
      'scope': ['lib/a.dart', 'lib/n.dart'],
      'emit': ['lib/n.dart'],
      'settings': {
        'trackedTypes': [
          {'signature': 'Node'},
        ],
      },
    })}\n');
    await trackedProc.stdin.close();
    final trackedOut = await trackedProc.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .toList()
        .timeout(const Duration(minutes: 2));
    check(await trackedProc.exitCode == 0, 'tracked: harvest exit');
    Map<String, Object?>? tree;
    List<Object?> refs = const [];
    for (final line in trackedOut) {
      if (line.trim().isEmpty) continue;
      final rec = jsonDecode(line) as Map<String, Object?>;
      if (rec['record'] != 'file' || rec['path'] != 'lib/n.dart') continue;
      for (final d in (rec['declarations'] as List)) {
        if ((d as Map<String, Object?>)['name'] == 'tree') tree = d;
      }
      refs = rec['references'] as List<Object?>;
    }
    check(tree?['primitive'] == 'node', 'tracked: tree is a node (got $tree)');
    check(jsonEncode(tree?['tracked']) == '{"list":"trackedTypes","index":0}',
        'tracked: tree tracked entry (got ${tree?['tracked']})');
    final props = tree?['props'];
    check(props is Map && props['label'] == 'hi',
        'tracked: const label inlined (got $props)');
    final child = props is Map && props['children'] is List
        ? (props['children'] as List).first
        : null;
    check(
        child is Map &&
            child[r'$expr'] == 'node' &&
            jsonEncode(child['constructor']) ==
                '{"list":"trackedTypes","index":0}' &&
            (child['props'] as Map)['label'] == 'leaf' &&
            ((child['props'] as Map)['onTap'] as Map)[r'$expr'] == 'function',
        'tracked: nested node props (got $child)');
    final helperRef = refs.cast<Map<String, Object?>>().where((r) =>
        r['from'] == 'tree' && '${r['to']}'.endsWith('helper'));
    check(
        helperRef.isNotEmpty &&
            jsonEncode(helperRef.first['fromNested']) == '["children",0]',
        'tracked: helper ref from the nested node (got $refs)');
    check(
        !refs.cast<Map<String, Object?>>().any(
            (r) => r['from'] == 'tree' && '${r['to']}'.endsWith('#node')),
        'tracked: the tracked callee is not a reference (got $refs)');

    final sig = await Process.start('dart', [bin, 'signatureAt'],
        workingDirectory: fixture.path);
    sig.stdin.write(jsonEncode({
      'protocol': 2,
      'op': 'signatureAt',
      'language': 'dart',
      'repoRoot': fixture.path,
      'path': 'lib/n.dart',
      'line': 7,
      'column': 6,
    }));
    await sig.stdin.close();
    final sigOut = await sig.stdout.transform(utf8.decoder).join();
    check(await sig.exitCode == 0, 'signatureAt exit');
    check(jsonDecode(sigOut)['signature'] == 'Node',
        'signatureAt: node returns Node (got $sigOut)');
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
