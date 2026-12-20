/// Adapter protocol types — GENERATED from
/// schema/adapter-protocol.schema.json by
/// scripts/gen-adapter-protocol.mjs. Do not edit by hand;
/// regenerate after running `go run ./cmd/schemaemit`.
library;

const int protocolVersion = 2;

class AdapterDecl {
  const AdapterDecl({
    this.boundTo,
    this.boundToNested,
    this.component,
    this.container,
    required this.exported,
    this.fields,
    this.member,
    required this.name,
    required this.primitive,
    this.propRanges,
    this.props,
    required this.range,
    this.tracked,
  });

  final String? boundTo;
  final Object? boundToNested;
  final bool? component;
  final String? container;
  final bool exported;
  final List<Field>? fields;
  final bool? member;
  final String name;
  final String primitive;
  final Object? propRanges;
  final Object? props;
  final Range range;
  final EntryRef? tracked;

  factory AdapterDecl.fromJson(Map<String, Object?> json) => AdapterDecl(
        boundTo: json['boundTo'] as String?,
        boundToNested: json['boundToNested'],
        component: json['component'] as bool?,
        container: json['container'] as String?,
        exported: json['exported'] as bool? ?? false,
        fields: json['fields'] == null ? null : ((json['fields'] as List?) ?? const []).map((e) => Field.fromJson((e as Map).cast<String, Object?>())).toList(),
        member: json['member'] as bool?,
        name: json['name'] as String? ?? '',
        primitive: json['primitive'] as String? ?? '',
        propRanges: json['propRanges'],
        props: json['props'],
        range: Range.fromJson((json['range'] as Map).cast<String, Object?>()),
        tracked: json['tracked'] == null ? null : EntryRef.fromJson((json['tracked'] as Map).cast<String, Object?>()),
      );

  Map<String, Object?> toJson() => {
        if (boundTo != null) 'boundTo': boundTo,
        if (boundToNested != null) 'boundToNested': boundToNested,
        if (component != null) 'component': component,
        if (container != null) 'container': container,
        'exported': exported,
        if (fields != null) 'fields': fields?.map((e) => e.toJson()).toList(),
        if (member != null) 'member': member,
        'name': name,
        'primitive': primitive,
        if (propRanges != null) 'propRanges': propRanges,
        if (props != null) 'props': props,
        'range': range.toJson(),
        if (tracked != null) 'tracked': tracked?.toJson(),
      };
}

class AdapterReference {
  const AdapterReference({
    required this.chain,
    required this.from,
    required this.fromNested,
    required this.index,
    required this.range,
    required this.to,
    required this.via,
  });

  final int chain;
  final String from;
  final Object? fromNested;
  final int index;
  final Range range;
  final String to;
  final String via;

  factory AdapterReference.fromJson(Map<String, Object?> json) => AdapterReference(
        chain: json['chain'] as int? ?? 0,
        from: json['from'] as String? ?? '',
        fromNested: json['fromNested'],
        index: json['index'] as int? ?? 0,
        range: Range.fromJson((json['range'] as Map).cast<String, Object?>()),
        to: json['to'] as String? ?? '',
        via: json['via'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'chain': chain,
        'from': from,
        'fromNested': fromNested,
        'index': index,
        'range': range.toJson(),
        'to': to,
        'via': via,
      };
}

class Describe {
  const Describe({
    required this.adapter,
    required this.adapterVersion,
    this.immutableRoots,
    required this.language,
    required this.protocol,
    required this.toolchain,
  });

  final String adapter;
  final String adapterVersion;
  final List<String>? immutableRoots;
  final String language;
  final int protocol;
  final Toolchain? toolchain;

  factory Describe.fromJson(Map<String, Object?> json) => Describe(
        adapter: json['adapter'] as String? ?? '',
        adapterVersion: json['adapterVersion'] as String? ?? '',
        immutableRoots: json['immutableRoots'] == null ? null : ((json['immutableRoots'] as List?) ?? const []).cast<String>(),
        language: json['language'] as String? ?? '',
        protocol: json['protocol'] as int? ?? 0,
        toolchain: json['toolchain'] == null ? null : Toolchain.fromJson((json['toolchain'] as Map).cast<String, Object?>()),
      );

