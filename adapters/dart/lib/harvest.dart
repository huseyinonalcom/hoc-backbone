/// Dart harvest on the analyzer element model.
///
/// Catalog (primitive categories, mirroring the TS and Go catalogs):
/// `function` (top-level functions, getters by `name`, setters by
/// `name=`), `class`, `mixin`, `enum`, `type` (typedefs and extension
/// types), `extension` (extensions; unnamed are `extension` with `@k`
/// suffixes), `const`/`var` (top-level variables, one per name),
/// `import` (`import:<uri>`), `reexport` (`export:<uri>`—recorded as
/// `reexport:<uri>`), `directive` (`part:<uri>`, `partof`, `library`).
/// Exported means the name does not start with `_` (Dart privacy).
/// A top-level variable initialised by a call (a function, method or
/// constructor invocation) whose static type is named by a tracked type
/// is a `node`; its props are the call's named arguments, or its first
/// positional argument when it has none. Units are libraries: a `part of` file
/// joins its library's unit; reads cover unit members plus resolved
/// in-repo import/export/part targets (fixpoint).
import 'dart:convert';
import 'dart:io' as io;

import 'package:analyzer/dart/analysis/analysis_context.dart';
import 'package:analyzer/dart/analysis/analysis_context_collection.dart';
import 'package:analyzer/dart/analysis/results.dart';
import 'package:analyzer/dart/ast/ast.dart';
import 'package:analyzer/dart/ast/token.dart';
import 'package:analyzer/dart/ast/visitor.dart';
import 'package:analyzer/dart/constant/value.dart';
import 'package:analyzer/dart/element/element.dart';
import 'package:analyzer/file_system/file_system.dart';
import 'package:analyzer/file_system/overlay_file_system.dart';
import 'package:analyzer/file_system/physical_file_system.dart';
import 'package:backbone_adapter_dart/protocol.dart';
import 'package:backbone_adapter_dart/sdk_path.dart';
import 'package:backbone_adapter_dart/type_name.dart';
import 'package:crypto/crypto.dart' as crypto;
import 'package:path/path.dart' as p;

class _Decl {
  _Decl(this.finalName, this.baseName, this.primitive, this.exported, this.range);

  final String finalName;
  final String baseName;
  final String primitive;
  final bool exported;
  final Map<String, Object?> range;
  List<Field> fields = const [];
  int tracked = -1;
  Expression? trackedCall;
  Object? props;
  bool hasProps = false;

  Map<String, Object?> toJson() => {
        'name': finalName,
        'primitive': primitive,
        'exported': exported,
        'range': range,
        if (fields.isNotEmpty) 'fields': fields.map((f) => f.toJson()).toList(),
        if (tracked >= 0) 'tracked': {'list': 'trackedTypes', 'index': tracked},
        if (hasProps) 'props': props,
      };
}

/// The callee shapes a tracked-type constructor call can take.
bool _isCall(Expression e) =>
    e is InstanceCreationExpression ||
    e is MethodInvocation ||
    e is FunctionExpressionInvocation;

Expression _unwrap(Expression e) {
  var cur = e;
  while (cur is ParenthesizedExpression) {
    cur = cur.expression;
  }
  return cur;
}

List<Argument> _argsOf(Expression call) {
  if (call is InstanceCreationExpression) return call.argumentList.arguments;
  if (call is MethodInvocation) return call.argumentList.arguments;
  if (call is FunctionExpressionInvocation) return call.argumentList.arguments;
  return const [];
}

/// Escapes `$`-prefixed source keys, which are reserved for `$expr`
/// and `$dynamic`.
String _storedKey(String k) => k.startsWith(r'$') ? '\$$k' : k;

/// Plain values beyond ±2^53 lose precision in JSON numbers.
const int _maxSafeInt = 9007199254740992;

/// Collapsed source text of node, at most 256 code points.
(String, bool) _exprText(String? content, AstNode node) {
  final raw = content != null && node.end <= content.length
      ? content.substring(node.offset, node.end)
      : node.toSource();
  final collapsed = raw.replaceAll(RegExp(r'\s+'), ' ').trim();
  final runes = collapsed.runes.toList();
  if (runes.length > 256) {
    return (String.fromCharCodes(runes.take(256)), true);
  }
  return (collapsed, false);
}

/// The public instance fields of a class in source order.
List<Field> _classFields(ClassDeclaration c) {
  final out = <Field>[];
  for (final member in c.body.members) {
    if (member is! FieldDeclaration || member.isStatic) continue;
    final type = member.fields.type;
    final typeText = type == null
        ? ''
        : type.toSource().split(RegExp(r'\s+')).where((s) => s.isNotEmpty).join(' ');
    for (final v in member.fields.variables) {
      final name = v.name.lexeme;
      if (_isPrivate(name)) continue;
      out.add(Field(
        name: name,
        type: typeText,
        optional: type?.question != null ? true : null,
      ));
    }
  }
  return out;
}

