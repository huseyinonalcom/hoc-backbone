import { createRequire } from "node:module";
import * as path from "node:path";
import { pathToFileURL } from "node:url";

export type Node = any;

/** The loaded TypeScript API constructor (set by loadTypescript). */
export const runtime: { apiCtor: any } = { apiCtor: null };
/** SyntaxKind names to numbers (filled by loadTypescript). */
export const K: Record<string, number> = {};
let tsLoadPromise: Promise<void> | null = null;

// Type-position subtrees carry no occurrences. Populated by
// loadTypescript once the SyntaxKind enum is available.
export const TYPE_KINDS = new Set<number>();
export const FUNCTION_LIKE_KINDS = new Set<number>();

export const FALLBACK_OPTIONS = {
  strict: true,
  target: 99, // ESNext-ish numeric enum accepted by the RC raw options
  module: 99,
  moduleResolution: 100, // Bundler
  jsx: 1, // Preserve
  allowJs: false,
  skipLibCheck: true,
};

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
    runtime.apiCtor = syncMod.API;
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
