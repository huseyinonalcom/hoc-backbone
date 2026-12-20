---
title: Configuration
---

# Configuration

Backbone reads one file, `backbone.config.mts`, at the repository root.
It is TypeScript in syntax, and its default export is the
configuration object. Every top-level key is optional.

```ts
import type { BackboneConfig } from "hoc-backbone";

export default {
  version: 1,
  nodeTypes: {
    Handler: { type: "languagePrimitives.go.function.exported" },
  },
  directories: [{ id: "internal", path: "internal", canNotContain: ["Handler"] }],
  rules: [],
} satisfies BackboneConfig;
```

## How the file is evaluated

The language server evaluates the file itself, without running
Node.js or any language adapter. Only a static subset of TypeScript
is accepted:

- string, number, boolean and `null` literals, and templates without
  substitutions;
- object and array literals, including spreads of objects and arrays
  and shorthand properties;
- `const` bindings (also `export const`), and references to them;
- `export default`, and `export { a, b as c }` of bound names;
- default and named imports from relative modules (`.mts`, `.ts`,
  `.mjs`, `.js`, or an `index` file) and from packages that resolve
  through `node_modules`; `import type` is skipped;
- property and element access with literal keys;
- unary minus on numbers, parentheses, and the `as`, `satisfies` and
  `!` wrappers.

Anything else, such as calls, operators, conditionals, `undefined`,
namespace imports, computed keys or methods, is the error
`backbone/config/not-static`. The other evaluation errors are
`syntax-error`, `import-cycle` and `import-not-found` (all under
`backbone/config/`). References to missing names are collected and
reported together.

### Top-level keys

| Key | Purpose |
|---|---|
| `version` | Config format version. When present it must be `1`. |
| `nodeTypes` | The node type tree: which declarations become graph nodes. |
| `directories` | Which declarations may live where. |
| `rules` | Rules over nodes, edges, files, declarations, imports, packages, the repo, and ignore entries. |
| `ignore` | Suppression entries. |
| `codegen` | Template generators ([Code generation](codegen.md)). |
| `lsp` | Editor behaviour. |
| `limits` | `adapterTimeout`: seconds before an adapter request is abandoned (default 600). |
| `failures` | Severity policy for broken code and kernel faults. |

Keys starting with `x-` are ignored, so you can keep your own data in
the file. Any other unknown top-level key, and any key in `limits`
other than `adapterTimeout`, is `backbone/config/unknown-key`. A
root `name` key is `backbone/config/invalid`.

### Ids

Rule, directory and generator ids share one namespace; ignore ids
have their own. An id matches `^[a-z0-9][a-z0-9._-]*$`, and the first
segment `backbone` is reserved for Backbone's own result ids. A
duplicate id is `backbone/config/duplicate-id`.

### Types

The `hoc-backbone` npm package in this repository (`npm/hoc-backbone`)
provides `BackboneConfig` and the related types. When it resolves
from the repository, the server's template config uses
`satisfies BackboneConfig`. On every full run the server writes
`.backbone/types/repo.d.ts`, which narrows `NodeTypeName` to the
node type names in your config.

## Node types

`nodeTypes` is a tree. Its groups are plain objects with keys matching
`^[A-Za-z][A-Za-z0-9_-]*$`, and its leaves are `{ type: "..." }`
objects whose names match `^[A-Z][A-Za-z0-9]*$`. Leaf names must be
unique across the tree, as must leaf `type` values, and a group may
not be empty. A node's type in rules is its leaf name.

A leaf `type` is one of two things.

**A tracked type.** Any value that is not a `languagePrimitives.`
term names a type whose constructor calls become nodes. Each
top-level binding initialised by such a call, like
`var Login = NewFunctionality(...)` in Go or
`export const login = functionality({...})` in TypeScript, is a node
of that leaf. The call's argument becomes the node's `props`.

- Go: a constructor is a function without a receiver that returns
  exactly one value, whose type is the tracked type. A bare name
  (`Functionality`) matches a type of that name in any package,
  pointer or not. A qualified name
  (`example.com/app/internal/core.Functionality`, or
  `*example.com/app/internal/core.Functionality` for a pointer)
  matches exactly. Props come from the call's argument.
- TypeScript: a constructor is a function whose declared return type
  is named by the tracked type. Props come from the object literal
  argument.
- Dart: a constructor is a function, method or constructor whose
  static return type is named by the tracked type (a typedef name
  matches the typedef). Props come from the call's named arguments as
  an object, or from its first positional argument when it has no
  named ones.