class _FileWork {
  _FileWork(this.rel, this.abs);

  final String rel;
  final String abs;
  ResolvedUnitResult? result;
  CompilationUnit? unit;
  final List<_Decl> decls = [];
  final List<Map<String, Object?>> imports = [];
  final List<String> resolvedTargets = []; // in-repo rel paths (reads fixpoint)
  String? analysisError;

  Map<String, Object?>? rangeOf(AstNode node) => _rangeOfUnit(unit, node);

  String get libraryRel {
    final r = result;
    if (r == null) return rel;
    try {
      final src = r.libraryElement.firstFragment.libraryFragment?.source;
      return (src == null ? null : _relOf(src.fullName)) ?? rel;
    } catch (_) {
      return rel;
    }
  }
}

String? _rootAbs;
final Map<String, String> _overlaysByAbs = {};

String _posix(String s) => s.replaceAll('\\', '/');

String? _relOf(String absPath) {
  final root = _rootAbs;
  if (root == null) return null;
  final a = _posix(p.normalize(absPath));
  final r = _posix(root);
  if (a == r) return '';
  if (a.startsWith('$r/')) return a.substring(r.length + 1);
  return null;
}

Map<String, Object?>? _rangeOfUnit(CompilationUnit? unit, AstNode node) {
  if (unit == null) return null;
  final info = unit.lineInfo;
  final s = info.getLocation(node.offset);
  final e = info.getLocation(node.end);
  return {
    'start': [s.lineNumber, s.columnNumber],
    'end': [e.lineNumber, e.columnNumber],
  };
}

bool _isPrivate(String name) => name.startsWith('_');

String _hashText(String text) =>
    'sha256:${crypto.sha256.convert(utf8.encode(text))}';

String _hashBytes(List<int> bytes) =>
    'sha256:${crypto.sha256.convert(bytes)}';

class DartHarvest {
  DartHarvest(this.request)
      : rootAbs = p.normalize(p.absolute(request.repoRoot)),
        trackedSignatures = _trackedSignatures(request.settings) {
    _rootAbs = rootAbs;
    for (final ov in request.overlays ?? const <Overlay>[]) {
      _overlaysByAbs[p.normalize(p.join(rootAbs, ov.path))] = ov.text;
    }
  }

  final HarvestRequest request;
  final String rootAbs;
  final List<String> trackedSignatures;
  final Map<String, String> _analysisErrors = {};

  static List<String> _trackedSignatures(Object? settings) {
    if (settings is! Map) return const [];
    final list = settings['trackedTypes'];
    if (list is! List) return const [];
    return [
      for (final t in list)
        if (t is Map && t['signature'] is String) t['signature'] as String else '',
    ];
  }

  /// The trackedTypes index of e's constructor, or -1.
  int trackedIndexOf(Expression? e) {
    if (e == null || trackedSignatures.isEmpty) return -1;
    final x = _unwrap(e);
    if (!_isCall(x)) return -1;
    final name = typeNameOf(x.staticType);
    return name == null ? -1 : trackedSignatures.indexOf(name);
  }
  AnalysisContextCollection? _collection;
  final Map<String, _FileWork> _works = {};
  final Map<String, ResolvedUnitResult?> _units = {};
  // "$rel#$baseName" -> "decl:$rel#$finalName"
  final Map<String, String> _declIndex = {};

  String absOf(String rel) => p.join(rootAbs, rel);
  String relOf(String abs) => _relOf(abs) ?? _posix(abs);

  /// The analysis context that owns abs, so a nested package resolves
  /// its own `package:` imports.
  AnalysisContext contextFor(String abs) {
    _collection ??= AnalysisContextCollection(
      includedPaths: [rootAbs],
      sdkPath: _normalizedSdkPath(),
      resourceProvider: _provider,
    );
    try {
      return _collection!.contextFor(abs);
    } on StateError {
      return _collection!.contextFor(rootAbs);
    }
  }

  String? _normalizedSdkPath() {
    final sdk = findDartSdkPath();
    return sdk == null ? null : p.normalize(sdk);
  }

  ResourceProvider get _provider {
    if (_overlaysByAbs.isEmpty) return PhysicalResourceProvider.INSTANCE;
    final overlay =
        OverlayResourceProvider(PhysicalResourceProvider.INSTANCE);
    var stamp = 0;
    for (final e in _overlaysByAbs.entries) {
      overlay.setOverlay(e.key, content: e.value, modificationStamp: ++stamp);
    }
    return overlay;
  }

