import { callAllowed } from "./effect.js";
import { checkSchema } from "./schema.js";
import type {
  BackboneError,
  Effect,
  ErrorCode,
  Frame,
  HostError,
  NodeValue,
  RuntimeOptions,
  StateName,
  Terminal,
} from "./types.js";
import { defaultOptions } from "./types.js";

export interface Host {
  /** (auth, acl) → allow | deny | error. Missing host evaluator fails Enter (RT3). */
  evaluateAcl?: (auth: unknown, acl: unknown) => "allow" | "deny" | "error";
  validateOpaque?: (schema: unknown, value: unknown) => boolean;
}

interface ResolvedOptions {
  maxDepth: number;
  allowReentry: boolean;
  effectMode: "chain" | "immediate";
}

function resolveOptions(options?: RuntimeOptions): ResolvedOptions {
  return {
    maxDepth: options?.maxDepth ?? defaultOptions.maxDepth,
    allowReentry: options?.allowReentry ?? defaultOptions.allowReentry,
    effectMode: options?.effectMode ?? defaultOptions.effectMode,
  };
}

/**
 * Run one invocation from Enter through a terminal state (RT3–RT5).
 * Every invocation ends in exactly one of Completed, Denied, or
 * Failed; failures are payloads, never throws.
 */
export function run(
  node: NodeValue,
  input: unknown,
  auth: unknown,
  host: Host,
  options?: RuntimeOptions,
): Promise<Terminal> {
  return enter(node, input, auth, host ?? {}, resolveOptions(options), undefined);
}

function backboneError(
  code: ErrorCode,
  frame: Frame,
  atState: StateName,
  detail?: string,
  cause?: BackboneError | HostError,
): BackboneError {
  const err: BackboneError = {
    code,
    nodeId: frame.node.id,
    atState,
    stack: [...frame.stack],
  };
  if (detail !== undefined) err.detail = detail;
  if (cause !== undefined) err.cause = cause;
  return err;
}

function failed(code: ErrorCode, frame: Frame, atState: StateName, detail?: string): Terminal {
  return { state: "Failed", error: backboneError(code, frame, atState, detail) };
}

function detailOf(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}

const ERROR_CODES = new Set<string>([
  "acl_denied",
  "acl_evaluator_error",
  "missing_evaluator",
  "validation_failed",
  "input_schema_failed",
  "handler_failed",
  "output_validation_failed",
  "effect_policy_call",
  "internal_call_denied",
  "call_depth_exceeded",
  "call_cycle",
]);

/** True for values thrown by the call capability carrying a BackboneError (RT5). */
function asBackboneError(e: unknown): BackboneError | undefined {
  if (typeof e !== "object" || e === null) return undefined;
  const c = e as Partial<BackboneError>;
  if (
    typeof c.code === "string" &&
    ERROR_CODES.has(c.code) &&
    typeof c.nodeId === "string" &&
    typeof c.atState === "string" &&
    Array.isArray(c.stack)
  ) {
    return c as BackboneError;
  }
  return undefined;
}