**A primitive selector.** `languagePrimitives.<lang>.<category>`
selects declarations by kind, with optional modifiers
`.exported` or `.unexported`, then `.member` or `.toplevel`.

| Language | Categories |
|---|---|
| `go` | `function`, `method`, `init`, `type`, `interface`, `const`, `var`, `import`, `node`, `all`, `anythingbutfunction` |
| `ts` | `function`, `class`, `type`, `const`, `var`, `enum`, `import`, `node`, `component`, `all`, `anythingbutfunction` |
| `dart` | `function`, `class`, `mixin`, `enum`, `type`, `extension`, `const`, `var`, `import`, `reexport`, `directive`, `node`, `all` |

- `node` is a binding initialised by a tracked-type constructor.
- In TypeScript, interfaces and type aliases are both `type`, object
  literal members are `function` declarations with `.member`, and
  `component` is a function the adapter recognises as a component
  (PascalCase, returning JSX).
- `anythingbutfunction` excludes `function` (and `method` in Go). The
  TS adapter also emits `statement`, `directive` and `reexport`
  declarations, which only `all` and `anythingbutfunction` select.
- `.member` and `.toplevel` only combine with `function`,
  `component` and `all`. In Go, `.member` matches methods.
- `all` is not allowed as a node type leaf.

When two primitive leaves match the same declaration, the first leaf by
name wins and the config warning `backbone/config/node-type-overlap`
is reported.

## Selectors

Wherever the config selects nodes or declarations, it takes a
selector string, a list of them, a leaf object (`nodeTypes.api.Handler`),
or a group (`nodeTypes.api`, which stands for every leaf below it).
A selector string is one or more terms joined by `+` (all must
match):

| Term | Matches |
|---|---|
| `*` | Everything. |
| `Handler` | Nodes of that node type. |
| `prop:<path>=<value>` | Nodes whose prop at `<path>` equals `<value>`. |
| `relation:self`, `parent`, `child`, `ancestor`, `descendant`, `sibling` | Nodes related to the subject along declared `contains` edges. Only in node-rule subjects and call forms. |
| `languagePrimitives.…` | Declarations, as in node types. Not allowed in node-rule or generator subjects. |

An unknown node type name is `backbone/config/selector-unknown-type`;
any other malformed selector is `backbone/config/selector-invalid`.

## Directories

Each `directories` entry maps a path mask to what may live under it.

```ts
directories: [
  { id: "tests", path: "internal/**/*_test.go", ignore: true },
  { id: "api", path: "internal/api", canContain: ["Handler", "languagePrimitives.go.type"] },
  { id: "domain", path: "internal/domain", canNotContain: [nodeTypes.api] },
  { id: "web", path: "web", canContain: ["languagePrimitives.ts.all"], languages: ["ts"] },
],
```

- An entry has exactly one of `canContain`, `canNotContain` or
  `ignore: true` (`backbone/config/directories-mode-invalid`).
  `canContain: ["languagePrimitives.go.all"]` allows everything while
  still scanning the directory. `ignore: true` removes the matched
  files from the scan.
- A mask is a repo-relative path using `*` and `**`. A mask without a
  slash but with a wildcard matches at any depth (`*.gen.go` is
  `**/*.gen.go`). A mask matches a file or any of its ancestor
  directories. `?`, `[]`, `{}`, backslashes, absolute paths, `..` and
  empty segments are rejected.
- The most specific entry for a file wins. Specificity compares, in
  order: the number of literal (wildcard-free) segments; how the last
  segment matched (a literal file name, then a pattern with literal
  characters such as `*_test.go`, then `*`, then a match on an ancestor
  directory or a trailing `**`); how deep the first `**` sits; the
  number of literal characters; and fewer wildcards. Equally specific
  entries resolve to the later one, with the warning
  `backbone/config/directories-tie`. Because literal segments count
  first, `**/*_test.go` loses to `internal`. To ignore the tests under
  `internal`, write `internal/**/*_test.go`. Identical masks are
  `backbone/config/directories-duplicate`, and masks that differ only
  in case are `backbone/config/directories-case-conflict`.
- `languages` (`go`, `ts` or `dart`) sends the entry's files to those
  adapters instead of choosing an adapter by file extension.
- A violation is always an error:
  `'{name}' is not allowed in '{file}' ({rule}).`

A config with no non-ignore directory entry scans nothing and gets the
warning `backbone/config/no-directories`.

### What is scanned

Backbone scans only what `directories` declares. Each non-ignore
entry contributes a walk root: the part of its path before the first
wildcard (`internal/api` for `internal/api`, the whole repository
for `**/*.go`). Files governed by an `ignore: true` entry are dropped.

