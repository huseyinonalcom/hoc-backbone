/**
 * TypeScript harvest (§6.5) on the pinned TypeScript 7.1.1-rc
 * programmatic API (typescript/sync spawn transport, plain paths).
 * Programs follow §6.6: root tsconfig (fixed discovery) with
 * depth-first project references, then one fallback program.
 */
import { createHash } from "node:crypto";
import * as fs from "node:fs";
import { createRequire } from "node:module";
import * as path from "node:path";
import { pathToFileURL } from "node:url";
import type {
  AdapterDecl,
  AdapterReference,
  DiagnosticRecord,
  HarvestRecord,
  HarvestRequest,
  Range,
  SignatureRecord,
  SignatureRequest,
} from "./protocol.js";
import type { TsSettings } from "./settings.js";

let tsApiCtor: any = null;
const K: Record<string, number> = {};
let tsLoadPromise: Promise<void> | null = null;

/**
 * Loads the pinned typescript runtime. Normal builds resolve the
 * typescript subpaths from node_modules; bundled binaries (SEA/Bun)
 * cannot resolve bare specifiers from their snapshot, so they fall
 * back to the vendored typescript package beside the executable.
 */
export function loadTypescript(): Promise<void> {
  tsLoadPromise ??= (async () => {
    let syncMod: any;
    let astMod: any;
    try {
      // @ts-ignore - RC subpath types are shimmed in shims.d.ts
      syncMod = await import("typescript/sync");
      // @ts-ignore - RC subpath types are shimmed in shims.d.ts
      astMod = await import("typescript/ast");
    } catch {
      const base = path.join(path.dirname(process.execPath), "node_modules", "typescript");
      try {
        syncMod = await import(pathToFileURL(path.join(base, "dist", "api", "sync", "api.js")).href);
        astMod = await import(pathToFileURL(path.join(base, "dist", "ast", "index.js")).href);
      } catch {
        // CJS bundles transform dynamic import() into require(), which
        // cannot load file URLs; require(esm) on the absolute path can.
        const require2 = createRequire(process.execPath);
        syncMod = require2(path.join(base, "dist", "api", "sync", "api.js"));
        astMod = require2(path.join(base, "dist", "ast", "index.js"));
      }
    }
    tsApiCtor = syncMod.API;
    Object.assign(K, astMod.SyntaxKind);
    for (const v of [
      K.TypeReference, K.TypeLiteral, K.ArrayType, K.TupleType, K.UnionType,
      K.IntersectionType, K.ParenthesizedType, K.FunctionType, K.ConstructorType,
      K.TypeOperator, K.IndexedAccessType, K.ConditionalType, K.InferType,
      K.MappedType, K.TemplateLiteralType, K.LiteralType, K.TypeQuery,
      K.ThisType, K.TypePredicate, K.TypeParameterDeclaration,
    ]) {
      if (v !== undefined) TYPE_KINDS.add(v);
    }
    for (const v of [
      K.ArrowFunction, K.FunctionExpression, K.MethodDeclaration,
      K.GetAccessor, K.SetAccessor, K.ConstructorDeclaration, K.FunctionDeclaration,
    ]) {
      if (v !== undefined) FUNCTION_LIKE_KINDS.add(v);
    }
  })();
  return tsLoadPromise;
}
const FALLBACK_OPTIONS = {
  strict: true,
  target: 99, // ESNext-ish numeric enum accepted by the RC raw options
  module: 99,
  moduleResolution: 100, // Bundler
  jsx: 1, // Preserve
  allowJs: false,
  skipLibCheck: true,
};

type Node = any;

interface DeclWork {
  node: Node;
  sf: Node;
  rel: string;
  name: string;
  primitive: string;
  exported: boolean;
  range: Range;
  member?: true;
  container?: string;
  component?: true;
  trackedIndex: number;
  trackedCall?: Node;
  init?: Node;
  id: string;
}

interface FileWork {
  rel: string;
  abs: string;
  sf: Node;
  program: any;
  checker: any;
  decls: DeclWork[];
  nameNodes: Set<Node>;
}

function toPosix(p: string): string {
  return p.split(path.sep).join("/").split("\\").join("/");
}

function sha256(bytes: Buffer | string): string {
  return "sha256:" + createHash("sha256").update(bytes).digest("hex");
}

function readOf(root: string, abs: string, overlays?: Map<string, string>): { path: string; sha256: string | null } {
  const rel = repoRel(root, abs);
  const overlayText = overlays?.get(toPosix(path.resolve(abs)));
  if (overlayText !== undefined) {
    return { path: rel, sha256: sha256(Buffer.from(overlayText)) };
  }
  try {
    return { path: rel, sha256: sha256(fs.readFileSync(abs)) };
  } catch {
    return { path: rel, sha256: null };
  }
}

function dirReadOf(root: string, absDir: string): { path: string; sha256: string | null } {
  const rel = repoRel(root, absDir) + "/";
  try {
    const names = fs.readdirSync(absDir).sort();
    return { path: rel, sha256: sha256(names.join("\n")) };
  } catch {
    return { path: rel, sha256: null };
  }
}

function repoRel(root: string, abs: string): string {
  const cleanRoot = path.resolve(root);
  const cleanAbs = path.resolve(abs);
  const rel = path.relative(cleanRoot, cleanAbs);
  if (rel.startsWith("..") || path.isAbsolute(rel)) {
    return toPosix(cleanAbs);
  }
  return toPosix(rel);
}

function codePointColumn(lineText: string, utf16Col: number): number {
  return [...lineText.slice(0, utf16Col)].length + 1;
}

function positionOf(sf: Node, pos: number): [number, number] {
  const lc = sf.getLineAndCharacterOfPosition(pos);
  const lineStart = sf.getPositionOfLineAndCharacter(lc.line, 0);
  const nl = sf.text.indexOf("\n", lineStart);
  const lineEnd = nl < 0 ? sf.text.length : nl;
  const lineText = sf.text.slice(lineStart, lineEnd);
  return [lc.line + 1, codePointColumn(lineText, lc.character)];
}

function rangeOf(sf: Node, node: Node, start?: number, end?: number): Range {
  const s = start ?? node.getStart();
  const e = end ?? node.end;
  return { start: positionOf(sf, s), end: positionOf(sf, e) };
}

function sourceText(sf: Node, node: Node): string {
  const raw = sf.text.slice(node.getStart(), node.end);
  const collapsed = raw.replace(/\s+/g, " ").trim();
  const cps = [...collapsed];
  return cps.length > 256 ? cps.slice(0, 256).join("") : collapsed;
}

function exprText(sf: Node, node: Node): { text: string; truncated?: true } {
  const raw = sf.text.slice(node.getStart(), node.end);
  const collapsed = raw.replace(/\s+/g, " ").trim();
  const cps = [...collapsed];
  if (cps.length > 256) {
    return { text: cps.slice(0, 256).join(""), truncated: true };
  }
  return { text: collapsed };
}

function kindName(node: Node): string {
  const rev = (K as any)[node.kind];
  return typeof rev === "string" ? rev : String(node.kind);
}

function unwrap(node: Node): Node {
  let n = node;
  for (;;) {
    if (n.kind === K.ParenthesizedExpression || n.kind === K.AsExpression || n.kind === K.SatisfiesExpression || n.kind === K.NonNullExpression || n.kind === K.TypeAssertionExpression) {
      n = n.expression;
    } else {
      return n;
    }
  }
}

function hasModifier(node: Node, kind: number): boolean {
  const mods = node.modifiers ?? [];
  return mods.some((m: Node) => m.kind === kind);
}

function isExported(node: Node): boolean {
  return hasModifier(node, K.ExportKeyword) || hasModifier(node, K.DefaultKeyword);
}

function isGenerated(text: string): boolean {
  const head = text.slice(0, text.indexOf("\n") > 0 ? text.indexOf("\n") : 512);
  return /^\/\/ Code generated .* DO NOT EDIT\.$/m.test(head.slice(0, 512));
}

interface ProgramWork {
  configPath: string | null;
  program: any;
  checker: any;
  members: string[];
  reads: { path: string; sha256: string | null }[];
}

