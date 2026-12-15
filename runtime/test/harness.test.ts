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

test("call-effect scenario fails with nested effect_policy_call (RT4/RT5/RT6)", async () => {
  const terminal = await runScenario({
    nodes: [
      { id: "billing.checkout", effect: "read", handler: { calls: ["billing.charge", {}] } },
      { id: "billing.charge", effect: "write", handler: { returns: { ok: true } } },
    ],
    host: { aclDecisions: [] },
    options: { effectMode: "chain", maxDepth: 32, allowReentry: false },
    invocation: { node: "billing.checkout", input: {}, auth: {} },
  });
  assert.deepEqual(terminal, {
    state: "Failed",
    error: {
      code: "handler_failed",
      nodeId: "billing.checkout",
      atState: "Running",
      detail: "nested call failed",
      stack: ["billing.checkout"],
      cause: {
        code: "effect_policy_call",
        nodeId: "billing.checkout",
        atState: "Running",
        detail: "billing.checkout (read) → billing.charge (write)",
        stack: ["billing.checkout"],
      },
    },
  });
});

test("acl deny first-match wins; allow completes (RT6)", async () => {
  const denied = await runScenario({
    nodes: [{ id: "n", effect: "pure", acl: { role: "admin" }, handler: { returns: 1 } }],
    host: {
      aclDecisions: [
        { acl: { role: "admin" }, decision: "deny" },
        { acl: { role: "admin" }, decision: "allow" },
      ],
    },
    invocation: { node: "n", input: null, auth: { user: "u" } },
  });
  assert.equal(denied.state, "Denied");
  if (denied.state === "Denied") {
    assert.equal(denied.error.code, "acl_denied");
    assert.deepEqual(denied.error.stack, ["n"]);
    assert.equal(denied.error.atState, "Enter");
  }

  const allowed = await runScenario({
    nodes: [{ id: "n", effect: "pure", acl: { role: "admin" }, handler: { returns: { ok: 1 } } }],
    host: { aclDecisions: [] },
    invocation: { node: "n", input: null, auth: {} },
  });
  assert.deepEqual(allowed, { state: "Completed", output: { ok: 1 } });
});

test("handler fails detail becomes host cause (RT4)", async () => {
  const terminal = await runScenario({
    nodes: [{ id: "n", effect: "write", handler: { fails: "boom" } }],
    invocation: { node: "n", input: null, auth: null },
  });
  assert.equal(terminal.state, "Failed");
  if (terminal.state === "Failed") {
    assert.equal(terminal.error.code, "handler_failed");
    assert.equal(terminal.error.detail, "boom");
    assert.deepEqual(terminal.error.cause, { code: "host:error", detail: "boom" });
  }
});
