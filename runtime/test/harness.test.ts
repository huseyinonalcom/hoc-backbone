import assert from "node:assert/strict";
import { test } from "node:test";
import { runScenario } from "../src/harness.js";
import { frameOf } from "../src/machine.js";

test("frame depth starts at 1", () => {
  const frame = frameOf({ id: "billing.plans", effect: "read" }, { user: "a" });
  assert.equal(frame.depth, 1);
  assert.deepEqual(frame.stack, ["billing.plans"]);
  assert.deepEqual(frame.effectStack, ["read"]);
});

test("harness is a stub", () => {
  assert.throws(
    () =>
      runScenario({
        nodes: [{ id: "n", handler: { returns: 1 } }],
        invocation: { node: "n", input: null, auth: null },
      }),
    /TODO\(RT6\)/,
  );
});
