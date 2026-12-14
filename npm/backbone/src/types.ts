/**
 * Configuration types from Appendix A.1. A property marked optional follows
 * the omission rule of §11.2; every other property is required.
 * Constraints the types cannot express are in the referenced spec sections.
 */

export type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
export type Severity = "error" | "warning" | "info";
export type Selector = string;
export type EdgeKind = "call" | "invokesTool" | "owns" | "composes";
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
  | "contains";

export type Predicate =
  | { operand: string; op: Op; value?: Json | { $ref: string } }
  | { allOf: Predicate[] }
  | { anyOf: Predicate[] }
  | { not: Predicate };

export interface BackboneConfig {
  version?: 1;
  presets?: Preset[];
  scan?: Scan;
  nodeTypes?: { [nodeType: string]: NodeType };
  groups?: { idSegments: number; nodeType?: string };
  effects?: { [callerEffect: string]: string[] };
  directories?: DirectoryEntry[];
  rules?: Rule[];
  overrides?: Overrides;
  commands?: { [id: string]: Command };
  generators?: { [id: string]: Generator };
  ignore?: IgnoreEntry[];
  ignorePolicy?: { forbid?: string[] };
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

export interface Preset extends Omit<BackboneConfig, "overrides"> {
  name: string;
}

export interface Scan {
  typeErrors?: "syntax" | "report";
  languages?: { ts?: TsLanguage; go?: GoLanguage; dart?: { extensions?: string[] } };
}

export interface TsLanguage {
  extensions?: string[];
  tsconfig?: string[];
  constructors?: ConstructorTS[];
  functionWrappers?: { module: string; export: string }[];
  bindNamedImplementations?: boolean;
}

export interface ConstructorTS {
  module: string;
  export: string;
  nodeType: string;
  propsArg?: number;
  defaultProps?: { [k: string]: Json };
}

export interface GoLanguage {
  extensions?: string[];
  modules?: string[];
  goos?: string;
  goarch?: string;
  cgo?: boolean;
  buildTags?: string[];
  constructors?: ConstructorGo[];
  factoryReturnTypes?: { type: string; nodeType: string }[];
  bindNamedImplementations?: boolean;
}

export interface ConstructorGo {
  package: string;
  func?: string;
  type?: string;
  nodeType: string;
  propsArg?: number;
  defaultProps?: { [k: string]: Json };
}

export interface NodeType {
  select?: Selector[];
  slots?: { id?: string; effect?: string; owner?: string };
  edges?: { [propsPath: string]: EdgeKind };
  entry?: boolean;
  rules?: NodeRule[];
}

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
  result: { message: string; severity: Severity; command?: string; code?: string };
}

export interface Rule extends NodeRule {
  on?: "node" | "edge" | "file" | "declaration" | "import" | "output" | "ignoreEntry" | "package" | "repo";
}

export interface DirectoryEntry {
  id: string;
  path: string;
  ignore?: true;
  canContain?: Selector[];
  canNotContain?: Selector[];
  imports?: {
    forbid?: { target: string; external?: boolean; reason: string; typeOnly?: "forbid" | "allow" }[];
    allow?: (string | { target: string; external: true })[];
  };
  extends?: boolean;
  severity?: Severity;
  message?: string;
  command?: string;
}

export interface IgnoreEntry {
  id: string;
  node?: string;
  declaration?: { file: string; name: string };
  file?: string;
  target?: { kind: string; key?: string };
  rules: string[];
  edgeTo?: Selector;
  reason: string;
  owner?: string;
  downgradeTo?: "warning" | "info";
}

export interface Hook {
  name: string;
  command: string[];
  timeout?: number;
  onTimeout?: "warn-and-continue" | "fail";
  runIn?: "cli" | "lsp" | "both";
  env?: { [k: string]: string };
}

export type Command =
  | { kind: "builtin"; builtin: "prep" | "add-ignore" | "remove-ignore"; title?: string }
  | { kind: "cli"; run: string[]; title?: string }
  | { kind: "lsp"; lspCommand: string; title?: string };

export interface Generator {
  kind: string;
  select?: Selector[];
  groupBy?: string;
  run?: string[];
  inputs?: { files?: string[]; env?: string[] };
  timeout?: number;
  output: {
    path?: string;
    dir?: string;
    targets?: string[];
    header?: "go" | "ts" | "json";
    format?: "none" | "gofmt";
  };
  skipWhenEmpty?: boolean;
  trigger?: "prep" | "manual";
  freshness?: "bytes" | "semantic" | "none";
  unchecked?: boolean;
  feedsHarvest?: boolean;
  cache?: boolean;
}

export interface Overrides {
  rules?: { [ruleId: string]: Severity | "off" };
  hooks?: {
    [hookName: string]:
      | "off"
      | {
          timeout?: number;
          onTimeout?: "warn-and-continue" | "fail";
          runIn?: "cli" | "lsp" | "both";
          env?: { [k: string]: string };
        };
  };
  generators?: { [generatorId: string]: "off" };
}

export interface Failures {
  brokenCode?: Severity | "off";
  kernelFault?: "error" | "warning";
}