  Future<ResolvedUnitResult?> unitFor(String abs) async {
    final norm = p.normalize(abs);
    if (_units.containsKey(norm)) return _units[norm];
    ResolvedUnitResult? out;
    try {
      final ctx = contextFor(norm);
      final res = await ctx.currentSession.getResolvedUnit(norm);
      if (res is ResolvedUnitResult) {
        out = res;
      } else {
        _analysisErrors[norm] = 'the analyzer returned ${res.runtimeType}';
      }
    } catch (e) {
      _analysisErrors[norm] = '$e';
      out = null;
    }
    _units[norm] = out;
    return out;
  }

  Future<_FileWork> workFor(String rel) async {
    final existing = _works[rel];
    if (existing != null) return existing;
    final abs = absOf(rel);
    final w = _FileWork(rel, abs);
    _works[rel] = w;
    w.result = await unitFor(abs);
    w.unit = w.result?.unit;
    w.analysisError = _analysisErrors[p.normalize(abs)];
    if (w.unit != null) _collectDecls(w);
    return w;
  }

  String hashOfRel(String rel) {
    final text = _overlaysByAbs[p.normalize(absOf(rel))];
    if (text != null) return _hashText(text);
    try {
      return _hashBytes(io.File(absOf(rel)).readAsBytesSync());
    } catch (_) {
      return 'unreadable';
    }
  }

  bool isGeneratedRel(String rel) {
    String? text = _overlaysByAbs[p.normalize(absOf(rel))];
    if (text == null) {
      try {
        text = io.File(absOf(rel)).readAsStringSync();
      } catch (_) {
        return false;
      }
    }
    final head = text.split('\n').take(8).join('\n');
    return RegExp(r'^// Code generated .* DO NOT EDIT\.$', multiLine: true)
        .hasMatch(head);
  }

  void _collectDecls(_FileWork w) {
    final unit = w.unit!;
    final counts = <String, int>{};
    void add(String base, String primitive, bool exported, AstNode node) {
      final n = (counts[base] ?? 0) + 1;
      counts[base] = n;
      final fin = n == 1 ? base : '$base@$n';
      final decl = _Decl(fin, base, primitive, exported,
          _rangeOfUnit(unit, node) ?? _emptyRange());
      if (node is ClassDeclaration) decl.fields = _classFields(node);
      w.decls.add(decl);
      _declIndex['${w.rel}#$base'] = 'decl:${w.rel}#$fin';
    }

    String? resolvedRelOf(Element? lib) {
      if (lib == null) return null;
      try {
        final src = lib.firstFragment.libraryFragment?.source;
        return src == null ? null : _relOf(src.fullName);
      } catch (_) {
        return null;
      }
    }

    void addImport(Map<String, Object?> rec, Element? lib) {
      if (lib == null) rec['unresolved'] = true;
      final resolvedRel = resolvedRelOf(lib);
      if (resolvedRel != null && resolvedRel.isNotEmpty) {
        rec['resolved'] = resolvedRel;
        w.resolvedTargets.add(resolvedRel);
      }
      w.imports.add(rec);
    }

    for (final d in unit.directives) {
      final range =
          _rangeOfUnit(unit, d) ?? _emptyRange();
      if (d is ImportDirective) {
        final uri = d.uri.stringValue ?? '';
        add('import:$uri', 'import', false, d);
        addImport({'range': range, 'specifier': uri},
            d.libraryImport?.importedLibrary);
      } else if (d is ExportDirective) {
        final uri = d.uri.stringValue ?? '';
        add('reexport:$uri', 'reexport', false, d);
        addImport(
            {'range': range, 'specifier': uri, 'reexport': true},
            d.libraryExport?.exportedLibrary);
      } else if (d is PartDirective) {
        final uri = d.uri.stringValue ?? '';
        add('part:$uri', 'directive', false, d);
        final target = _resolveRelative(w.rel, uri);
        if (target != null) w.resolvedTargets.add(target);
      } else if (d is PartOfDirective) {
        add('partof', 'directive', false, d);
      } else if (d is LibraryDirective) {
        add('library', 'directive', false, d);
      }
    }

    for (final m in unit.declarations) {
      if (m is FunctionDeclaration) {
        var base = m.name.lexeme;
        if (m.isSetter) base = '$base=';
        add(base, 'function', !_isPrivate(m.name.lexeme), m);
      } else if (m is ClassDeclaration) {
        add(m.namePart.typeName.lexeme, 'class',
            !_isPrivate(m.namePart.typeName.lexeme), m);
      } else if (m is MixinDeclaration) {
        add(m.name.lexeme, 'mixin', !_isPrivate(m.name.lexeme), m);
      } else if (m is EnumDeclaration) {
        add(m.namePart.typeName.lexeme, 'enum',
            !_isPrivate(m.namePart.typeName.lexeme), m);
      } else if (m is ExtensionDeclaration) {
        final name = m.name?.lexeme;
        add(name ?? 'extension', 'extension',
            name != null && !_isPrivate(name), m);
      } else if (m is ExtensionTypeDeclaration) {
        add(m.namePart.typeName.lexeme, 'type',
            !_isPrivate(m.namePart.typeName.lexeme), m);
      } else if (m is GenericTypeAlias) {
        add(m.name.lexeme, 'type', !_isPrivate(m.name.lexeme), m);
      } else if (m is TopLevelVariableDeclaration) {
        final prim =
            m.variables.keyword?.lexeme == 'const' ? 'const' : 'var';
        for (final v in m.variables.variables) {
          final idx = trackedIndexOf(v.initializer);
          add(v.name.lexeme, idx >= 0 ? 'node' : prim,
              !_isPrivate(v.name.lexeme), m);
          if (idx >= 0) {
            w.decls.last
              ..tracked = idx
              ..trackedCall = _unwrap(v.initializer!);
          }
        }
      }
    }
  }

