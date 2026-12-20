import { test } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { withBuildLock } = require("../out/buildLock.js");

function tempDir(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "bb-lock-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test("concurrent builds run one at a time", async (t) => {
  const dir = tempDir(t);
  const events = [];
  const job = (name) => () =>
    withBuildLock(dir, async () => {
      events.push(`${name}:start`);
      await new Promise((r) => setTimeout(r, 100));
      events.push(`${name}:end`);
    });
  await Promise.all([job("a")(), job("b")()]);
  assert.equal(events.length, 4);
  assert.equal(events[0].split(":")[0], events[1].split(":")[0], `interleaved: ${events}`);
  assert.equal(fs.existsSync(path.join(dir, "build.lock")), false);
});

test("a lock held by a dead process is taken over", async (t) => {
  const dir = tempDir(t);
  // PIDs are positive and below 2^22 on every platform we support.
  fs.writeFileSync(path.join(dir, "build.lock"), "4194303");
  const got = await withBuildLock(dir, async () => "ran");
  assert.equal(got, "ran");
});

test("the lock is released when the build throws", async (t) => {
  const dir = tempDir(t);
  await assert.rejects(withBuildLock(dir, async () => { throw new Error("boom"); }), /boom/);
  assert.equal(fs.existsSync(path.join(dir, "build.lock")), false);
});