async function enter(
  node: NodeValue,
  input: unknown,
  auth: unknown,
  host: Host,
  opts: ResolvedOptions,
  parent: Frame | undefined,
): Promise<Terminal> {
  const frame = frameOf(node, auth, parent);

  // Enter (RT3), in the specified order.
  if (frame.depth > opts.maxDepth) {
    return failed("call_depth_exceeded", frame, "Enter");
  }
  if (!opts.allowReentry && parent !== undefined && parent.stack.includes(node.id)) {
    return failed("call_cycle", frame, "Enter");
  }
  if (frame.effectiveAcl.length > 0 && host.evaluateAcl === undefined) {
    return failed("missing_evaluator", frame, "Enter");
  }
  for (const acl of frame.effectiveAcl) {
    let decision: string;
    try {
      decision = host.evaluateAcl!(auth, acl);
    } catch (e) {
      return failed("acl_evaluator_error", frame, "Enter", detailOf(e));
    }
    if (decision === "deny") {
      return { state: "Denied", error: backboneError("acl_denied", frame, "Enter") };
    }
    if (decision !== "allow") {
      return failed("acl_evaluator_error", frame, "Enter");
    }
  }

  // Validating (RT3): validators in order, then inputSchema.
  let current = input;
  for (const validator of node.validators ?? []) {
    try {
      current = await validator(current);
    } catch (e) {
      return failed("validation_failed", frame, "Validating", detailOf(e));
    }
  }
  if (node.inputSchema !== undefined && !(await checkSchema(host, node.inputSchema, current))) {
    return failed("input_schema_failed", frame, "Validating");
  }

  // Running (RT3): handler({ input, auth, call }).
  let output: unknown;
  try {
    output =
      node.handler !== undefined
        ? await node.handler({ input: current, auth, call: makeCall(frame, host, opts) })
        : current;
  } catch (e) {
    const cause = asBackboneError(e);
    if (cause !== undefined) {
      return {
        state: "Failed",
        error: backboneError("handler_failed", frame, "Running", "nested call failed", cause),
      };
    }
    const detail = detailOf(e);
    return {
      state: "Failed",
      error: backboneError("handler_failed", frame, "Running", detail, {
        code: "host:error",
        detail,
      }),
    };
  }

  // Finishing (RT3): outputSchema.
  if (node.outputSchema !== undefined && !(await checkSchema(host, node.outputSchema, output))) {
    return failed("output_validation_failed", frame, "Finishing");
  }
  return { state: "Completed", output };
}

/** The RT5 call capability bound to one caller frame. */
function makeCall(
  frame: Frame,
  host: Host,
  opts: ResolvedOptions,
): (callee: NodeValue, input: unknown) => Promise<unknown> {
  return async (callee: NodeValue, calleeInput: unknown) => {
    // 1. Effect policy (RT5), before the callee's Enter.
    if (callee.effect !== undefined && !callAllowed(frame.effectStack, callee.effect, opts.effectMode)) {
      const callerEffect = frame.node.effect ?? frame.effectStack[frame.effectStack.length - 1] ?? "none";
      throw backboneError(
        "effect_policy_call",
        frame,
        "Running",
        `${frame.node.id} (${callerEffect}) → ${callee.id} (${callee.effect})`,
      );
    }
    // 2. Visibility (RT5).
    if ((callee.visibility ?? "exported") === "internal" && !visibleTo(frame, callee)) {
      throw backboneError("internal_call_denied", frame, "Running");
    }
    // 3. Frame + Enter (RT5): auth propagates unchanged, ACL always runs.
    const terminal = await enter(callee, calleeInput, frame.auth, host, opts, frame);
    if (terminal.state === "Completed") return terminal.output;
    throw terminal.error;
  };
}

/** RT5 visibility from aclChain ids: ancestor, descendant, or sibling. */
function visibleTo(caller: Frame, callee: NodeValue): boolean {
  const callerChain = caller.node.aclChain ?? [];
  const calleeChain = callee.aclChain ?? [];
  if (calleeChain.some((link) => link.id === caller.node.id)) return true; // descendant
  if (callerChain.some((link) => link.id === callee.id)) return true; // ancestor
  const callerEnd = callerChain[callerChain.length - 1]?.id;
  const calleeEnd = calleeChain[calleeChain.length - 1]?.id;
  return callerEnd !== undefined && callerEnd === calleeEnd; // sibling
}

/** Build the frame RT2 describes. Undefined ACL entries do not reach the evaluator. */
export function frameOf(node: NodeValue, auth: unknown, parent?: Frame): Frame {
  const chain: unknown[] = [];
  for (const link of node.aclChain ?? []) {
    if (link.acl !== undefined) chain.push(link.acl);
  }
  if (node.acl !== undefined) chain.push(node.acl);
  const stack = parent ? [...parent.stack, node.id] : [node.id];
  const effectStack: Effect[] = parent ? [...parent.effectStack] : [];
  if (node.effect) effectStack.push(node.effect);
  return {
    node,
    auth,
    effectiveAcl: chain,
    effectStack,
    stack,
    depth: stack.length,
  };
}
