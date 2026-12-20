/**
 * Types for `backbone.config.mts`. Optional properties may be omitted;
 * every other property is required. Selector fields also accept type
 * objects (`nodeTypes.api.Handler`) and node-type subtrees
 * (`nodeTypes.api`), which the server expands to node type names.
 * See https://github.com/huseyinonalcom/hoc-backbone/blob/master/docs/configuration.md
 * for the rules the types cannot express.
 */

export type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
export type Severity = "error" | "warning" | "info";
export type EdgeKind = "call" | "contains";
export type Op =
  | "exists"
  | "notExists"
  | "equals"
  | "notEquals"
  | "in"
  | "notIn"
  | "matches"
  | "lt"
  | "lte"
  | "gt"
  | "gte"
  | "contains"
  | "containsOnce";

/**
 * A comparison or a boolean combination. `value` may be a `{ $ref: path }`
 * to compare against another path, and for `matches` a `{ regex }` or
 * `{ glob }`. References into the nodeTypes tree lower to node type
 * names (a group to the list of its leaf names).
 */
export type Predicate =
  | { operand: string; op: Op; value?: Json | { $ref: string } | { regex: string } | { glob: string } }
  | { allOf: Predicate[] }
  | { anyOf: Predicate[] }
  | { not: Predicate };

/** Narrowed by the generated `.backbone/types/repo.d.ts`. */
export interface RepoNames {}
export type NodeTypeName = RepoNames extends { nodeType: infer T extends string } ? T : string;

export interface BackboneConfig {
  version?: 1;
  nodeTypes?: NodeTypeTree;
  directories?: DirectoryEntry[];
  rules?: Rule[];
  ignore?: IgnoreEntry[];
  lsp?: Lsp;
  limits?: Limits;
  failures?: Failures;
  codegen?: Codegen;
}

export interface Lsp {
  /** How graph-wide results show on files edited since the last full run. Default `withholdStaleFiles`. */
  graphDiagnostics?: "withholdStaleFiles" | "showStale" | "off";
  /** Show suppressed results as hints. */
  showSuppressed?: boolean;
}

export interface Limits {
  /** Seconds before an adapter request is abandoned. Default 600. */
  adapterTimeout?: number;
}

export interface Failures {
  /** Severity of broken-code results (syntax, load, missing dependency). Default `warning`. */
  brokenCode?: Severity | "off";
  /** Severity of the kernel-fault result. Default `error`. */
  kernelFault?: "error" | "warning";
}

/** Template code generation. */
export interface Codegen {
  globalConfig?: { tokenShape?: TokenShape };
  generators?: Generator[];
}

/** Delimiters around tags in templates and output paths. */
export interface TokenShape {
  start: string;
  end: string;
}

export interface Generator {
  id: string;
  subject?: Selector | Selector[];
  where?: Predicate;
  /** Template file, repo-relative. */
  template: string;
  /** Output path per subject; tags in the token shape are rendered. */
  output: string;
  /** Replaces codegen.globalConfig.tokenShape for this generator. */
  tokenShape?: TokenShape;
  /** Markers around fill regions in the output; both may contain the key tag. */
  fill?: { start: string; end: string };
  /**
   * When a fill region counts as unfilled, read per region in the node
   * context plus `fill.key`, `fill.content` and `fill.default` (both
   * trimmed). Without it, no region is reported unfilled.
   */
  unfilled?: Predicate;
  /** Named values: a path, or a path with formatting. */
  tokens?: { [name: string]: string | Token };
  /** Severity of this generator's results. Default `error`. */
  severity?: Severity;
}

export interface Token {
  path: string;
  /** Separator for array values. Default ", ". */
  join?: string;
  /** Text used when the value is absent or empty. */
  empty?: string;
  transform?: "slug" | "lower" | "upper";
}

export type NodeTypeTree = { [segment: string]: NodeTypeTree | NodeTypeLeaf };
export interface NodeTypeLeaf {
  /** A tracked type signature, or a `languagePrimitives.<lang>.<category>` term. */
  type: string;
}

/** A selector string, a type object, or a node-type subtree. */
export type Selector = string | { type: string } | NodeTypeTree;

/** At most one of canCall, canNotCall, canBeCalledBy, canNotBeCalledBy. */
export interface Condition {
  canCall?: Selector[];
  canNotCall?: Selector[];
  canBeCalledBy?: Selector[];
  canNotBeCalledBy?: Selector[];
  where?: Predicate;
  /** Edge kinds the call forms follow. Default `["call"]`. */
  edges?: EdgeKind[];
  /** Edge provenance the call forms follow. Default `any`. */
  source?: "declared" | "observed" | "any";
}

export interface NodeRule {
  id: string;
  subject?: Selector | Selector[];
  condition: Condition;
  /** `severity` defaults to `error`; `code` defaults to the rule id. */
  result: { message: string; severity?: Severity; code?: string };
}

export interface Rule extends NodeRule {
  on?: "node" | "edge" | "file" | "declaration" | "import" | "ignoreEntry" | "package" | "repo";
}

/** Exactly one of canContain, canNotContain, or ignore: true. */
export interface DirectoryEntry {
  id: string;
  path: string;
  ignore?: true;
  canContain?: Selector[];
  canNotContain?: Selector[];
  /** Languages under this entry; default: each file's extension language. */
  languages?: ("go" | "ts" | "dart")[];
}

/** Exactly one subject: declaration, file, or target. */
export interface IgnoreEntry {
  id: string;
  declaration?: { file: string; name: string };
  file?: string;
  target?: { kind: string; key?: string };
  rules: string[];
  edgeTo?: Selector;
  reason: string;
  downgradeTo?: "warning" | "info";
}
