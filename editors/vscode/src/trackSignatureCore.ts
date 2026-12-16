/**
 * Pure helpers for "Track Functions With This Signature":
 * signature-to-leaf-name derivation and nodeTypes insertion
 * point lookup. Kept free of the vscode module so the plain
 * node test runner can exercise them.
 */

/** Derives a valid leaf name from a signature string. */
export function deriveNodeTypeName(signature: string): string {
  let s = signature.trim().replace(/^\*/, "");
  const lt = s.indexOf("<");
  if (lt >= 0) {
    s = s.slice(0, lt);
  }
  const dot = s.lastIndexOf(".");
  if (dot >= 0) {
    s = s.slice(dot + 1);
  }
  s = s.replace(/[^A-Za-z0-9_$]/g, "");
  if (!s) {
    return "Tracked";
  }
  return s[0].toUpperCase() + s.slice(1);
}

export interface NodeTypesInsert {
  /** Offset just after the nodeTypes opening brace. */
  index: number;
  /** Indentation for the inserted entry line. */
  indent: string;
  /** Top-level keys already present in the nodeTypes object. */
  keys: Set<string>;
}

/**
 * Locates the nodeTypes object literal in config text and the
 * insertion point for a new top-level leaf. Returns null when
 * nodeTypes is not a plain object literal (variable, call, or
 * spread), where textual insertion would be guessing.
 */
export function findNodeTypesInsert(text: string): NodeTypesInsert | null {
  const m = /\bnodeTypes\s*:/.exec(text);
  if (!m) {
    return null;
  }
  const after = m.index + m[0].length;
  const brace = text.indexOf("{", after);
  const semi = text.indexOf(";", after);
  if (brace < 0 || (semi >= 0 && semi < brace)) {
    return null;
  }
  const between = text.slice(after, brace);
  if (between.includes("(") || between.includes("=")) {
    return null;
  }
  const lineStart = text.lastIndexOf("\n", m.index) + 1;
  const indentM = /^[ \t]*/.exec(text.slice(lineStart, m.index));
  const indent = (indentM ? indentM[0] : "") + "  ";
  return { index: brace + 1, indent, keys: topLevelKeys(text, brace) };
}

/** Collects depth-1 identifier keys of the object at brace. */
function topLevelKeys(text: string, brace: number): Set<string> {
  const keys = new Set<string>();
  let depth = 0;
  let i = brace;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '"' || ch === "'" || ch === "`") {
      i = skipString(text, i);
      continue;
    }
    if (ch === "/" && text[i + 1] === "/") {
      const e = text.indexOf("\n", i);
      i = e < 0 ? text.length : e;
      continue;
    }
    if (ch === "/" && text[i + 1] === "*") {
      const e = text.indexOf("*/", i + 2);
      i = e < 0 ? text.length : e + 2;
      continue;
    }
    if (ch === "{") {
      depth++;
      i++;
      continue;
    }
    if (ch === "}") {
      depth--;
      i++;
      if (depth === 0) {
        break;
      }
      continue;
    }
    if (depth === 1 && /[A-Za-z_$]/.test(ch)) {
      let j = i + 1;
      while (j < text.length && /[A-Za-z0-9_$]/.test(text[j])) {
        j++;
      }
      let k = j;
      while (k < text.length && /\s/.test(text[k])) {
        k++;
      }
      if (text[k] === ":") {
        keys.add(text.slice(i, j));
      }
      i = j;
      continue;
    }
    i++;
  }
  return keys;
}

function skipString(text: string, i: number): number {
  const q = text[i];
  i++;
  while (i < text.length) {
    if (text[i] === "\\") {
      i += 2;
      continue;
    }
    if (text[i] === q) {
      return i + 1;
    }
    if (q !== "`" && text[i] === "\n") {
      return i;
    }
    i++;
  }
  return i;
}