  Map<String, Object?> toJson() => {
        'adapter': adapter,
        'adapterVersion': adapterVersion,
        if (immutableRoots != null) 'immutableRoots': immutableRoots,
        'language': language,
        'protocol': protocol,
        'toolchain': toolchain?.toJson(),
      };
}

class EntryRef {
  const EntryRef({required this.index, required this.list});

  final int index;
  final String list;

  factory EntryRef.fromJson(Map<String, Object?> json) => EntryRef(
        index: json['index'] as int? ?? 0,
        list: json['list'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'index': index,
        'list': list,
      };
}

class Field {
  const Field({
    required this.name,
    this.optional,
    this.tags,
    required this.type,
  });

  final String name;
  final bool? optional;
  final Map<String, String>? tags;
  final String type;

  factory Field.fromJson(Map<String, Object?> json) => Field(
        name: json['name'] as String? ?? '',
        optional: json['optional'] as bool?,
        tags: json['tags'] == null ? null : ((json['tags'] as Map?) ?? const {}).cast<String, String>(),
        type: json['type'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'name': name,
        if (optional != null) 'optional': optional,
        if (tags != null) 'tags': tags,
        'type': type,
      };
}

class HarvestRecord {
  const HarvestRecord({
    this.members,
    this.reads,
    required this.record,
    this.uncacheable,
    this.importPath,
    this.name,
    this.path,
    this.contentHash,
    this.declarations,
    this.generated,
    this.imports,
    this.references,
    this.skipped,
    this.unsupported,
    this.detail,
    this.id,
    this.range,
    this.syntax,
    this.files,
  });

  final List<String>? members;
  final List<Read>? reads;
  final String record;
  final bool? uncacheable;
  final String? importPath;
  final String? name;
  final String? path;
  final String? contentHash;
  final List<AdapterDecl>? declarations;
  final bool? generated;
  final List<Import>? imports;
  final List<AdapterReference>? references;
  final String? skipped;
  final List<Unsupported>? unsupported;
  final String? detail;
  final String? id;
  final Range? range;
  final bool? syntax;
  final int? files;

  factory HarvestRecord.fromJson(Map<String, Object?> json) => HarvestRecord(
        members: json['members'] == null ? null : ((json['members'] as List?) ?? const []).cast<String>(),
        reads: json['reads'] == null ? null : ((json['reads'] as List?) ?? const []).map((e) => Read.fromJson((e as Map).cast<String, Object?>())).toList(),
        record: json['record'] as String? ?? '',
        uncacheable: json['uncacheable'] as bool?,
        importPath: json['importPath'] as String?,
        name: json['name'] as String?,
        path: json['path'] as String?,
        contentHash: json['contentHash'] as String?,
        declarations: json['declarations'] == null ? null : ((json['declarations'] as List?) ?? const []).map((e) => AdapterDecl.fromJson((e as Map).cast<String, Object?>())).toList(),
        generated: json['generated'] as bool?,
        imports: json['imports'] == null ? null : ((json['imports'] as List?) ?? const []).map((e) => Import.fromJson((e as Map).cast<String, Object?>())).toList(),
        references: json['references'] == null ? null : ((json['references'] as List?) ?? const []).map((e) => AdapterReference.fromJson((e as Map).cast<String, Object?>())).toList(),
        skipped: json['skipped'] as String?,
        unsupported: json['unsupported'] == null ? null : ((json['unsupported'] as List?) ?? const []).map((e) => Unsupported.fromJson((e as Map).cast<String, Object?>())).toList(),
        detail: json['detail'] as String?,
        id: json['id'] as String?,
        range: json['range'] == null ? null : Range.fromJson((json['range'] as Map).cast<String, Object?>()),
        syntax: json['syntax'] as bool?,
        files: json['files'] as int?,
      );

