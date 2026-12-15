import assert from "node:assert/strict";
import { test } from "node:test";
import { run } from "../src/machine.js";
import type { Host } from "../src/machine.js";
import { defineNode } from "../src/node.js";
import type { NodeValue } from "../src/types.js";

const allowAll: Host = { evaluateAcl: () => "allow" };

test("enter: depth beyond maxDepth fails call_depth_exceeded", async () => {
  const leaf: NodeValue = { id: "leaf", effect: "pure", handler: ({ call }) => call(leaf, null) };
  const terminal = await run(leaf, null, {}, allowAll, { maxDepth: 3, allowReentry: true });
  assert.equal(terminal.state, "Failed");
  if (terminal.state === "Failed") {
    // Each propagating caller wraps handler_failed; the deepest
    // cause is the depth failure at Enter.
    let err: { code: string; cause?: unknown } = terminal.error;
    while (err.cause !== undefined && typeof err.cause === "object" && err.cause !== null && "code" in err.cause) {
      err = err.cause as { code: string; cause?: unknown };
    }
    assert.equal(err.code, "call_depth_exceeded");
  }
});

test("enter: re-entry fails call_cycle unless allowReentry", async () => {
  const self: NodeValue = { id: "self", effect: "pure", handler: ({ call }) => call(self, null) };
  const denied = await run(self, null, {}, allowAll);
  assert.equal(denied.state, "Failed");
  if (denied.state === "Failed") {
    assert.equal(denied.error.code, "handler_failed");
    const cause = denied.error.cause as { code?: string } | undefined;
    assert.equal(cause?.code, "call_cycle");
  }
  const allowed = await run(self, null, {}, allowAll, { allowReentry: true, maxDepth: 4 });
  assert.equal(allowed.state, "Failed");
  if (allowed.state === "Failed") {
    let err: { code: string; cause?: unknown } = allowed.error;
    while (err.cause !== undefined && typeof err.cause === "object" && err.cause !== null && "code" in err.cause) {
      err = err.cause as { code: string; cause?: unknown };
    }
    assert.equal(err.code, "call_depth_exceeded");
  }
});

test("enter: missing evaluator fails only when ACL entries exist", async () => {
  const node: NodeValue = { id: "n", effect: "pure", acl: "x", handler: () => 1 };
  const missing = await run(node, null, {}, {});
  assert.equal(missing.state, "Failed");
  if (missing.state === "Failed") assert.equal(missing.error.code, "missing_evaluator");

  const noAcl: NodeValue = { id: "n", effect: "pure", handler: () => 1 };
  assert.deepEqual(await run(noAcl, null, {}, {}), { state: "Completed", output: 1 });
});

test("enter: evaluator error decision and throw both fail acl_evaluator_error", async () => {
  const node: NodeValue = { id: "n", effect: "pure", acl: "x", handler: () => 1 };
  const byDecision = await run(node, null, {}, { evaluateAcl: () => "error" });
  assert.equal(byDecision.state, "Failed");
  if (byDecision.state === "Failed") assert.equal(byDecision.error.code, "acl_evaluator_error");
  const byThrow = await run(node, null, {}, {
    evaluateAcl: () => {
      throw new Error("IdP down");
    },
  });
  assert.equal(byThrow.state, "Failed");
  if (byThrow.state === "Failed") {
    assert.equal(byThrow.error.code, "acl_evaluator_error");
    assert.equal(byThrow.error.detail, "IdP down");
  }
});

test("enter: ACL chain runs every entry in order, first deny stops", async () => {
  const seen: unknown[] = [];
  const child: NodeValue = {
    id: "child",
    effect: "pure",
    acl: "own",
    aclChain: [
      { id: "root", acl: "root-acl" },
      { id: "mid", acl: "mid-acl" },
    ],
    handler: () => 1,
  };
  const host: Host = {
    evaluateAcl: (_auth, acl) => {
      seen.push(acl);
      return acl === "mid-acl" ? "deny" : "allow";
    },
  };
  const terminal = await run(child, null, {}, host);
  assert.deepEqual(seen, ["root-acl", "mid-acl"]);
  assert.equal(terminal.state, "Denied");
});

