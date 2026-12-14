/**
 * Runtime node values, frames, and terminal payloads (RT1, RT2, RT4).
 * The kernel does not depend on this package.
 */

export type Effect = "write" | "read" | "telemetry" | "pure";
export type Visibility = "exported" | "internal";
export type SchemaFormat = "jsonschema" | "opaque";

export interface Schema {
  format: SchemaFormat;
  value: unknown;
}

export interface AclLink {
  id: string;
  acl: unknown;
}

/** A node value. Nodes are passed by value; the runtime does not resolve them by id (RT1). */
export interface NodeValue {
  id: string;
  effect?: Effect;
  visibility?: Visibility;
  acl?: unknown;
  aclChain?: AclLink[];
  validators?: unknown[];
  inputSchema?: Schema;
  outputSchema?: Schema;
  handler?: Handler;
  children?: NodeValue[];
}

export interface CallContext {
  input: unknown;
  auth: unknown;
  call: (callee: NodeValue, input: unknown) => Promise<unknown>;
}

export type Handler = (ctx: CallContext) => unknown | Promise<unknown>;

/** Fixture handlers (RT6). Real handlers are functions; scenarios describe them as data. */
export type HandlerSpec =
  | { returns: unknown }
  | { fails: string }
  | { calls: [string, unknown] };

export interface Frame {
  node: NodeValue;
  auth: unknown;
  effectiveAcl: unknown[];
  effectStack: Effect[];
  stack: string[];
  depth: number;
}

export type ErrorCode =
  | "acl_denied"
  | "acl_evaluator_error"
  | "missing_evaluator"
  | "validation_failed"
  | "input_schema_failed"
  | "handler_failed"
  | "output_validation_failed"
  | "effect_policy_call"
  | "internal_call_denied"
  | "call_depth_exceeded"
  | "call_cycle";

export interface BackboneError {
  code: ErrorCode | `host:${string}`;
  nodeId?: string;
  atState?: StateName;
  stack?: string[];
  detail?: string;
  cause?: BackboneError | { code: `host:${string}`; detail?: string };
}

export type StateName = "Enter" | "Validating" | "Running" | "Finishing" | "Completed" | "Denied" | "Failed";

export type Terminal =
  | { state: "Completed"; output: unknown }
  | { state: "Denied"; error: BackboneError }
  | { state: "Failed"; error: BackboneError };

export interface RuntimeOptions {
  maxDepth?: number;
  allowReentry?: boolean;
  effectMode?: "chain" | "immediate";
}

export const defaultOptions: Required<RuntimeOptions> = {
  maxDepth: 32,
  allowReentry: false,
  effectMode: "chain",
};