  String? _resolveRelative(String fromRel, String uri) {
    if (uri.startsWith('dart:') || uri.startsWith('package:')) return null;
    final dir = p.posix.dirname(fromRel);
    final joined = p.posix.normalize(p.posix.join(dir, uri));
    if (joined.startsWith('../') || joined == '..') return null;
    return joined;
  }

  Map<String, Object?> _emptyRange() => {
        'start': [1, 1],
        'end': [1, 1],
      };

  String? _fileRelOf(Element e) {
    try {
      final src = e.firstFragment.libraryFragment?.source;
      return src == null ? null : _relOf(src.fullName);
    } catch (_) {
      return null;
    }
  }

  /// Maps a resolved element to a full declaration id via the index,
  /// unwrapping constructors (to their class/enum) and accessors
  /// (getters by name, setters by `name=`; member accessors to their
  /// enclosing type). Returns null for locals, parameters, prefixes,
  /// SDK elements, and anything outside the scanned declarations.
  String? declByBaseName(String rel, String base) =>
      _declIndex['$rel#$base'];

  String? targetDeclId(Element? e) {
    if (e == null) return null;
    String? lookup(Element el, String base) {
      final rel = _fileRelOf(el);
      if (rel == null) return null;
      return _declIndex['$rel#$base'];
    }

    if (e is ConstructorElement) {
      final enc = e.enclosingElement;
      final n = enc.name;
      if (n == null) return null;
      return lookup(enc, n);
    }
    if (e is PropertyAccessorElement) {
      final enc = e.enclosingElement;
      final en = e.name;
      if (en == null) return null;
      if (enc is LibraryElement) {
        if (e is SetterElement) {
          // Top-level setters declare as `name=`; variable setters
          // resolve to the variable declaration itself.
          return lookup(enc, '$en=') ?? lookup(enc, en);
        }
        return lookup(enc, en);
      }
      final cn = enc.name;
      if (cn == null) return null;
      return lookup(enc, cn);
    }
    if (e is FieldElement) {
      final enc = e.enclosingElement;
      if (enc is LibraryElement) return null;
      final cn = enc.name;
      if (cn == null) return null;
      return lookup(enc, cn);
    }
    final n = e.name;
    if (n == null) return null;
    if (e.enclosingElement is LibraryElement) {
      return lookup(e, n);
    }
    return null;
  }
}

extension on DartHarvest {
  Map<String, Object?> _exprObj(_FileWork w, AstNode node, String kind,
      [String? ref]) {
    final (text, truncated) = _exprText(w.result?.content, node);
    return {
      r'$expr': kind,
      'range': w.rangeOf(node) ?? _emptyRange(),
      'text': text,
      if (truncated) 'truncated': true,
      if (ref != null) 'ref': ref,
    };
  }

  /// The props of a tracked call: its named arguments, or its first
  /// positional argument when it has none. hasProps is false for a call
  /// without arguments.
  (Object?, bool) callProps(_FileWork w, Expression call) {
    final args = _argsOf(call);
    final named = args.whereType<NamedArgument>().toList();
    if (named.isNotEmpty) {
      final out = <String, Object?>{};
      for (final n in named) {
        out[_storedKey(n.name.lexeme)] = extract(w, n.argumentExpression);
      }
      return (out, true);
    }
    if (args.isEmpty) return (null, false);
    return (extract(w, args.first.argumentExpression), true);
  }

  Element? _elementOf(Expression e) {
    if (e is SimpleIdentifier) return e.element;
    if (e is PrefixedIdentifier) return e.identifier.element;
    if (e is PropertyAccess) return e.propertyName.element;
    return null;
  }

