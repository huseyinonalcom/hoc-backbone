import { canonicalJson } from "./canon.js";
import { run } from "./machine.js";
import type { Host } from "./machine.js";
import { defineNode } from "./node.js";
import type { HandlerSpec, NodeValue, RuntimeOptions, Terminal } from "./types.js";

/**
 * A runtime conformance scenario (RT6). `handler` on each node is a HandlerSpec,
 * not a function. The harness binds `calls` ids to node values at build time.
 */
export interface Scenario {
  nodes: ScenarioNode[];
  host?: {
    aclDecisions?: { acl: unknown; decision: "allow" | "deny" | "error" }[];
  };
  options?: RuntimeOptions;
  invocation: { node: string; input: unknown; auth: unknown };
}

export interface ScenarioNode {
  id: string;
  effect?: "write" | "read" | "telemetry" | "pure";
  visibility?: "exported" | "internal";
  acl?: unknown;
  aclChain?: { id: string; acl: unknown }[];
  inputSchema?: { format: "jsonschema" | "opaque"; value: unknown };
  outputSchema?: { format: "jsonschema" | "opaque"; value: unknown };
  handler?: HandlerSpec;
  children?: string[];
}

/**
 * Build node values from a scenario (RT6): stub handlers with
 * `calls` bound by id at build time, composition children stamped
 * through `defineNode`, and a stub host whose ACL decisions are
 * first-match with default allow.
 */
export function buildScenario(scenario: Scenario): { root: NodeValue; host: Host } {
  const byId = new Map<string, NodeValue>();
  const stub = (spec: HandlerSpec | undefined): NodeValue["handler"] => {
    if (spec === undefined) return undefined;
    if ("returns" in spec) {
      const value = spec.returns;
      return () => value;
    }
    if ("fails" in spec) {
      const detail = spec.fails;
      return () => {
        throw new Error(detail);
      };
    }
    const [calleeId, input] = spec.calls;
    return async ({ call }) => {
      const callee = byId.get(calleeId);
      if (callee === undefined) throw new Error(`unknown callee ${JSON.stringify(calleeId)}`);
      return call(callee, input);
    };
  };
  for (const n of scenario.nodes) {
    byId.set(n.id, {
      id: n.id,
      effect: n.effect,
      visibility: n.visibility,
      acl: n.acl,
      aclChain: n.aclChain,
      inputSchema: n.inputSchema,
      outputSchema: n.outputSchema,
      handler: stub(n.handler),
    });
  }
  for (const n of scenario.nodes) {
    if (n.children !== undefined && n.children.length > 0) {
      const children = n.children.map((childId) => {
        const child = byId.get(childId);
        if (child === undefined) throw new Error(`unknown child ${JSON.stringify(childId)}`);
        return child;
      });
      byId.set(n.id, defineNode({ ...byId.get(n.id)!, children }));
    }
  }
  const root = byId.get(scenario.invocation.node);
  if (root === undefined) {
    throw new Error(`unknown invocation node ${JSON.stringify(scenario.invocation.node)}`);
  }
  const decisions = scenario.host?.aclDecisions ?? [];
  const host: Host = {
    evaluateAcl: (_auth, acl) => {
      const key = canonicalJson(acl ?? null);
      for (const d of decisions) {
        if (canonicalJson(d.acl ?? null) === key) return d.decision;
      }
      return "allow";
    },
  };
  return { root, host };
}

/** Load a scenario and run its invocation (RT6). */
export async function runScenario(scenario: Scenario): Promise<Terminal> {
  const { root, host } = buildScenario(scenario);
  return run(root, scenario.invocation.input, scenario.invocation.auth, host, scenario.options);
}

/** Run a scenario and print the terminal payload as canonical JSON (RT6). */
export async function printScenario(scenario: Scenario): Promise<string> {
  return canonicalJson(await runScenario(scenario));
}
