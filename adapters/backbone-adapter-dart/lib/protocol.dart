/// Adapter protocol version 1 (spec §6.5, Appendix A.6).
/// Dart files are recorded as unsupported until the catalog exists (§6.6, §9.5).
library;

class Toolchain {
  const Toolchain({required this.name, required this.version});

  final String name;
  final String version;

  Map<String, Object?> toJson() => {'name': name, 'version': version};
}

class DescribeInfo {
  const DescribeInfo({
    required this.adapter,
    required this.adapterVersion,
    required this.protocol,
    required this.language,
    required this.toolchain,
  });

  final String adapter;
  final String adapterVersion;
  final int protocol;
  final String language;
  final Toolchain? toolchain;

  Map<String, Object?> toJson() => {
        'adapter': adapter,
        'adapterVersion': adapterVersion,
        'protocol': protocol,
        'language': language,
        'toolchain': toolchain?.toJson(),
      };
}

class HarvestRequest {
  const HarvestRequest({
    required this.repoRoot,
    required this.language,
    required this.scope,
    required this.emit,
    required this.settings,
    required this.typeErrors,
  });

  final int protocol = 1;
  final String op = 'harvest';
  final String repoRoot;
  final String language;
  final List<String> scope;
  final List<String> emit;
  final Map<String, Object?> settings;
  final String typeErrors;
}

class Range {
  const Range(this.start, this.end);

  final List<int> start;
  final List<int> end;
}

/// One harvest file record. [unsupported] carries `catalog` for every Dart file (§6.6).
class FileRecord {
  const FileRecord({
    required this.path,
    required this.contentHash,
    required this.generated,
    required this.declarations,
    required this.references,
    required this.imports,
    required this.unsupported,
  });

  final String record = 'file';
  final String path;
  final String contentHash;
  final bool generated;
  final List<Object?> declarations;
  final List<Object?> references;
  final List<Object?> imports;
  final List<Object?> unsupported;
}

DescribeInfo describe({Toolchain? toolchain}) {
  return DescribeInfo(
    adapter: 'backbone-adapter-dart',
    adapterVersion: '0.0.0-starter',
    protocol: 1,
    language: 'dart',
    toolchain: toolchain,
  );
}