function discoverConfigs(api: any, root: string): { configs: { path: string; fileNames: string[]; options: any; refs: string[] }[]; diags: DiagnosticRecord[] } {
  const diags: DiagnosticRecord[] = [];
  const rootConfig = path.join(root, "tsconfig.json");
  if (!fs.existsSync(rootConfig)) {
    return { configs: [], diags };
  }
  const order: string[] = [];
  const seen = new Set<string>();
  const visit = (cfg: string) => {
    const norm = path.resolve(cfg);
    if (seen.has(norm)) return;
    seen.add(norm);
    order.push(norm);
  };
  // Depth-first: root first, then references in declaration order (§6.6
  // says references are appended after the tsconfig). Collect all, then
  // expand references discovered while parsing.
  visit(rootConfig);
  const parsedByPath = new Map<string, any>();
  const queue = [path.resolve(rootConfig)];
  while (queue.length > 0) {
    const cfg = queue.shift()!;
    let parsed: any;
    try {
      parsed = api.parseConfigFile(cfg);
    } catch (e) {
      diags.push({ record: "diagnostic", id: "backbone/ts/tsconfig", detail: String((e as Error)?.message ?? e) });
      continue;
    }
    parsedByPath.set(cfg, parsed);
    const refs: any[] = parsed?.projectReferences ?? parsed?.raw?.references ?? [];
    for (const r of refs) {
      const refPath = typeof r === "string" ? r : r?.path;
      if (!refPath) continue;
      const refAbs = path.resolve(path.dirname(cfg), refPath);
      const refCfg = fs.existsSync(refAbs) && fs.statSync(refAbs).isDirectory() ? path.join(refAbs, "tsconfig.json") : refAbs;
      if (!seen.has(refCfg)) {
        seen.add(refCfg);
        order.push(refCfg);
        queue.push(refCfg);
      }
    }
    void visit;
  }
  const configs = order.map((cfg) => {
    const parsed = parsedByPath.get(cfg);
    return {
      path: cfg,
      fileNames: (parsed?.fileNames ?? []) as string[],
      options: parsed?.options ?? parsed?.compilerOptions ?? {},
      refs: [] as string[],
    };
  });
  return { configs, diags };
}

function createProgramWork(api: any, root: string, cfg: { path: string; fileNames: string[]; options: any } | null, members: string[], overlays?: Map<string, string>): ProgramWork {
  const roots = cfg && cfg.fileNames.length > 0 ? cfg.fileNames.map((f) => toPosix(path.resolve(f))) : members.map((m) => toPosix(path.join(root, m)));
  const options = cfg && cfg.options && typeof cfg.options === "object" && Object.keys(cfg.options).length > 0 ? cfg.options : FALLBACK_OPTIONS;
  let program: any;
  try {
    program = api.createProgram(roots, options);
  } catch {
    program = api.createProgram(roots, FALLBACK_OPTIONS);
  }
  const readsByPath = new Map<string, { path: string; sha256: string | null }>();
  const names: string[] = program.getSourceFileNames?.() ?? roots;
  for (const n of names) {
    const abs = path.resolve(String(n));
    const r = readOf(root, abs, overlays);
    readsByPath.set(r.path, r);
  }
  if (cfg) {
    const r = readOf(root, cfg.path, overlays);
    readsByPath.set(r.path, r);
  }
  for (const m of members) {
    const dir = path.join(root, path.dirname(m));
    const dr = dirReadOf(root, dir);
    readsByPath.set(dr.path, dr);
  }
  let checker: any = null;
  try {
    checker = program.getProject?.()?.checker ?? program.checker ?? null;
  } catch {
    checker = null;
  }
  return {
    configPath: cfg?.path ?? null,
    program,
    checker,
    members: [...members].sort(),
    reads: [...readsByPath.values()].sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0)),
  };
}

function sourceFileFor(program: any, root: string, rel: string): Node | undefined {
  const abs = toPosix(path.join(root, rel));
  const names: string[] = program.getSourceFileNames?.() ?? [];
  const found = names.find((n) => toPosix(path.resolve(String(n))) === toPosix(path.resolve(abs)));
  if (!found) return undefined;
  return program.getSourceFile(found);
}

function returnTypeName(checker: any, call: Node): string | undefined {
  if (!checker) return undefined;
  try {
    const t = checker.getTypeAtLocation?.(call);
    if (!t) return undefined;
    return typeNameOf(checker, t);
  } catch {
    return undefined;
  }
}

/** Renders a checker type as a bare tracked signature name. */
function typeNameOf(checker: any, t: any): string | undefined {
  try {
    const viaString = checker.typeToString?.(t);
    if (typeof viaString === "string" && viaString) {
      const lt = viaString.indexOf("<");
      const name = (lt >= 0 ? viaString.slice(0, lt) : viaString).trim();
      // Reject anonymous/structural renderings.
      if (/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(name)) return name;
    }
    const sym = typeof t.getSymbol === "function" ? t.getSymbol() : t.symbol;
    if (sym?.name) return sym.name;
    const alias = typeof t.getAliasSymbol === "function" ? t.getAliasSymbol() : t.aliasSymbol;
    if (alias?.name) return alias.name;
    const target = typeof t.getTarget === "function" ? t.getTarget() : t.target;
    const tsym = typeof target?.getSymbol === "function" ? target.getSymbol() : target?.symbol;
    return tsym?.name ?? undefined;
  } catch {
    return undefined;
  }
}

function trackedIndexFor(settings: TsSettings, checker: any, call: Node): number {
  const tracked = settings.trackedTypes ?? [];
  if (tracked.length === 0) return -1;
  const name = returnTypeName(checker, call);
  if (!name) return -1;
  return tracked.findIndex((t) => t.signature === name);
}

/** Line start offsets (UTF-16 units, as in sf.text) for text. */
function computeLineStarts(text: string): number[] {
  const starts = [0];
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "\n") starts.push(i + 1);
  }
  return starts;
}

/** UTF-16 length of the first n code points of s. */
function utf16PrefixLength(s: string, n: number): number {
  let units = 0;
  let count = 0;
  for (const ch of s) {
    if (count >= n) break;
    units += ch.codePointAt(0)! > 0xffff ? 2 : 1;
    count++;
  }
  return units;
}

/** Ancestor path of the deepest node containing offset. */
function pathAt(node: any, offset: number): any[] {
  if (!node || node.pos > offset || offset > node.end) return [];
  let kids: any[] = [];
  if (typeof node.getChildren === "function") {
    kids = node.getChildren();
  } else if (typeof node.forEachChild === "function") {
    node.forEachChild((c: any) => {
      kids.push(c);
    });
  }
  for (const c of kids) {
    const p = pathAt(c, offset);
    if (p.length > 0) return [node, ...p];
  }
  return [node];
}

/**
 * Resolves the tracked signature (§7.5) of the function at the
 * request position: its (inferred or declared) return type name,
 * rendered exactly as trackedIndexFor compares it. Programs are
 * built from disk; with an editor overlay the offset maps
 * approximately. Resolution failures come back in Error.
 */
export async function signatureAt(api: any, root: string, req: SignatureRequest): Promise<SignatureRecord> {
  const fail = (error: string): SignatureRecord => ({ error });
  const absPath = path.isAbsolute(req.path) ? path.resolve(req.path) : path.resolve(root, req.path);
  let program: any;
  try {
    program = api.createProgram([toPosix(absPath)], FALLBACK_OPTIONS);
  } catch (e) {
    return fail(`cannot create program: ${(e as Error)?.message ?? e}`);
  }
  const checker = program.getProject?.()?.checker ?? program.checker ?? null;
  if (!checker) return fail("typescript checker unavailable");
  const names: string[] = program.getSourceFileNames?.() ?? [];
  const found = names.find((n: string) => toPosix(path.resolve(String(n))) === toPosix(absPath));
  const sf = found ? program.getSourceFile(found) : undefined;
  if (!sf) return fail(`no TypeScript source file for ${req.path}`);
  const text: string = req.text ? req.text : sf.text;
  const starts = computeLineStarts(text);
  if (req.line < 1 || req.line > starts.length) return fail(`line ${req.line} is out of range`);
  const lineStart = starts[req.line - 1];
  const lineEnd = req.line < starts.length ? starts[req.line] : text.length;
  const lineText = text.slice(lineStart, lineEnd).replace(/\r?\n$/, "").replace(/\r$/, "");
  const offset = lineStart + utf16PrefixLength(lineText, Math.max(0, req.column - 1));
  const p = pathAt(sf, offset);
  let fn: any = undefined;
  for (let i = p.length - 1; i >= 0; i--) {
    if (p[i].kind === K.ConstructorDeclaration) {
      return fail("constructors have no return type to track");
    }
    if (FUNCTION_LIKE_KINDS.has(p[i].kind)) {
      fn = p[i];
      break;
    }
  }
  if (!fn) return fail("no function declaration at this position");
  const sig = checker.getSignatureFromDeclaration?.(fn);
  if (!sig) return fail("cannot resolve the signature of this function");
  const ret = checker.getReturnTypeOfSignature?.(sig);
  const name = ret ? typeNameOf(checker, ret) : undefined;
  if (!name) return fail("return type is not a named type");
  return { signature: name };
}

