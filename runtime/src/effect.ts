import type { Effect } from "./types.js";

/**
 * allowed(c, t) (RT5): write may call anything; read and telemetry may not call
 * write; pure may call only pure.
 */
export function allowed(caller: Effect, callee: Effect): boolean {
  switch (caller) {
    case "write":
      return true;
    case "read":
    case "telemetry":
      return callee !== "write";
    case "pure":
      return callee === "pure";
  }
}

/**
 * Effect policy for one call, before the callee's Enter (RT5).
 * `chain` (default) requires allowed(e, callee) for every effect on the stack.
 * `immediate` checks only the caller's effect.
 */
export function callAllowed(effectStack: readonly Effect[], callee: Effect, mode: "chain" | "immediate"): boolean {
  const effects = mode === "immediate" ? effectStack.slice(-1) : effectStack;
  return effects.every((effect) => allowed(effect, callee));
}
