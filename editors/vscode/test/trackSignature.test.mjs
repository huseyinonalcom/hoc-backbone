import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { deriveNodeTypeName } = require("../out/deriveNodeTypeName.js");
const { findNodeTypesInsert } = require("../out/trackSignatureCore.js");

test("deriveNodeTypeName strips pointer, package and generics", () => {
  assert.equal(deriveNodeTypeName("*example.com/fix.Widget"), "Widget");
  assert.equal(deriveNodeTypeName("example.com/fix.Widget"), "Widget");
  assert.equal(deriveNodeTypeName("Thing"), "Thing");
  assert.equal(deriveNodeTypeName("*Thing"), "Thing");
  assert.equal(deriveNodeTypeName("Box<Thing>"), "Box");
  assert.equal(deriveNodeTypeName("widget"), "Widget");
  assert.equal(deriveNodeTypeName("*"), "Tracked");
});

test("findNodeTypesInsert locates the object literal", () => {
  const text = [
    "export default {",
    "  version: 1,",
    "  nodeTypes: {",
    "    api: { Thing: { type: \"*Thing\" } },",
    "  },",
    "};",
    "",
  ].join("\n");
  const found = findNodeTypesInsert(text);
  assert.ok(found, "insert point found");
  assert.equal(text[found.index - 1], "{");
  assert.equal(found.indent, "    ");
  assert.deepEqual([...found.keys], ["api"]);
});

test("findNodeTypesInsert rejects non-literal nodeTypes", () => {
  assert.equal(findNodeTypesInsert("export default { nodeTypes: build() };\n"), null);
  assert.equal(findNodeTypesInsert("export default { nodeTypes: someVar };\n"), null);
  assert.equal(findNodeTypesInsert("const nodeTypes = {};\nexport default { nodeTypes };\n"), null);
});

test("findNodeTypesInsert sees nested names are not top level", () => {
  const text = "export default {\n  nodeTypes: { api: { Widget: { type: \"*Widget\" } } },\n};\n";
  const found = findNodeTypesInsert(text);
  assert.ok(found);
  assert.equal(found.keys.has("Widget"), false);
  assert.equal(found.keys.has("api"), true);
});