function isJSXExpr(node: Node): boolean {
  const n = unwrap(node);
  return n.kind === K.JsxElement || n.kind === K.JsxFragment || n.kind === K.JsxSelfClosingElement;
}

function returnsJSX(fn: Node): boolean {
  const body = fn.body;
  if (!body) return false;
  if (body.kind !== K.Block) return isJSXExpr(body);
  let found = false;
  const visit = (n: Node) => {
    if (found) return;
    if (n !== body && (n.kind === K.FunctionDeclaration || n.kind === K.ArrowFunction || n.kind === K.FunctionExpression)) return;
    if (n.kind === K.ReturnStatement && n.expression) {
      const e = unwrap(n.expression);
      if (isJSXExpr(e)) found = true;
      else if (e.kind === K.ConditionalExpression && (isJSXExpr(e.whenTrue) || isJSXExpr(e.whenFalse))) found = true;
      else if ((e.kind === K.BinaryExpression) && (isJSXExpr(e.left) || isJSXExpr(e.right))) found = true;
    }
    n.forEachChild?.(visit);
  };
  visit(body);
  return found;
}

function bindingNames(nameNode: Node, out: { name: string; node: Node }[]): void {
  if (!nameNode) return;
  if (nameNode.kind === K.Identifier) {
    out.push({ name: nameNode.text, node: nameNode });
    return;
  }
  const elements = nameNode.elements ?? [];
  for (const el of elements) {
    if (el.kind === K.OmittedExpression) continue;
    const target = el.name ?? el;
    const inner: { name: string; node: Node }[] = [];
    bindingNames(target, inner);
    for (const b of inner) out.push({ name: b.name, node: b.node === target ? el : b.node });
  }
}

function collectNameNodes(node: Node, into: Set<Node>): void {
  // Only the declaration's own name identifier is not an occurrence
  // (§10.4) — other identifier children (e.g. a bare-identifier
  // initializer) are value positions and must be visited.
  const namedKinds = [
    K.FunctionDeclaration, K.ClassDeclaration, K.InterfaceDeclaration,
    K.TypeAliasDeclaration, K.EnumDeclaration, K.VariableDeclaration,
    K.Parameter, K.MethodDeclaration, K.PropertyDeclaration,
    K.GetAccessor, K.SetAccessor, K.ModuleDeclaration, K.EnumMember,
    K.ImportClause, K.ImportSpecifier, K.NamespaceImport,
    K.ExportSpecifier, K.ImportEqualsDeclaration,
    K.MethodSignature, K.PropertySignature,
  ];
  if (namedKinds.includes(node.kind) && node.name?.kind === K.Identifier) {
    into.add(node.name);
  }
  node.forEachChild?.((c: Node) => collectNameNodes(c, into));
  // Destructuring bound identifiers are declaration names too.
  if (node.kind === K.VariableDeclaration && node.name && node.name.kind !== K.Identifier) {
    const walk = (n: Node) => {
      if (n.kind === K.Identifier) into.add(n);
      n.forEachChild?.(walk);
    };
    walk(node.name);
  }
}

interface FilePass1 {
  decls: DeclWork[];
  imports: any[];
  unsupported: { kind: string; range: Range }[];
  exportedNames: Set<string>;
}

function classifyBinding(init: Node | undefined, checker: any, settings: TsSettings): { primitive: string; trackedIndex: number; trackedCall?: Node } {
  if (!init) return { primitive: "var", trackedIndex: -1 };
  const v = unwrap(init);
  if (v.kind === K.CallExpression) {
    const idx = trackedIndexFor(settings, checker, v);
    if (idx >= 0) return { primitive: "node", trackedIndex: idx, trackedCall: v };
  }
  if (v.kind === K.ArrowFunction || v.kind === K.FunctionExpression) return { primitive: "function", trackedIndex: -1 };
  if (v.kind === K.ClassExpression) return { primitive: "class", trackedIndex: -1 };
  return { primitive: "var", trackedIndex: -1 };
}

// §8.2 key escaping: source keys starting with $ gain one more $.
function storedKey(key: string): string {
  return key.startsWith("$") ? "$" + key : key;
}

function memberKey(prop: Node): string | undefined {
  const n = prop.name;
  if (!n) return undefined;
  if (n.kind === K.ComputedPropertyName) return undefined;
  if (n.kind === K.Identifier) return n.text;
  if (n.kind === K.StringLiteral) return n.text;
  if (n.kind === K.NumericLiteral) return String(Number(n.text));
  return undefined;
}

function isFunctionValuedProp(prop: Node): boolean {
  if (prop.kind === K.MethodDeclaration || prop.kind === K.GetAccessor || prop.kind === K.SetAccessor) return true;
  if (prop.kind === K.PropertyAssignment) {
    const v = unwrap(prop.initializer);
    return v.kind === K.ArrowFunction || v.kind === K.FunctionExpression;
  }
  return false;
}