  Map<String, Object?> toJson() => {
        if (members != null) 'members': members,
        if (reads != null) 'reads': reads?.map((e) => e.toJson()).toList(),
        'record': record,
        if (uncacheable != null) 'uncacheable': uncacheable,
        if (importPath != null) 'importPath': importPath,
        if (name != null) 'name': name,
        if (path != null) 'path': path,
        if (contentHash != null) 'contentHash': contentHash,
        if (declarations != null) 'declarations': declarations?.map((e) => e.toJson()).toList(),
        if (generated != null) 'generated': generated,
        if (imports != null) 'imports': imports?.map((e) => e.toJson()).toList(),
        if (references != null) 'references': references?.map((e) => e.toJson()).toList(),
        if (skipped != null) 'skipped': skipped,
        if (unsupported != null) 'unsupported': unsupported?.map((e) => e.toJson()).toList(),
        if (detail != null) 'detail': detail,
        if (id != null) 'id': id,
        if (range != null) 'range': range?.toJson(),
        if (syntax != null) 'syntax': syntax,
        if (files != null) 'files': files,
      };
}

class HarvestRequest {
  const HarvestRequest({
    required this.emit,
    required this.language,
    required this.op,
    this.overlays,
    required this.protocol,
    required this.repoRoot,
    required this.scope,
    required this.settings,
  });

  final List<String> emit;
  final String language;
  final String op;
  final List<Overlay>? overlays;
  final int protocol;
  final String repoRoot;
  final List<String> scope;
  final Object? settings;

  factory HarvestRequest.fromJson(Map<String, Object?> json) => HarvestRequest(
        emit: ((json['emit'] as List?) ?? const []).cast<String>(),
        language: json['language'] as String? ?? '',
        op: (json['op'] as String?) ?? 'harvest',
        overlays: json['overlays'] == null ? null : ((json['overlays'] as List?) ?? const []).map((e) => Overlay.fromJson((e as Map).cast<String, Object?>())).toList(),
        protocol: (json['protocol'] as int?) ?? 2,
        repoRoot: json['repoRoot'] as String? ?? '',
        scope: ((json['scope'] as List?) ?? const []).cast<String>(),
        settings: json['settings'],
      );

  Map<String, Object?> toJson() => {
        'emit': emit,
        'language': language,
        'op': op,
        if (overlays != null) 'overlays': overlays?.map((e) => e.toJson()).toList(),
        'protocol': protocol,
        'repoRoot': repoRoot,
        'scope': scope,
        'settings': settings,
      };
}

class Import {
  const Import({
    this.external,
    required this.file,
    required this.range,
    this.reexport,
    this.resolved,
    required this.specifier,
    this.typeOnly,
    this.unresolved,
  });

  final String? external;
  final String file;
  final Range range;
  final bool? reexport;
  final String? resolved;
  final String specifier;
  final bool? typeOnly;
  final bool? unresolved;

  factory Import.fromJson(Map<String, Object?> json) => Import(
        external: json['external'] as String?,
        file: json['file'] as String? ?? '',
        range: Range.fromJson((json['range'] as Map).cast<String, Object?>()),
        reexport: json['reexport'] as bool?,
        resolved: json['resolved'] as String?,
        specifier: json['specifier'] as String? ?? '',
        typeOnly: json['typeOnly'] as bool?,
        unresolved: json['unresolved'] as bool?,
      );

  Map<String, Object?> toJson() => {
        if (external != null) 'external': external,
        'file': file,
        'range': range.toJson(),
        if (reexport != null) 'reexport': reexport,
        if (resolved != null) 'resolved': resolved,
        'specifier': specifier,
        if (typeOnly != null) 'typeOnly': typeOnly,
        if (unresolved != null) 'unresolved': unresolved,
      };
}

class Overlay {
  const Overlay({required this.path, required this.text});

  final String path;
  final String text;

  factory Overlay.fromJson(Map<String, Object?> json) => Overlay(
        path: json['path'] as String? ?? '',
        text: json['text'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'path': path,
        'text': text,
      };
}

class ParseError {
  const ParseError({required this.message, required this.range});

  final String message;
  final Range range;

  factory ParseError.fromJson(Map<String, Object?> json) => ParseError(
        message: json['message'] as String? ?? '',
        range: Range.fromJson((json['range'] as Map).cast<String, Object?>()),
      );

  Map<String, Object?> toJson() => {
        'message': message,
        'range': range.toJson(),
      };
}

class ParseRecord {
  const ParseRecord({
    this.errors,
    this.path,
    required this.record,
    this.tree,
    this.files,
  });

  final List<ParseError>? errors;
  final String? path;
  final String record;
  final Object? tree;
  final int? files;

