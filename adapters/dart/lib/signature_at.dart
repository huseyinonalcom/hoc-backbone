import 'dart:io' as io;

import 'package:analyzer/dart/analysis/analysis_context_collection.dart';
import 'package:analyzer/dart/analysis/results.dart';
import 'package:analyzer/dart/ast/ast.dart';
import 'package:analyzer/file_system/overlay_file_system.dart';
import 'package:analyzer/file_system/physical_file_system.dart';
import 'package:backbone_adapter_dart/protocol.dart';
import 'package:backbone_adapter_dart/sdk_path.dart';
import 'package:backbone_adapter_dart/type_name.dart';
import 'package:path/path.dart' as p;

/// Resolves the tracked signature of the function, method or
/// constructor at the request position (1-based line, 1-based column in
/// code points): the name of its return type, which is what harvest
/// matches tracked calls by. A constructor's signature is its class.
Future<SignatureRecord> signatureAt(SignatureRequest req) async {
  SignatureRecord fail(String message) => SignatureRecord(error: message);
  final sdk = findDartSdkPath();
  if (sdk == null) {
    return fail('no Dart SDK found: put dart on PATH or set DART_SDK');
  }
  final abs = p.normalize(p.isAbsolute(req.path)
      ? req.path
      : p.join(req.repoRoot, req.path));
  String content;
  try {
    content = req.text ?? io.File(abs).readAsStringSync();
  } catch (e) {
    return fail('cannot read $abs: $e');
  }
  final provider = OverlayResourceProvider(PhysicalResourceProvider.INSTANCE);
  if (req.text != null) {
    provider.setOverlay(abs, content: req.text!, modificationStamp: 0);
  }
  final ResolvedUnitResult unit;
  try {
    final collection = AnalysisContextCollection(
      includedPaths: [abs],
      sdkPath: p.normalize(sdk),
      resourceProvider: provider,
    );
    final res =
        await collection.contextFor(abs).currentSession.getResolvedUnit(abs);
    if (res is! ResolvedUnitResult) {
      return fail('cannot analyze $abs: ${res.runtimeType}');
    }
    unit = res;
  } catch (e) {
    return fail('cannot analyze $abs: $e');
  }
  final lines = content.replaceAll('\r\n', '\n').split('\n');
  if (req.line < 1 || req.line > lines.length) {
    return fail('line ${req.line} is out of range for $abs');
  }
  final lineText = lines[req.line - 1];
  final runes = lineText.runes.toList();
  final col = (req.column - 1).clamp(0, runes.length);
  final utf16Col = String.fromCharCodes(runes.take(col)).length;
  final offset = unit.lineInfo.getOffsetOfLine(req.line - 1) + utf16Col;

  AstNode? hit;
  void visit(AstNode node) {
    if (offset < node.offset || offset > node.end) return;
    if (node is FunctionDeclaration ||
        node is MethodDeclaration ||
        node is ConstructorDeclaration) {
      hit = node;
    }
    for (final child in node.childEntities) {
      if (child is AstNode) visit(child);
    }
  }

  visit(unit.unit);
  final node = hit;
  String? name;
  if (node is FunctionDeclaration) {
    name = typeNameOf(node.declaredFragment?.element.returnType);
  } else if (node is MethodDeclaration) {
    name = typeNameOf(node.declaredFragment?.element.returnType);
  } else if (node is ConstructorDeclaration) {
    name = typeNameOf(node.declaredFragment?.element.returnType);
  } else {
    return fail('no function, method or constructor declaration at this position');
  }
  if (name == null) {
    return fail('cannot resolve the return type at this position');
  }
  return SignatureRecord(signature: name);
}
