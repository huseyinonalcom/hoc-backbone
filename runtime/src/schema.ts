import type { Host } from "./machine.js";
import type { Schema } from "./types.js";

/**
 * Validate a value against a declared schema (RT1/RT3).
 * `jsonschema` is checked by the subset validator below;
 * `opaque` goes through the host, and with no host validator the
 * check fails.
 */
export async function checkSchema(host: Host, schema: Schema, value: unknown): Promise<boolean> {
  if (schema.format === "opaque") {
    if (host.validateOpaque === undefined) return false;
    try {
      return host.validateOpaque(schema.value, value) === true;
    } catch {
      return false;
    }
  }
  return validateJsonSchema(schema.value, value, schema.value);
}

type Obj = Record<string, unknown>;

function isObj(v: unknown): v is Obj {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function typeOf(v: unknown): string {
  if (v === null) return "null";
  if (Array.isArray(v)) return "array";
  if (typeof v === "number") return Number.isInteger(v) ? "integer" : "number";
  return typeof v;
}

function resolveRef(root: unknown, ref: string): unknown {
  if (ref === "#") return root;
  const m = /^#\/(.*)$/.exec(ref);
  if (!m) return undefined;
  let cur: unknown = root;
  for (const raw of m[1].split("/")) {
    const key = raw.replace(/~1/g, "/").replace(/~0/g, "~");
    if (Array.isArray(cur)) {
      const i = Number(key);
      if (!Number.isInteger(i) || i < 0 || i >= cur.length) return undefined;
      cur = cur[i];
    } else if (isObj(cur)) {
      cur = cur[key];
    } else {
      return undefined;
    }
  }
  return cur;
}

/**
 * JSON Schema (draft 2020-12) subset: type, enum, const, numeric and
 * string bounds, required/properties/additionalProperties, items and
 * prefixItems, minItems/maxItems, allOf/anyOf/oneOf/not, and local
 * $ref. Unsupported keywords are ignored (schemas here are guard
 * rails, not a full validator).
 */
export function validateJsonSchema(schema: unknown, value: unknown, root?: unknown): boolean {
  const rootSchema = root ?? schema;
  if (schema === true) return true;
  if (schema === false) return false;
  if (!isObj(schema)) return true;
  if (typeof schema.$ref === "string") {
    const target = resolveRef(rootSchema, schema.$ref);
    if (target === undefined) return false;
    if (!validateJsonSchema(target, value, rootSchema)) return false;
  }
  if ("const" in schema && !deepEqual(value, schema.const)) return false;
  if (Array.isArray(schema.enum) && !schema.enum.some((e) => deepEqual(value, e))) return false;
  if (typeof schema.type === "string") {
    const t = typeOf(value);
    const want = schema.type;
    if (want === "number" ? t !== "number" && t !== "integer" : t !== want) return false;
  } else if (Array.isArray(schema.type)) {
    const t = typeOf(value);
    const ok = schema.type.some((w) => (w === "number" ? t === "number" || t === "integer" : t === w));
    if (!ok) return false;
  }
  if (typeof value === "number") {
    if (typeof schema.minimum === "number" && value < schema.minimum) return false;
    if (typeof schema.maximum === "number" && value > schema.maximum) return false;
    if (typeof schema.exclusiveMinimum === "number" && value <= schema.exclusiveMinimum) return false;
    if (typeof schema.exclusiveMaximum === "number" && value >= schema.exclusiveMaximum) return false;
  }
  if (typeof value === "string") {
    const len = [...value].length;
    if (typeof schema.minLength === "number" && len < schema.minLength) return false;
    if (typeof schema.maxLength === "number" && len > schema.maxLength) return false;
    if (typeof schema.pattern === "string" && !new RegExp(schema.pattern).test(value)) return false;
  }
  if (Array.isArray(value)) {
    if (typeof schema.minItems === "number" && value.length < schema.minItems) return false;
    if (typeof schema.maxItems === "number" && value.length > schema.maxItems) return false;
    if (Array.isArray(schema.prefixItems)) {
      for (let i = 0; i < schema.prefixItems.length && i < value.length; i++) {
        if (!validateJsonSchema(schema.prefixItems[i], value[i], rootSchema)) return false;
      }
    }
    if (isObj(schema.items)) {
      const start = Array.isArray(schema.prefixItems) ? schema.prefixItems.length : 0;
      for (let i = start; i < value.length; i++) {
        if (!validateJsonSchema(schema.items, value[i], rootSchema)) return false;
      }
    }
  }
  if (isObj(value)) {
    const required = Array.isArray(schema.required) ? schema.required : [];
    for (const key of required) {
      if (typeof key === "string" && !(key in value)) return false;
    }
    const props = isObj(schema.properties) ? schema.properties : {};
    const patternProps = isObj(schema.patternProperties) ? schema.patternProperties : {};
    const extra: string[] = [];
    for (const key of Object.keys(value)) {
      if (key in props) {
        if (!validateJsonSchema(props[key], value[key], rootSchema)) return false;
        continue;
      }
      let matched = false;
      for (const [pat, sub] of Object.entries(patternProps)) {
        if (new RegExp(pat).test(key)) {
          matched = true;
          if (!validateJsonSchema(sub, value[key], rootSchema)) return false;
        }
      }
      if (!matched) extra.push(key);
    }
    if (schema.additionalProperties === false && extra.length > 0) return false;
    if (isObj(schema.additionalProperties)) {
      for (const key of extra) {
        if (!validateJsonSchema(schema.additionalProperties, value[key], rootSchema)) return false;
      }
    }
  }
  if (Array.isArray(schema.allOf)) {
    for (const sub of schema.allOf) {
      if (!validateJsonSchema(sub, value, rootSchema)) return false;
    }
  }
  if (Array.isArray(schema.anyOf)) {
    if (!schema.anyOf.some((sub) => validateJsonSchema(sub, value, rootSchema))) return false;
  }
  if (Array.isArray(schema.oneOf)) {
    const hits = schema.oneOf.filter((sub) => validateJsonSchema(sub, value, rootSchema)).length;
    if (hits !== 1) return false;
  }
  if ("not" in schema && validateJsonSchema(schema.not, value, rootSchema)) return false;
  return true;
}

function deepEqual(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== typeof b) return false;
  if (Array.isArray(a) && Array.isArray(b)) {
    return a.length === b.length && a.every((v, i) => deepEqual(v, b[i]));
  }
  if (isObj(a) && isObj(b)) {
    const ka = Object.keys(a);
    const kb = Object.keys(b);
    return ka.length === kb.length && ka.every((k) => deepEqual(a[k], b[k]));
  }
  return false;
}
