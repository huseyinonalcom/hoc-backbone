/**
 * Adapter protocol types — GENERATED from
 * schema/adapter-protocol.schema.json by
 * scripts/gen-adapter-protocol.mjs. Do not edit by hand;
 * regenerate after running `go run ./cmd/schemaemit`.
 */

export const protocolVersion = 2 as const;

export interface AdapterDecl {
  boundTo?: string;
  boundToNested?: unknown;
  component?: boolean;
  container?: string;
  exported: boolean;
  fields?: Field[];
  member?: boolean;
  name: string;
  primitive: string;
  propRanges?: unknown;
  props?: unknown;
  range: Range;
  tracked?: EntryRef;
}

export interface AdapterReference {
  chain: number;
  from: string;
  fromNested: unknown;
  index: number;
  range: Range;
  to: string;
  via: string;
}

export interface Describe {
  adapter: string;
  adapterVersion: string;
  immutableRoots?: string[];
  language: string;
  protocol: number;
  toolchain: Toolchain | null;
}

export interface EntryRef {
  index: number;
  list: string;
}

export interface Field {
  name: string;
  optional?: boolean;
  tags?: Record<string, string>;
  type: string;
}

export interface HarvestRecordBase {
  members?: string[];
  reads?: Read[];
  record: string;
  uncacheable?: boolean;
  importPath?: string;
  name?: string;
  path?: string;
  contentHash?: string;
  declarations?: AdapterDecl[];
  generated?: boolean;
  imports?: Import[];
  references?: AdapterReference[];
  skipped?: string;
  unsupported?: Unsupported[];
  detail?: string;
  id?: string;
  range?: Range;
  syntax?: boolean;
  files?: number;
}

export type FileRecord = HarvestRecordBase & {
  record: "file";
  path: string;
  contentHash: string;
  generated: boolean;
  declarations: AdapterDecl[];
  references: AdapterReference[];
  imports: Import[];
  unsupported: Unsupported[];
  skipped?: string;
};

export type UnitRecord = HarvestRecordBase & {
  record: "unit";
  members: string[];
  reads: Read[];
  uncacheable?: boolean;
};

export type DiagnosticRecord = HarvestRecordBase & {
  record: "diagnostic";
  id: string;
  path?: string;
  range?: Range;
  syntax?: boolean;
  detail?: string;
};

export type PackageRecord = HarvestRecordBase & {
  record: "package";
  path: string;
  importPath?: string;
  name?: string;
};

export type HarvestEnd = HarvestRecordBase & {
  record: "end";
  files: number;
};

export type HarvestRecord = FileRecord | UnitRecord | DiagnosticRecord | PackageRecord | HarvestEnd;

export interface HarvestRequest {
  emit: string[];
  language: string;
  op: string;
  overlays?: Overlay[];
  protocol: number;
  repoRoot: string;
  scope: string[];
  settings: unknown;
}

export interface Import {
  external?: string;
  file: string;
  range: Range;
  reexport?: boolean;
  resolved?: string;
  specifier: string;
  typeOnly?: boolean;
  unresolved?: boolean;
}

export interface Overlay {
  path: string;
  text: string;
}

export interface ParseError {
  message: string;
  range: Range;
}

export interface ParseRecordBase {
  errors?: ParseError[];
  path?: string;
  record: string;
  tree?: unknown;
  files?: number;
}

export type SyntaxRecord = ParseRecordBase & {
  record: "syntax";
  path: string;
  tree: unknown;
  errors: ParseError[];
};

export type ParseEndRecord = ParseRecordBase & {
  record: "end";
  files: number;
};

export type ParseRecord = SyntaxRecord | ParseEndRecord;

export interface ParseRequest {
  files: string[];
  op: string;
  protocol: number;
}

export interface Range {
  end: number[];
  start: number[];
}

export interface Read {
  path: string;
  sha256: string | null;
}

export interface SignatureRecord {
  error?: string;
  signature?: string;
}

export interface SignatureRequest {
  column: number;
  language: string;
  line: number;
  op: string;
  path: string;
  protocol: number;
  repoRoot: string;
  text?: string;
}

export interface Toolchain {
  name: string;
  version: string;
}

export interface Unsupported {
  kind: string;
  range?: Range;
}
