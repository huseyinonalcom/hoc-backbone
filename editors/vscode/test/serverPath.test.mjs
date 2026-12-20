import { test } from "node:test";
import assert from "node:assert/strict";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { storageServerPath } = require("../out/serverPath.js");

test("storage path per platform", () => {
  assert.equal(
    storageServerPath("/storage", "win32"),
    path.join("/storage", "backbone", "backbone-server.exe")
  );
  assert.equal(
    storageServerPath("/storage", "linux"),
    path.join("/storage", "backbone", "backbone-server")
  );
});