  /// A constant's plain value (string, number, bool or null) as a
  /// one-element list, or null when it has none.
  List<Object?>? _constPlain(Element? el) {
    Element? v = el;
    if (v is PropertyAccessorElement) v = v.variable;
    if (v is! VariableElement || !v.isConst) return null;
    DartObject? value;
    try {
      value = v.computeConstantValue();
    } catch (_) {
      return null;
    }
    if (value == null) return null;
    if (value.isNull) return [null];
    final s = value.toStringValue();
    if (s != null) return [s];
    final b = value.toBoolValue();
    if (b != null) return [b];
    final i = value.toIntValue();
    if (i != null) return i.abs() > _maxSafeInt ? null : [i];
    final d = value.toDoubleValue();
    if (d != null) return [d];
    return null;
  }

  String? _constString(Expression key) {
    final k = _unwrap(key);
    if (k is SimpleStringLiteral) return k.value;
    final c = _constPlain(_elementOf(k));
    final v = c?.first;
    return v is String ? v : null;
  }

  /// The props value of expr: plain data where it is a literal or a
  /// constant, else a `$expr` object.
  Object? extract(_FileWork w, Expression expr) {
    final e = _unwrap(expr);
    Map<String, Object?> obj(String kind, [String? ref]) =>
        _exprObj(w, e, kind, ref);
    if (e is SimpleStringLiteral) return e.value;
    if (e is AdjacentStrings) {
      if (e.strings.every((s) => s is SimpleStringLiteral)) {
        return e.strings.map((s) => (s as SimpleStringLiteral).value).join();
      }
      return obj('template');
    }
    if (e is StringInterpolation) return obj('template');
    if (e is IntegerLiteral) {
      final v = e.value;
      return v == null || v.abs() > _maxSafeInt ? obj('bigint') : v;
    }
    if (e is DoubleLiteral) return e.value;
    if (e is BooleanLiteral) return e.value;
    if (e is NullLiteral) return null;
    if (e is PrefixExpression && e.operator.type == TokenType.MINUS) {
      final o = _unwrap(e.operand);
      if (o is IntegerLiteral) {
        final v = o.value;
        return v == null || v.abs() > _maxSafeInt ? obj('bigint') : -v;
      }
      if (o is DoubleLiteral) return -o.value;
      return obj('other');
    }
    if (e is ListLiteral) {
      return [
        for (final el in e.elements)
          if (el is Expression) extract(w, el) else _exprObj(w, el, 'other'),
      ];
    }
    if (e is SetOrMapLiteral) {
      if (!e.isMap) return obj('other');
      final out = <String, Object?>{};
      final dynamic = <Object?>[];
      for (final el in e.elements) {
        final key = el is MapLiteralEntry ? _constString(el.key) : null;
        if (el is MapLiteralEntry && key != null) {
          out[_storedKey(key)] = extract(w, el.value);
        } else {
          dynamic.add(_exprObj(w, el, 'other'));
        }
      }
      if (dynamic.isNotEmpty) out[r'$dynamic'] = dynamic;
      return out;
    }
    if (e is FunctionExpression) return obj('function');
    final idx = trackedIndexOf(e);
    if (idx >= 0) {
      final (props, has) = callProps(w, e);
      return {
        ...obj('node'),
        'constructor': {'list': 'trackedTypes', 'index': idx},
        if (has) 'props': props,
      };
    }
    if (e is InstanceCreationExpression) {
      return obj('new', targetDeclId(e.constructorName.element));
    }
    if (e is MethodInvocation) {
      return obj('call', targetDeclId(e.methodName.element));
    }
    if (e is FunctionExpressionInvocation) return obj('call');
    if (e is SimpleIdentifier || e is PrefixedIdentifier || e is PropertyAccess) {
      final el = _elementOf(e);
      final plain = _constPlain(el);
      if (plain != null) return plain.first;
      final id = targetDeclId(el);
      return id != null ? obj('ref', id) : obj('other');
    }
    return obj('other');
  }
}

/// Reference/factory-call collection over one file's resolved AST.
/// Declaration names are tokens in the analyzer AST, not
/// SimpleIdentifier nodes, so every visited identifier is a use.
class _RefVisitor extends GeneralizingAstVisitor<void> {
  _RefVisitor(this.harvest, this.work);

  final DartHarvest harvest;
  final _FileWork work;
  final List<Map<String, Object?>> refs = [];
  String? currentFrom;
  int _nextChain = 0;

  /// Props path of the innermost enclosing nested tracked call; null
  /// outside one (or at the top-level node).
  List<Object>? _nested;

  /// Accumulated path inside a tracked binding's props; null outside.
  List<Object>? _propsPath;

  /// Inside a function body within props: the path no longer extends.
  bool _frozen = false;

  Object? get _fromNested =>
      (_nested == null || _nested!.isEmpty) ? null : [..._nested!];