function pass1File(fw: FileWork, settings: TsSettings, isDts: boolean, root: string): FilePass1 {
  const sf = fw.sf;
  const decls: DeclWork[] = [];
  const imports: any[] = [];
  const unsupported: { kind: string; range: Range }[] = [];
  const exportedNames = new Set<string>();
  let statementOrdinal = 0;
  const prevByName = new Map<string, DeclWork>();
  const fnGroups = new Map<string, DeclWork>();

  const push = (d: Omit<DeclWork, "id">) => {
    // §9.1: names are unique within a file across all categories
    // (declaration merging, getter/setter pairs); the k-th equal
    // name gets @k. Function overloads merge before push.
    let name = d.name;
    const key = name;
    const prev = prevByName.get(key);
    if (prev) {
      const count = (prevByName.get(key + "#count") as any) ?? 2;
      prevByName.set(key + "#count", count + 1);
      name = `${name}@${count}`;
    }
    prevByName.set(key, d as DeclWork);
    const work: DeclWork = { ...d, name, id: `decl:${fw.rel}#${name}` };
    decls.push(work);
    return work;
  };

  // §11.8 import resolution: repo path, outside: path, or the
  // external package name for paths below node_modules (a linked
  // workspace package resolves to its real repo path instead).
  const resolveImport = (specNode: Node | undefined, spec: string): { resolved?: string; external?: string } => {
    let rf: string | undefined;
    try {
      const rm = fw.program.getResolvedModuleFromModuleSpecifier?.(specNode) ?? fw.program.getResolvedModule?.(fw.abs, spec, 99);
      rf = rm?.resolvedFileName ?? rm?.resolved?.resolvedFileName;
    } catch { /* unresolved */ }
    if (!rf) return {};
    const absPosix = toPosix(path.resolve(String(rf)));
    const nm = absPosix.lastIndexOf("/node_modules/");
    if (nm >= 0) {
      try {
        const real = toPosix(fs.realpathSync(absPosix));
        if (!real.includes("/node_modules/")) {
          const rel = repoRel(root, real);
          if (!rel.startsWith("/") && !/^[A-Za-z]:/.test(rel)) return { resolved: rel };
          return { resolved: "outside:" + toPosix(path.relative(path.resolve(root), real)) };
        }
      } catch { /* fall through to external */ }
      const segs = absPosix.slice(nm + "/node_modules/".length).split("/");
      const name = segs[0].startsWith("@") && segs[1] ? `${segs[0]}/${segs[1]}` : segs[0];
      return { external: name };
    }
    const rel = repoRel(root, absPosix);
    if (rel.startsWith("/") || /^[A-Za-z]:/.test(rel)) {
      return { resolved: "outside:" + toPosix(path.relative(path.resolve(root), absPosix)) };
    }
    return { resolved: rel };
  };

  const packageNameOf = (spec: string): string => {
    const segs = spec.split("/");
    return spec.startsWith("@") && segs[1] ? `${segs[0]}/${segs[1]}` : segs[0];
  };

  const isBareSpecifier = (spec: string): boolean =>
    !spec.startsWith(".") && !spec.startsWith("/") && !/^[A-Za-z]:[\\/]/.test(spec);

  const finishImport = (imp: any, specNode: Node | undefined, spec: string) => {
    const r = resolveImport(specNode, spec);
    if (r.resolved) imp.resolved = r.resolved;
    else if (r.external) imp.external = r.external;
    else if (isBareSpecifier(spec)) {
      imp.external = packageNameOf(spec);
      imp.unresolved = true;
    } else {
      imp.unresolved = true;
    }
    return imp;
  };

  const stmts: Node[] = sf.statements ?? [];
  let inDirectives = true;
  for (const st of stmts) {
    const exported = isExported(st);
    const stRange = rangeOf(sf, st);
    if (inDirectives && st.kind === K.ExpressionStatement && unwrap(st.expression).kind === K.StringLiteral) {
      const text = unwrap(st.expression).text;
      if (!isDts) push({ node: st, sf, rel: fw.rel, name: `directive:${text}`, primitive: "directive", exported: false, range: stRange, trackedIndex: -1 });
      continue;
    }
    inDirectives = false;
    switch (st.kind) {
      case K.ImportDeclaration: {
        const spec = st.moduleSpecifier?.text ?? "";
        if (!isDts || true) {
          push({ node: st, sf, rel: fw.rel, name: `import:${spec}`, primitive: "import", exported: false, range: stRange, trackedIndex: -1 });
        }
        const imp: any = { range: stRange, specifier: spec };
        if (st.importClause?.isTypeOnly || st.attributes?.some?.((a: Node) => a.name?.text === "type")) imp.typeOnly = true;
        imports.push(finishImport(imp, st.moduleSpecifier, spec));
        break;
      }
      case K.ImportEqualsDeclaration: {
        const rhs = st.moduleReference;
        const isRequire = rhs?.kind === K.ExternalModuleReference;
        const spec = isRequire ? (rhs.expression?.text ?? "") : sourceText(sf, rhs ?? st);
        push({ node: st, sf, rel: fw.rel, name: `import:${spec}`, primitive: "import", exported: false, range: stRange, trackedIndex: -1 });
        // §11.8: import x = require() is an import; import x = A.B is not.
        if (isRequire) {
          imports.push(finishImport({ range: stRange, specifier: spec }, rhs.expression, spec));
        }
        break;
      }
      case K.ExportDeclaration: {
        if (st.moduleSpecifier) {
          const spec = st.moduleSpecifier.text ?? "";
          push({ node: st, sf, rel: fw.rel, name: `reexport:${spec}`, primitive: "reexport", exported: false, range: stRange, trackedIndex: -1 });
          const imp: any = { range: stRange, specifier: spec, reexport: true };
          if (st.isTypeOnly || st.exportClause?.isTypeOnly) imp.typeOnly = true;
          imports.push(finishImport(imp, st.moduleSpecifier, spec));
        } else {
          const clause = st.exportClause;
          const elements = clause?.elements ?? [];
          for (const el of elements) {
            exportedNames.add((el.name ?? el.propertyName)?.text ?? el.text);
          }
        }
        break;
      }
      case K.ExportAssignment: {
        if (st.isExportEquals) {
          // §9.2/§7.3: export = e is the export= const declaration.
          push({ node: st, sf, rel: fw.rel, name: "export=", primitive: "const", exported: true, range: stRange, trackedIndex: -1, init: st.expression });
        } else {
          // Anonymous export default: name default (§9.2), category
          // by value (§7.3/§8.4: a constructor call is a node).
          const cls = classifyBinding(st.expression, fw.checker, settings);
          push({
            node: st, sf, rel: fw.rel, name: "default",
            primitive: cls.primitive === "var" ? "const" : cls.primitive,
            exported: true, range: stRange,
            trackedIndex: cls.trackedIndex, trackedCall: cls.trackedCall,
            init: st.expression,
          });
        }
        break;
      }
      case K.FunctionDeclaration: {
        if (isDts && !st.body) {
          // ambient signatures still yield declarations; handled below
        }
        const name = st.name?.text ?? "default";
        const existing = fnGroups.get(name);
        if (existing && !st.body) {
          break; // overload signature before implementation: merged later
        }
        if (existing) {
          existing.range = { start: existing.range.start, end: stRange.end };
          existing.node = st;
          break;
        }
        const work = push({
          node: st, sf, rel: fw.rel, name, primitive: "function", exported,
          range: stRange, trackedIndex: -1,
          component: /^[A-Z]/.test(name) && returnsJSX(st) ? true : undefined,
        });
        fnGroups.set(name, work);
        break;
      }
      case K.ClassDeclaration: {
        if (isDts) break;
        const name = st.name?.text ?? "default";
        push({ node: st, sf, rel: fw.rel, name, primitive: "class", exported, range: stRange, trackedIndex: -1 });
        break;
      }
      case K.InterfaceDeclaration:
      case K.TypeAliasDeclaration: {
        const name = st.name?.text ?? "default";
        push({ node: st, sf, rel: fw.rel, name, primitive: "type", exported, range: stRange, trackedIndex: -1 });
        break;
      }
      case K.EnumDeclaration: {
        if (isDts) break;
        push({ node: st, sf, rel: fw.rel, name: st.name?.text ?? "default", primitive: "enum", exported, range: stRange, trackedIndex: -1 });
        break;
      }
      case K.ModuleDeclaration: {
        const isAmbient = hasModifier(st, K.DeclareKeyword);
        let name: string;
        let prim = "const";
        if (st.name?.kind === K.StringLiteral) {
          name = `module:${st.name.text}`;
          prim = "type";
        } else {
          const parts: string[] = [];
          let cur: Node = st;
          while (cur.kind === K.ModuleDeclaration) {
            parts.push(cur.name?.text ?? "");
            cur = cur.body;
          }
          name = parts.join(".");
          // Namespace containing only types is a type (§7.3).
          prim = "type";
          const scan = (n: Node) => {
            n.forEachChild?.((c: Node) => {
              if (c.kind === K.VariableStatement || c.kind === K.FunctionDeclaration || c.kind === K.ClassDeclaration || c.kind === K.EnumDeclaration) prim = "const";
              scan(c);
            });
          };
          scan(st);
        }
        if (isAmbient && name === "global") prim = "type";
        push({ node: st, sf, rel: fw.rel, name: name || "global", primitive: isDts && prim !== "type" ? "type" : prim, exported, range: stRange, trackedIndex: -1 });
        break;
      }
      case K.VariableStatement: {
        if (isDts) break;
        const isConst = (st.declarationList.flags & 2) !== 0; // NodeFlags.Const
        const declarators = st.declarationList.declarations ?? [];
        for (const decl of declarators) {
          const cls = classifyBinding(decl.initializer, fw.checker, settings);
          const primitive = cls.primitive === "var" ? (isConst ? "const" : "var") : cls.primitive;
          const names: { name: string; node: Node }[] = [];
          bindingNames(decl.name, names);
          const destructured = decl.name?.kind !== K.Identifier;
          for (const b of names) {
            const isFirst = names.length === 1 && b.node === decl.name;
            const range = isFirst ? rangeOf(sf, decl) : rangeOf(sf, b.node.kind === K.Identifier && decl.name.kind !== K.Identifier ? b.node.parent ?? b.node : b.node);
            const work = push({
              node: decl, sf, rel: fw.rel, name: b.name,
              primitive: destructured ? (isConst ? "const" : "var") : primitive,
              exported,
              range: names.length === 1 && declarators.length === 1 ? stRange : range,
              trackedIndex: destructured ? -1 : cls.trackedIndex,
              trackedCall: destructured ? undefined : cls.trackedCall,
              init: decl.initializer,
            });
            // R7 members of a top-level object literal container.
            if (!destructured && cls.trackedIndex < 0 && decl.initializer) {
              const v = unwrap(decl.initializer);
              if (v.kind === K.ObjectLiteralExpression) {
                for (const prop of v.properties ?? []) {
                  if (prop.kind === K.SpreadAssignment) continue;
                  const key = memberKey(prop);
                  if (!key || !isFunctionValuedProp(prop)) continue;
                  push({
                    node: prop, sf, rel: fw.rel, name: `${b.name}.${key}`,
                    primitive: "function", exported, range: rangeOf(sf, prop),
                    member: true, container: work.id, trackedIndex: -1,
                  });
                }
              }
            }
          }
        }
        break;
      }
      default: {
        if (isDts) break;
        // export default <expression> is a const declaration (§7.3);
        // anything else is a statement declaration.
        const isDefaultExport = exported && hasModifier(st, K.DefaultKeyword);
        statementOrdinal++;
        if (isDefaultExport && (st.kind === K.ExpressionStatement || st.kind === K.ArrowFunction || st.kind === K.ClassExpression)) {
          push({ node: st, sf, rel: fw.rel, name: "default", primitive: "const", exported: true, range: stRange, trackedIndex: -1 });
        } else {
          push({ node: st, sf, rel: fw.rel, name: `statement:${statementOrdinal}`, primitive: "statement", exported: false, range: stRange, trackedIndex: -1 });
          unsupported.push({ kind: "statement", range: stRange });
        }
      }
    }
  }
  for (const d of decls) {
    if (d.name && exportedNames.has(d.name)) d.exported = true;
  }
  return { decls, imports, unsupported, exportedNames };
}

