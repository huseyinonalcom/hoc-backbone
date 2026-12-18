/**
 * Canonical JSON (RT6): object keys sorted lexicographically,
 * no insignificant whitespace, numbers via JSON.stringify.
 * Matches the kernel's canonical body form for JSON values.
 */
export function canonicalJson(value: unknown): string {
  if (value === null) return "null";
  switch (typeof value) {
    case "boolean":
    case "number":
    case "string":
      return JSON.stringify(value) ?? "null";
    case "object": {
      if (Array.isArray(value)) {
        return "[" + value.map((v) => canonicalJson(v === undefined ? null : v)).join(",") + "]";
      }
      const obj = value as Record<string, unknown>;
      const keys = Object.keys(obj)
        .filter((k) => obj[k] !== undefined)
        .sort();
      return (
        "{" +
        keys.map((k) => JSON.stringify(k) + ":" + canonicalJson(obj[k])).join(",") +
        "}"
      );
    }
    default:
      return "null";
  }
}