  bool get _inProps => _propsPath != null && !_frozen;

  void _scoped(List<Object>? path, List<Object>? nested, bool frozen,
      void Function() body) {
    final (pp, ns, fr) = (_propsPath, _nested, _frozen);
    _propsPath = path;
    _nested = nested;
    _frozen = frozen;
    body();
    _propsPath = pp;
    _nested = ns;
    _frozen = fr;
  }

  /// A tracked call's callee is not an occurrence; occurrences in its
  /// arguments belong to the nested node at the current props path.
  bool _visitTrackedCall(Expression node) {
    if (harvest.trackedIndexOf(node) < 0) return false;
    final nested = _inProps ? [..._propsPath!] : _nested;
    final args = _argsOf(node);
    final hasNamed = args.any((a) => a is NamedArgument);
    for (var i = 0; i < args.length; i++) {
      final a = args[i];
      if (a is NamedArgument) {
        final path = _inProps
            ? [..._propsPath!, _storedKey(a.name.lexeme)]
            : _propsPath;
        _scoped(path, nested, _frozen, () => a.argumentExpression.accept(this));
      } else if (!hasNamed && i == 0) {
        _scoped(_propsPath, nested, _frozen, () => a.accept(this));
      } else {
        _scoped(_propsPath, nested, true, () => a.accept(this));
      }
    }
    return true;
  }

  @override
  void visitListLiteral(ListLiteral node) {
    if (!_inProps) {
      super.visitListLiteral(node);
      return;
    }
    node.typeArguments?.accept(this);
    final elements = node.elements;
    for (var i = 0; i < elements.length; i++) {
      final el = elements[i];
      _scoped(el is Expression ? [..._propsPath!, i] : _propsPath, _nested,
          el is! Expression, () => el.accept(this));
    }
  }

  @override
  void visitSetOrMapLiteral(SetOrMapLiteral node) {
    if (!_inProps || !node.isMap) {
      super.visitSetOrMapLiteral(node);
      return;
    }
    node.typeArguments?.accept(this);
    for (final el in node.elements) {
      final key = el is MapLiteralEntry ? harvest._constString(el.key) : null;
      _scoped(key != null ? [..._propsPath!, _storedKey(key)] : _propsPath,
          _nested, key == null, () => el.accept(this));
    }
  }

  @override
  void visitFunctionExpression(FunctionExpression node) {
    _scoped(_propsPath, _nested, true, () => super.visitFunctionExpression(node));
  }

  void _record(SimpleIdentifier id, String via, int chain, int index) {
    final from = currentFrom;
    if (from == null) return;
    var to = harvest.targetDeclId(id.element);
    if (to == null && id.element == null) {
      // The analyzer leaves some write targets (assignment LHS)
      // unresolved; fall back to a same-file declaration by name.
      to = harvest.declByBaseName(work.rel, id.name);
    }
    if (to == null) return;
    refs.add({
      'from': from,
      'fromNested': _fromNested,
      'to': to,
      'range': work.rangeOf(id) ?? harvest._emptyRange(),
      'via': via,
      'chain': chain,
      'index': index,
    });
  }

  void _chainSegments(Expression expr, List<SimpleIdentifier> out) {
    var cur = expr;
    while (cur is PrefixedIdentifier) {
      out.insert(0, cur.identifier);
      cur = cur.prefix;
    }
    if (cur is SimpleIdentifier) out.insert(0, cur);
  }

  /// Mirrors the TS callee-chain walk: a plain/prefixed receiver chain
  /// shares one chain id with per-segment indices; a complex base is
  /// visited normally first, then its trailing segments share a chain.
  void _visitCalleeChain(Expression expr, String via) {
    final segments = <SimpleIdentifier>[];
    _chainSegments(expr, segments);
    Expression? base = expr;
    var cur = expr;
    while (cur is PrefixedIdentifier) {
      cur = cur.prefix;
    }
    base = cur;
    if (base is SimpleIdentifier) {
      final chain = _nextChain++;
      for (var i = 0; i < segments.length; i++) {
        _record(segments[i], via, chain, i);
      }
      return;
    }
    base.accept(this);
    if (segments.isNotEmpty) {
      final chain = _nextChain++;
      for (var i = 0; i < segments.length; i++) {
        _record(segments[i], via, chain, i);
      }
    }
  }