interface HarvestCtx {
  root: string;
  settings: TsSettings;
  // `${rel}|${startOffset}` -> declaration id (all scope files)
  declByPos: Map<string, string>;
  // declaration id -> work (for const inlining)
  declById: Map<string, DeclWork>;
  files: Map<string, FileWork>;
}

function symbolDeclId(ctx: HarvestCtx, fw: FileWork, node: Node): string | undefined {
  const checker = fw.checker;
  if (!checker) return undefined;
  let sym: any;
  try {
    sym = checker.getSymbolAtLocation?.(node);
  } catch {
    return undefined;
  }
  const candidates: any[] = [];
  if (sym) candidates.push(sym);
  try {
    const aliased = checker.getAliasedSymbol?.(sym);
    if (aliased && aliased !== sym) candidates.push(aliased);
  } catch { /* ignore */ }
  for (const c of candidates) {
    for (const rawDecl of c?.declarations ?? []) {
      try {
        // Checker declarations may be NodeHandles; resolve to the AST node.
        const d = typeof rawDecl.resolve === "function" ? (rawDecl.resolve() ?? rawDecl) : rawDecl;
        // A module symbol's SourceFile declaration starts at offset
        // 0 and would collide with the file's first declaration.
        // Import/export binding nodes are never the target: module
        // bindings resolve through the aliased candidate only (§10.4).
        if (
          d.kind === K.SourceFile ||
          d.kind === K.ImportSpecifier || d.kind === K.ImportClause ||
          d.kind === K.NamespaceImport || d.kind === K.ExportSpecifier ||
          d.kind === K.ImportEqualsDeclaration
        ) continue;
        const dsf = d.getSourceFile?.();
        if (!dsf) continue;
        const rel = repoRel(ctx.root, String(dsf.fileName));
        if (rel.startsWith("/") || rel.includes(":")) continue;
        const id = ctx.declByPos.get(`${rel}|${d.getStart()}`);
        if (id) return id;
        // §10.4 rule 2: a plain identifier (not a property name)
        // resolving to a member declared nested inside a top-level
        // declaration or member (no function body between) targets
        // the enclosing decl.
        const isPropertyName =
          node.parent?.kind === K.PropertyAccessExpression && node.parent.name === node;
        const climbed = isPropertyName ? undefined : climbToTopDecl(ctx, rel, d);
        if (climbed) return climbed;
      } catch { /* try next */ }
    }
  }
  return undefined;
}

// climbToTopDecl walks from a nested declaration node to the
// innermost registered top-level declaration containing it,
// stopping at any function boundary (§10.4 rule 2).
function climbToTopDecl(ctx: HarvestCtx, rel: string, d: Node): string | undefined {
  const FUNCTION_LIKE = new Set<number>([
    K.FunctionDeclaration, K.FunctionExpression, K.ArrowFunction,
    K.MethodDeclaration, K.ConstructorDeclaration,
    K.GetAccessor, K.SetAccessor,
  ]);
  let cur: Node | undefined = d.parent;
  while (cur && cur.kind !== K.SourceFile) {
    if (FUNCTION_LIKE.has(cur.kind)) return undefined;
    const id = ctx.declByPos.get(`${rel}|${cur.getStart()}`);
    if (id) return id;
    cur = cur.parent;
  }
  return undefined;
}

function exprObj(sf: Node, node: Node, kind: string, ref?: string): any {
  const { text, truncated } = exprText(sf, node);
  const o: any = { $expr: kind, range: rangeOf(sf, node), text };
  if (truncated) o.truncated = true;
  if (ref) o.ref = ref;
  return o;
}

function extractProps(ctx: HarvestCtx, fw: FileWork, node: Node, depth: number, seen: Set<string>): any {
  const sf = fw.sf;
  const n = unwrap(node);
  switch (n.kind) {
    case K.StringLiteral:
    case K.NoSubstitutionTemplateLiteral:
      return n.text;
    case K.NumericLiteral:
      return Number(n.text.replace(/_/g, ""));
    case K.BigIntLiteral:
      return exprObj(sf, n, "bigint");
    case K.TrueKeyword:
      return true;
    case K.FalseKeyword:
      return false;
    case K.NullKeyword:
      return null;
    case K.PrefixUnaryExpression: {
      // §8.2: unary minus on a numeric literal is plain; anything
      // else (including minus on a reference) is not.
      const op = n.operator;
      const operand = unwrap(n.operand);
      if (op === K.MinusToken || op === SyntaxKindMinus) {
        if (operand.kind === K.NumericLiteral) return -Number(operand.text.replace(/_/g, ""));
        if (operand.kind === K.BigIntLiteral) return exprObj(sf, n, "bigint");
      }
      return exprObj(sf, n, "other");
    }
    case K.TemplateExpression:
      return exprObj(sf, n, "template");
    case K.RegularExpressionLiteral:
      return exprObj(sf, n, "regex");
    case K.JsxElement:
    case K.JsxSelfClosingElement:
    case K.JsxFragment:
      return exprObj(sf, n, "jsx");
    case K.ObjectLiteralExpression: {
      const out: Record<string, any> = {};
      const pushDynamic = (e: any) => {
        out["$dynamic"] = [...(out["$dynamic"] ?? []), e];
      };
      for (const prop of n.properties ?? []) {
        if (prop.kind === K.SpreadAssignment) {
          const v = extractProps(ctx, fw, prop.expression, depth, seen);
          if (v && typeof v === "object" && !Array.isArray(v) && !("$expr" in v)) Object.assign(out, v);
          else pushDynamic(exprObj(sf, prop.expression, "other"));
          continue;
        }
        if (prop.kind === K.MethodDeclaration || prop.kind === K.GetAccessor || prop.kind === K.SetAccessor) {
          const key = memberKey(prop);
          if (key) out[storedKey(key)] = exprObj(sf, prop, "function");
          continue;
        }
        if (prop.kind === K.ShorthandPropertyAssignment) {
          out[storedKey(prop.name.text)] = extractProps(ctx, fw, prop.name, depth, seen);
          continue;
        }
        if (prop.kind === K.PropertyAssignment) {
          const key = memberKey(prop);
          if (!key) {
            pushDynamic(exprObj(sf, prop, "other"));
            continue;
          }
          out[storedKey(key)] = extractProps(ctx, fw, prop.initializer, depth, seen);
        }
      }
      return out;
    }
    case K.ArrayLiteralExpression: {
      const out: any[] = [];
      for (const el of n.elements ?? []) {
        if (el.kind === K.SpreadElement) {
          const v = extractProps(ctx, fw, el.expression, depth, seen);
          if (Array.isArray(v)) out.push(...v);
          else out.push(exprObj(sf, el.expression, "other"));
          continue;
        }
        if (el.kind === K.OmittedExpression) {
          out.push(exprObj(sf, el, "undefined"));
          continue;
        }
        out.push(extractProps(ctx, fw, el, depth, seen));
      }
      return out;
    }
    case K.ArrowFunction:
    case K.FunctionExpression:
      return exprObj(sf, n, "function");
    case K.ClassExpression:
      return exprObj(sf, n, "class");
    case K.CallExpression: {
      const idx = trackedIndexFor(ctx.settings, fw.checker, n);
      if (idx >= 0) {
        // §6.5 adapter form: the kernel materializes the nested
        // node from constructor+props and drops both (§8.4).
        const o: any = exprObj(sf, n, "node");
        o.constructor = { list: "trackedTypes", index: idx };
        const arg = n.arguments?.[0];
        if (arg) o.props = extractProps(ctx, fw, arg, depth, seen);
        return o;
      }
      const callee = n.expression?.kind === K.Identifier ? symbolDeclId(ctx, fw, n.expression) : undefined;
      return exprObj(sf, n, "call", callee);
    }
    case K.NewExpression: {
      const callee = n.expression?.kind === K.Identifier ? symbolDeclId(ctx, fw, n.expression) : undefined;
      return exprObj(sf, n, "new", callee);
    }
    case K.TaggedTemplateExpression: {
      const callee = n.tag?.kind === K.Identifier ? symbolDeclId(ctx, fw, n.tag) : undefined;
      return exprObj(sf, n, "call", callee);
    }
    case K.Identifier: {
      if (n.text === "undefined") return exprObj(sf, n, "undefined");
      // Constant inlining (§8.2): resolve to a const declaration whose
      // initializer extracts to plain data.
      if (depth < 32) {
        const id = symbolDeclId(ctx, fw, n);
        const target = id ? ctx.declById.get(id) : undefined;
        if (target?.init && !seen.has(id!)) {
          seen.add(id!);
          const tf = ctx.files.get(target.rel);
          if (tf) {
            const v = extractProps(ctx, tf, target.init, depth + 1, seen);
            seen.delete(id!);
            if (!(v && typeof v === "object" && "$expr" in v)) return v;
          } else {
            seen.delete(id!);
          }
        }
        if (id) return exprObj(sf, n, "ref", id);
      }
      return exprObj(sf, n, "other");
    }
    case K.PropertyAccessExpression: {
      const id = symbolDeclId(ctx, fw, n.name);
      return exprObj(sf, n, id ? "ref" : "other", id);
    }
    default:
      return exprObj(sf, n, "other");
  }
}

