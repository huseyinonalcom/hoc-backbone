import type { Frame, NodeValue, RuntimeOptions, Terminal } from "./types.js";

export interface Host {
  /** (auth, acl) → allow | deny | error. Missing host evaluator fails Enter (RT3). */
  evaluateAcl?: (auth: unknown, acl: unknown) => "allow" | "deny" | "error";
  validateOpaque?: (schema: unknown, value: unknown) => boolean;
}

/**
 * Run one invocation from Enter through a terminal state (RT3).
 *
 * TODO(RT3): Enter checks depth, re-entry, and effectiveAcl in order.
 * TODO(RT3): Validating runs validators then inputSchema.
 * TODO(RT3): Running invokes handler({ input, auth, call }).
 * TODO(RT3): Finishing checks outputSchema.
 * TODO(RT5): call() applies the effect policy and visibility before Enter.
 * Every invocation ends in exactly one of Completed, Denied, or Failed.
 */
export function run(
  _node: NodeValue,
  _input: unknown,
  _auth: unknown,
  _host: Host,
  _options?: RuntimeOptions,
): Promise<Terminal> {
  return Promise.reject(new Error("TODO(RT3): runtime state machine is not implemented in this starter"));
}

/** Build the frame RT2 describes. Used by the state machine once it exists. */
export function frameOf(node: NodeValue, auth: unknown, parent?: Frame): Frame {
  const chain = (node.aclChain ?? []).map((link) => link.acl);
  if (node.acl !== undefined) chain.push(node.acl);
  const stack = parent ? [...parent.stack, node.id] : [node.id];
  const effectStack = parent ? [...parent.effectStack] : [];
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
