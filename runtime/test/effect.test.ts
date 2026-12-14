import assert from "node:assert/strict";
import { test } from "node:test";
import { allowed, callAllowed } from "../src/effect.js";

test("write may call any effect", () => {
  for (const callee of ["write", "read", "telemetry", "pure"] as const) {
    assert.equal(allowed("write", callee), true);
  }
});

test("read and telemetry may not call write", () => {
  assert.equal(allowed("read", "write"), false);
  assert.equal(allowed("telemetry", "write"), false);
  assert.equal(allowed("read", "pure"), true);
  assert.equal(allowed("telemetry", "read"), true);
});

test("pure may call only pure", () => {
  assert.equal(allowed("pure", "pure"), true);
  assert.equal(allowed("pure", "read"), false);
});

test("chain mode checks the whole stack", () => {
  assert.equal(callAllowed(["write", "read"], "write", "chain"), false);
  assert.equal(callAllowed(["write", "read"], "write", "immediate"), false);
  assert.equal(callAllowed(["write", "read"], "read", "chain"), true);
  assert.equal(callAllowed(["read"], "pure", "immediate"), true);
});
