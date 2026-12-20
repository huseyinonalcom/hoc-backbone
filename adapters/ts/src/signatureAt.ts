import * as path from "node:path";

import type { SignatureRecord, SignatureRequest } from "./protocol.js";
import { toPosix } from "./toPosix.js";
import { FALLBACK_OPTIONS, FUNCTION_LIKE_KINDS, K } from "./tsRuntime.js";
import { typeNameOf } from "./typeNameOf.js";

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
 * Resolves the tracked signature of the function at the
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