Within the walk roots, the scan covers `.go`, `.ts`, `.tsx`, `.mts`,
`.cts` and `.dart` files; JavaScript files are not scanned. The scan
honours `.gitignore`, and always skips `node_modules`, `.git`,
`.backbone`, `.dart_tool`, a `vendor` directory next to a `go.mod`,
symbolic links, and the config modules themselves. A walk root inside
`.backbone` is `backbone/config/directories-invalid`, and a walk root
reached through a symbolic link walks nothing and gets the warning
`backbone/config/directory-symlink`.

## Rules

```ts
{
  id: "handlers-do-not-call-db",
  on: "node",                       // default
  subject: nodeTypes.api.Handler,
  condition: { canNotCall: [nodeTypes.db] },
  result: { message: "'{from}' calls '{to}' directly.", severity: "error" },
}
```

| Field | Meaning |
|---|---|
| `id` | Rule id. |
| `on` | What the rule iterates: `node` (default), `edge`, `file`, `declaration`, `import`, `package`, `repo`, `ignoreEntry`. |
| `subject` | Selector for the elements to check. Node rules default to every node. |
| `condition` | What must hold (see below). |
| `result.message` | Message, with placeholders. |
| `result.severity` | `error` (default), `warning` or `info`. |
| `result.code` | Result code. Defaults to the rule id. |

### Conditions

A node rule's condition has at most one call form:

- `canCall` / `canNotCall`: what the subject's callees may be;
- `canBeCalledBy` / `canNotBeCalledBy`: what its callers may be.

Each takes selectors. A call form follows `edges` (`["call"]` by
default, or `"contains"` too), restricted by `source`: `declared`
(edges from props), `observed` (calls seen in the code), or `any`
(default). An empty `canNotCall` gets the warning
`backbone/config/rule-vacuous`.

`where` is a predicate. A node rule reports a subject when `where`
holds. With a call form, `where` is evaluated per edge. Rules with any
other `on` accept only `where`.

### Predicates

A predicate is a comparison or a combination:

```ts
{ operand: "node.props.Effect", op: "in", value: ["read", "write"] }
{ allOf: [p1, p2] }   { anyOf: [p1, p2] }   { not: p }
```

| Operator | Holds when the operand… |
|---|---|
| `exists`, `notExists` | is present or absent. |
| `equals`, `notEquals` | equals the value (deep equality). |
| `in`, `notIn` | is one of the listed values. |
| `matches` | matches `{ regex: "…" }` or `{ glob: "…" }`. |
| `lt`, `lte`, `gt`, `gte` | compares numerically. |
| `contains` | contains the value: an array element, a substring, or an object key. |
| `containsOnce` | contains the value exactly once. |

A value may be `{ $ref: "path" }` to compare against another path.
Values compared with a node type path (`node.type`, `caller.type`,
`callee.type`, `target.type`, `caller.nodeType`, `rule.subjects.type`)
may be written as leaf or group references into `nodeTypes`. A
literal that names no node type is `backbone/config/rule-invalid`.

### Paths

A path starts at a root and reads with `.name`, `[0]` and `["a.b"]`.
A segment applied to an array reads from every element and flattens
one level, skipping elements without it; with props
`DBFunctions: [db1, db2]`, `node.props.DBFunctions.ref` is the list of
referenced ids. References in props are followed, so
`node.props.Feature.props.Title` reads the referenced node's prop.

The roots depend on `on`:

| `on` | Roots |
|---|---|
| `node` | `node`, `caller`, `declaration`, `file`, `repo`, `rule`; with a call form also `callee`, `edge`, `target` |
| `edge` | `caller`, `callee`, `edge`, `file`, `repo` |
| `file` | `file`, `repo` |
| `declaration` | `declaration`, `node`, `file`, `repo` |
| `import` | `import`, `file`, `repo` |
| `package` | `package`, `repo` |
| `repo` | `repo` |
| `ignoreEntry` | `ignoreEntry`, `repo` |

The fields of each root:

