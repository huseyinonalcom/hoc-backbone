/**
 * Adapter protocol version 1 (spec §6.5, Appendix A.6).
 * Harvest and parse bodies are typed here; only --describe is implemented.
 */

export const protocolVersion = 1 as const;

export interface Toolchain {
  name: string;
  version: string;
}

/** `--describe` object. `toolchain` is null when tsgo is not wired (§6.4). */
export interface DescribeInfo {
  adapter: "backbone-adapter-ts";
  adapterVersion: string;
  protocol: 1;
  language: "ts";
  toolchain: Toolchain | null;
  immutableRoots?: string[];
}

export interface Overlay {
  path: string;
  text: string;
}

export interface HarvestRequest {
  protocol: 1;
  op: "harvest";
  repoRoot: string;
  language: "ts";
  scope: string[];
  emit: string[];
  settings: unknown;
  typeErrors: "syntax" | "report";
  overlays?: Overlay[];
}

export interface Range {
  start: [number, number];
  end: [number, number];
}

export interface EntryRef {
  list: "constructors" | "functionWrappers" | "factoryReturnTypes";
  index: number;
}

export interface AdapterDeclaration {
  name: string;
  primitive: string;
  exported: boolean;
  range: Range;
  member?: true;
  container?: string;
  component?: true;
  constructor?: EntryRef;
  props?: unknown;
  propRanges?: Record<string, Range>;
  boundTo?: string;
  boundToNested?: (string | number)[] | null;
}

export interface AdapterReference {
  from: string;
  fromNested: (string | number)[] | null;
  to: string;
  range: Range;
  via: "call" | "reference";
  chain: number;
  index: number;
}

export interface FileRecord {
  record: "file";
  path: string;
  contentHash: string;
  generated: boolean;
  skipped?: "build-constraints";
  declarations: AdapterDeclaration[];
  references: AdapterReference[];
  imports: unknown[];
  unsupported: { kind: string; range?: Range }[];
}

export interface UnitRecord {
  record: "unit";
  members: string[];
  reads: { path: string; sha256: string | null }[];
  uncacheable?: true;
}

export interface DiagnosticRecord {
  record: "diagnostic";
  id: string;
  path?: string;
  range?: Range;
  syntax?: true;
  detail?: string;
}

export interface HarvestEnd {
  record: "end";
  files: number;
  unresolvedConstructors: EntryRef[];
}

export type HarvestRecord = UnitRecord | FileRecord | DiagnosticRecord | HarvestEnd;

export interface ParseRequest {
  protocol: 1;
  op: "parse";
  files: string[];
}

export type ParseRecord =
  | { record: "syntax"; path: string; tree: unknown | null; errors: { range: Range; message: string }[] }
  | { record: "end"; files: number };
