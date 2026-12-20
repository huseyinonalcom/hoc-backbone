import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const cli = path.join(here, "..", "dist", "cli.js");

function runCli(args, input) {
  return execFileSync(process.execPath, [cli, ...args], {
    input,
    encoding: "utf8",
    maxBuffer: 64 * 1024 * 1024,
  });
}

test("signatureAt resolves the declared return type name", () => {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    const file = path.join(root, "a.ts");
    fs.writeFileSync(file,
      "export type Thing = { id: string };\nexport function make(p: Thing): Thing { return p; }\nexport const n = 1;\n");
    const req = (line, column) => JSON.stringify({
      protocol: 2, op: "signatureAt", repoRoot: root, language: "ts",
      path: file, line, column,
    });
    const rec = JSON.parse(runCli(["signatureAt"], req(2, 20)).trim());
    assert.equal(rec.signature, "Thing");
    const atConst = JSON.parse(runCli(["signatureAt"], req(3, 1)).trim());
    assert.match(atConst.error, /no function declaration/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("describe reports pinned typescript toolchain", () => {
  const d = JSON.parse(runCli(["--describe"], ""));
  assert.equal(d.protocol, 2);
  assert.equal(d.language, "ts");
  assert.equal(d.toolchain.name, "typescript");
  assert.match(d.toolchain.version, /^7\.1\.1-rc/);
  assert.ok(Array.isArray(d.immutableRoots) && d.immutableRoots.length > 0);
});

test("parse returns syntax trees in request order", () => {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    fs.writeFileSync(path.join(root, "cfg.ts"),
      "import def, { x as y, type T } from './m.mts';\nexport const z = -2;\nexport default { a: 1, b: def.rules };\n");
    const prev = process.cwd();
    process.chdir(root);
    let out;
    try {
      out = runCli(["parse"], JSON.stringify({ protocol: 2, op: "parse", files: ["cfg.ts"] }));
    } finally {
      process.chdir(prev);
    }
    const records = out.trim().split("\n").map((l) => JSON.parse(l));
    assert.equal(records[0].record, "syntax");
    assert.equal(records[0].path, "cfg.ts");
    assert.ok(records[0].tree, "tree present");
    assert.equal(records[records.length - 1].record, "end");
    assert.equal(records[records.length - 1].files, 1);
    // Explicit evaluator fields.
    const stmts = records[0].tree.statements;
    assert.equal(records[0].tree.type, "SourceFile");
    const imp = stmts[0];
    assert.equal(imp.type, "ImportDeclaration");
    assert.equal(imp.source, "./m.mts");
    assert.deepEqual(
      imp.specifiers.map((s) => [s.local, s.imported, s.kind, s.typeOnly]),
      [["def", "default", "default", false], ["y", "x", "named", false], ["T", "T", "named", true]],
    );
    const decl = stmts[1];
    assert.equal(decl.type, "VariableStatement");
    assert.equal(decl.declKind, "const");
    assert.equal(decl.isExport, true);
    assert.equal(decl.declarations[0].name, "z");
    assert.equal(decl.declarations[0].initializer.type, "PrefixUnaryExpression");
    assert.equal(decl.declarations[0].initializer.operator, "MinusToken");
    const def = stmts[2];
    assert.equal(def.type, "ExportAssignment");
    assert.equal(def.isExportEquals, false);
    const obj = def.expression;
    assert.equal(obj.type, "ObjectLiteralExpression");
    const propB = obj.properties[1];
    assert.deepEqual(propB.key, { kind: "identifier", value: "b" });
    assert.equal(propB.initializer.type, "PropertyAccessExpression");
    assert.equal(propB.initializer.property, "rules");
    assert.equal(propB.initializer.object.name, "def");
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

function harvestFixture(files, trackedTypes = []) {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    fs.mkdirSync(path.join(root, "src"), { recursive: true });
    fs.writeFileSync(path.join(root, "tsconfig.json"), JSON.stringify({
      compilerOptions: { module: "esnext", moduleResolution: "bundler", jsx: "react-jsx", target: "es2022" },
      include: ["src"],
    }));
    const scope = [];
    for (const [rel, body] of Object.entries(files)) {
      fs.writeFileSync(path.join(root, rel), body);
      scope.push(rel);
    }
    scope.sort();
    const req = {
      protocol: 2, op: "harvest", repoRoot: root, language: "ts",
      scope, emit: scope,
      settings: { extensions: [".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"], trackedTypes },
    };
    const out = runCli(["harvest"], JSON.stringify(req));
    return out.trim().split("\n").map((l) => JSON.parse(l));
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
}

function fileRecord(records, p) {
  return records.find((r) => r.record === "file" && r.path === p);
}

test("harvest overlay buffer replaces disk content", () => {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    fs.mkdirSync(path.join(root, "src"), { recursive: true });
    fs.writeFileSync(path.join(root, "tsconfig.json"), JSON.stringify({
      compilerOptions: { module: "esnext", moduleResolution: "bundler" },
      include: ["src"],
    }));
    const disk = "export const diskOnly = 1;\n";
    const overlay = "export const bufferOnly = 2;\n";
    fs.writeFileSync(path.join(root, "src", "a.ts"), disk);
    const req = {
      protocol: 2, op: "harvest", repoRoot: root, language: "ts",
      scope: ["src/a.ts"], emit: ["src/a.ts"],
      overlays: [{ path: "src/a.ts", text: overlay }],
      settings: { trackedTypes: [] },
    };
    const out = runCli(["harvest"], JSON.stringify(req));
    const records = out.trim().split("\n").map((l) => JSON.parse(l));
    const rec = fileRecord(records, "src/a.ts");
    const names = rec.declarations.map((d) => d.name);
    assert.ok(names.includes("bufferOnly"), `overlay decl present: ${names}`);
    assert.ok(!names.includes("diskOnly"), "disk decl absent under overlay");
    assert.equal(rec.contentHash, "sha256:" + createHash("sha256").update(overlay).digest("hex"));
    const unit = records.find((r) => r.record === "unit");
    const read = unit?.reads?.find((r) => r.path === "src/a.ts");
    assert.equal(read?.sha256, rec.contentHash, "unit read hashes the overlay");
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("harvest name forms and catalog", () => {
  const records = harvestFixture({
    "src/probe.ts": [
      '"use client";',
      'import "./dep.js";',
      "export interface Shape { area(): number }",
      "export interface Shape { extra: string }",
      "export enum Color { Red }",
      'declare module "ambient" { export const z: number; }',
      "declare global { interface Window { x: number } }",
      "export namespace TypesOnly { export type T = number; }",
      "export namespace Values { export const v = 1; export function f() { const y = v; return y; } }",
      "export namespace A.B { export const ab = 2; }",
      "export function overloaded(x: string): void;",
      "export function overloaded(x: number): void;",
      "export function overloaded(x: unknown): void {}",
      "export const arrowFn = (a: any) => a;",
      "const { a1, b1: c1, ...rest1 } = { a1: 1, b1: 2, rest1: 3 };",
      "export const multi1 = 1, multi2 = 2;",
      "export const objLit = { method() { return 1; }, get g() { return 1; }, set g(v: number) {}, arrow: () => 2, plain: 3 };",
      'if (true) { console.log("x"); }',
    ].join("\n"),
    "src/dep.ts": "export const dep = 0;\n",
    "src/defaultarrow.ts": "export default () => 42;\n",
    "src/defaultval.ts": "export default 42;\n",
    "src/exporteq.ts": "const e = { v: 1 };\nexport = e;\n",
  });
  const byName = new Map(fileRecord(records, "src/probe.ts").declarations.map((d) => [d.name, d]));
  const expect = (name, primitive, extra = {}) => {
    const d = byName.get(name);
    assert.ok(d, `missing decl ${name} in ${[...byName.keys()].join(",")}`);
    assert.equal(d.primitive, primitive, `${name} primitive`);
    for (const [k, v] of Object.entries(extra)) assert.equal(d[k], v, `${name}.${k}`);
  };
  expect("directive:use client", "directive");
  expect("import:./dep.js", "import");
  expect("Shape", "type", { exported: true });
  expect("Shape@2", "type");
  expect("Color", "enum");
  expect("module:ambient", "type");
  expect("global", "type");
  expect("TypesOnly", "type");
  expect("Values", "const");
  expect("A.B", "const");
  expect("overloaded", "function");
  expect("arrowFn", "function");
  expect("a1", "const");
  expect("c1", "const");
  expect("rest1", "const");
  expect("multi1", "const");
  expect("multi2", "const");
  expect("objLit", "const");
  expect("objLit.method", "function", { member: true });
  expect("objLit.g", "function", { member: true });
  expect("objLit.g@2", "function", { member: true });
  expect("objLit.arrow", "function", { member: true });
  assert.ok(!byName.has("objLit.plain"), "plain property is not a member");
  expect("statement:1", "statement");
  // Overload range spans first signature to implementation end.
  assert.equal(byName.get("overloaded").range.start[0], byName.get("overloaded").range.end[0] - 2);
  // Multi-declarator ranges are per-declarator.
  assert.ok(byName.get("multi1").range.start[1] < byName.get("multi2").range.start[1]);
  assert.deepEqual(byName.get("multi1").range.end, byName.get("multi1").range.end);

  const defArrow = fileRecord(records, "src/defaultarrow.ts").declarations;
  assert.deepEqual(defArrow.map((d) => [d.name, d.primitive]), [["default", "function"]]);
  const defVal = fileRecord(records, "src/defaultval.ts").declarations;
  assert.deepEqual(defVal.map((d) => [d.name, d.primitive]), [["default", "const"]]);
  const eq = fileRecord(records, "src/exporteq.ts").declarations;
  assert.ok(eq.some((d) => d.name === "export=" && d.primitive === "const"));
});

test("harvest imports/reexports and resolution", () => {
  const records = harvestFixture({
    "src/dep.ts": [
      "export function named() { return 1; }",
      "export default function def() { return 2; }",
      "export type TT = string;",
    ].join("\n"),
    "src/main.ts": [
      'import def from "./dep.js";',
      'import { named as alias } from "./dep.js";',
      'import type { TT } from "./dep.js";',
      'import * as ns from "./dep.js";',
      'import req = require("./dep.js");',
      "import depAlias = ns.named;",
      'export { named as q } from "./dep.js";',
      'export type { TT as TT2 } from "./dep.js";',
      "export namespace Values { export const v = 1; export function f() { const y = v; return y; } }",
      "export function uses() { return alias() + def() + ns.named() + req.named(); }",
      "export const viaEq = depAlias;",
      "export function typed(x: TT): TT { return x; }",
    ].join("\n"),
  });
  const main = fileRecord(records, "src/main.ts");
  const bySpec = new Map(main.imports.map((i) => [i.specifier + "|" + (i.range.start[0]), i]));
  const depAt = (line) => bySpec.get("./dep.js|" + line);
  assert.equal(depAt(1).resolved, "src/dep.ts");
  assert.equal(depAt(3).typeOnly, true);
  // import = require() is an import record; import = A.B is not.
  assert.equal(depAt(5).resolved, "src/dep.ts");
  assert.equal(bySpec.get("ns.named|6"), undefined);
  // Reexports carry reexport (+ typeOnly) and resolve.
  assert.equal(depAt(7).reexport, true);
  assert.equal(depAt(7).resolved, "src/dep.ts");
  assert.equal(depAt(8).reexport, true);
  assert.equal(depAt(8).typeOnly, true);

  const refsTo = (name) => main.references.filter((r) => r.to === "decl:src/dep.ts#" + name);
  assert.equal(refsTo("named").filter((r) => r.from === "uses").length, 3, "alias, ns.named, req.named");
  assert.equal(refsTo("def").length, 1);
  // Rule 2: namespace member referenced by plain identifier.
  const rule2 = main.references.filter((r) => r.to === "decl:src/main.ts#Values");
  assert.equal(rule2.length, 1);
  assert.equal(rule2[0].from, "Values");
  // import = A.B alias resolves to the original declaration.
  assert.equal(main.references.filter((r) => r.from === "viaEq" && r.to === "decl:src/dep.ts#named").length, 1);
  // Type annotations are not occurrences.
  assert.equal(main.references.filter((r) => r.from === "typed").length, 0);
  // No dependency-missing diagnostics for resolved imports.
  const diags = records.filter((r) => r.record === "diagnostic" && r.id === "backbone/harvest/dependency-missing");
  assert.deepEqual(diags, []);
});

test("harvest nested tracked props, JSX and decorator occurrences", () => {
  const records = harvestFixture({
    "src/nested.ts": [
      "export type Thing = { id: string; inner?: unknown; fn?: unknown };",
      "export function makeThing(p: Thing): Thing { return p; }",
      'export const handler = () => "h";',
      'export const innerId = "inner-id";',
      'export const outer = makeThing({ id: "o", inner: makeThing({ id: innerId }), fn: handler });',
    ].join("\n"),
    "src/comp.tsx": [
      "export function Panel() { return <div>hi</div>; }",
      "export const view = <Panel />;",
      "function dec(target: unknown) { return target; }",
      "@dec",
      "export class Decorated { }",
    ].join("\n"),
  }, [{ signature: "Thing", nodeType: "Thing" }]);

  const nested = fileRecord(records, "src/nested.ts");
  const outer = nested.declarations.find((d) => d.name === "outer");
  assert.equal(outer.primitive, "node");
  assert.equal(outer.props.inner.$expr, "node");
  assert.deepEqual(outer.props.inner.constructor, { list: "trackedTypes", index: 0 });
  assert.equal(outer.props.inner.props.id, "inner-id");
  assert.equal(outer.props.fn.$expr, "ref");
  const innerRef = nested.references.find((r) => r.to === "decl:src/nested.ts#innerId");
  assert.deepEqual(innerRef.fromNested, ["inner"]);
  // Defining constructor callee is not an occurrence.
  assert.equal(nested.references.filter((r) => r.to === "decl:src/nested.ts#makeThing").length, 0);

  const comp = fileRecord(records, "src/comp.tsx");
  assert.equal(comp.declarations.find((d) => d.name === "Panel").component, true);
  const jsxRef = comp.references.find((r) => r.to === "decl:src/comp.tsx#Panel");
  assert.equal(jsxRef.via, "call");
  const decRef = comp.references.find((r) => r.to === "decl:src/comp.tsx#dec");
  assert.equal(decRef.via, "call");
});

test("harvest type fields and call typeArgs", () => {
  const records = harvestFixture({
    "src/schema.ts": [
      "export interface Input { id: string; 'display name'?: string; run(): void; [k: string]: unknown }",
      "export type Output = { total: number };",
      "export type Alias = Input;",
      "export type Thing = { schema?: unknown };",
      "export function makeThing(p: Thing): Thing { return p; }",
      "export function schemaOf<T>(): unknown { return undefined; }",
      "export const t = makeThing({ schema: schemaOf<Input>() });",
    ].join("\n"),
  }, [{ signature: "Thing", nodeType: "Thing" }]);
  const rec = fileRecord(records, "src/schema.ts");
  const decl = (name) => rec.declarations.find((d) => d.name === name);
  assert.deepEqual(decl("Input").fields, [
    { name: "id", type: "string" },
    { name: "display name", type: "string", optional: true },
  ]);
  assert.deepEqual(decl("Output").fields, [{ name: "total", type: "number" }]);
  assert.equal(decl("Alias").fields, undefined);
  const schema = decl("t").props.schema;
  assert.equal(schema.$expr, "call");
  assert.equal(schema.typeArgs.length, 1);
  assert.equal(schema.typeArgs[0].$expr, "ref");
  assert.equal(schema.typeArgs[0].ref, "decl:src/schema.ts#Input");
  assert.equal(schema.typeArgs[0].text, "Input");
});

test("harvest compiles nested projects with their own tsconfig", () => {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    fs.mkdirSync(path.join(root, "pkg", "src"), { recursive: true });
    fs.writeFileSync(path.join(root, "pkg", "tsconfig.json"), JSON.stringify({
      compilerOptions: { module: "esnext", moduleResolution: "bundler", paths: { "@lib": ["./src/lib.ts"] } },
      include: ["src"],
    }));
    fs.writeFileSync(path.join(root, "pkg", "src", "lib.ts"), "export const v = 1;\n");
    fs.writeFileSync(path.join(root, "pkg", "src", "ambient.d.ts"), 'declare module "amb" { export const a: number; }\n');
    fs.writeFileSync(path.join(root, "pkg", "src", "main.ts"),
      'import { v } from "@lib";\nimport { a } from "amb";\nimport { n } from "nope";\nexport const w = v + a + n;\n');
    const scope = ["pkg/src/ambient.d.ts", "pkg/src/lib.ts", "pkg/src/main.ts"];
    const req = { protocol: 2, op: "harvest", repoRoot: root, language: "ts", scope, emit: scope, settings: { trackedTypes: [] } };
    const records = runCli(["harvest"], JSON.stringify(req)).trim().split("\n").map((l) => JSON.parse(l));
    const main = fileRecord(records, "pkg/src/main.ts");
    assert.equal(main.imports[0].resolved, "pkg/src/lib.ts");
    assert.equal(main.imports[1].external, "amb");
    assert.equal(main.imports[1].unresolved, undefined);
    const missing = records.filter((r) => r.record === "diagnostic").map((r) => r.detail);
    assert.deepEqual(missing, ["Cannot resolve 'nope'"]);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("harvest tracked call, references and resolved imports", () => {
  const root = fs.mkdtempSync(path.join(here, "..", ".test-tmp-"));
  try {
    fs.mkdirSync(path.join(root, "src"), { recursive: true });
    fs.writeFileSync(path.join(root, "tsconfig.json"), JSON.stringify({
      compilerOptions: { module: "esnext", moduleResolution: "bundler" },
      include: ["src"],
    }));
    fs.writeFileSync(path.join(root, "src", "a.ts"),
      "export type Thing = { id: string };\nexport function make(p: Thing): Thing { return p; }\nexport function useThing(): string { return 'x'; }\n");
    fs.writeFileSync(path.join(root, "src", "b.ts"),
      "import { make, useThing } from './a.js';\nexport const thing = make({ id: 'one' });\nexport const label = useThing();\n");
    const req = {
      protocol: 2, op: "harvest", repoRoot: root, language: "ts",
      scope: ["src/a.ts", "src/b.ts"], emit: ["src/a.ts", "src/b.ts"],
      settings: { trackedTypes: [{ signature: "Thing", nodeType: "Thing" }] },
    };
    const out = runCli(["harvest"], JSON.stringify(req));
    const records = out.trim().split("\n").map((l) => JSON.parse(l));
    const kinds = records.map((r) => r.record);
    assert.equal(kinds[kinds.length - 1], "end");
    const unit = records.find((r) => r.record === "unit");
    assert.ok(unit?.members?.includes("src/b.ts"), "unit members");
    assert.ok(unit?.reads?.length > 0, "unit reads");
    const b = records.find((r) => r.record === "file" && r.path === "src/b.ts");
    const thing = b.declarations.find((d) => d.name === "thing");
    assert.equal(thing.primitive, "node");
    assert.equal(thing.tracked.index, 0);
    assert.equal(thing.props.id, "one");
    const imp = b.imports[0];
    assert.equal(imp.resolved, "src/a.ts");
    const toUse = b.references.filter((r) => r.to === "decl:src/a.ts#useThing");
    assert.equal(toUse.length, 1);
    assert.equal(toUse[0].via, "call");
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});