| Root | Fields |
|---|---|
| node (`node`, `callee`, `target`) | `backbone-id`, `type`, `file`, `range`, `props`, `tags`, `derived` |
| `caller` (node rules without a call form) | Aggregate over the subject's callers: `count`, `ids`, `nodeType`, plus the props of every caller |
| `declaration` | `id`, `name`, `primitive`, `exported`, `range`, `member`, `container`, `component`, `backboneId`, `fields[{name, type, optional, tags}]`, `tags` |
| `file` | `path`, `language`, `contentHash`, `declarations`, `generated`, `skipped`, `unsupported`, `errors`, `tags`, `derived` |
| `edge` | `from`, `to`, `kind`, `sources`, `locations[{file, range, via, through}]`, `derived` |
| `import` | `file`, `range`, `specifier`, `resolved`, `external`, `unresolved`, `typeOnly`, `reexport` |
| `package` | `path`, `importPath`, `name`, `derived` |
| `repo` | `derived`, `tags`, `irVersion`, `meta` |
| `rule` | `id`, `subjects.{count, ids, nodeType, …}` (every subject of the rule, for uniqueness checks) |
| `ignoreEntry` | `id`, `rules`, `reason`, `matched`, `status`, `declaration`, `file`, `target`, `edgeTo`, `downgradeTo` |

Derived facts:

| Element | `derived` |
|---|---|
| node | `callers{count, ids}`, `callees{count, ids}`, `callDepth`, `inCycle`, `cycleId` |
| edge | `unresolved`, `indirect` |
| file | `nodeCount`, `nodesByType`, `covered`, `harvestError`, `brokenCode`, `kernelFault` |
| package | `nodeCount`, `nodesByType` |
| repo | `brokenCodeCount`, `harvestErrorCount`, `kernelFaultCount` |

### Messages

Messages take `{id}`, `{name}`, `{type}`, `{file}`, `{rule}` and
`{value:<path>}` (which renders `<absent>` when the path is absent).
Call forms and edge rules add `{from}`, `{to}` and `{kind}`.

### Edges

- Every reference in a node's props produces a declared `contains`
  edge. A reference to something that is not a node produces an
  unresolved edge, which rules skip.
- Calls seen in the code produce observed `call` edges. A call to a
  node that the caller also references in its props is not an observed
  call.
- A props reference to a plain function, such as a named handler, is
  followed: the calls made through it count as the node's calls.

## Ignore entries

```ts
ignore: [
  {
    id: "legacy-login",
    declaration: { file: "internal/auth/login.go", name: "LegacyLogin" },
    rules: ["handlers-do-not-call-db"],
    reason: "Scheduled for removal in Q3.",
    downgradeTo: "warning",
  },
],
```

- Each entry has exactly one subject: `declaration: { file, name }`,
  `file` (a mask, as in directories), or `target: { kind, key }`
  (`key` may be omitted only for kind `repo`). For kind `node` the key
  is a backbone id, and for kind `edge` it is an edge key.
- `rules` (non-empty) lists the rule ids the entry applies to, and
  `reason` is required. `edgeTo` narrows a call-form result to edges
  whose target matches a selector.
- `downgradeTo: "warning" | "info"` lowers the severity. An entry
  without it suppresses the result. When several entries match, any
  suppressing entry wins, otherwise the lowest downgrade does.
- An entry naming `backbone/kernel-fault` is the tool error
  `backbone/ignore/forbidden`. An entry naming an unknown rule id gets
  the warning `backbone/config/stale-reference`.

Each entry gets a status: `used`, `stale` (matched nothing), or
`unreachable` (its subject is in a file that failed to harvest). An
`on: "ignoreEntry"` rule can report stale entries:

```ts
{ id: "ignore-stale", on: "ignoreEntry",
  condition: { where: { operand: "ignoreEntry.status", op: "equals", value: "stale" } },
  result: { message: "Ignore entry '{id}' matches nothing." } }
```

`stale` is only computed by full runs.

## Failure policy

| Key | Values | Default |
|---|---|---|
| `failures.brokenCode` | `error`, `warning`, `info`, `off` | `warning` |
| `failures.kernelFault` | `error`, `warning` | `error` |

Broken code means syntax errors, Go package load errors, TypeScript
diagnostics, Dart analyzer errors, unreadable files and missing
dependencies (deduplicated per language and specifier). A kernel
fault is a single `backbone/kernel-fault` result that points to the
crash report. See [Results](results.md).

## Editor options

| Key | Values | Default |
|---|---|---|
| `lsp.graphDiagnostics` | `withholdStaleFiles`, `showStale`, `off` | `withholdStaleFiles` |
| `lsp.showSuppressed` | `true`, `false` | `false` |

Graph-wide results come from the last full run. For a file whose
editor text differs from what that run analysed,
`withholdStaleFiles` hides them until the next run, `showStale` shows
them with a `(stale)` suffix, and `off` never shows graph-wide
results (file-local results still show). `showSuppressed` shows
suppressed results as faded hints. See [LSP and editor](lsp-and-editor.md).
