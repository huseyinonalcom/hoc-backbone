# HOC Backbone Runtime (companion to Draft v3.8)

Status: draft. Date: 2026-12-14. Companion to `spec-v3.md`; section and appendix references (§n, Appendix X) point into that document.

# Part IV. Runtime (companion)

The runtime is an optional library (TypeScript first, Go later) that applications use to execute nodes. The kernel does not depend on it, and nothing in Parts I–III assumes it. Conformance profile: `runtime`.

## RT1. Node values

The runtime's constructors return **node values** with at least these fields (others MAY be present; a preset maps them to kernel slots, Appendix B):

| Field | Meaning |
|---|---|
| `id` | Node id. |
| `effect` | `write` \| `read` \| `telemetry` \| `pure`; required on nodes with a `handler` (constructors reject a missing one). |
| `visibility` | `exported` (default) \| `internal`. |
| `acl` | Opaque host ACL requirements. |
| `aclChain` | Ordered `[{ id, acl }]` from the outermost composition ancestor to the direct parent, stamped when the parent is defined by copying the child and, recursively, its whole subtree with the parent prepended to each chain; a value used under several parents gets one copy per parent. |
| `validators` | Ordered input transformers. |
| `inputSchema`, `outputSchema` | `{ format: "jsonschema" \| "opaque", value }`. `jsonschema` (JSON Schema draft 2020-12) is validated by the runtime; `opaque` through the host (no host validator: the schema check fails). |
| `handler` | The function invoked with `{ input, auth, call }`. |
| `children` | Composition children. |

Nodes are passed by value. The runtime MUST NOT resolve nodes by id on the execution path; a registry, if any, is for enumeration only.

## RT2. Frame

```text
Frame {
  node          // the node value
  auth          // opaque host auth context, propagated unchanged to nested calls
  effectiveAcl  // the acls of node.aclChain (root → parent) then node.acl; the evaluator must allow every one, so a node can only narrow
  effectStack   // effects of all frames on the call stack, root first
  stack         // node ids on the call stack, root first, including this frame
  depth         // len(stack); the root frame has depth 1
}
```

## RT3. States

```text
          ┌──────────── deny ───────────────► Denied
Enter ────┤
          ├── error ──────────────────────► Failed
          └── allow ──► Validating ──fail─► Failed
                            │ ok
                            ▼
                         Running ───fail──► Failed
                            │ ok
                            ▼
                        Finishing ──fail──► Failed
                            │ ok
                            ▼
                        Completed
```

| State | Action | Transitions |
|---|---|---|
| **Enter** | (1) `depth > maxDepth` → **Failed** `call_depth_exceeded`. (2) `node.id` occurs earlier in `stack` and `allowReentry` is false → **Failed** `call_cycle`. (3) No host ACL evaluator → **Failed** `missing_evaluator`. (4) Call the evaluator once per `effectiveAcl` entry, in order, stopping at the first deny or error, which decides the outcome; with no entries, allow. | allow → Validating; deny → **Denied** `acl_denied`; evaluator error → **Failed** `acl_evaluator_error` |
| **Validating** | Run validators in order, each receiving the previous output; then validate against `inputSchema` if declared. | ok → Running; validator error → **Failed** `validation_failed`; mismatch → **Failed** `input_schema_failed` |
| **Running** | Invoke `handler({ input, auth, call })`. | return → Finishing; error, throw or panic → **Failed** `handler_failed` |
| **Finishing** | Validate the output against `outputSchema` if declared. | ok → **Completed**; mismatch → **Failed** `output_validation_failed` |

Every invocation ends in exactly one terminal state: **Completed**, **Denied** or **Failed**.

## RT4. Terminal payloads

```json
[
  { "state": "Completed", "output": "<handler output>" },
  { "state": "Denied", "error": { "code": "acl_denied", "nodeId": "billing.plans", "atState": "Enter", "stack": ["billing.plans"] } },
  { "state": "Failed", "error": {
      "code": "handler_failed", "nodeId": "billing.checkout", "atState": "Running", "detail": "nested call failed",
      "stack": ["billing.checkout"],
      "cause": { "code": "effect_policy_call", "nodeId": "billing.checkout", "atState": "Running",
                 "detail": "billing.checkout (read) → billing.charge (write)", "stack": ["billing.checkout"] } } }
]
```

`BackboneError = { code, nodeId, atState, stack, detail?, cause? }`, `code` ∈ `acl_denied`, `acl_evaluator_error`, `missing_evaluator`, `validation_failed`, `input_schema_failed`, `handler_failed`, `output_validation_failed`, `effect_policy_call`, `internal_call_denied`, `call_depth_exceeded`, `call_cycle`. `cause` is a nested `BackboneError` or an opaque host error `{ "code": "host:<…>", "detail" }`.

## RT5. Call capability and options

When a handler calls `call(callee, input)`, the capability, before the callee's **Enter**:

1. **Effect policy.** `allowed(c, t)`: `c = write` → any `t`; `c ∈ {read, telemetry}` → `t ≠ write`; `c = pure` → `t = pure`. In `chain` mode (default) the call is allowed iff `allowed(e, callee.effect)` for every `e` in `effectStack` (which ends with the caller's effect); in `immediate` mode only for the caller's effect. Violation: `effect_policy_call`.
2. **Visibility.** If `callee.visibility = internal`, the call is allowed iff the callee is an ancestor, a descendant or a sibling (same parent) of the caller in the composition tree, read from the `aclChain` ids: ancestor if the callee's id is in the caller's chain, descendant if the caller's id is in the callee's chain, sibling if both chains end with the same id (per value copy, RT1; statically any chain suffices, §13.4). Violation: `internal_call_denied`.
3. **Frame.** Push the callee's frame (its depth is the caller's depth + 1), propagate `auth` unchanged, and run the callee from **Enter** (the callee's ACL always runs).

A rejected call (steps 1–2) yields a `BackboneError` with the caller's `nodeId` and `stack` and `atState: "Running"` (as in RT4); that error, or the `BackboneError` of a callee ending Denied or Failed, is returned to the calling handler as an error value. If the handler propagates it, the caller ends **Failed** `handler_failed` with `cause` set.

| Option | Default | Meaning |
|---|---|---|
| `maxDepth` | 32 | Maximum frame depth. |
| `allowReentry` | false | If true, `call_cycle` is not raised. |
| `effectMode` | `chain` | `chain` \| `immediate`. The static effect facts (§12) are not a runtime guarantee. |

## RT6. Boundaries and conformance

- **Runtime core:** state transitions, the call capability and schema validation; language standard library only; no transport, store, identity-provider or host imports.
- **Runtime host:** ACL evaluator `(auth, acl) → allow | deny | error`, auth context helpers, store injection through context, runtime options, opaque-schema validator.
- **Transports** (HTTP, gRPC, MCP, jobs) decode requests, build the auth context, invoke the runtime and encode the terminal payload; they contain no business logic.
- **Conformance.** Fixtures are JSON scenarios with an expected terminal payload: `nodes` (node values as in RT1, with `handler` given as `{ "returns": <json> }`, `{ "fails": <detail> }` or `{ "calls": [<node id>, <input>] }`, which returns the callee's output or propagates its error), `host.aclDecisions` (`[{ "acl": <json>, "decision": "allow" | "deny" | "error" }]`, first match; default allow), `options` (RT5) and `invocation` (`{ "node": <id>, "input": <json>, "auth": <json> }`). Each runtime implementation ships a harness that builds node values from a scenario with stub handlers (binding `calls` ids to values at build time) and a stub host, runs the invocation, and prints the payload as canonical JSON.