const SyntaxKindMinus = 22; // MinusToken numeric fallback if ast enum lacks member access above

interface RefCtx {
  from: string;
  nested: any[] | null; // props path of innermost enclosing nested tracked call
  propsPath: any[] | null; // accumulated path inside a tracked decl's props (null = outside)
  frozen: boolean; // inside a function body within props: path no longer extends
}

// Type-position subtrees carry no occurrences (§10.4). Populated by
// loadTypescript once the SyntaxKind enum is available.
const TYPE_KINDS = new Set<number>();
const FUNCTION_LIKE_KINDS = new Set<number>();

function collectRefs(ctx: HarvestCtx, fw: FileWork, nameNodes: Set<Node>, decls: DeclWork[]): AdapterReference[] {
  const sf = fw.sf;
  const refs: AdapterReference[] = [];
  let nextChain = 0;
  const declWorkByNode = new Map<Node, DeclWork>();
  for (const d of decls) declWorkByNode.set(d.node, d);

  const record = (node: Node, via: "call" | "reference", chain: number, index: number, rctx: RefCtx) => {
    if (!rctx.from) return;
    const target = symbolDeclId(ctx, fw, node);
    if (!target) return;
    refs.push({
      from: rctx.from,
      fromNested: rctx.nested && rctx.nested.length > 0 ? [...rctx.nested] : null,
      to: target,
      range: rangeOf(sf, node), via, chain, index,
    });
  };

  const visitCalleeChain = (expr: Node, via: "call" | "reference", rctx: RefCtx) => {
    const segments: Node[] = [];
    let cur = expr;
    while (cur && cur.kind === K.PropertyAccessExpression) {
      segments.unshift(cur.name);
      cur = cur.expression;
    }
    if (cur && cur.kind === K.Identifier) {
      segments.unshift(cur);
      const chain = nextChain++;
      segments.forEach((s, i) => record(s, via, chain, i, rctx));
      return;
    }
    // Base is a call/member/index expression: visit it normally.
    if (cur) visit(cur, rctx);
    if (segments.length > 0) {
      const chain = nextChain++;
      segments.forEach((s, i) => record(s, via, chain, i, rctx));
    }
  };

  const visitDecoratorExpr = (expr: Node, rctx: RefCtx) => {
    if (!expr) return;
    if (expr.kind === K.CallExpression) {
      visitCalleeChain(expr.expression, "call", rctx);
      for (const a of expr.arguments ?? []) visit(a, rctx);
    } else if (expr.kind === K.PropertyAccessExpression || expr.kind === K.Identifier) {
      visitCalleeChain(expr, "call", rctx);
    } else {
      visit(expr, rctx);
    }
  };

  const visitDecorators = (node: Node, rctx: RefCtx) => {
    const mods = [...(node.modifiers ?? []), ...(((node as any).decorators ?? []) as Node[])];
    for (const m of mods) {
      if (m.kind === K.Decorator) visitDecoratorExpr(m.expression, rctx);
    }
  };

  const visit = (node: Node, rctx: RefCtx): void => {
    if (!node || nameNodes.has(node) || TYPE_KINDS.has(node.kind)) return;
    if (node.kind === K.ExpressionWithTypeArguments) return; // heritage handled at the clause
    const dw = declWorkByNode.get(node);
    if (dw) {
      const cur: RefCtx = { from: dw.name, nested: null, propsPath: null, frozen: false };
      visitDecorators(node, cur);
      if (dw.trackedCall) {
        // Occurrences in a tracked decl's props region (§10.3):
        // the defining callee itself is not an occurrence (§10.4).
        visit(dw.trackedCall, { ...cur, propsPath: [] });
      } else {
        visitInner(node, cur);
      }
      return;
    }
    visitDecorators(node, rctx);
    visitInner(node, rctx);
  };

  const visitJsxTag = (tag: Node, rctx: RefCtx) => {
    if (!tag) return;
    if (tag.kind === K.Identifier) {
      record(tag, "call", nextChain++, 0, rctx);
    } else if (tag.kind === K.PropertyAccessExpression) {
      visitCalleeChain(tag, "call", rctx);
    }
  };

  const visitInner = (node: Node, rctx: RefCtx): void => {
    switch (node.kind) {
      case K.CallExpression:
      case K.NewExpression: {
        if (node.kind === K.CallExpression && trackedIndexFor(ctx.settings, fw.checker, node) >= 0) {
          const inner: RefCtx = { ...rctx };
          if (rctx.propsPath && !rctx.frozen && rctx.propsPath.length > 0) {
            inner.nested = [...rctx.propsPath];
          }
          for (const a of node.arguments ?? []) visit(a, inner);
          return;
        }
        visitCalleeChain(node.expression, "call", rctx);
        for (const a of node.arguments ?? []) visit(a, rctx);
        return;
      }
      case K.TaggedTemplateExpression: {
        visitCalleeChain(node.tag, "call", rctx);
        visit(node.template, rctx);
        return;
      }
      case K.PropertyAccessExpression: {
        visitCalleeChain(node, "reference", rctx);
        return;
      }
      case K.Identifier: {
        record(node, "reference", nextChain++, 0, rctx);
        return;
      }
      case K.ObjectLiteralExpression: {
        for (const prop of node.properties ?? []) {
          if (prop.kind === K.PropertyAssignment) {
            let child = rctx;
            if (rctx.propsPath && !rctx.frozen) {
              const key = memberKey(prop);
              child = key
                ? { ...rctx, propsPath: [...rctx.propsPath, storedKey(key)] }
                : { ...rctx, frozen: true };
            }
            if (prop.name?.kind === K.ComputedPropertyName) visit(prop.name.expression, child);
            visit(prop.initializer, child);
          } else if (prop.kind === K.ShorthandPropertyAssignment) {
            record(prop.name, "reference", nextChain++, 0, rctx);
            if (prop.objectAssignmentInitializer) visit(prop.objectAssignmentInitializer, { ...rctx, frozen: true });
          } else if (prop.kind === K.SpreadAssignment) {
            visit(prop.expression, { ...rctx, frozen: true });
          } else {
            visit(prop, rctx);
          }
        }
        return;
      }
      case K.ArrayLiteralExpression: {
        (node.elements ?? []).forEach((el: Node, i: number) => {
          if (el.kind === K.SpreadElement) {
            visit(el.expression, { ...rctx, frozen: true });
          } else if (el.kind === K.OmittedExpression) {
            // Array hole: no occurrence.
          } else {
            const child = rctx.propsPath && !rctx.frozen
              ? { ...rctx, propsPath: [...rctx.propsPath, i] }
              : rctx;
            visit(el, child);
          }
        });
        return;
      }
      case K.JsxSelfClosingElement: {
        visitJsxTag(node.tagName, rctx);
        for (const a of node.attributes?.properties ?? []) visit(a, rctx);
        return;
      }
      case K.JsxElement: {
        visitJsxTag(node.openingElement?.tagName, rctx);
        for (const a of node.openingElement?.attributes?.properties ?? []) visit(a, rctx);
        for (const c of node.children ?? []) visit(c, rctx);
        return;
      }
      case K.JsxFragment: {
        for (const c of node.children ?? []) visit(c, rctx);
        return;
      }
      case K.ImportDeclaration:
      case K.ExportDeclaration:
      case K.ImportEqualsDeclaration:
        return;
      default: {
        if (FUNCTION_LIKE_KINDS.has(node.kind)) {
          // Function body: the nested path is kept, not extended (§10.3).
          node.forEachChild?.((c: Node) => {
            if (c.kind !== K.Decorator) visit(c, { ...rctx, frozen: true });
          });
          return;
        }
        // Heritage clauses: extends is a value position, implements is not (§10.4).
        for (const h of (node as any).heritageClauses ?? []) {
          if (h.token === K.ImplementsKeyword) continue;
          for (const t of h.types ?? []) visit(t.expression, rctx);
        }
        node.forEachChild?.((c: Node) => {
          if (c.kind !== K.Decorator && c.kind !== K.HeritageClause) visit(c, rctx);
        });
      }
    }
  };

  const rootCtx: RefCtx = { from: "", nested: null, propsPath: null, frozen: false };
  for (const st of sf.statements ?? []) visit(st, rootCtx);

  // Sort by range.start, renumber chains 0-based by first occurrence.
  const startKey = (r: AdapterReference) => r.range.start[0] * 1e9 + r.range.start[1];
  refs.sort((a, b) => startKey(a) - startKey(b) || a.chain - b.chain || a.index - b.index);
  const remap = new Map<number, number>();
  for (const r of refs) {
    if (!remap.has(r.chain)) remap.set(r.chain, remap.size);
    r.chain = remap.get(r.chain)!;
  }
  return refs;
}