test("validating: validators transform in order; throw fails validation_failed", async () => {
  const node: NodeValue = {
    id: "n",
    effect: "pure",
    validators: [(v) => (v as number) + 1, async (v) => (v as number) * 10],
    handler: ({ input }) => input,
  };
  assert.deepEqual(await run(node, 1, {}, allowAll), { state: "Completed", output: 20 });

  const bad: NodeValue = {
    id: "n",
    effect: "pure",
    validators: [
      () => {
        throw new Error("nope");
      },
    ],
    handler: () => 1,
  };
  const failedT = await run(bad, null, {}, allowAll);
  assert.equal(failedT.state, "Failed");
  if (failedT.state === "Failed") {
    assert.equal(failedT.error.code, "validation_failed");
    assert.equal(failedT.error.atState, "Validating");
    assert.equal(failedT.error.detail, "nope");
  }
});

test("validating: inputSchema mismatch fails input_schema_failed", async () => {
  const node: NodeValue = {
    id: "n",
    effect: "pure",
    inputSchema: {
      format: "jsonschema",
      value: {
        type: "object",
        required: ["id"],
        properties: { id: { type: "string" } },
        additionalProperties: false,
      },
    },
    handler: ({ input }) => input,
  };
  const failedT = await run(node, { name: "x" }, {}, allowAll);
  assert.equal(failedT.state, "Failed");
  if (failedT.state === "Failed") assert.equal(failedT.error.code, "input_schema_failed");
  assert.deepEqual(await run(node, { id: "1" }, {}, allowAll), {
    state: "Completed",
    output: { id: "1" },
  });
});

test("finishing: outputSchema mismatch fails output_validation_failed", async () => {
  const node: NodeValue = {
    id: "n",
    effect: "pure",
    outputSchema: { format: "jsonschema", value: { type: "string" } },
    handler: () => 42,
  };
  const terminal = await run(node, null, {}, allowAll);
  assert.equal(terminal.state, "Failed");
  if (terminal.state === "Failed") {
    assert.equal(terminal.error.code, "output_validation_failed");
    assert.equal(terminal.error.atState, "Finishing");
  }
});

test("opaque schema without host validator fails the check", async () => {
  const node: NodeValue = {
    id: "n",
    effect: "pure",
    inputSchema: { format: "opaque", value: { kingdom: "animalia" } },
    handler: () => 1,
  };
  const failedT = await run(node, {}, {}, allowAll);
  assert.equal(failedT.state, "Failed");
  if (failedT.state === "Failed") assert.equal(failedT.error.code, "input_schema_failed");
  const ok = await run(node, {}, {}, { ...allowAll, validateOpaque: () => true });
  assert.equal(ok.state, "Completed");
});

test("running: handler catching a nested error may recover", async () => {
  const callee: NodeValue = {
    id: "callee",
    effect: "write",
    handler: () => {
      throw new Error("charge failed");
    },
  };
  const caller: NodeValue = {
    id: "caller",
    effect: "write",
    handler: async ({ call }) => {
      try {
        return await call(callee, {});
      } catch {
        return { recovered: true };
      }
    },
  };
  assert.deepEqual(await run(caller, {}, {}, allowAll), {
    state: "Completed",
    output: { recovered: true },
  });
});

