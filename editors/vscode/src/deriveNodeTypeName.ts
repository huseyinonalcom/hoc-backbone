/**
 * Pure helper for "Track Functions With This Signature", kept free of
 * the vscode module so the plain node test runner can exercise it.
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
