---
title: Configuration
---

# Configuration

The config file is `backbone.config.mts` at the repository root
(spec §3–§5). It is TypeScript in syntax, but only a static subset is
evaluated: literals, object/array literals, identifiers bound by
`const`, relative and `backbone`-package imports, spreads, property
and element access with literal keys, unary minus on numeric
literals, parentheses, `as`/`satisfies`/non-null wrappers, and
no-substitution templates. Anything else is a
`backbone/config/not-static` error.

The kernel parses the config itself with a dedicated static-subset
parser. Language adapters are never involved in config evaluation.

## Top-level keys

| Key | Purpose |
|---|---|
| `version` | Config format version (`1`). |
| `nodeTypes` | Node type tree; leaves select declarations or tracked calls. |
| `directories` | Directory rules with `canContain`/`canNotContain` selectors. |
| `rules` | Evaluation rules over nodes (§13). |
| `ignore` | Suppression entries (§14). |
| `hooks` | Plugin hook configuration (parsed; the runner is planned later). |
| `lsp` | Language-server options. |
| `limits`, `failures` | Resource limits and failure policy. |

## Node types and primitives

`nodeTypes` is a tree whose leaves carry a `type`. A leaf type is
either a tracked constructor identity (by name for TS, by signature
for Go) or a primitive selector `languagePrimitives.<lang>.<category>`
with optional `.exported`/`.unexported` and
`.member`/`.toplevel` modifiers.

Categories:

- TS: `function`, `method`, `class`, `type`, `interface`, `const`,
  `var`, `enum`, `import`, `node`, `component`, `all`,
  `anythingbutfunction`.
- Go: `function`, `method`, `type`, `interface`, `const`, `var`,
  `import`, `node`, `all`, `anythingbutfunction`.
- Dart: `function`, `class`, `mixin`, `enum`, `type`, `extension`,
  `const`, `var`, `import`, `reexport`, `directive`, `all`.

Example:

```ts
export default {
  version: 1,
  nodeTypes: {
    DartClass: { type: "languagePrimitives.dart.class" },
    DartFn: { type: "languagePrimitives.dart.function.exported" },
  },
  directories: [{ id: "lib", path: "lib", canNotContain: [] }],
  rules: [],
};
```

Directory `canContain`/`canNotContain` entries accept node type
names and `languagePrimitives.…` terms. A directory entry may
also declare `languages` (for example `["ts"]`): the kernel then
groups the directory's scanned filepaths under those languages
when handing them to the adapter bridge, instead of grouping by
file extension. Rule conditions use
predicates over `node.*`, `caller.*`, and `rule.*` paths (operators
include `exists`, `equals`, `in`, `matches`, `lt`/`lte`/`gt`/`gte`).

## Tracked types

TS tracked types match constructor calls by the declared return-type
name (`trackedTypes` in adapter settings; declarations whose single
result type matches become constructors of the node type). Go tracked
types match by function signature. Dart defines no tracked types in
this version. Node `props` are read from the constructor call's
argument object (TS) or literal argument (Go).
