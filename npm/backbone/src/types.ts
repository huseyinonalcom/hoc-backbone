/**
 * Configuration types from Appendix A.1 (spec v3.11). A property marked
 * optional follows the omission rule of §11.2; every other property is
 * required. Constraints the types cannot express are in the referenced
 * spec sections. Selector fields also accept the pre-lowering forms of
 * §5.2 (type objects and node-type subtree references), which lowering
 * expands to selector strings.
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
 * A predicate value may hold references into the nodeTypes tree; they
 * lower to node type names (a group to the list of its leaf names).
 */
export type Predicate =
  | { operand: string; op: Op; value?: Json | { $ref: string } }
  | { allOf: Predicate[] }
  | { anyOf: Predicate[] }
  | { not: Predicate };

/** Narrowed by the generated .backbone/types/repo.d.ts (§3.6). */
export interface RepoNames {}
export type NodeTypeName = RepoNames extends { nodeType: infer T extends string } ? T : string;
export type HookName = RepoNames extends { hook: infer T extends string } ? T : string;

export interface BackboneConfig {
  version?: 1;
  nodeTypes?: NodeTypeTree;
  directories?: DirectoryEntry[];
  rules?: Rule[];
  ignore?: IgnoreEntry[];
  hooks?: Hook[];
  lsp?: { graphDiagnostics?: "withholdStaleFiles" | "showStale" | "off"; showSuppressed?: boolean };
  limits?: {
    tagBytesPerTarget?: number;
    tagBytesPerHook?: number;
    controlLineBytes?: number;
    adapterTimeout?: number;
  };
  failures?: { brokenCode?: Severity | "off"; kernelFault?: "error" | "warning" };
}

export type NodeTypeTree = { [segment: string]: NodeTypeTree | NodeTypeLeaf };
export interface NodeTypeLeaf {
  type: string;
}

/** A selector string, a type object, or a node-type subtree reference (§5.2). */
export type Selector = string | { type: string } | NodeTypeTree;

export interface Condition {
  canCall?: Selector[];
  canNotCall?: Selector[];
  canBeCalledBy?: Selector[];
  canNotBeCalledBy?: Selector[];
  where?: Predicate;
  edges?: EdgeKind[];
  source?: "declared" | "observed" | "any";
}

export interface NodeRule {
  id: string;
  subject?: Selector | Selector[];
  condition: Condition;
  result: { message: string; severity: Severity; code?: string };
}

export interface Rule extends NodeRule {
  on?: "node" | "edge" | "file" | "declaration" | "import" | "ignoreEntry" | "package" | "repo";
}

export interface DirectoryEntry {
  id: string;
  path: string;
  ignore?: true;
  canContain?: Selector[];
  canNotContain?: Selector[];
}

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

export interface Hook {
  name: HookName;
  command: string[];
  timeout?: number;
  onTimeout?: "warn-and-continue" | "fail";
  runIn?: "cli" | "lsp" | "both";
  env?: { [k: string]: string };
}

export interface Failures {
  brokenCode?: Severity | "off";
  kernelFault?: "error" | "warning";
}