  @override
  void visitMethodInvocation(MethodInvocation node) {
    if (_visitTrackedCall(node)) return;
    final target = node.target;
    if (target == null) {
      _record(node.methodName, 'call', _nextChain++, 0);
    } else {
      final segments = <SimpleIdentifier>[];
      _chainSegments(target, segments);
      var base = target;
      while (base is PrefixedIdentifier) {
        base = base.prefix;
      }
      if (base is SimpleIdentifier) {
        final chain = _nextChain++;
        for (var i = 0; i < segments.length; i++) {
          _record(segments[i], 'call', chain, i);
        }
        _record(node.methodName, 'call', chain, segments.length);
      } else {
        base.accept(this);
        final chain = _nextChain++;
        for (var i = 0; i < segments.length; i++) {
          _record(segments[i], 'call', chain, i);
        }
        _record(node.methodName, 'call', chain, segments.length);
      }
    }
    for (final t in node.typeArguments?.arguments ?? const <TypeAnnotation>[]) {
      t.accept(this);
    }
    for (final a in node.argumentList.arguments) {
      a.accept(this);
    }
  }

  @override
  void visitFunctionExpressionInvocation(FunctionExpressionInvocation node) {
    if (_visitTrackedCall(node)) return;
    _visitCalleeChain(node.function, 'call');
    for (final a in node.argumentList.arguments) {
      a.accept(this);
    }
  }

  void _recordToken(Token tok, Element? el, String via, int chain, int index) {
    final from = currentFrom;
    if (from == null) return;
    final to = harvest.targetDeclId(el);
    if (to == null) return;
    final unit = work.unit;
    Map<String, Object?> range = harvest._emptyRange();
    if (unit != null) {
      final info = unit.lineInfo;
      final s = info.getLocation(tok.offset);
      final e = info.getLocation(tok.end);
      range = {
        'start': [s.lineNumber, s.columnNumber],
        'end': [e.lineNumber, e.columnNumber],
      };
    }
    refs.add({
      'from': from,
      'fromNested': _fromNested,
      'to': to,
      'range': range,
      'via': via,
      'chain': chain,
      'index': index,
    });
  }

  @override
  void visitInstanceCreationExpression(InstanceCreationExpression node) {
    if (_visitTrackedCall(node)) return;
    final cn = node.constructorName;
    final ctorName = cn.name;
    if (ctorName != null) {
      _record(ctorName, 'call', _nextChain++, 0);
    } else {
      // Unnamed constructor: the type name token carries the reference.
      _recordToken(cn.type.name, cn.type.element, 'call', _nextChain++, 0);
    }
    for (final a in cn.type.typeArguments?.arguments ??
        const <TypeAnnotation>[]) {
      a.accept(this);
    }
    for (final a in node.argumentList.arguments) {
      a.accept(this);
    }
  }

  @override
  void visitPrefixedIdentifier(PrefixedIdentifier node) {
    // Only the prefix is a top-level use; the member name resolves to
    // a member element, which this catalog does not record.
    node.prefix.accept(this);
  }

  @override
  void visitSimpleIdentifier(SimpleIdentifier node) {
    _record(node, 'reference', _nextChain++, 0);
  }

  /// Visits one top-level member with `from` set to its declaration
  /// base name (multi-name variables switch per declarator).
  void visitTopLevel(AstNode node, List<_Decl> decls) {
    if (node is TopLevelVariableDeclaration) {
      final vars = node.variables.variables;
      for (var i = 0; i < vars.length; i++) {
        final name = i < decls.length ? decls[i].baseName : vars[i].name.lexeme;
        final tracked = i < decls.length && decls[i].tracked >= 0;
        final prev = currentFrom;
        currentFrom = name;
        _scoped(tracked ? <Object>[] : null, null, false,
            () => vars[i].accept(this));
        currentFrom = prev;
      }
      return;
    }
    if (decls.isEmpty) return;
    final prev = currentFrom;
    currentFrom = decls.first.baseName;
    node.accept(this);
    currentFrom = prev;
  }
}