  factory ParseRecord.fromJson(Map<String, Object?> json) => ParseRecord(
        errors: json['errors'] == null ? null : ((json['errors'] as List?) ?? const []).map((e) => ParseError.fromJson((e as Map).cast<String, Object?>())).toList(),
        path: json['path'] as String?,
        record: json['record'] as String? ?? '',
        tree: json['tree'],
        files: json['files'] as int?,
      );

  Map<String, Object?> toJson() => {
        if (errors != null) 'errors': errors?.map((e) => e.toJson()).toList(),
        if (path != null) 'path': path,
        'record': record,
        if (tree != null) 'tree': tree,
        if (files != null) 'files': files,
      };
}

class ParseRequest {
  const ParseRequest({required this.files, required this.op, required this.protocol});

  final List<String> files;
  final String op;
  final int protocol;

  factory ParseRequest.fromJson(Map<String, Object?> json) => ParseRequest(
        files: ((json['files'] as List?) ?? const []).cast<String>(),
        op: json['op'] as String? ?? '',
        protocol: json['protocol'] as int? ?? 0,
      );

  Map<String, Object?> toJson() => {
        'files': files,
        'op': op,
        'protocol': protocol,
      };
}

class Range {
  const Range({required this.end, required this.start});

  final List<int> end;
  final List<int> start;

  factory Range.fromJson(Map<String, Object?> json) => Range(
        end: ((json['end'] as List?) ?? const []).cast<int>(),
        start: ((json['start'] as List?) ?? const []).cast<int>(),
      );

  Map<String, Object?> toJson() => {
        'end': end,
        'start': start,
      };
}

class Read {
  const Read({required this.path, required this.sha256});

  final String path;
  final String? sha256;

  factory Read.fromJson(Map<String, Object?> json) => Read(
        path: json['path'] as String? ?? '',
        sha256: json['sha256'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'path': path,
        'sha256': sha256,
      };
}

class SignatureRecord {
  const SignatureRecord({this.error, this.signature});

  final String? error;
  final String? signature;

  factory SignatureRecord.fromJson(Map<String, Object?> json) => SignatureRecord(
        error: json['error'] as String?,
        signature: json['signature'] as String?,
      );

  Map<String, Object?> toJson() => {
        if (error != null) 'error': error,
        if (signature != null) 'signature': signature,
      };
}

class SignatureRequest {
  const SignatureRequest({
    required this.column,
    required this.language,
    required this.line,
    required this.op,
    required this.path,
    required this.protocol,
    required this.repoRoot,
    this.text,
  });

  final int column;
  final String language;
  final int line;
  final String op;
  final String path;
  final int protocol;
  final String repoRoot;
  final String? text;

  factory SignatureRequest.fromJson(Map<String, Object?> json) => SignatureRequest(
        column: json['column'] as int? ?? 0,
        language: json['language'] as String? ?? '',
        line: json['line'] as int? ?? 0,
        op: json['op'] as String? ?? '',
        path: json['path'] as String? ?? '',
        protocol: json['protocol'] as int? ?? 0,
        repoRoot: json['repoRoot'] as String? ?? '',
        text: json['text'] as String?,
      );

  Map<String, Object?> toJson() => {
        'column': column,
        'language': language,
        'line': line,
        'op': op,
        'path': path,
        'protocol': protocol,
        'repoRoot': repoRoot,
        if (text != null) 'text': text,
      };
}

class Toolchain {
  const Toolchain({required this.name, required this.version});

  final String name;
  final String version;

  factory Toolchain.fromJson(Map<String, Object?> json) => Toolchain(
        name: json['name'] as String? ?? '',
        version: json['version'] as String? ?? '',
      );

  Map<String, Object?> toJson() => {
        'name': name,
        'version': version,
      };
}

class Unsupported {
  const Unsupported({required this.kind, this.range});

  final String kind;
  final Range? range;

  factory Unsupported.fromJson(Map<String, Object?> json) => Unsupported(
        kind: json['kind'] as String? ?? '',
        range: json['range'] == null ? null : Range.fromJson((json['range'] as Map).cast<String, Object?>()),
      );

  Map<String, Object?> toJson() => {
        'kind': kind,
        if (range != null) 'range': range?.toJson(),
      };
}