function syntacticDiagnostics(fw: FileWork, rel: string): DiagnosticRecord[] {
  const out: DiagnosticRecord[] = [];
  let diags: any[] = [];
  try {
    diags = fw.program.getSyntacticDiagnostics?.(fw.abs) ?? fw.program.getSyntacticDiagnostics?.(fw.sf) ?? [];
  } catch {
    diags = [];
  }
  for (const d of diags ?? []) {
    const code = d.code ?? "";
    const rec: DiagnosticRecord = { record: "diagnostic", id: code ? `backbone/ts/ts${code}` : "backbone/ts/ts1005", path: rel, syntax: true };
    if (d.start !== undefined && d.length !== undefined) {
      rec.range = rangeOf(fw.sf, fw.sf, d.start, d.start + d.length);
    }
    rec.detail = typeof d.messageText === "string" ? d.messageText : d.messageText?.messageText ?? "";
    out.push(rec);
  }
  return out;
}

export async function harvest(req: HarvestRequest): Promise<HarvestRecord[]> {
  await loadTypescript();
  const root = req.repoRoot;
  const settings: TsSettings = (req.settings as TsSettings) ?? {};
  const emitSet = new Set(req.emit ?? []);
  const overlays = new Map<string, string>();
  for (const ov of req.overlays ?? []) {
    overlays.set(toPosix(path.resolve(root, ov.path)), ov.text);
  }

  const api = new tsApiCtor({ cwd: root });
  const { configs, diags: configDiags } = discoverConfigs(api, root);

  // Assign scope files to first program containing them (§6.6).
  const claimed = new Map<string, number>();
  const assignments: string[][] = configs.map(() => []);
  configs.forEach((cfg, i) => {
    const names = new Set(cfg.fileNames.map((f) => repoRel(root, f)));
    for (const rel of req.scope) {
      if (!claimed.has(rel) && names.has(rel)) {
        claimed.set(rel, i);
        assignments[i].push(rel);
      }
    }
  });
  const fallbackMembers = req.scope.filter((r) => !claimed.has(r));

  const programs: ProgramWork[] = [];
  configs.forEach((cfg, i) => {
    if (assignments[i].length === 0) return;
    programs.push(createProgramWork(api, root, cfg, assignments[i], overlays));
  });
  if (fallbackMembers.length > 0) {
    programs.push(createProgramWork(api, root, null, fallbackMembers, overlays));
  }
  // Leases for overlay SourceFiles, disposed once records are built.
  const overlayLeases: any[] = [];

  // Pass 1: declarations for every scoped file.
  interface FileState extends FileWork { pass1: FilePass1 }
  const states = new Map<string, FileState>();
  const fileWorks = new Map<string, FileWork>();
  for (const pw of programs) {
    const names = (pw.program.getSourceFileNames?.() ?? []) as string[];
    for (const rel of pw.members) {
      const abs = path.join(root, rel);
      // Overlay buffers (§6.5): parse the buffer text directly and
      // harvest checker-less (all checker uses are guarded); import
      // resolution still falls back to the disk program. The disk
      // program's AST would otherwise describe stale buffer content.
      const overlayText = overlays.get(toPosix(path.resolve(root, rel)));
      let sf: Node | undefined;
      let checker: any = pw.checker;
      if (overlayText !== undefined) {
        try {
          const leased = api.createSourceFile(toPosix(abs), overlayText, {});
          overlayLeases.push(leased);
          sf = leased?.sourceFile ?? leased;
          checker = null;
        } catch {
          sf = sourceFileFor(pw.program, root, rel);
        }
      } else {
        sf = sourceFileFor(pw.program, root, rel);
      }
      if (!sf) continue;
      const fw: FileWork = { rel, abs: toPosix(abs), sf, program: pw.program, checker, decls: [], nameNodes: new Set() };
      collectNameNodes(sf, fw.nameNodes);
      const isDts = rel.endsWith(".d.ts");
      const p1 = pass1File(fw, settings, isDts, root);
      fw.decls = p1.decls;
      states.set(rel, { ...fw, pass1: p1 });
      fileWorks.set(rel, fw);
      void names;
    }
  }

  const ctx: HarvestCtx = {
    root, settings,
    declByPos: new Map(),
    declById: new Map(),
    files: fileWorks,
  };
  for (const st of states.values()) {
    for (const d of st.decls) {
      ctx.declById.set(d.id, d);
      ctx.declByPos.set(`${st.rel}|${d.node.getStart()}`, d.id);
    }
  }

  // Pass 2: file records (+ props, references, diagnostics).
  const fileRecords = new Map<string, any>();
  const diagnostics: DiagnosticRecord[] = [...configDiags];
  for (const st of states.values()) {
    const decls: AdapterDecl[] = st.decls.map((d) => {
      const out: AdapterDecl = {
        name: d.name, primitive: d.primitive, exported: d.exported, range: d.range,
      };
      if (d.member) out.member = true;
      if (d.container) out.container = d.container;
      if (d.component) out.component = true;
      if (d.trackedIndex >= 0) {
        out.tracked = { list: "trackedTypes", index: d.trackedIndex };
        if (d.trackedCall) {
          out.props = extractProps(ctx, st, d.trackedCall.arguments?.[0] ?? d.trackedCall, 0, new Set());
        }
      }
      return out;
    });
    const overlayText = overlays.get(toPosix(path.resolve(root, st.rel)));
    const disk = overlayText !== undefined ? Buffer.from(overlayText) : fs.readFileSync(path.resolve(root, st.rel));
    const refs = collectRefs(ctx, st, st.nameNodes, st.decls);
    fileRecords.set(st.rel, {
      record: "file",
      path: st.rel,
      contentHash: sha256(disk),
      generated: isGenerated(disk.toString("utf8")),
      declarations: decls,
      references: refs,
      imports: st.pass1.imports,
      unsupported: st.pass1.unsupported,
    });
    // Diagnostics: syntactic + dependency-missing (§6.7).
    if (emitSet.has(st.rel)) {
      diagnostics.push(...syntacticDiagnostics(st, st.rel));
      const depSeen = new Set<string>();
      for (const imp of st.pass1.imports) {
        if (!imp.resolved && imp.specifier && !depSeen.has(imp.specifier)) {
          depSeen.add(imp.specifier);
          diagnostics.push({
            record: "diagnostic", id: "backbone/harvest/dependency-missing",
            path: st.rel, range: imp.range as Range,
            detail: `Cannot resolve '${imp.specifier}'`,
          });
        }
      }
    }
  }

  // Scoped files with no source file in any program: hash-only record
  // plus a load diagnostic (should not happen; fallback roots them).
  for (const rel of req.scope) {
    if (!fileRecords.has(rel)) {
      let hash = "unreadable";
      const ov = overlays.get(toPosix(path.resolve(root, rel)));
      if (ov !== undefined) {
        hash = sha256(Buffer.from(ov));
      } else {
        try {
          hash = sha256(fs.readFileSync(path.join(root, rel)));
        } catch { /* keep unreadable */ }
      }
      fileRecords.set(rel, {
        record: "file", path: rel, contentHash: hash, generated: false,
        declarations: [], references: [], imports: [], unsupported: [],
      });
      if (emitSet.has(rel)) {
        diagnostics.push({ record: "diagnostic", id: "backbone/ts/tsconfig", path: rel, detail: "file is in no TypeScript program" });
      }
    }
  }

  // Packages: one per directory containing scoped files (§6.5).
  const dirs = new Set<string>();
  for (const rel of req.scope) {
    const d = path.posix.dirname(rel);
    dirs.add(d === "." ? "." : d);
  }
  const packageRecords: HarvestRecord[] = [...dirs].sort().map((d) => ({ record: "package", path: d }));

  const unitRecords: HarvestRecord[] = programs.map((pw) => ({
    record: "unit", members: pw.members, reads: pw.reads,
  }));

  const files = (req.emit ?? req.scope).filter((r) => fileRecords.has(r)).map((r) => fileRecords.get(r));
  diagnostics.sort((a, b) => {
    const ka = [a.path ?? "", a.range?.start?.[0] ?? 0, a.range?.start?.[1] ?? 0, a.id];
    const kb = [b.path ?? "", b.range?.start?.[0] ?? 0, b.range?.start?.[1] ?? 0, b.id];
    if (ka[0] === "" && kb[0] !== "") return -1;
    if (kb[0] === "" && ka[0] !== "") return 1;
    for (let i = 0; i < 4; i++) {
      if (ka[i] < kb[i]) return -1;
      if (ka[i] > kb[i]) return 1;
    }
    return 0;
  });

  const records: HarvestRecord[] = [
    ...packageRecords,
    ...unitRecords,
    ...files,
    ...diagnostics,
    { record: "end", files: files.length },
  ];
  for (const lease of overlayLeases) {
    try { lease?.dispose?.(); } catch { /* ignore */ }
  }
  return records;
}