/// Runs one harvest request and returns NDJSON records in order:
/// packages, units, files (emit order), diagnostics, end.
Future<List<Map<String, Object?>>> harvestDart(HarvestRequest req) async {
  if (findDartSdkPath() == null) {
    throw StateError('no Dart SDK found: put dart on PATH or set DART_SDK');
  }
  final h = DartHarvest(req);
  final sortedScope = [...req.scope]..sort();
  final emitSet = req.emit.toSet();

  // Load every scope file first so the declaration index covers all
  // in-scope targets before references resolve.
  final works = <String, _FileWork>{};
  for (final rel in sortedScope) {
    works[rel] = await h.workFor(rel);
  }

  final out = <Map<String, Object?>>[];

  final dirs = <String>{};
  for (final rel in req.scope) {
    final i = rel.lastIndexOf('/');
    dirs.add(i < 0 ? '.' : rel.substring(0, i));
  }
  final sortedDirs = dirs.toList()..sort();
  for (final d in sortedDirs) {
    out.add({'record': 'package', 'path': d});
  }

  // Units grouped by library, reads by fixpoint over resolved targets.
  final byRel = <String, _FileWork>{};
  for (final w in works.values) {
    byRel[w.rel] = w;
  }
  Future<void> ensureWork(String rel) async {
    if (!byRel.containsKey(rel)) {
      byRel[rel] = await h.workFor(rel);
    }
  }

  final byLibrary = <String, List<String>>{};
  for (final w in works.values) {
    byLibrary.putIfAbsent(w.libraryRel, () => []).add(w.rel);
  }
  final libNames = byLibrary.keys.toList()..sort();
  for (final lib in libNames) {
    final members = byLibrary[lib]!..sort();
    final reads = <String>{...members};
    final queue = [...members];
    final seen = <String>{...members};
    while (queue.isNotEmpty) {
      final cur = queue.removeLast();
      final w = byRel[cur];
      if (w == null) continue;
      for (final t in w.resolvedTargets) {
        if (seen.add(t)) {
          reads.add(t);
          queue.add(t);
          await ensureWork(t);
        }
      }
    }
    final readList = reads.toList()..sort();
    out.add({
      'record': 'unit',
      'members': members,
      'reads': [
        for (final r in readList)
          {
            'path': r,
            'sha256': h.hashOfRel(r) == 'unreadable' ? null : h.hashOfRel(r),
          },
      ],
    });
  }

  final diagnostics = <Map<String, Object?>>[];
  for (final rel in req.emit) {
    final w = works[rel] ?? await h.workFor(rel);
    List<Map<String, Object?>> refs = [];
    if (w.unit != null) {
      final visitor = _RefVisitor(h, w);
      // Map each top-level node to its declarations by base name order:
      // directives carry no references; declarations follow in order.
      final declsByNode = <AstNode, List<_Decl>>{};
      var di = 0;
      final allDecls = w.decls;
      // Directives were collected first, in directive order.
      for (final d in w.unit!.directives) {
        if (di < allDecls.length) {
          declsByNode[d] = [allDecls[di++]];
        }
      }
      for (final m in w.unit!.declarations) {
        if (m is TopLevelVariableDeclaration) {
          final group = <_Decl>[];
          for (var i = 0; i < m.variables.variables.length && di < allDecls.length; i++) {
            group.add(allDecls[di++]);
          }
          declsByNode[m] = group;
        } else if (di < allDecls.length) {
          declsByNode[m] = [allDecls[di++]];
        }
      }
      final members = [...w.unit!.directives, ...w.unit!.declarations]
        ..sort((a, b) => a.offset.compareTo(b.offset));
      for (final node in members) {
        final decls = declsByNode[node];
        if (decls != null) visitor.visitTopLevel(node, decls);
      }
      refs = visitor.refs;
    }
    for (final d in w.decls) {
      final call = d.trackedCall;
      if (call != null) {
        final (props, has) = h.callProps(w, call);
        d
          ..props = props
          ..hasProps = has;
      }
    }
    out.add({
      'record': 'file',
      'path': rel,
      'contentHash': h.hashOfRel(rel),
      'generated': h.isGeneratedRel(rel),
      'declarations': [for (final d in w.decls) d.toJson()],
      'references': refs,
      'imports': w.imports,
      'unsupported': <Object?>[],
    });

    if (emitSet.contains(rel) && w.analysisError != null) {
      diagnostics.add({
        'record': 'diagnostic',
        'id': 'backbone/dart/analysis-failed',
        'path': rel,
        'detail': w.analysisError,
      });
    }
    if (emitSet.contains(rel) && w.result != null) {
      for (final e in w.result!.diagnostics) {
        if (!e.diagnosticCode.runtimeType.toString().contains('Scanner')) {
          continue;
        }
        final unit = w.unit;
        Map<String, Object?> range = h._emptyRange();
        if (unit != null) {
          final info = unit.lineInfo;
          final s = info.getLocation(e.offset);
          final en = info.getLocation(e.offset + e.length);
          range = {
            'start': [s.lineNumber, s.columnNumber],
            'end': [en.lineNumber, en.columnNumber],
          };
        }
        diagnostics.add({
          'record': 'diagnostic',
          'id': 'backbone/dart/${e.diagnosticCode.lowerCaseName}',
          'path': rel,
          'range': range,
          'syntax': true,
          'detail': e.message,
        });
      }
      for (final imp in w.imports) {
        final spec = imp['specifier'] as String? ?? '';
        if (spec.isEmpty || spec.startsWith('dart:')) continue;
        if (imp['unresolved'] == true) {
          diagnostics.add({
            'record': 'diagnostic',
            'id': 'backbone/harvest/dependency-missing',
            'path': rel,
            'range': imp['range'],
            'detail': "Cannot resolve '$spec'",
          });
        }
      }
    }
  }

  out.addAll(diagnostics);
  out.add({'record': 'end', 'files': req.emit.length});
  return out;
}