test("effect policy: chain checks ancestors, immediate only the caller", async () => {
  const leaf: NodeValue = { id: "leaf", effect: "write", handler: () => 1 };
  const mid: NodeValue = {
    id: "mid",
    effect: "write",
    handler: ({ call }) => call(leaf, null),
  };
  const root: NodeValue = {
    id: "root",
    effect: "read",
    handler: ({ call }) => call(mid, null),
  };
  // Chain: root (read) may not even enter mid (write).
  const chain = await run(root, null, {}, allowAll, { effectMode: "chain" });
  assert.equal(chain.state, "Failed");
  if (chain.state === "Failed") {
    assert.equal(chain.error.code, "handler_failed");
    const cause = chain.error.cause as { code?: string; detail?: string } | undefined;
    assert.equal(cause?.code, "effect_policy_call");
    assert.equal(cause?.detail, "root (read) → mid (write)");
  }
  // Immediate mode also denies here: the caller (root, read) is
  // checked for the mid (write) entry itself. With entry checks on
  // every call, chain and immediate coincide on reachable stacks
  // (a write frame under a read/pure ancestor is unreachable);
  // callAllowed's unit tests cover the stack-level distinction.
  const immediate = await run(root, null, {}, allowAll, { effectMode: "immediate" });
  assert.equal(immediate.state, "Failed");
  if (immediate.state === "Failed") {
    assert.equal(immediate.error.code, "handler_failed");
    const cause = immediate.error.cause as { code?: string } | undefined;
    assert.equal(cause?.code, "effect_policy_call");
  }
  // Direct read → write is denied in both modes.
  const read: NodeValue = {
    id: "r",
    effect: "read",
    handler: ({ call }) => call(leaf, null),
  };
  for (const effectMode of ["chain", "immediate"] as const) {
    const direct = await run(read, null, {}, allowAll, { effectMode });
    assert.equal(direct.state, "Failed", effectMode);
  }
});

test("visibility: internal callee allowed for ancestor callers only (RT5)", async () => {
  const internal: NodeValue = {
    id: "sibling-or-stranger",
    effect: "pure",
    visibility: "internal",
    handler: () => "secret",
  };
  const stranger: NodeValue = {
    id: "stranger",
    effect: "pure",
    handler: ({ call }) => call(internal, null),
  };
  const denied = await run(stranger, null, {}, allowAll);
  assert.equal(denied.state, "Failed");
  if (denied.state === "Failed") {
    const cause = denied.error.cause as { code?: string } | undefined;
    assert.equal(cause?.code, "internal_call_denied");
  }

  // Parent composes the internal node; the stamped child copy
  // (chain ends with parent) is a descendant, so the call is allowed.
  let parent!: NodeValue;
  parent = defineNode({
    id: "parent",
    effect: "pure",
    handler: ({ call }) => call(parent.children![0], null),
    children: [internal],
  });
  assert.deepEqual(await run(parent, null, {}, allowAll), { state: "Completed", output: "secret" });
});

test("visibility: descendant via aclChain ids", async () => {
  const leaf: NodeValue = {
    id: "leaf",
    effect: "pure",
    visibility: "internal",
    aclChain: [{ id: "root", acl: undefined }],
    handler: () => "leaf",
  };
  const root: NodeValue = {
    id: "root",
    effect: "pure",
    handler: ({ call }) => call(leaf, null),
  };
  assert.deepEqual(await run(root, null, {}, allowAll), { state: "Completed", output: "leaf" });
});

test("auth propagates unchanged to nested calls", async () => {
  const auth = { user: "alice", scopes: ["billing:read"] };
  const callee: NodeValue = { id: "c", effect: "pure", handler: ({ auth: a }) => a };
  const caller: NodeValue = {
    id: "p",
    effect: "pure",
    handler: ({ call, auth: a }) => call(callee, a),
  };
  const terminal = await run(caller, null, auth, allowAll);
  assert.deepEqual(terminal, { state: "Completed", output: auth });
});

test("defineNode rejects handler without effect and stamps aclChain recursively", () => {
  assert.throws(() => defineNode({ id: "x", handler: () => 1 }), /has a handler but no effect/);
  const grandchild: NodeValue = { id: "g", effect: "pure", handler: () => 1 };
  const child = defineNode({ id: "c", effect: "pure", acl: "c-acl", children: [grandchild] });
  const root = defineNode({ id: "r", effect: "pure", acl: "r-acl", children: [child] });
  const stampedChild = root.children![0];
  assert.deepEqual(stampedChild.aclChain, [{ id: "r", acl: "r-acl" }]);
  assert.deepEqual(stampedChild.children![0].aclChain, [
    { id: "r", acl: "r-acl" },
    { id: "c", acl: "c-acl" },
  ]);
  // One copy per parent: the pre-stamp child keeps its own chain.
  assert.deepEqual(child.children![0].aclChain, [{ id: "c", acl: "c-acl" }]);
  assert.notStrictEqual(stampedChild.children![0], child.children![0]);
});