export function parseFiles(api: any, root: string, files: string[]): any[] {
  const program = api.createProgram(files.map((f) => toPosix(path.join(root, f))), FALLBACK_OPTIONS);
  const out: any[] = [];
  const kindNames = new Map<number, string>();
  for (const [name, value] of Object.entries(K)) {
    if (typeof value === "number" && !kindNames.has(value)) kindNames.set(value, name);
  }
  // Syntax trees carry the generic ESTree-like shape (type/loc/name/
  // value/children) plus explicit fields for the shapes the kernel
  // static evaluator (§4.2) consumes, so it never has to guess child
  // positions (type annotations, question-dot tokens, and modifiers
  // also appear as children).
  const toTree = (node: Node, sf: Node, depth: number): any => {
    if (!node || depth > 200) return null;
    const t: any = { type: kindNames.get(node.kind) ?? String(node.kind) };
    try { t.loc = rangeOf(sf, node); } catch { /* ignore */ }
    if (node.kind === K.Identifier) t.name = node.text;
    if (typeof node.text === "string" && (node.kind === K.StringLiteral || node.kind === K.NumericLiteral || node.kind === K.NoSubstitutionTemplateLiteral)) t.value = node.text;
    const mods: Node[] = node.modifiers ?? [];
    if (mods.length) {
      t.isExport = mods.some((m: Node) => m.kind === K.ExportKeyword);
      t.isDeclare = mods.some((m: Node) => m.kind === K.DeclareKeyword);
    }
    const children: any[] = [];
    node.forEachChild?.((c: Node) => {
      const ct = toTree(c, sf, depth + 1);
      if (ct) children.push(ct);
    });
    if (children.length) t.children = children;
    const sub = (n: Node) => (n ? toTree(n, sf, depth + 1) : null);
    switch (node.kind) {
      case K.SourceFile:
        t.statements = children.filter((c: any) => c.type !== "EndOfFile" && c.type !== "EndOfFileToken");
        break;
      case K.ImportDeclaration: {
        t.source = typeof node.moduleSpecifier?.text === "string" ? node.moduleSpecifier.text : null;
        t.hasClause = !!node.importClause;
        t.typeOnly = !!node.importClause?.isTypeOnly;
        t.specifiers = [];
        const clause = node.importClause;
        if (clause) {
          if (clause.name) t.specifiers.push({ local: clause.name.text, imported: "default", kind: "default", typeOnly: false });
          const nb = clause.namedBindings;
          if (nb?.kind === K.NamespaceImport) {
            t.specifiers.push({ local: nb.name.text, imported: "*", kind: "namespace", typeOnly: false });
          } else if (nb?.elements) {
            for (const el of nb.elements) {
              t.specifiers.push({
                local: el.name.text,
                imported: el.propertyName?.text ?? el.name.text,
                kind: "named",
                typeOnly: !!el.isTypeOnly,
              });
            }
          }
        }
        break;
      }
      case K.VariableStatement: {
        const flags = node.declarationList?.flags ?? 0;
        t.declKind = flags & 2 ? "const" : flags & 1 ? "let" : "var";
        t.declarations = (node.declarationList?.declarations ?? []).map((d: Node) => ({
          name: d.name?.kind === K.Identifier ? d.name.text : null,
          initializer: sub(d.initializer),
        }));
        break;
      }
      case K.ExportAssignment:
        t.expression = sub(node.expression);
        t.isExportEquals = !!node.isExportEquals;
        break;
      case K.ExportDeclaration: {
        t.typeOnly = !!node.isTypeOnly;
        t.moduleSpecifier = typeof node.moduleSpecifier?.text === "string" ? node.moduleSpecifier.text : null;
        const clause = node.exportClause;
        t.isNamespace = !clause || clause.kind === K.NamespaceExport;
        t.elements = clause?.elements
          ? clause.elements.map((el: Node) => ({
              local: el.propertyName?.text ?? el.name.text,
              exported: el.name.text,
              typeOnly: !!el.isTypeOnly,
            }))
          : null;
        break;
      }
      case K.PropertyAssignment: {
        const nameNode = node.name;
        const keyKind = nameNode?.kind === K.ComputedPropertyName ? "computed"
          : nameNode?.kind === K.StringLiteral ? "string"
          : nameNode?.kind === K.NumericLiteral ? "number" : "identifier";
        t.key = { kind: keyKind, value: typeof nameNode?.text === "string" ? nameNode.text : "" };
        t.initializer = sub(node.initializer);
        break;
      }
      case K.ShorthandPropertyAssignment:
        t.initializer = sub(node.objectAssignmentInitializer);
        break;
      case K.SpreadAssignment:
      case K.SpreadElement:
        t.expression = sub(node.expression);
        break;
      case K.ObjectLiteralExpression:
        t.properties = children;
        break;
      case K.ArrayLiteralExpression:
        t.items = (node.elements ?? []).map((el: Node) => (el.kind === K.OmittedExpression ? null : sub(el)));
        break;
      case K.PropertyAccessExpression:
        t.object = sub(node.expression);
        t.property = typeof node.name?.text === "string" ? node.name.text : "";
        t.optional = !!node.questionDotToken;
        break;
      case K.ElementAccessExpression:
        t.object = sub(node.expression);
        t.argument = sub(node.argumentExpression);
        t.optional = !!node.questionDotToken;
        break;
      case K.PrefixUnaryExpression:
        t.operator = kindNames.get(node.operator) ?? String(node.operator);
        t.operand = sub(node.operand);
        break;
      case K.BinaryExpression:
        t.operator = kindNames.get(node.operatorToken?.kind) ?? "";
        break;
      case K.ParenthesizedExpression:
      case K.AsExpression:
      case K.SatisfiesExpression:
      case K.NonNullExpression:
      case K.TypeAssertionExpression:
        t.expression = sub(node.expression);
        break;
      default:
        break;
    }
    return t;
  };
  for (const rel of files) {
    const sf = sourceFileFor(program, root, rel);
    if (!sf) {
      out.push({ record: "syntax", path: rel, tree: null, errors: [] });
      continue;
    }
    const fw: FileWork = { rel, abs: toPosix(path.join(root, rel)), sf, program, checker: program.checker, decls: [], nameNodes: new Set() };
    const errors = syntacticDiagnostics(fw, rel).map((d) => ({
      range: d.range ?? { start: [1, 1], end: [1, 1] }, message: d.detail ?? "",
    }));
    out.push({ record: "syntax", path: rel, tree: toTree(sf, sf, 0), errors });
  }
  out.push({ record: "end", files: files.length });
  return out;
}

export async function newAPI(cwd: string): Promise<any> {
  await loadTypescript();
  return new tsApiCtor({ cwd });
}
