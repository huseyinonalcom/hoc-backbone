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
file extension.

Every selector position (rule `subject`, the call forms `canCall`,
`canNotCall`, `canBeCalledBy`, `canNotBeCalledBy`, directory
containment, and ignore `edgeTo`) accepts a node type name, a
`languagePrimitives.…` term, or a reference into the `nodeTypes`
tree: a leaf stands for its node type, a group for every leaf below
it.

## Rule predicates

Rule conditions use predicates over paths such as `node.*`,
`caller.*`, `callee.*` and `rule.*` (operators include `exists`,
`equals`, `in`, `contains`, `matches`, `lt`/`lte`/`gt`/`gte`).

A path segment applied to an array reads that segment from every
element and collects the results, flattening array results one
level; elements without it are skipped, and a path that resolves on
no element is absent. With props `DBFunctions: [db1, db2]`,
`node.props.DBFunctions.ref` is the list of the referenced ids, so

```ts
{ not: { operand: "caller.props.DBFunctions.ref", op: "contains", value: { $ref: "callee.backbone-id" } } }
```

holds when the caller does not declare the callee. An index
(`node.props.DBFunctions[0].ref`) still selects one element.

A node's `type` is the node type's key in `nodeTypes` (`DbFunction`
for `DbFunction: { type: "DBFunction" }`), not its tracked type.
Values compared with a node type path (`node.type`, `caller.type`,
`callee.type`, `target.type`, `caller.nodeType`,
`rule.subjects.type`) may be written as names or as references into
`nodeTypes`, which lower to names (a group to the list of its leaf
names). A literal that names no node type is a
`backbone/config/rule-invalid` error, since such a comparison could
never match.

Only references to nodes in props are declarations: they produce a
declared `contains` edge and no `call` edge. A props reference to a
plain function (a named handler) is followed, so the calls made
through it count as the node's calls.

## Language server

The editor extension runs `backbone lsp`. Each full run (at startup,
on save, and when a watched config or source file changes outside an
editor) publishes graph-wide results to every file that has them,
open or not, and clears files whose results are gone. Open buffers
also get file-local results while typing. With `lsp.graphDiagnostics`
at its default `"withholdStaleFiles"`, results for a file whose
current text differs from what the last run analysed are withheld
until the next run; `"showStale"` shows them marked `(stale)`.

## Tracked types

TS tracked types match constructor calls by the declared return-type
name (`trackedTypes` in adapter settings; declarations whose single
result type matches become constructors of the node type). Go tracked
types match by function signature. Dart defines no tracked types in
this version. Node `props` are read from the constructor call's
argument object (TS) or literal argument (Go).
