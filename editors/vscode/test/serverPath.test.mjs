import { test } from "node:test";
import assert from "node:assert/strict";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { bundledServerPath, resolveServerPath, storageServerPath } =
  require("../out/serverPath.js");

test("bundled path per platform", () => {
  assert.equal(
    bundledServerPath("win32", "x64", "/ext"),
    path.join("/ext", "bin", "win32-x64", "backbone.exe")
  );
  assert.equal(
    bundledServerPath("darwin", "arm64", "/ext"),
    path.join("/ext", "bin", "darwin-arm64", "backbone")
  );
  assert.equal(
    bundledServerPath("linux", "x64", "/ext"),
    path.join("/ext", "bin", "linux-x64", "backbone")
  );
});

test("override wins, blank falls back", () => {
  assert.equal(
    resolveServerPath("/custom/backbone", "linux", "x64", "/ext"),
    "/custom/backbone"
  );
  assert.equal(
    resolveServerPath("  ", "linux", "x64", "/ext"),
    bundledServerPath("linux", "x64", "/ext")
  );
  assert.equal(
    resolveServerPath(undefined, "win32", "arm64", "/ext"),
    bundledServerPath("win32", "arm64", "/ext")
  );
});

test("storage path per platform", () => {
  assert.equal(
    storageServerPath("/storage", "win32"),
    path.join("/storage", "backbone", "backbone.exe")
  );
  assert.equal(
    storageServerPath("/storage", "linux"),
    path.join("/storage", "backbone", "backbone")
  );
});
