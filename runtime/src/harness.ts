import type { HandlerSpec, RuntimeOptions, Terminal } from "./types.js";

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
 * Load a scenario and run it, printing the terminal payload as canonical JSON (RT6).
 *
 * TODO(RT6): build node values with stub handlers, a stub host (first matching
 * aclDecisions, default allow), run the invocation, and print JCS.
 */
export function runScenario(_scenario: Scenario): Terminal {
  throw new Error("TODO(RT6): runtime conformance harness is not implemented in this starter");
}
