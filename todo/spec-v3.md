# HOC Backbone Specification (Draft v3.12)

Status: draft. Date: 2026-12-15. Package and CLI name: `backbone`.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are used as in RFC 2119. Sections and blocks marked *(informative)* are not normative; everything else is. JSON blocks show the JSON equivalent of `.mts` object literals or the canonical shape of artifacts, pretty-printed and with keys in reading order (files on disk are JCS, §11.2); a block that starts with `"key":` is a member of the config object. A normative example that states its context is a conformance fixture (§24) with exactly that context; other examples illustrate syntax. Hashes in examples are placeholders the fixture recomputes.

**Document map.**

| Part | Sections | Content |
|---|---|---|
| I. Core | §1–§18 | Configuration, scanning and adapters, nodes and edges, IR, rules, diagnostics, lifecycle, artifacts. |
| II. Extensions | §19–§21 | Hooks and tags (deferred, §19), code generation (deferred, §20), commands (deferred, §21). |
| III. Tooling | §22–§25 | Output, reports and LSP, performance and caching, conformance, consolidated code table. |
| IV. Runtime | §RT1–§RT6 | Companion document `spec-v3-runtime.md`: the runtime execution state machine (separate conformance profile). |
| Appendices | A–C | Schemas (normative). This version has no presets (§4) and no builtin generators (§20). The prototype mapping (informative) is in `spec-v3-prototype-mapping.md`. |

**Architecture.** One kernel, written in Go, drives native **language adapters** (§6.4) through a versioned protocol (§6.5). The kernel MUST satisfy Parts I–III and §24; adapters MUST satisfy §6.4–§6.6; runtime libraries satisfy Part IV.

---

# Part I. Core

## 1. Terminology

| Term | Meaning |
|---|---|
| **Kernel** | The `backbone` program (CLI and LSP server), written in Go. |
| **Language adapter** | A per-language program built on native tooling that harvests files for the kernel (§6.4–§6.6). |
| **Scan set** | The files the kernel harvests and lists in the IR (§6.1). |
| **Declaration** | A top-level construct in a scanned file, or a member (R7), identified by a declaration id (§9). |
| **Node** | A tracked entity of a node type: a declaration whose type matches a tracked type, or a declaration of a `languagePrimitives.…` type (§8). |
| **Node type** | A dotted name defined by a leaf of the `nodeTypes` tree: a tracked type or a `languagePrimitives.…` primitive (§8.1). |
| **Edge** | A directed relation between two nodes with a kind (`call`, `contains`) and provenance (`declared`, `observed`) (§10). |
| **Helper** | An untracked function, method or class of a scanned file; paths through helpers collapse into node-to-node edges (§10.4). |
| **IR** | The canonical, versioned description of the scan set (§11). |
| **Rule** | A config-defined violation condition identified by a rule id (§13). Directory entries are rules too. |
| **Result** | A reported violation from a rule, a hook or a kernel diagnostic (§17); there are no "pass" results. |
| **Hook** | A configured user command the kernel runs after building the IR (§19). Identified by its **name**. |

**Positions and ranges.** A position is `[line, column]`, both 1-based, column counted in Unicode code points. A range is `{ "start": <pos>, "end": <pos> }` with `end` exclusive (the position just after the last code point). Positions compare lexicographically. Adapters convert from their native offsets (UTF-16 for TS, bytes for Go and Dart); the LSP converts to UTF-16.

**Paths.** Every path in config, IR, results and artifacts is normalised: relative to the repo root; no leading `/` or `./`; no `..` segments (a config path with `..` is a validation error; module specifiers are not config paths); separator `/` on every OS; no trailing `/`; Unicode NFC; `"."` names the repo root as a directory. A file outside the repo and not below a `node_modules` directory is written `outside:` + its real path relative to the repo root (`outside:../shared/x.mts`), the only form with `..`. Paths come from directory listings; matching is case-sensitive, so a walk root must match the on-disk case.

**Symlinks.** Scanning never follows symlinks: a symlinked file or directory inside a declared directory is skipped and not listed. Module resolution (config modules and adapters resolving imports) follows symlinks, so pnpm and workspace links work; a resolved module is identified by its real path (§4.4).

**Composite keys and escaping.** Every key built from several parts uses one scheme. `esc_R(s)` replaces every `%` and every character of the reserved set *R* in *s* by `%` and two upper-case hex digits per UTF-8 byte (`#` → `%23`, `.` → `%2E`, `@` → `%40`, `|` → `%7C`, `[` → `%5B`, `]` → `%5D`, `~` → `%7E`, `%` → `%25`). Structural separators inserted by the kernel are never escaped; parts already built by this table (node ids, declaration ids) are inserted unchanged. Fields holding a path or specifier store it unescaped; every `name` field (IR, ignore entries, results, hook results) holds the escaped §9 name.

| Key | Form | Escaping of parts | Split rule | Defined in |
|---|---|---|---|---|
| Declaration name | segments and structural parts (`import:`, `.`, `[i]`, `@k`, …) | segment: `esc` with `{ # @ | ~ }`; member keys and Go map keys add `{ . [ ] }` | `@k` suffix = after the last `@` | §9.1 |
| Declaration id | `decl:` *P* `#` *N* | *P* = `esc` of the path with `{ # | ~ }`; *N* = the name | first `#` | §9.1 |
| Nested node id | *C* `~` *K₁* `.` *K₂* … | *C* = containing backbone-id; *Kᵢ* = `esc` of a props key with `{ . ~ [ ] # | }`, or a decimal array index | §8.5 |
| Edge key | *F* `|` *T* `|` *kind* | *F*, *T* = backbone-ids; an unresolved *T* (§10.6) is `esc` with `{ | }` | first and last `|` | §10.5 |
| Import key | *P* `#` *S* | *P* = `esc` of the importing path with `{ # | ~ }`; *S* = specifier, unescaped | first `#` | §11.8 |
| External reference | `ext:` *M* `#` *N* | *M* = `esc` of the module with `{ # | ~ }`; *N* = the exported name, `esc` with `{ # @ | ~ }` | first `#` | §8.2 |
| Tag target | `node:`*id* · *declaration id* · `edge:`*edge key* · `file:`*path* · `repo` | parts as above; *path* unescaped | first `:` | §19.6 |

Backbone-ids are kernel-generated (§8.5): a top-level node’s backbone-id is its declaration id; a nested node’s is the container’s backbone-id plus `~` plus the props path. They never contain `|` or an unescaped `%`. Example: the import `import db from "#internal/db"` in `src/a~b.ts` has the declaration id `decl:src/a%7Eb.ts#import:%23internal/db` and the import key `src/a%7Eb.ts##internal/db`.

---

## 2. Purpose, scope and principles

### 2.1 Scope

This specification defines a language-agnostic **IR** of the declared parts of a repository, a **configuration language** (`backbone.config.mts`) that declares what is tracked and constrains it, the **language adapter** boundary (§6.4–§6.6), the kernel's **lifecycle** (§16), **artifacts** and **exit codes**, and a companion **runtime** (Part IV). Out of scope: product RBAC/ABAC semantics, transport protocols, database introspection internals, and the Deferred items.


### 2.2 Principles

1. **Two independent axes.** Every declaration is classified by node type and by language primitive; rules can target either, and primitives can be node types (§7, §8.1, §13.4).
2. **Declared scope only.** The kernel scans only the declared directories and tracks only the declared node types (§6.1).
3. **Facts, not policy.** The kernel computes facts. Every verdict about the user's architecture is a rule written in config; the kernel has no built-in checks and no built-in node types.
4. **Empty configuration does nothing** (§2.3).
5. **Determinism.** An identical input closure gives byte-identical canonical bodies (§11.1).
6. **Read-only check.** Nothing in a check-like run writes the source tree (§3.8); `prep` behaves like `check` in this version (§20); housekeeping writes only `.gitignore` and a created config (§3.3–§3.4).
7. **Plugins are not policed.** Hooks are ordinary user commands; the kernel only namespaces their data and reports what it observes (§19).
8. **Explicit exceptions.** Suppressions are explicit, reasoned and scoped to rules and subjects (§14).
9. **Graceful failure.** Broken code, missing adapters and kernel faults are recorded in the artifacts and never prevent writing them (§15).

### 2.3 The empty-configuration rule (normative, stated once)

A configuration is **empty** when its lowered form (§4.5) has no keys, or when no `backbone.config.mts` exists. Emptiness needs the config to be read: a file whose bytes equal a template of §3.4 is empty without parsing; any other file is parsed through the TS adapter (§4.2). With an empty configuration, every command runs only S0, S1 and S8 (§16.1) and:

- scans **nothing** and runs no adapters, rules or hooks, so there are no results and no kernel diagnostics;
- deletes `types/repo.d.ts` and `reports/` and writes an **empty IR** (§11.3 with empty arrays and zero counts), the empty graph files (§18.4), `config.json` as `{}` and `inputs.json` listing the config file if it exists (§4.6), the note (§3.7), and, for commands that have an evaluation output (§16.2), one with empty result arrays;
- prints **nothing** except tool errors (§15.2) and the IR printed by `backbone ir`; the LSP publishes no diagnostics; the exit code is **0** unless a tool error occurs.

A **non-empty configuration without directories** (no `directories` entry other than `ignore` entries) is valid but scans nothing: the kernel runs every state over an IR without files, writes the note, and reports `backbone/config/no-directories` (warning). A configuration whose directory entries match no files also has an empty scan set but gets neither the note nor that warning. With an empty scope a language gets no adapter request. Every other part of the spec assumes a non-empty configuration.

## 3. Repository layout and housekeeping

### 3.1 Repo root

The repo root is the `--root` argument if given; otherwise the nearest ancestor of the working directory (inclusive) that contains `backbone.config.mts`; otherwise the nearest ancestor that contains `.git`; otherwise the working directory.

### 3.2 The `.backbone/` directory

Everything the kernel writes on its own, apart from §3.3–§3.4, goes under `.backbone/`:

| Path | Content |
|---|---|
| `NOTE.md` | Written when no directories are declared (§3.7); deleted otherwise. |
| `artifacts/config/config.json`, `inputs.json` | Lowered configuration and resolved config input files (§4.6). |
| `artifacts/ir/ir.json` | The final IR (§11). Written once per run, in S8. |
| `artifacts/run/<runId>/` | Per-run working files: `ir.hooks.json` (the IR handed to hooks). Deleted at the end of the run. |
| `artifacts/eval/evaluation.json` | Evaluation output (§17). |
| `artifacts/graph/graph.json`, `graph.mmd`, `graph.dot` | Graph visualisation (§18). |
| `artifacts/crash/<runId>.json` | Crash report (§15.5). |
| `artifacts/hooks/<hookName>.log` | Captured hook log output (§19.4). |
| `hooks/<hookName>/` | Reserved state directory for each hook (§19.10). |
| `reports/backbone-report.json`, `backbone-report.md` | Reports (§22.2). |
| `types/repo.d.ts` | Generated repo-specific type unions (§3.6). |
| `cache/` | Caches (§23). Deleting it never changes outputs. |
| `lock` | Run lock (§3.8). |

In these paths a qualified hook name `p/g` is written `p%2Fg` (`artifacts/hooks/zod%2Fschemas.log`), so it never nests under a root `p`. Crash reports of earlier runs are kept; implementations MAY prune them to the 20 most recent.

### 3.3 The managed `.gitignore` block

Unless housekeeping is skipped (§3.5), every command (the LSP server: once at startup) maintains a managed block in the root `.gitignore`, holding the run lock (§3.8): in S0 it creates a missing config and writes the block (§3.4 item 1); the config line is removed at the end of S1, once lowering has decided emptiness (§3.4 item 2):

```text
# >>> backbone (managed) >>>
.backbone/
backbone.config.mts
# <<< backbone (managed) <<<
```

1. **Location.** If `.gitignore` does not exist, it is created containing only the block. If it has no block, the block is appended at the end (adding a final newline first if missing). Otherwise the block is rewritten in place.
2. **Scope.** The tool reads and writes only the lines between the markers. Lines outside the block are never modified, reordered or removed. A user who wants to ignore the config permanently adds their own line outside the block.
3. **Content.** `.backbone/` is always in the block, even if a line outside also ignores it. `backbone.config.mts` is in the block only from the run that generated the config until a run finds the configuration non-empty (§3.4). The block contains nothing else.
4. **Malformed markers.** More than one start or end marker, a start without an end, an end before the start, or a marker line with other text on it, is the tool error `backbone/gitignore/markers-invalid`. The tool then does not modify `.gitignore`.
5. **Idempotence.** The file is written only if the block content changes. Existing line endings are preserved (CRLF stays CRLF); a new file uses LF. The final-newline state of the file is preserved.

### 3.4 The generated config and the config line

1. **Missing config.** If `backbone.config.mts` does not exist, the tool creates it with exactly one of the templates below and adds `backbone.config.mts` to the block. The run proceeds with the empty configuration.
2. **Changed config.** If the block contains `backbone.config.mts` and the configuration is no longer empty (§4.5), the tool removes that line from the block. A config on which S1 stops with a tool error (unparseable, not static, invalid) counts as changed; the line is removed before the run stops. Whitespace, comments, type imports and `satisfies` wrappers never count as a change, because emptiness is decided on the lowered form.
3. If the user deletes a generated config, the next run recreates it and re-adds the line. If a config exists and the block has no config line, the tool never adds one.
4. A `backbone.config.mts` line outside the block is never touched.

Templates (exact bytes, LF line endings). If the package `backbone` resolves from the repo root (§4.3), the typed template is written:

```ts
import type { BackboneConfig } from "backbone";

export default {} satisfies BackboneConfig;
```

Otherwise the untyped template is written, so a fresh clone never contains an import that cannot resolve:

```ts
export default {};
```

### 3.5 Skipping housekeeping

Housekeeping (§3.3, §3.4) is skipped when `--no-housekeeping` is given, when the environment variable `BACKBONE_NO_HOUSEKEEPING` is set to a non-empty value, or when `CI` is set to a value other than empty, `0` or `false` (case-insensitive). When skipped, the tool neither reads nor writes `.gitignore` and creates no config file; a missing config is treated as empty in memory. Writes under `.backbone/` still happen.

### 3.6 Types

- The config types (`BackboneConfig`, `Rule` and the rest of Appendix A.1) are shipped in the `backbone` npm package. Configs import them from there: `import type { BackboneConfig } from "backbone"`. The config never imports from `.backbone/`.
- On every run with a non-empty configuration the kernel writes `.backbone/types/repo.d.ts`, a module augmentation that narrows names to the repo's lowered config:

```ts
declare module "backbone" {
  interface RepoNames { nodeType: "Functionality" | "Util"; hook: "team-owners" | "zod/schemas" }
}
export {};
```

- The package types use `RepoNames["nodeType"]` and `RepoNames["hook"]` where present and fall back to `string` otherwise. A repo opts in by adding `.backbone/types/*.d.ts` to a tsconfig `include`.

### 3.7 The note

When the configuration has no non-`ignore` directory entry (empty configuration, or no directories, §2.3), the kernel writes `.backbone/NOTE.md` in S8 with exactly these bytes (LF line endings); on every other completed run it deletes the file:

```text
# Backbone: nothing is scanned yet

Backbone scans only what backbone.config.mts declares. Add at least one
entry to "directories" and declare the node types to track in "nodeTypes"
(a tracked type or a language primitive such as
"languagePrimitives.ts.function.exported").
```

### 3.8 Concurrency and write points

- A run holds an exclusive advisory lock on `.backbone/lock` from the start of S0 until the end of S8. A second run prints `backbone: waiting for lock` to stderr and waits, without timeout; the LSP cancels its own queued runs instead. The lock is released when its process dies. When housekeeping is skipped (§3.5) the lock is still taken.
- Every file the kernel writes (artifacts, `.gitignore`, the generated config) is written to a temporary file in the same directory and renamed into place, so readers never see a partial file.
- **Write points** are the "Writes" column of §16.1, plus the crash report of an uncontained crash, written when it happens. What a cancelled or failed run leaves: §22.3, §15.2. LSP full runs hold the lock from S1 and also perform the S1 config-line removal.
- Hooks read the per-run files under `artifacts/run/<runId>/`, never `ir.json`.

## 4. Configuration file

### 4.1 Location and shape

- The configuration MUST be the file `backbone.config.mts` at the repo root. No other name or format is supported.
- Its default export is the configuration object. The root configuration MUST NOT contain `name` (`backbone/config/invalid`).
- All top-level keys are OPTIONAL. Unknown top-level keys are the tool error `backbone/config/unknown-key`, except keys starting with `x-`, which are ignored and dropped during lowering. `version`, if present, MUST be `1`.

| Key | Section | Key | Section |
|---|---|---|---|
| `version` | §4.1 | `ignore` | §14 |
| `directories` | §13.7 | `hooks` | §19 |
| `rules` | §13 | `lsp` | §22.3 |
| `failures` | §15.6 | `limits` | §19.9 |

The complete schema is in Appendix A.1.

### 4.2 Static evaluation

The config is **parsed and evaluated statically, never executed**. The kernel obtains the syntax tree of each config module from the TS adapter's `parse` operation (§6.5; syntax only, no type check) and evaluates it itself; no JavaScript runtime is involved. Allowed constructs:

- `import type` declarations (ignored);
- value imports (default and named; namespace imports are `backbone/config/not-static`) of other static config modules (§4.3);
- top-level `const` declarations, with optional type annotations, whose initialiser is statically evaluable;
- in the root module, exactly one `export default <expr>`; in other modules at most one; named exports (`export const`, `export { … }`) for use by importers;
- wrappers that are stripped: parentheses, `as const`, `as T`, `satisfies T`, `<T>expr`, non-null `!`;
- JSON-compatible literals: object literals with identifier, string or numeric-literal keys; array literals; strings; template literals without substitutions; numbers; unary minus on a number; `true`, `false`, `null`;
- references to imported bindings and top-level consts, and property access with identifier or string-literal keys on statically known objects (`config.rules`, `x["a-b"]`);
- spread in object literals (shallow, later properties win) and array literals, where the operand resolves to an object or array respectively.

Everything else is the tool error `backbone/config/not-static` (with file and range): calls (including `require`), `new`, conditionals and logical operators, template literals with substitutions, computed keys, shorthand methods and functions, `process` or environment access, side-effect imports, dynamic `import()`, `let`/`var`, and any other statement or expression.

### 4.3 Module resolution

- **Relative specifiers** (`./`, `../`) resolve against the importing file. If the specifier has no extension, the kernel tries, in order, `.mts`, `.ts`, `.mjs`, `.js`, then `/index` with the same extensions.
- **Package specifiers** resolve by looking for `node_modules/<package>` in the importing file's directory and its ancestors (up to the filesystem root), then applying the package's `package.json` `exports` map with the conditions `backbone`, `import`, `default` (Node.js resolution algorithm, conditions tried in that order); without `exports`, the subpath is resolved like a relative specifier from the package directory, and a bare package name uses `main`.
- The resolved file MUST have one of the extensions `.mts`, `.ts`, `.mjs`, `.js` and MUST be statically evaluable source. `tsconfig` path aliases are not used for config imports.
- Resolution follows symlinks (§1). Two specifiers that resolve to the same real path are the same module.
- Each module is evaluated once per run. An import cycle is `backbone/config/import-cycle`; an unresolvable import is `backbone/config/import-not-found`.

### 4.4 Source identity

Every module has a **source id**: `npm:<name>@<version>/<subpath>` if its real path has a `node_modules` segment (`<name>` and `<version>` from the nearest enclosing `package.json` with a `name`, `<subpath>` relative to its directory); otherwise its repo path, or its `outside:` path (§1). An exported value's source id appends `#<export>` (`#default` for the default export). Two installs of the same package version at different real paths have the same source id and are treated as one module (the first in resolution order is used); if their bytes differ, the run stops with `backbone/config/invalid`.

### 4.5 Lowering and emptiness

Lowering turns the root module into one **lowered configuration** in these steps:

1. Evaluate the root module statically (§4.2).
2. Flatten and expand per §5.
3. Validate the result against Appendix A.1 and the per-section rules (selectors, predicates, masks, ids, references).
4. Add `source` to every identified item (§5.5). Drop `x-` keys.
5. Normalise: drop `version`; drop every top-level key whose value is an empty array or empty object.

The configuration is **empty** iff the lowered configuration is `{}`. Thus `{}`, `{ version: 1 }` and `{ rules: [] }` are empty.

### 4.6 Config artifacts and `configHash`

- `.backbone/artifacts/config/config.json`: the lowered configuration in canonical JSON (§11.2).
- `.backbone/artifacts/config/inputs.json`: `[{ "source": "<source id of the module>", "sha256": "<hex>" }]` for every evaluated module, sorted by `source`. Informational.
- `configHash` = `"sha256:" + hex(SHA-256(canonical lowered config bytes, without the trailing LF))`. It is part of the IR's canonical body.

---

## 5. Configuration lowering

### 5.1 Node type tree

`nodeTypes` in the evaluated configuration is a tree (§8.1). Lowering flattens it: an object carrying a `type` key is a **leaf** (one node type definition); an object without a `type` key is a **group** whose values are subtrees. The leaf's key in its parent object is the node type name. Flattening yields the flat node type map used everywhere else in this specification.

- Leaf names MUST match `^[A-Z][A-Za-z0-9]*$`; group keys MUST match `^[A-Za-z][A-Za-z0-9_-]*$`. Anything else is `backbone/config/invalid`.
- A group with no leaves below it is `backbone/config/invalid`.
- The same leaf name twice in the tree is `backbone/config/invalid`. The same `type` value declared by two leaves is `backbone/config/invalid`.

### 5.2 Type values as selectors

Where rule subjects and directory containment accept selectors, the evaluated configuration may also contain node type objects instead of selector strings:

- An object with a `type` key expands to the node type whose leaf declares that `type` value. A `languagePrimitives.` value expands to that selector term (§13.4). A `type` value no leaf declares expands to nothing and is then caught by the usual unknown-type validation.
- An object without a `type` key is a subtree reference and expands to every leaf below it, in tree order.

The lowered configuration stores selector strings only; expansion is a lowering step.

### 5.3 Ids and references

Declared ids (rule ids, directory entry ids, ignore entry ids) MUST match `^[a-z0-9][a-z0-9._-]*$` (hook names: `^[a-z][a-z0-9-]*$`). The first segments `backbone/` and `hook/` are reserved for kernel diagnostics and hook results. Rule ids and directory ids share one namespace; hook names and ignore ids each have their own. A duplicate within a namespace is `backbone/config/duplicate-id`.

References to ids (ignore `rules`) MUST resolve to an existing id, else `backbone/config/unknown-reference`; rule ids in ignore entries are the exception: an unknown id produces the warning `backbone/config/stale-reference` and that id is inert (§14.3). Tag paths naming an unconfigured hook simply resolve to absent values (§19.11).

### 5.4 Severity precedence

The final severity of a result is computed in this order; each step replaces the previous value:

1. **Base**: the rule's `result.severity`, `error` for directory containment results, the severity a hook gives its result, or the kernel diagnostic's default (§25).
2. **Class default** for broken-code and kernel-fault diagnostics: `failures.brokenCode` / `failures.kernelFault` (§15.6).
3. CLI `--severity <ruleId>=<level|off>` (repeatable). `<ruleId>` may be any rule or directory entry id, a kernel diagnostic id from the code table (§25), or a hook result id `hook/<hookName>`; `off` disables it entirely (not evaluated, or the diagnostic or hook result is dropped before suppression). `backbone/kernel-fault`, broken-code ids and tool-error ids are restricted: naming one is `backbone/tool/usage`. `backbone/hook/timeout` here means its diagnostic form. An unknown id is `backbone/config/stale-reference` (§17; not checked with an empty configuration, §2.3).
4. The ignore list (§14): suppression, or `downgradeTo`, which can only lower the severity.

### 5.5 Source tracking

Every rule, directory entry, ignore entry and hook in the lowered configuration carries `"source": "<source id>#<binding>"` of the object that declared it, where `<binding>` is the export name (`default` for the default export), or the top-level `const` name for a literal in a non-exported `const`; a node type carries the `source` of the module that declared its leaf (for values reached through spread or const references, the module that wrote the literal). Results carry the `source` of their rule or hook. Kernel diagnostics carry no `source`.

## 6. Scan scope and language adapters

### 6.1 The scan set and the three tiers

Nothing is scanned unless the configuration declares it. The **scan set** is the set of regular files *p* such that:

1. *p* is **reached** by the walk of at least one non-`ignore` directory entry (§13.7) whose mask matches *p*: the walk starts at the entry's **walk root** (its leading wildcard-free segments; the empty path for a mask that starts with a wildcard) and descends, skipping excluded paths (§6.2) and symlinks (§1);
2. the governing entry of *p* (§13.7.2) is not an `ignore` entry;
3. *p* is not a config module evaluated in this run (§4) and not under `.backbone/`.

If a walk root or one of its ancestors below the repo root is a symlink, that entry walks nothing and the kernel reports `backbone/config/directory-symlink` (warning). A mask such as `*.types.*` (normalised to `**/*.types.*`) walks from the repo root. If `directories` contain no non-`ignore` entry, the scan set is empty (§2.3).

**Tiers.** The kernel and adapters touch files in exactly three ways:

| Tier | Files | Access | Appears in the IR |
|---|---|---|---|
| **Scanned** | The scan set. | Read, hashed, harvested. | `files` entries and everything derived from them. |
| **Walked** | Every file and directory the walks visit (directory entries), including files removed by rules 2–3; plus the `.gitignore` files of §6.3 and the `go.mod` probe of §6.2. | Directory listing and stat (size, modification time). | Nothing. |
| **Resolution** | Any file inside or outside the repo: config modules (§4.3), tsconfig chains, `package.json` files and `node_modules`, `go.mod`/`go.sum`/`go.work` and the Go module cache, unscanned repo sources that define types, imported modules or inlined constants (§8.2). | Read as needed. | Only as `imports[].resolved` (a repo path, possibly outside the scan set) and `external`, `ext:` references, and inlined constant values in `props`. |

No other access happens; hook file-change detection (§19.10) uses the walked tier. Everything in the three tiers belongs to the run's input closure (§11.1).

### 6.2 Always-excluded paths and opt-in

During every walk the kernel skips, at any depth below the walk root:

- directories named `node_modules`, `.git` and `.backbone`;
- Go `vendor/` directories (a directory named `vendor` whose parent contains a `go.mod`);
- Dart `.dart_tool/` directories;
- every file and directory matched by the repo's `.gitignore` files (§6.3).

An excluded directory is not entered by any walk, so nothing below it is scanned or walked (resolution may still read it). **Opt-in:** exclusions are tested only strictly below a walk root; the walk root itself and its ancestors are never tested. A directory entry whose literal path names an excluded folder therefore opts it back in (`vendor/github.com/acme/lib`); broad masks (`**`, `src/**`) never do. Exclusions still apply below an opted-in walk root (a `node_modules` nested inside an opted-in package is skipped), except that a `.gitignore` pattern from a file at or above walk root *W* is disregarded below *W* if it matches *W* or an ancestor of *W*, or ends in `/**` and its part before `/**` does: with `gen/` or `gen/**` in the root `.gitignore`, an entry for `gen` scans `gen/api.ts`, while `*.log` still excludes `gen/x.log`. `.backbone` can never be opted in: a walk root at or below `.backbone` is `backbone/config/directories-invalid`.

### 6.3 Reading `.gitignore`

- The kernel reads the `.gitignore` file in the repo root and in every directory it enters or passes through on the way from the repo root to a walk root. `.gitignore` files inside excluded directories are not read, except at and below an opted-in walk root (§6.2), whose own `.gitignore` is read (those of its excluded ancestors are not). `.gitignore` files above the repo root (when the repo root lies inside a larger git work tree, §3.1) are not read either, so the scan never depends on files outside the repo.
- Patterns follow gitignore(5): blank lines and lines starting with `#` are skipped; trailing unescaped spaces are trimmed; `\` escapes a leading `#` or `!` and a trailing space; a pattern containing a `/` other than a trailing one is anchored to the directory of its `.gitignore`, otherwise it matches a name at any depth below that directory; a trailing `/` matches directories only; `*`, `?` and `[…]` do not match `/`; `**` matches across directories in the leading (`**/x`), trailing (`x/**`) and middle (`a/**/b`) forms.
- **Precedence.** A path is tested against the patterns of every applicable `.gitignore` from the repo root down to the path's directory; within one file and across files, the last matching pattern wins, so a deeper file overrides a shallower one. A pattern starting with `!` re-includes a path a previous pattern excluded, but cannot re-include a path whose parent directory is excluded (that directory is never entered).
- Only `.gitignore` files are read. `.git/info/exclude`, `core.excludesFile` and other machine-specific sources are not, and no git binary or index is consulted; a tracked file that a `.gitignore` pattern matches is still excluded. The `.gitignore` files themselves are ordinary files: they are in the scan set only if a directory entry reaches them.

### 6.4 Language adapters

| Language | Default extensions | Adapter executable | Built on |
|---|---|---|---|
| `ts` | `.ts`, `.tsx`, `.mts`, `.cts` | `backbone-adapter-ts` | tsgo, the TypeScript 7 native compiler (parser, binder, checker) |
| `go` | `.go` | `backbone-adapter-go` | `go/packages`, `go/ast`, `go/types` (needs the `go` command) |
| `dart` | `.dart` | `backbone-adapter-dart` | the Dart `analyzer` package (needs the Dart SDK) |

- **Enabled languages.** A language is enabled exactly when the scan set contains at least one file with one of its default extensions (the table above, fixed). A scanned file whose extension belongs to no language gets `"language": "other"` and no declarations.
- **Location.** For language `<lang>` the kernel uses the first of: the absolute path in the environment variable `BACKBONE_ADAPTER_<LANG>` (upper case); `adapters/backbone-adapter-<lang>` (`.exe` on Windows) next to the kernel executable; `backbone-adapter-<lang>` on `PATH` (with `PATHEXT` on Windows). The kernel MAY link an adapter into its own process instead; it MUST then behave exactly like the executable, including its `--describe` output.
- **Versioning.** `backbone-adapter-<lang> --describe` prints one JSON object and exits 0:

```json
{ "adapter": "backbone-adapter-go", "adapterVersion": "1.4.0", "protocol": 2,
  "language": "go", "toolchain": { "name": "go", "version": "go1.24.3" } }
```

  `protocol` is the major version of the adapter protocol (§6.5); the kernel MUST use only adapters whose `protocol` equals its own. `toolchain` is `null` when the adapter cannot find its toolchain. Optional `immutableRoots`: absolute directories whose contents are fixed by the versions (the toolchain installation, the Go module cache); reads below them leave the read set (§23). The other values are recorded in `meta.adapters` (§11.12), where a `null` toolchain is omitted.
- **Distribution.** Every kernel distribution includes the TS adapter, because config modules are parsed by it (§4.2). The Go and Dart adapters MAY be separate downloads.
- **Missing or incompatible adapter.** If an enabled language with at least one scanned file has no adapter at any location, or `--describe` fails, reports a different `protocol`, or reports `toolchain: null`: every scanned file of that language gets no declarations and `unsupported: [{ "kind": "adapter-missing" }]`, and the kernel reports one warning for the language, `backbone/adapter/missing` (not found, or no toolchain) or `backbone/adapter/incompatible` (describe failed or protocol mismatch), with the locations tried in `detail`. If a config file must be parsed (it is not a template, §2.3) and the TS adapter is missing or incompatible, the run stops with the tool error `backbone/config/parser-missing`.
- **Adapter failure.** An adapter that, during a request, exits non-zero, writes invalid output, violates §6.5, or exceeds `limits.adapterTimeout` (default 600 s) is a kernel fault `backbone/adapter/crash` (§15.4): each file in `emit` that has no valid file record gets an error entry of class `kernel`; valid records already received are kept. A failed `parse` request is the tool error `backbone/tool/crash`.
- Generic parsers such as tree-sitter MUST NOT be used by adapters.

### 6.5 Adapter protocol (version 2)

**Transport.** The kernel runs the adapter with one argument, the operation (`harvest` or `parse`), writes one JSON request to its stdin and closes stdin. The adapter writes NDJSON (one JSON object per line, UTF-8, LF) to stdout and free-form log text to stderr (kept in the crash report on failure, otherwise discarded). The working directory is the repo root. Exit code 0 means the output is complete. Unknown fields are ignored; a missing required field, a record out of order or a missing `end` record is a protocol violation (§6.4).

**Harvest request.**

```json
{ "protocol": 2, "op": "harvest", "repoRoot": "/work/app", "language": "go",
  "scope": ["internal/core/money.go", "internal/features/billing/plans.go"],
  "emit": ["internal/core/money.go", "internal/features/billing/plans.go"],
  "settings": { "extensions": [".go"], "trackedTypes": [ { "signature": "Functionality", "nodeType": "Functionality" } ] } }
```

- `scope`: every scanned file of that language, sorted. References and `ref` values may name declarations of any file in `scope`; a reference to anything else is a protocol violation (§6.4).
- `emit`: the files to produce records for, a sorted subset of `scope` (all of it on a cold run; the members of changed units on a warm run, §23; one buffer in an LSP buffer run, §22.3).
- **Emit independence.** The record of a file MUST depend only on that file, `scope`, `settings`, `overlays` and the input closure (§11.1), never on which other files are in `emit`. Warm, cold and LSP runs therefore produce identical records.
- **Request-level output.** `package` and `unit` records and diagnostics with no scanned file in `path` depend only on `scope`, `settings`, `overlays` and the input closure; the adapter writes them on every request. A warm run with an empty `emit` still sends one request per language whose `scope` is non-empty.
- `settings`: fixed per language, with no configuration input. `extensions` is the language's default extensions (§6.4). `tsconfig` (TS only) is the §6.6 discovery result. `trackedTypes` is the flattened leaf list of `{ "signature", "nodeType" }` pairs from §8.1, in leaf-name order; tracked entries are referred to by their index in it. Build context values (§6.6) are fixed constants and are not sent.
- `overlays` (optional, LSP buffer runs only): `[{ "path", "text" }]`, unsaved editor contents that replace those files' bytes.

**Harvest output**, in this order: zero or more `package` records (sorted by `path`), zero or more `unit` records, one `file` record per file in `emit` (in `emit` order), zero or more `diagnostic` records (sorted by `path`, `range.start`, `id`; file-less ones first), then exactly one `end` record.

| Record / field | Meaning |
|---|---|
| `package`: `path`, `importPath`?, `name`? | A Go package directory with its import path and package name (§6.6; `p` when `p` and `p_test` share the directory). Other adapters emit none. |
| `file`: `path`, `contentHash` | The path and `"sha256:<hex>"` of the bytes read (overlay text when overlaid); `"unreadable"` if the bytes cannot be read (then every other field is empty or `false`, and the file gets a `backbone/harvest/unreadable` diagnostic). |
| `generated`, `skipped`? | `generated`: the Go header of §7.4 (always `false` for other languages). `skipped`: `"build-constraints"` for Go files outside the build context (no declarations then). |
| `declarations` | In source order. `name` is the final, escaped §9 name with `@k` suffixes. `primitive` is the catalog category (§7.3, §7.4; `node` for R2 matches). `exported` (R6), `range` (§9.4), optional `member` and `container` (the container's name, R7), `component`, `tracked` (`{ "list": "trackedTypes", "index": <i> }` for the tracked entry that matched, §7.5), `props` and `propRanges` (§8.2, only with `tracked`), `boundTo` and `boundToNested` (for an R5 implementation, the declaration and nested props path of its node, as `from` and `fromNested` of `references`). |
| `props` values | Plain JSON and `$expr` objects as in §8.2, with one adapter-level form: a nested constructor call is `{ "$expr": "node", "constructor", "range", "text", "props" }`; the kernel creates the nested node, sets `ref` to its id and drops `constructor` and `props`. A `ref` holds a declaration id of a scoped file or an `ext:` reference (§8.2); the kernel replaces a declaration id by its node id when the declaration is part of a node. |
| `references` | The occurrences of §10.4 whose target (after rules 1–3) is a declaration of a scoped file, in every declaration, tracked or not (helpers, §10.4), sorted by `range.start`: `from` = the name of the innermost declaration (member or top-level) containing the occurrence; `fromNested` = the props path (array of stored keys, §8.2, and indices, relative to the declaration's props) of the innermost nested constructor call containing it, or `null`; `to` = the target declaration id; `range` of the name token; `via`. `chain` numbers, from 0, the property-access chains of the file that contain a reported reference, in order of each chain's first occurrence; an occurrence outside any chain is a chain of its own; `index` is the 0-based position within the chain, left to right. |
| `imports` | §11.8 fields except `file`. |
| `unsupported` | `[{ "kind", "range"? }]` (§6.7). |
| `unit`: `members`, `reads`, `uncacheable`? | Request-level, sorted by first member: one per resolution unit (TS program, Go package variant, §6.6) with a scoped file. `members`: its scoped files (each in exactly one unit). `reads`, `uncacheable`: §23. |
| `diagnostic`: `id`, `path`?, `range`?, `syntax`?, `detail`? | `syntax: true` marks a diagnostic that means the file could not be parsed (TS syntactic diagnostics, `go/parser` errors, Dart parse errors; §14.4). A broken-code diagnostic (§15.3), `backbone/harvest/dependency-missing` (one per file and specifier, at its first occurrence in that file, §6.7), or `backbone/go/load`. `path` is absent or names a non-scanned file (a `tsconfig.json`, a `go.mod`) for diagnostics that belong to no scanned file. `detail` is the toolchain's text. Diagnostics of files outside `emit` are not written. |
| `end`: `files` | The number of file records written. |

**Parse request** (TS adapter only): `{ "protocol": 2, "op": "parse", "files": [<absolute paths>] }`. Output: one `{ "record": "syntax", "path", "tree", "errors" }` per file in request order, then `{ "record": "end", "files": <n> }`. `errors` lists syntax errors as `{ "range", "message" }`; if it is non-empty, `tree` is `null` and the kernel stops with the tool error `backbone/config/syntax-error` at the first error (source id, range; message in `detail`). `tree` is the TypeScript-ESTree tree with `range` fields in §1 form. The kernel reads only the node types and fields listed in A.6; type-only declarations are skipped. Every other node is emitted with `type` and `range` only; meeting one where a value is needed is `backbone/config/not-static`.

**Division of work.** Adapters do everything that needs the language's tooling and report it in the records above; the kernel does everything else (nodes and their ids, edge assembly, facts, rules and artifacts).

**Determinism.** For identical requests and input closure, an adapter MUST write identical output, independent of time, parallelism, OS and locale.

### 6.6 Language settings

**TypeScript programs.**

- tsconfig discovery is fixed: `["tsconfig.json"]` if that file exists at the repo root, otherwise `[]`.
- Each listed tsconfig defines a program; its project `references` are followed depth-first in declaration order and appended after it (each tsconfig at most once).
- A scanned `ts` file belongs to the **first** program (in that order) whose root file names (after `files`, `include` and `exclude`) contain it; the program's other files are those it loads through imports. Scanned files that belong to no program are processed in one **fallback program** with the compiler options `{ "strict": true, "target": "es2022", "module": "esnext", "moduleResolution": "bundler", "jsx": "preserve", "allowJs": false, "skipLibCheck": true }` rooted at the repo root.
- Module resolution, path aliases (`paths`, `baseUrl`) and JSX settings come from the file's program.
- `.d.ts` files yield only `type`, `import` and `reexport` declarations.
- **Tracked types.** A call whose return type’s name equals a `trackedTypes` signature (§6.5) is a tracked call of that entry’s node type; its props come from the call (§8.2).

**Go modules and build context.**

- **Modules.** If `go.work` exists at the repo root, its `use` directives define the modules. Otherwise the nearest `go.mod` at or above each scanned Go file defines its module. A Go file with no module gets `backbone/go/load`.
- **Packages.** The adapter loads the packages of the scoped files with tests included, with `GOFLAGS=-mod=readonly`, `GOPROXY=off` and `GOWORK` set to the root `go.work` or `off`.
- **Test variants.** Of the variants `go/packages` returns for a directory, the adapter uses `p [p.test]` (or `p` if the package has no in-package tests) for the files of package `p`, and `p_test [p.test]` for the files of the external test package; the synthetic `p.test` main package is skipped. Each file is reported once. References from `p_test` into `p` resolve to the same declaration ids.
- **Build context.** Fixed constants, independent of the host and not configurable: `goos: "linux"`, `goarch: "amd64"`, `cgo: false`, `buildTags: []`. Files excluded by build constraints in this context get `"skipped": "build-constraints"` and no declarations.

**Dart.** Profile `dart`: the catalog is deferred (§9.5). When `dart` is enabled, the Dart adapter reports diagnostics only and every `.dart` file gets `"language": "dart"` and `unsupported: [{ "kind": "catalog" }]`.

**Helpers** (§10.4) need no adapter support beyond reporting the occurrences of untracked declarations; the kernel collapses them. TS helpers are `function` (members included) and `class` declarations, Go helpers `function` and `method` declarations (so an unexported function, or a method called on a value of a scanned type, is collapsed); Dart files have no declarations, so nothing collapses there.

### 6.7 Missing dependencies, type checking and unsupported input

- **Missing dependencies.** Nothing is downloaded. Imports of external modules that cannot be resolved (missing `node_modules`, missing Go module cache entries) produce no per-use diagnostics; the adapter emits one broken-code diagnostic `backbone/harvest/dependency-missing` per file and specifier (module specifier or import path) at its first occurrence in that file, and the kernel records every one as an error entry but gives a result only to the first per (language, specifier) in (`path`, `range.start`) order (§15.3).
- **Type checking.** Adapters always use the type checker for symbol resolution. Emitted diagnostics are only syntactic diagnostics (§6.5) and unreadable files; semantic diagnostics are never emitted. Load failures (`backbone/go/load`, tsconfig diagnostics) are emitted; without a scanned file they become document-level error entries (§11.11).
- **Unsupported input** is recorded in the IR and never produces a result, except the per-language adapter warning of §6.4: files whose extension belongs to no enabled language (`"language": "other"`); files whose adapter is missing (`adapter-missing`); constructs an adapter does not recognise, classified as `statement` (§7.3) and listed in the file's `unsupported` array as `{ "kind": "<adapter-defined kind>", "range" }`.

---

## 7. Classification

### 7.1 Two axes

Every declaration *d* is classified on two independent axes:

1. **Node axis:** `nodeType(d)` is the node type if *d* is produced by a tracked constructor (§7.5), else none.
2. **Primitive axis:** `primitive(d)` is exactly one category from the language catalog (§7.3, §7.4).

### 7.2 Classification rules

- **R1. Value kind, not keyword.** The category is determined by the kind of value the declaration binds. `export const foo = (a: any) => a` is `ts.function`, not `ts.const`. `var Handle = func(ctx context.Context) error { … }` is `go.function`.
- **R2. Constructor-wrapped values are nodes.** If the bound value is a call to a tracked constructor (§7.5), `nodeType(d)` is the constructor's node type and `primitive(d)` is the reserved category `node`, even if the constructor's argument is a function. Destructured bindings are never nodes.
- **R3. Wrapper unwrapping.** Before classifying, adapters strip parentheses, TS `as`/`satisfies`/non-null `!`/angle-bracket assertions and Go `&` on composite literals. They do not look through other calls: `export const f = memoize((x) => x)` is `ts.const`.
- **R4. Nested code belongs to its enclosing declaration.** Closures, class methods, callbacks and inline handlers are not separate declarations (members, R7, excepted). The same attribution applies to edges (§10.3).
- **R5. Named implementations.** In Go (fixed behavior, no configuration): a top-level function referenced exactly once in its file, and that reference is inside the props of a tracked call in the same file (`Handler: handle`), becomes **part of the node of the innermost such call** (a nested node when that call is nested, §8.5): it gets `nodeType` of the node, primitive `node`, and its declaration's `backboneId` is the node's backbone-id. TS and Dart factories do not bind named implementations in this version.
- **R6. Export status.** `exported` is `true` for TS declarations with an `export` modifier, `export default`, or named in a same-file `export { … }` clause without `from`; for Go identifiers starting with an upper-case letter (methods: the method name). Members inherit the container's export status.
- **R7. Members of top-level literals.** These are **members**, each its own declaration with category `function` and `"member": true`: in TS, direct properties of a top-level object literal (the unwrapped initializer of a top-level `const`/`let`/`var` binding or of `export default`) that are method definitions, getters, setters, or properties whose unwrapped value is an arrow or function expression; in Go, direct fields of a top-level composite literal (the value of a package-level `var` spec, including struct literals that are direct elements of a top-level slice, array or map literal) whose value is a func literal. Properties with computed keys and properties of nested literals are not members. If the container is a node (R2), its properties are not members: they are props (§8.2). Properties defined by reference (`{ run: someFn }`) are not members; `someFn` is classified on its own. The container keeps its own category.

### 7.3 Catalog: `ts`

| Category | Declarations |
|---|---|
| `function` | Function declarations (incl. async, generator, overloads, `export default function`); bindings whose unwrapped initializer is an arrow or function expression; `export default` of an arrow or function expression; members (R7). A `function` declaration whose name is PascalCase (first character an upper-case letter) and that syntactically returns JSX additionally carries `"component": true`: a concise arrow body, or the expression of a `return` statement of the function itself (not of nested functions), is, after R3 unwrapping, a JSX element or fragment, or a conditional (`?:`) or logical (`&&`, `||`, `??`) expression with such an operand. |
| `class` | Class declarations and bindings whose initializer is a class expression; `export default class`. |
| `type` | `type` aliases, interfaces, ambient declarations (`declare …`, `declare module`, `declare global`), namespaces that contain only types. |
| `enum` | `enum`, `const enum`. |
| `const` | `const` bindings whose value is not a function, class or node (incl. destructured bindings); namespaces that contain values; `export default` of any other expression; `export =`. |
| `var` | `let`/`var` bindings whose value is not a function, class or node. |
| `import` | Import declarations (incl. side-effect, type-only, `import x = require()` and `import x = A.B`). |
| `reexport` | `export … from`, `export * from`, `export * as ns from`. |
| `directive` | Directive prologues (`"use client"`, `"use server"`, `"use strict"`). |
| `statement` | Any other top-level statement (expression statements, `if`, loops, top-level `await`) and unsupported constructs. |
| `node` | Reserved: produced by a constructor (R2, R5). |

Selector-only pseudo-categories: `component` (function declarations with `"component": true`), `anythingbutfunction` (every category except `function`) and `all`.

### 7.4 Catalog: `go`

| Category | Declarations |
|---|---|
| `function` | `func` declarations without a receiver, except `init`; `var` specs whose value is a func literal (R1); members (R7). |
| `method` | `func` declarations with a receiver. |
| `init` | `func init()`. |
| `type` | `type` specs other than interfaces (incl. aliases). |
| `interface` | `type X interface { … }`. |
| `const` | `const` specs. |
| `var` | `var` specs whose value is not a func literal or node. |
| `import` | Import specs (incl. blank and dot imports). |
| `node` | Reserved: produced by a constructor (R2, R5). |

Selector-only pseudo-categories: `anythingbutfunction` (every category except `function` and `method`) and `all`. Members only exist in category `function`; a member modifier on any category other than `function` or `all` is `backbone/config/selector-invalid`.

A file whose header (before the `package` clause) contains a line matching `^// Code generated .* DO NOT EDIT\.$` gets `"generated": true`. Test files are not special in any language; repos govern them with `directories` entries.

### 7.5 Tracked constructors (Go)

Node creation from code happens only through tracked signatures (§8.1). For Go, a node type leaf whose `type` value is not a `languagePrimitives.` selector declares a **return-type signature**. After loading the scoped packages, the adapter synthesizes a constructor for every top-level function without a receiver whose single result type matches the signature:

- A bare type name matches any package's type of that name, pointer or not.
- A qualified `[*]<import path>.<TypeName>` matches exactly; a leading `*` requires a pointer result. The pointer marker is significant.

Every call to a matched function is a constructor call of that node type; its props come from the call (§8.2). The props argument index is inferred per matched function: the index of the first struct-typed parameter, or 0 when there is none. There are no explicit constructor entries and no default props.

A leaf whose `type` starts with `languagePrimitives.` declares no constructors; it creates primitive nodes instead (§8.1).

Dart defines no tracked types in this version, so Dart files yield no tracked-type nodes. TS tracked types match by return type name (§6.6).

Code that defines the tracked functions themselves is governed with ordinary `directories` entries; the kernel has no special cases for it.

---

## 8. Nodes

### 8.1 Node types

`nodeTypes` is a tree (§5.1): groups nested arbitrarily deep, ending in leaves. A leaf defines one user-defined node type and carries exactly one field, `type`. The kernel attaches no meaning to type names beyond identity.

The `type` value decides how nodes of this type arise:

- **`languagePrimitives.` values are primitive types.** The value is a language-primitive selector (§13.4). Every declaration in the scan set matching it and not already part of a node (R2, R5) becomes a node of this type. Primitive nodes have no props, keep their catalog primitive (they do not become `node`), and their backbone-id is the declaration id (§9.1); the declaration's `backboneId` is set.
- **Any other value is a tracked type.** Every call to a function whose signature matches becomes a node of this type, with props (§8.2). Go: signature matching per §7.5. TS: the call’s return type name is the value (bare type names only, §6.6).

A declaration matched by several primitive types belongs to the first by type name (code-point order); the kernel reports `backbone/config/node-type-overlap` (warning) once per pair of types.

```json
"nodeTypes": {
  "api": {
    "Feature":       { "type": "Feature" },
    "Functionality": { "type": "Functionality" },
    "EntryPoint":    { "type": "EntryPoint" }
  },
  "PublicFunction": { "type": "languagePrimitives.go.function.exported" }
},
"directories": [ { "id": "core", "path": "internal/core", "canNotContain": [] } ]
```

With this config, every exported Go function under `internal/core` is a `PublicFunction` node (e.g. `decl:internal/core/money.go#FormatPrice`); unexported helpers stay untracked declarations (§10.1).

### 8.2 Props extraction

The **props** of a node are the extracted value of its props argument (the inferred argument of a tracked constructor call, §7.5). A call without that argument has no props. Extraction is a total, deterministic function *X* from an expression (after R3 unwrapping) to JSON.

**Plain values** are stored as-is:

| Source | Value |
|---|---|
| String literal; TS template without substitutions; Go interpreted or raw string | string |
| Numeric literal whose value rounds (round-half-even) to a finite IEEE-754 double; unary minus on one; Go rune literal (its code point) | number (serialised per RFC 8785) |
| `true`, `false`; TS `null`; Go `nil` | boolean / `null` |
| TS object literal | object: identifier, string and numeric-literal keys (numeric keys in canonical number form) map to *X*(value); shorthand `{ a }` means `{ a: a }`; method, getter and setter definitions map to a `function` `$expr`; spread of an operand whose *X* is an object merges its entries at that position; later keys win, also among duplicate plain keys |
| TS array literal | array of *X*(element); spread of an operand whose *X* is an array is spliced in |
| Go composite literal of a struct (not a constructor), also behind `&` | object keyed by Go field name as written (keyed form) or by the declared field names (unkeyed form); an embedded field's key is its type name without package and pointer |
| Go composite literal of a map | object keyed by each constant key's string form: string kinds (incl. named string types) as-is, integers in decimal, booleans `true`/`false`, floats in canonical JSON number form; an entry with a non-constant key goes to `$dynamic` (§8.2, whole entry) |
| Go composite literal of a slice or array | array |
| A reference that resolves to a compile-time constant: TS `const` whose initializer extracts to plain data (transitively), TS enum member with a constant value, Go constant (`go/types` constant value, incl. `iota` and typed constant expressions) | the constant's value; property access on an inlined object navigates into it (a missing key gives an `other` `$expr`) |

Inlining follows references transitively, also into files outside the scan set, `node_modules` and the Go standard library (resolution tier, §6.1). A cycle, a depth above 32, or any non-plain value on the way stops inlining of the reference written in the node's file: its value is then a `ref` `$expr` at that reference's range. Every `$expr` therefore describes an expression in the node's file. Go integer constants outside ±2^53 and non-finite numbers are not plain values.

**Non-plain values** are stored as an `$expr` object:

```json
{ "$expr": "function", "range": { "start": [14, 12], "end": [17, 4] }, "text": "async ({ input }) => { return list(input) }" }
```

| Field | Req. | Meaning |
|---|---|---|
| `$expr` | MUST | Kind (closed set below). |
| `range` | MUST | Source range of the expression (in the node's file). |
| `text` | MUST | Source text of the expression with every run of whitespace (incl. newlines) collapsed to one space and trimmed, cut to the first 256 code points. |
| `truncated` | opt | Present (`true`) iff `text` was cut. |
| `ref` | MAY | The resolved reference: a node id, a declaration id (§9) of a scanned file, or `ext:<module>#<name>` (§1) for symbols outside the scan set, where `<module>` is the repo path for repo files, the `outside:` path (§1) for other files outside `node_modules`, the package name with subpath for TS packages (`@scope/pkg/sub`), or the Go import path. |

| Kind | Expression |
|---|---|
| `function` | Arrow function, function expression, method definition, Go func literal. |
| `class` | Class expression. |
| `node` | Call or literal of a tracked constructor: creates a nested node (§8.4); `ref` is its id. |
| `ref` | A reference to a declaration, node or external symbol that is not a compile-time constant. `ref` is always set. |
| `call` | Any other call; `ref` is the callee's reference when it resolves. |
| `new` | TS `new` expression; `ref` as for `call`. |
| `template` | TS template literal with substitutions. |
| `regex` | TS regular-expression literal. |
| `bigint` | TS BigInt literal; Go integer constant outside ±2^53. |
| `jsx` | JSX element or fragment. |
| `undefined` | TS `undefined`, array holes. |
| `spread` | A spread element (array) whose operand is not a plain array. |
| `other` | Anything else (locals, parameters, operators, conditionals, unresolved names, non-finite numbers). |

**Objects with non-plain parts.** A spread whose operand is not a plain object, and a property with a computed key, are listed in source order in the reserved key `$dynamic` of that object (an array of `$expr` objects; for computed keys the `$expr` covers the whole property). Plain parts stay keyed.

**Value ranges.** With `props` the adapter reports `propRanges`: for every value below the props root that is not inside a `$expr` (a nested call's props included, its paths continuing the call's path), its props path (§8.3, with indices) and the range of the expression that produced it; a value inlined from a reference gets that reference's range. "The value's range" means that entry, a `$expr`'s own `range`, else the node's range.

**Key escaping.** Source keys starting with `$` are stored with one extra leading `$` (`$x` becomes `$$x`), so `$expr` and `$dynamic` never collide with user keys. Predicates read escaped keys (`node.props.$$x`).

### 8.3 Declared edges from props

A **props path** is segments in the path syntax of §13.5 (plain segments joined by `.`, `["…"]` for any other key, `[n]` for array indices) over stored keys (`$$x`, §8.2). `$dynamic` entries are not addressable. `prop:` selectors and `groupBy: "prop:…"` use props paths too.

Declared edges come from the props tree, walked recursively: arrays and plain objects are walked element by element (object values in JCS key order); every other value is skipped. Every `$expr` of kind `ref` or `node` encountered yields a declared `contains` edge from the node to its `ref` target (§8.2). A target that is not a node (a declaration id of an untracked declaration, an `ext:` reference) yields an unresolved edge (§10.6). Plain values, including strings, create no edges: they are data, and rules read them through props paths.

### 8.4 Nested nodes

A tracked constructor call that props extraction reaches as a `node` `$expr` (§8.2) inside the props of node *N* creates a **nested node** *M*: its type comes from the tracked signature, its `file` is *N*'s file, its `range` is the call's range, its props are extracted from the call, and it has no declaration. The declared `contains` edge *N* → *M* comes from §8.3. Nested nodes nest recursively. Constructor calls that extraction does not reach (inside function bodies, other `$expr` kinds such as `call` or `new`, or `$dynamic` entries) are not nodes, nor is a top-level constructor call that does not initialise a declaration (R2); `export default <constructor call>` initialises the declaration `default`.

### 8.5 Node ids

The node's id is its **backbone-id**. It is generated by the kernel from structure and carries no authored meaning:

1. **Top-level node:** its declaration id (§9), e.g. `decl:internal/core/strings.go#SlugifyUtil`.
2. **Nested node:** `<containing node's backbone-id>~<props path of the call>`: the props path's stored keys joined by `.`, each key escaped as in §1, array indices as decimal segments (0-based): `decl:internal/features/billing/plans.go#Fn~Validators.0`, `decl:internal/features/billing/plans.go#Fn~InputSchema.v1%2Elist` (key `v1.list`).

Declaration ids escape `~`, so the first `~` separates the top-level declaration id from the nested props path, and each nesting level appends one `~` level. Backbone-ids are unique by construction: declaration ids are unique within a file (§9.1) and nested paths are unique within their parent. No duplicate handling applies, and no props field is consulted for identity.

---

## 9. Declaration identity

### 9.1 Form

A **declaration id** is `decl:` + *P* + `#` + *N*, with *P* and *N* as in §1.

**Names.** A name is built from **segments** (identifiers, keys, specifiers, directive texts) and the structural parts the tables below insert (the prefixes `import:`, `reexport:`, `module:`, `directive:`, `statement:`, the `.` between container and key, `[` and `]` around Go indices and keys, and the `@k` suffix). Segments are escaped as in §1. Examples: `import:%40scope/pkg`, `api.v1%2Elist` (key `"v1.list"` of container `api`), `Routes[GET /x].Handle`.

**Uniqueness.** Names are unique within a file: if two declarations of one file get the same name, the first in source order keeps it and the *k*-th gets the suffix `@k` (*k* ≥ 2). Because segments escape `@`, a name's suffix is everything after its last `@`. In ignore entries and results the pair `{ file, name }` identifies a declaration (§14). Ignore entries on positional names (`statement:<n>`, `@k`) are fragile.

### 9.2 TypeScript names

| Construct | Name |
|---|---|
| Function, class, enum, interface, type alias | Its identifier. |
| Namespace / module declaration `namespace A.B` | `A.B`. |
| Variable statement | One declaration per bound identifier, including each identifier bound by a destructuring pattern: `export const { a, b: c, ...rest } = x` declares `a`, `c`, `rest`. |
| Overloads | One declaration for the signatures and the implementation together. |
| Declaration merging (interface + namespace, class + interface, multiple interfaces, …) | One declaration per syntactic declaration; equal names are separated by the `@k` suffix. |
| `export default function f` / `export default class C` | `f` / `C`. |
| Anonymous `export default` (function, class or expression) | `default`. |
| `export = e` | `export=`. |
| `declare module "m"` / `declare global` | `module:m` / `global`. |
| Import declaration; `import x = require("m")` | `import:<specifier>`. |
| `import x = A.B` | `import:A.B`. |
| `export … from "m"`, `export * from "m"` | `reexport:m`. |
| Directive | `directive:<text>` (unquoted, e.g. `directive:use client`). |
| Other top-level statement | `statement:<n>`, *n* = 1-based ordinal among the file's `statement` declarations. |
| Member (R7) | `<container>.<key>`; `<key>` is the identifier, the string literal's value, or the canonical form of a numeric key. A getter and a setter of one key are two declarations (`@k` suffix). |

A local `export { a as b }` clause declares nothing; it makes `a` exported.

### 9.3 Go names

| Construct | Name |
|---|---|
| Function | Its name. |
| Method | `<Recv>.<Method>`, where `<Recv>` is the receiver's base type name without `*` and type parameters: `func (p *Plan[T]) Price()` is `Plan.Price`. |
| `init` | `init`; several `init` functions in one file get `init@2`, `init@3`, … |
| Type, const and var specs | One declaration per name: `var a, b = 1, 2` declares `a` and `b`; blank identifiers are named `_` (with `@k` suffixes). |
| Import spec | `import:<path>`. |
| Member (R7) | `<var>.<Field>`; for struct literals inside a top-level slice or array `<var>[<i>].<Field>` (0-based); inside a map `<var>[<key>].<Field>` with the constant key's string form, escaped (`Routes[GET /x].Handle`). |

A method `T.M` and a member `v.F` cannot collide: one Go package cannot declare a type and a variable with the same name, and the category and `member` flag differ.

### 9.4 Declaration ranges

- **TS:** the whole statement including `export`, `default`, `declare`, other modifiers and decorators, excluding leading comments. If one statement declares several names (several declarators, or destructuring), each name's range is its declarator (`a = 1`) or binding element. Overloads span from the first signature to the end of the implementation.
- **Go:** a `FuncDecl` without its doc comment; for a `GenDecl` with one unparenthesised spec, the whole `GenDecl`; otherwise the spec. Every name of a multi-name spec has the spec's range.
- **Members:** the property assignment, method definition or keyed element.

### 9.5 Dart *(informative sketch; normative with the Dart catalog)*

Top-level functions, classes, mixins, enums, extension types and typedefs by name; top-level variables one per name; getters `name`, setters `name=`; named extensions by name, unnamed extensions `extension` (with `@k`); directives `import:<uri>`, `export:<uri>`, `part:<uri>`, `partof`, `library`. Edges follow §10 with the analyzer's element model. Until the Dart catalog exists, Dart files are recorded with `"language": "dart"` and an `unsupported` entry of kind `catalog`, and carry no declarations.

---

## 10. Edges

### 10.1 Kinds and endpoints

| Kind | Provenance | Meaning |
|---|---|---|
| `call` | observed | `from` calls or references the callable `to`, directly or through helpers (§10.4). |
| `contains` | declared | `from` structurally contains `to`: a nested node or a props `$expr` reference (§8.3, §8.4). |

Endpoints are **backbone-ids** (§8.5). Only nodes are tracked: declarations that are not part of a node have no edges, and a declaration that is part of a node (R2, R5, or selected by a primitive node type) is represented by its node. Edges from a node to itself are never created.

### 10.2 Declared edges

Declared edges come from props: every `$expr` of kind `ref` or `node` in a node's props tree (§8.3), including nested nodes (§8.4), always with kind `contains`.

### 10.3 Source attribution

Each reference occurrence at position *p* is attributed to a source node: the innermost nested node whose constructor call range contains *p*; otherwise the node of the member whose range contains *p*, if that member is part of a node; otherwise the node of the top-level declaration whose range contains *p* (which includes bound implementations under R5). An occurrence with no such node is dropped. Code in closures, callbacks and class bodies therefore belongs to the enclosing declaration (R4). The adapter reports the innermost declaration and nested props path (§6.5); the kernel maps them to the source node.

### 10.4 Observed references

An **occurrence** is an identifier, a property name of a property access or qualified name, or a JSX tag name, in a **value position** (not in type annotations, type arguments, `implements` clauses, type queries in types, or Go type expressions). Identifiers in import and export clauses (`import { a }`, `export { a }`, `export { a } from`, `export * as ns from`) are not occurrences, even when those declarations are selected as primitive nodes.

**Resolution.** The adapter resolves the occurrence with the type checker and follows import aliases, re-exports, `export =`, TS `import x = A.B` aliases, Go aliased and dot imports, and generic instantiation (TS: the generic declaration; Go: `Origin()`) to the original symbol *S*. Its **target declaration**:

1. If *S* is a top-level declaration or member of a scanned file: that declaration.
2. If the occurrence is a plain identifier (not a property name) and *S* is a class member, namespace member or object-literal property declared nested inside a top-level declaration or member *D* of a scanned file, and no function body or parameter list lies between *S* and *D*: *D*.
3. **Go members:** if the occurrence is the selector `F` of `V.F` (or `V[i].F`, `V[k].F` with a constant index) and `V` resolves to a package-level var with a member named accordingly, that member.
4. Otherwise (locals, parameters and type parameters at any depth, which never get a target; symbols in external modules or in files outside the scan set, unresolved names, interface methods, struct fields, class members reached through a property access): no target.

Rules 1–4 are applied by the adapter (§6.5). The kernel then maps the target declaration to its node.

**Filter.** An occurrence is **eligible** only if its target declaration is part of a node, and that node is a tracked-type node or its declaration's primitive is `function` (incl. members and components), `method` or `class`. References to untracked declarations, and to primitive nodes over types, constants, variables, enums, interfaces and imports, create no edges.

**One edge per chain.** A property-access chain is a maximal run of property accesses (`a.b.c`); a call, index or other expression ends it, so `a.b().c` has the chains `a.b` and `c`. In a chain, only the rightmost eligible occurrence produces an edge. For example `plans.run(x)`, where `plans` is a node and `run` is a method of an external library type, produces one edge to `plans`.

**Via.** Each occurrence has `via` = `call` if it lies in the callee expression of a call (TS call, `new`, tagged template, decorator, JSX tag; Go call, incl. `go` and `defer`), otherwise `reference`. Both create edges.

**Exclusions.** The callee of a node's own defining constructor call is not an occurrence, nor is an occurrence attributed to a node (§10.3) inside a props value consumed as a declared `contains` target (§8.3): the declared edge stands for it. Dynamic forms create no edges: computed member access (`o[k]()`), `eval`, reflection, dynamic `import()`, calls through interface values or function-typed variables and fields.

**Helpers.** A **helper** is a declaration of a scanned file with primitive `function`, `method` or `class` that is not part of a node and not contained (R7) in a declaration that is. Its **body** is the occurrences with no source node (§10.3) whose innermost declaration (`from`) is the helper or contained in it. An occurrence that has a source node or lies in a body, and whose target declaration is a helper, is **followed** if its chain has no eligible occurrence and it is the chain's rightmost helper occurrence; excluded occurrences and dynamic forms (above) are never followed. Following an occurrence *o* of helper *H*₁ gives one **indirect occurrence** of each node *B* reached through a sequence *o*₁ … *o*ₖ (*k* ≥ 1) where *o*ᵢ lies in the body of *H*ᵢ, each *o*ᵢ with *i* < *k* is a followed occurrence of *H*ᵢ₊₁, the helpers are pairwise distinct, and *o*ₖ is an eligible occurrence of *B* (rightmost in its chain, as above). The indirect occurrence has the range and `via` of *o* and `through` = `[{ "declaration": <id of Hᵢ>, "range": <range of oᵢ> }, …]` in path order, for the shortest such sequence; among equally short ones, the first when comparing the *o*ᵢ in turn by (file, `range.start`). Distinctness bounds every walk, so cycles among helpers terminate; a breadth-first walk with a visited set per followed occurrence, expanding each body in (file, `range.start`) order, computes exactly this. Only the scanned tier is walked: references never target files outside the scan set (rule 4). Helpers are never nodes and have no edges or facts of their own.

### 10.5 Edge assembly

- Observed occurrences (§10.4) produce edges of kind `call` between source node and target node. There is no kind upgrading: observed edges are always `call`, and declared contributions are always `contains` (§8.3), so the two never merge into one edge.
- Declared and observed contributions with the same (`from`, `to`, `kind`) form one edge whose `sources` is the union of `declared` and `observed`. Indirect occurrences are observed contributions, so direct and indirect paths between the same pair give one edge.
- `locations` lists every contribution as `{ "file", "range", "via" }`: observed occurrences with `via` `call` or `reference` and the range of the occurrence's name token; declared contributions with `via` `declared` and the range of the target value (§8.2), or the call's range for a nested node's contribution (§8.4). The location of an indirect occurrence also has `through` (§10.4); an occurrence has one target, so it gives at most one location per edge. Locations are sorted by (`file`, `range.start`, `range.end`, `via`), exact duplicates removed.

Context: the node types `{ "api": { "Fn": { "type": "Fn" } } }`, and these files (`H1` and `H2` call each other):

```text
internal/define/define.go
  package define

  type Props struct {
  	ID      string
  	Handler func()
  }

  type Fn struct{ Props }

  func DefineFn(p Props) *Fn { return &Fn{p} }

internal/b/b.go
  package b

  import "example.com/app/internal/define"

  var B = define.DefineFn(define.Props{ID: "b"})

internal/helpers/helpers.go
  package helpers

  import "example.com/app/internal/b"

  func H1() { H2() }
  func H2() { H1(); _ = b.B }

internal/a/a.go
  package a

  import (
  	"example.com/app/internal/b"
  	"example.com/app/internal/define"
  	"example.com/app/internal/helpers"
  )

  var A = define.DefineFn(define.Props{ID: "a", Handler: func() { helpers.H1(); b.B.Handler() }})

internal/c/c.go
  package c

  import (
  	"example.com/app/internal/define"
  	"example.com/app/internal/helpers"
  )

  var C = define.DefineFn(define.Props{ID: "c", Handler: func() { helpers.H2() }})
```

The `edges` of `ir.json` are exactly these: A → B merges the indirect path with the direct call, C → B is indirect only.

```json
"edges": [
  { "from": "decl:internal/a/a.go#A", "kind": "call", "sources": ["observed"], "to": "decl:internal/b/b.go#B",
    "locations": [
      { "file": "internal/a/a.go", "range": { "start": [9, 73], "end": [9, 75] }, "via": "call",
        "through": [ { "declaration": "decl:internal/helpers/helpers.go#H1", "range": { "start": [5, 13], "end": [5, 15] } },
                     { "declaration": "decl:internal/helpers/helpers.go#H2", "range": { "start": [6, 25], "end": [6, 26] } } ] },
      { "file": "internal/a/a.go", "range": { "start": [9, 81], "end": [9, 82] }, "via": "call" } ],
    "derived": { "indirect": false, "unresolved": false } },
  { "from": "decl:internal/c/c.go#C", "kind": "call", "sources": ["observed"], "to": "decl:internal/b/b.go#B",
    "locations": [
      { "file": "internal/c/c.go", "range": { "start": [8, 73], "end": [8, 75] }, "via": "call",
        "through": [ { "declaration": "decl:internal/helpers/helpers.go#H2", "range": { "start": [6, 25], "end": [6, 26] } } ] } ],
    "derived": { "indirect": true, "unresolved": false } }
]
```

### 10.6 Unresolved declared targets

A declared target that is not a node (§8.3) gives an edge whose `to` is that `ref` value and whose `derived.unresolved` is `true`. Unresolved edges are excluded from every graph fact of §12 and from the graph visualisation; rules can still read them (`on: "edge"`).

### 10.7 Known limitations

Observed edges follow statically resolvable references only. The following produce no edge, or an edge to a coarser target:

- **TS class methods on instances.** `svc.run()` where `svc` is an instance of a scanned class resolves to a class member reached through a property access (rule 4): no edge. A reference to the class itself (`new Service()`, `Service.create()`) gives an edge to the class's node.
- **Interface dispatch.** Calls through TS interfaces or Go interface values are not resolved to implementations.
- **Dependency injection and registries.** Values obtained from containers, maps or registries at run time.
- **Function-typed variables, fields and parameters.** Calls through them are not followed to the function that was assigned.
- **Code outside the scan set.** Helpers there (libraries, unscanned repo files) are not followed (§10.4); scan them or declare the edge.

Declared `contains` edges state such relations explicitly when the target is a node-valued prop.


---

## 11. IR

### 11.1 Canonical body and meta

Every JSON artifact the kernel writes (IR, evaluation output, `graph.json`, crash report) is one JSON object with two parts:

- the **canonical body**: the document without its top-level `meta` member, without every member named `detail` in kernel-defined objects, and without `toolError.message` and the `message` of results whose `class` is `brokenCode`, `kernelFault` or `diagnostic`; members inside `props` values, `$expr` objects, tag values and hook-supplied `data` are user data and are never removed;
- the **meta** part: `meta`, `detail` fields and kernel messages, which MAY differ between runs.

**Input closure.** The input closure of a run is: the bytes of the config modules and the lowered config; everything in the three tiers of §6.1 that the run touched; the adapter and toolchain versions (§6.4); the command and its options; and the environment variables the kernel and adapters consult (`BACKBONE_*`, `CI`, `PATH` and `PATHEXT` for lookup, and the Go variables `GOROOT`, `GOPATH`, `GOMODCACHE`, `GOFLAGS` and `GOWORK` before the adapter's overrides). Hook behaviour is outside it (§19.8).

**Determinism.** For an identical input closure the kernel MUST produce byte-identical canonical bodies, serialised per §11.2, across runs and machines. `graph.mmd` and `graph.dot` have no meta part and MUST be byte-identical as a whole. Conformance compares canonical bodies (§24).

### 11.2 Serialization

- Canonical JSON per RFC 8785 (JCS): UTF-8, object keys sorted by UTF-16 code units, no insignificant whitespace. Files on disk end with one LF.
- **String order** everywhere in this specification (array sorting, tie-breaks, smallest id) is the JCS order: comparison by UTF-16 code units.
- **Required fields** (marked "req" in the tables and non-optional in Appendix A) are always present, even when their value is an empty array or `false`.
- **Optional fields** are omitted when absent, and MUST be omitted when their value would be an empty string, an empty array, an empty object, or `false`. User data is exempt: `props` (present iff the props argument is present), tag values and hook `data` are written as given. Kernel-defined fields never hold `null`.
- **Derived facts** are the exception to the `false`/`0` omission: every fact applicable to an element (§12) is present, including `false` and `0`.
- Numbers produced by the kernel are non-negative integers. `props` and tag values MAY hold any JSON value, serialised per JCS.
- The canonical body contains no timestamps, absolute paths or machine-specific data; messages that need them (locations tried, toolchain output) put them in `detail`.

### 11.3 Document

| Field | Req. | Meaning |
|---|---|---|
| `irVersion` | req | `"1.0"`. Minor versions only add optional fields; readers ignore unknown fields of the same major and reject unknown majors. |
| `configHash` | req | §4.6. |
| `files` | req | File entries (§11.4). |
| `nodes` | req | Nodes (§11.6). |
| `edges` | req | Edges (§11.7). |
| `imports` | req | Imports (§11.8). |
| `packages` | opt | Packages (§11.9). |
| `tags` | opt | Repo tags, keyed by hook name (§19.6). |
| `derived` | req | Repo-level derived facts (§12). |
| `errors` | opt | Document-level error entries (§11.11): diagnostics that belong to no scanned file, and total failure (§15.4). |
| `meta` | req | §11.12. Not canonical. |

### 11.4 File entry

| Field | Req. | Meaning |
|---|---|---|
| `path` | req | Normalised path. |
| `language` | req | `ts` \| `go` \| `dart` \| `other`. |
| `contentHash` | req | `"sha256:<hex>"` of the file bytes (computed by the kernel for files no adapter reads), or `"unreadable"` if they cannot be read (§15.3). |
| `declarations` | opt | Declarations (§11.5). |
| `generated` | opt | `true` for files with the generated-code header (§7.4). |
| `skipped` | opt | `"build-constraints"` (§6.6). |
| `unsupported` | opt | `[{ "kind", "range"? }]` (§6.7). |
| `errors` | opt | Error entries (§11.11). |
| `tags` | opt | §19.6. |
| `derived` | req | §12. |

### 11.5 Declaration

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | Declaration id (§9). |
| `name` | req | Name (§9). |
| `primitive` | req | Category (§7.3, §7.4). |
| `exported` | req | R6. |
| `range` | req | §9.4. |
| `member` | opt | `true` for members (R7). |
| `container` | opt | Container declaration name, for members. |
| `component` | opt | `true` for TS components (§7.3). |
| `backboneId` | opt | The node this declaration is part of (R2, R5, primitive node types). |
| `tags` | opt | Declaration tags, keyed by hook name (§19.6). |

Declarations carry no derived facts; facts about a tracked declaration are on its node.

### 11.6 Node

| Field | Req. | Meaning |
|---|---|---|
| `backbone-id` | req | §8.5. |
| `type` | req | Node type. |
| `file`, `range` | req | The defining declaration's file and range, or the nested constructor call's. |
| `props` | opt | §8.2 (never for primitive nodes). |
| `tags` | opt | §19.6. |
| `derived` | req | §12. |

### 11.7 Edge

| Field | Req. | Meaning |
|---|---|---|
| `from`, `to` | req | Backbone-ids (§10.1); `to` MAY be an unresolved string (§10.6). |
| `kind` | req | §10.1. |
| `sources` | req | Non-empty, sorted subset of `["declared", "observed"]`. |
| `locations` | req | Non-empty list (§10.5). |
| `tags` | opt | §19.6. |
| `derived` | req | §12. |

### 11.8 Import

| Field | Req. | Meaning |
|---|---|---|
| `file`, `range` | req | The import: a TS import declaration (incl. side-effect, type-only and `import x = require()`), a TS re-export (`export … from`, `export * from`), or a Go import spec. Dynamic `import()`, `require()` calls and `import x = A.B` are not imports. |
| `specifier` | req | As written (TS) or the import path (Go). |
| `resolved` | opt | Repo path (or `outside:` path, §1) of the resolved file (TS) or package directory (Go), possibly outside the scan set (§6.1). A real path below `node_modules` gives `external` instead, so a workspace package linked there resolves to its real repo path. |
| `external` | opt | Module name: the package name with scope for TS bare specifiers (`@scope/pkg`), the import path for Go non-repo packages (incl. the standard library). |
| `unresolved` | opt | `true` if resolution failed (a missing repo file or an uninstalled external module). |
| `typeOnly` | opt | `true` for TS type-only imports and re-exports. |
| `reexport` | opt | `true` for TS re-exports. |

Exactly one of `resolved` and `external` is present, except that a relative or aliased TS import, or a Go import inside a repo module, that resolves nowhere has neither (and `unresolved: true`).

### 11.9 Package

`{ "path", "importPath"?, "name"?, "derived" }`: one entry per directory that contains at least one scanned file with declarations; `path` is the directory (`"."` for the repo root, also in adapter `package` records). For Go this is the package directory, and `importPath` and `name` come from the adapter's `package` record (§6.5).

### 11.10 Output

There are no outputs in this version (§20): the IR has no `outputs` field.

### 11.11 Error entries

`{ "class", "id", "syntax"?, "range"?, "detail"? }` on a file: `class` is `code` (broken code) or `kernel` (kernel fault); `id` is the diagnostic id (§15, §25); `syntax` is `true` when the file could not be parsed (an adapter diagnostic with `syntax: true`, §6.5, or `backbone/harvest/unreadable`); `detail` is the toolchain's or kernel's message text (not canonical). A diagnostic whose `path` is absent or names a non-scanned file (`backbone/go/load`, tsconfig errors) is a **document-level** entry (§11.3), with `"file"` set to that path when present; its result carries that `file` and no `range` unless one is given.

### 11.12 Meta

```json
"meta": {
  "kernel": { "name": "backbone", "version": "3.9.0" },
  "adapters": [
    { "language": "go", "adapter": "backbone-adapter-go", "adapterVersion": "1.4.0", "protocol": 2, "toolchain": { "name": "go", "version": "go1.24.3" } },
    { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 2, "toolchain": { "name": "tsgo", "version": "7.0.2" } }
  ],
  "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5",
  "stage": "final"
}
```

`adapters` lists every adapter whose `--describe` succeeded (incompatible ones included), sorted by `language`; `--describe` runs only for enabled languages with scanned files. §11.15). Implementations MAY add fields to `meta`.

### 11.13 Array order

| Array | Order |
|---|---|
| `files` | `path` |
| `declarations` | (`range.start`, `name`) |
| `nodes` | `backbone-id` |
| `edges` | (`from`, `to`, `kind`) |
| `imports` | (`file`, `range.start`, `specifier`) |
| `packages` | `path` |
| file `errors` | (`range.start`, `class`, `id`); entries without a range first |
| document `errors` | (`file`, `range.start`, `class`, `id`); absent values first |
| `unsupported` | (`range.start`, `kind`) |
| `locations` | §10.5 |
| string sets (`sources`, `callers.ids`) | string order |
| `props` arrays, tag arrays | as written |

### 11.14 Example

Config: the tracked TS type `Functionality` (§8.1), returned by `defineFunctionality`, the primitive type `PublicFunction` (`languagePrimitives.ts.function.exported`, §8.1), and the directory entries `{ "id": "core", "path": "src/core", "canNotContain": [] }` and `{ "id": "features", "path": "src/features", "canNotContain": [] }`; `tsconfig.json` is `{ "compilerOptions": { "module": "esnext", "moduleResolution": "bundler", "paths": { "@/*": ["./src/*"] } }, "include": ["src"] }` and there is no `package.json`; `src/core/money.ts` has the three lines `export function formatPrice(amount: number): string {`, `  return amount.toFixed(2);`, `}`; `src/backbone/define_functionality.ts` is `export type Functionality = { id: string; effect: string; handler: (input: { amount: number }) => string }; export function defineFunctionality(p: Functionality): Functionality { return p; }`. `src/features/billing/plans.ts` is:

```ts
import { formatPrice } from "../../core/money";
import { defineFunctionality } from "@/backbone/define_functionality";

export const plans = defineFunctionality({
  id: "billing.plans",
  effect: "read",
  handler: async ({ input }) => {
    const amount = input.amount;
    return formatPrice(amount);
  },
});
```

```json
{
  "configHash": "sha256:5f1c0a9e3b7d2c4f6a8e0b1d3f5a7c9e2b4d6f8a0c1e3b5d7f9a2c4e6b8d0f1a",
  "edges": [
    { "from": "decl:src/features/billing/plans.ts#plans", "kind": "call", "sources": ["observed"], "to": "decl:src/core/money.ts#formatPrice",
      "locations": [ { "file": "src/features/billing/plans.ts", "range": { "start": [9, 12], "end": [9, 23] }, "via": "call" } ],
      "derived": { "unresolved": false } }
  ],
  "files": [
    { "path": "src/core/money.ts", "language": "ts", "contentHash": "sha256:0d4b4e8c9a1f2e3d4c5b6a7980f1e2d3c4b5a69788f9e0d1c2b3a4958677e8f9",
      "declarations": [ { "id": "decl:src/core/money.ts#formatPrice", "name": "formatPrice", "primitive": "function", "exported": true,
                          "backboneId": "decl:src/core/money.ts#formatPrice", "range": { "start": [1, 1], "end": [3, 2] } } ],
      "derived": { "brokenCode": false, "covered": true, "harvestError": false, "kernelFault": false, "nodeCount": 1, "nodesByType": { "PublicFunction": 1 } } },
    { "path": "src/features/billing/plans.ts", "language": "ts", "contentHash": "sha256:7e2f1d0c9b8a7f6e5d4c3b2a1908f7e6d5c4b3a29180f7e6d5c4b3a2918f7e6d",
      "declarations": [ { "id": "decl:src/features/billing/plans.ts#import:../../core/money", "name": "import:../../core/money", "primitive": "import", "exported": false,
                          "range": { "start": [1, 1], "end": [1, 48] } },
                        { "id": "decl:src/features/billing/plans.ts#import:%40/backbone/define_functionality", "name": "import:%40/backbone/define_functionality",
                          "primitive": "import", "exported": false, "range": { "start": [2, 1], "end": [2, 71] } },
                        { "id": "decl:src/features/billing/plans.ts#plans", "name": "plans", "primitive": "node", "exported": true,
                          "backboneId": "decl:src/features/billing/plans.ts#plans", "range": { "start": [4, 1], "end": [11, 4] } } ],
      "derived": { "brokenCode": false, "covered": true, "harvestError": false, "kernelFault": false, "nodeCount": 1, "nodesByType": { "Functionality": 1 } } }
  ],
  "imports": [
    { "file": "src/features/billing/plans.ts", "range": { "start": [1, 1], "end": [1, 48] }, "resolved": "src/core/money.ts", "specifier": "../../core/money" },
    { "file": "src/features/billing/plans.ts", "range": { "start": [2, 1], "end": [2, 71] }, "resolved": "src/backbone/define_functionality.ts",
      "specifier": "@/backbone/define_functionality" }
  ],
  "irVersion": "1.0",
  "meta": { "kernel": { "name": "backbone", "version": "3.9.0" }, "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5", "stage": "final",
            "adapters": [ { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 2, "toolchain": { "name": "tsgo", "version": "7.0.2" } } ] },
  "nodes": [
    { "backbone-id": "decl:src/features/billing/plans.ts#plans", "type": "Functionality", "file": "src/features/billing/plans.ts", "range": { "start": [4, 1], "end": [11, 4] },
      "props": { "effect": "read", "handler": { "$expr": "function", "range": { "start": [7, 12], "end": [10, 4] },
                   "text": "async ({ input }) => { const amount = input.amount; return formatPrice(amount); }" }, "id": "billing.plans" },
      "derived": { "callDepth": 1, "callees": { "count": 1, "ids": ["decl:src/core/money.ts#formatPrice"] }, "callers": { "count": 0, "ids": [] }, "inCycle": false } },
    { "backbone-id": "decl:src/core/money.ts#formatPrice", "type": "PublicFunction", "file": "src/core/money.ts", "range": { "start": [1, 1], "end": [3, 2] },
      "derived": { "callDepth": 0, "callees": { "count": 0, "ids": [] }, "callers": { "count": 1, "ids": ["decl:src/features/billing/plans.ts#plans"] }, "inCycle": false } }
  ],
  "packages": [
    { "path": "src/core", "derived": { "nodeCount": 1, "nodesByType": { "PublicFunction": 1 } } },
    { "path": "src/features/billing", "derived": { "nodeCount": 1, "nodesByType": { "Functionality": 1 } } }
  ],
  "derived": { "brokenCodeCount": 0, "harvestErrorCount": 0, "kernelFaultCount": 0 }
}
```

### 11.15 IR stages

- **Hook-stage IR** (`meta.stage: "hooks"`), written in S4 (§16) to `artifacts/run/<runId>/ir.hooks.json` before hooks start: everything of §11.3 except `tags`. Derived facts are present.
- **Final IR** (`meta.stage: "final"`), written once, in S8, to `artifacts/ir/ir.json`: the IR of the last harvest (S2) plus accepted tags and all derived facts. `ir.json` is never written in any other state; this is what it contains after every completed run and what `backbone ir` prints.
- Ignore-entry facts are never part of the IR; they are in the evaluation output (§17).

## 12. Derived facts

The kernel computes derived facts after each harvest (S3, §16), from kernel facts only (never from tags), and stores them under `derived` on the element they describe. Facts never produce results; only rules do. Within `derived`, every fact applicable to the element is present (§11.2).

**Graphs.** Only resolved edges count. *C* (call graph) = edges of kind `call`. The vertices of the graph are the nodes; untracked declarations have no facts.

| Element | Fact | Applies to | Definition |
|---|---|---|---|
| node | `callers.count`, `callers.ids` | all | Distinct sources of incoming *C* edges; ids sorted. |
| | `callees.count` | all | Distinct targets of outgoing *C* edges (fan-out). |
| | `callees.ids` | all | Sorted backbone-ids of distinct targets of outgoing *C* edges. |
| | `callDepth` | all | Longest path from the node's strongly connected component in the condensation of *C*, counting edges between distinct components; `0` if none. |
| | `inCycle` | all | The node's strongly connected component in *C* has at least two members. |
| | `cycleId` | `inCycle` nodes | Smallest backbone-id (string order) in that component. |
| edge | `unresolved` | all | `to` is not a node (§10.6). |
| | `indirect` | edges with a `through` location | Every location has `through` (§10.4). |
| file | `nodeCount` | all | Nodes whose `file` is this file. |
| | `nodesByType` | `nodeCount > 0` | Per node type. |
| | `covered` | all | The file contains a node, or a declaration matched by a `canContain` selector of its effective directory chain (§13.7). |
| | `harvestError`, `brokenCode`, `kernelFault` | all | The file has any error entry / one of class `code` / one of class `kernel`. |
| package | `nodeCount`, `nodesByType` | all / `nodeCount > 0` | Nodes in the package's files. |
| repo | `harvestErrorCount`, `brokenCodeCount`, `kernelFaultCount` | always | Files with any error / with a `code` error / with a `kernel` error. |
| ignore entry | `matched`, `status` | evaluation output only | §14.4. |

---

## 13. Rules

### 13.1 Where rules live

- Top-level `rules`: rules over any subject kind (`on`).
- `directories`: containment (§13.7). Directory entries hold no `imports`, `extends`, `severity`, `message` or `command` fields; containment results use the fixed severity `error` and the fixed message of §13.7, and import restrictions are ordinary rules with `on: "import"` (§13.8).

Rule ids and directory ids share one namespace (§5.4). A rule states a **violation condition**: each subject (or edge) for which it holds produces one result. Rules are independent; a subject may receive results from several rules.

### 13.2 Rule shape

Context: a node type `Util`.

```json
{
  "id": "leaf-calls-nothing",
  "subject": "Util",
  "condition": { "canCall": [], "edges": ["call"], "source": "any" },
  "result": { "message": "'{id}' cannot call other units; promote it.", "severity": "error" }
}
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | §5.3. Used in results, ignore entries and `--severity`. |
| `on` | opt | Top-level rules only: `node` (default) \| `edge` \| `file` \| `declaration` \| `import` \| `output` \| `ignoreEntry` \| `package` \| `repo`. |
| `subject` | opt | A selector or array of selectors (any may match) narrowing the subjects; only for `on: "node"` and `on: "declaration"`. Default: all subjects of the kind. |
| `condition` | req | §13.3. |
| `condition.edges` | opt | Edge kinds examined by call forms. Default `["call"]`. |
| `condition.source` | opt | `declared` \| `observed` \| `any` (default). |
| `result.message` | req | Message with placeholders (§13.6). |
| `result.severity` | req | `error` \| `warning` \| `info`. |
| `result.code` | opt | Stable machine code. Default: the rule id. |

### 13.3 Condition forms

A node rule's condition uses exactly one of these forms:

| Form | Examines | Violation |
|---|---|---|
| `canCall: S`, optional `where` | outgoing edges in scope | Edge *e* of subject *n* is a violation iff `to(e)` matches no selector in *S*. `canCall: []` forbids every edge in scope. |
| `canNotCall: S`, optional `where` | outgoing edges in scope | *e* is a violation iff `to(e)` matches at least one selector in *S*. `canNotCall: []` never fires (warning `backbone/config/rule-vacuous`). |
| `canBeCalledBy: S`, optional `where` | incoming edges in scope | *e* is a violation iff `from(e)` matches no selector in *S*. |
| `canNotBeCalledBy: S`, optional `where` | incoming edges in scope | *e* is a violation iff `from(e)` matches at least one selector in *S*. `canNotBeCalledBy: []` is vacuous like `canNotCall: []`. |
| `where: P` alone | the subject | The subject is a violation iff *P* is true. |

- At most one call form; a condition with none and no `where`, or with two call forms, is `backbone/config/rule-invalid`.
- **Scope.** An edge is in scope iff its kind is in `edges`, its provenance satisfies `source`, it is resolved, and `where` (if present) is true in the edge context (§13.5).
- Rules with `on` other than `node` MUST use `{ "where": P }`, evaluated once per subject of that kind.

### 13.4 Selectors

```ebnf
selector  = "*" | term { "+" term } ;                        (* "+" is conjunction *)
term      = nodeType
          | "prop:" propsPath "=" scalar                     (* scalar: any characters except "+" *)
          | "relation:" ( "self" | "parent" | "child" | "ancestor" | "descendant" | "sibling" )
          | "languagePrimitives." lang "." category [ "." modifier [ "." modifier ] ] ;
nodeType  = UPPER { ALNUM } ;                                (* a key of nodeTypes *)
lang      = "ts" | "go" ;
modifier  = "exported" | "unexported" | "member" | "toplevel" ;  (* export modifier first *)
```

Selectors match nodes and declarations. For a declaration that is part of a node, node terms evaluate on its node.

| Term | Matches |
|---|---|
| `*` | Any node or declaration. |
| node type | Nodes of that type (and declarations that are part of them). |
| `prop:p=v` | Split at the first `=` outside `["…"]`. Nodes whose props value at `p` is the string `v`, or a number, boolean or `null` whose canonical JSON is `v`. |
| `relation:` | Relative to the subject node: `parent`/`child`/`ancestor`/`descendant`/`sibling` over resolved `contains` edges through any chain (siblings share a parent and differ from the subject), `self` the subject. |
| `languagePrimitives.` | Declarations of that category (node declarations: category `node`; pseudo-categories §7.3, §7.4). `exported`/`unexported` filter R6; `member`/`toplevel` filter R7 and are allowed only with `function`, `component` and `all`. At most one modifier of each kind, export modifier first. |

| Context | Allowed terms |
|---|---|
| `subject` of node rules | all except `languagePrimitives.` |
| `subject` of declaration rules; directory `canContain` / `canNotContain` | all except `relation:` |
| call forms | all (`relation:` is relative to the rule's subject) |
| ignore `edgeTo` | all except `relation:` |

A term outside its context, an unknown node type or category, or an invalid modifier is `backbone/config/selector-invalid` (unknown node type: `backbone/config/selector-unknown-type`). A term for a language that is not enabled is valid and matches nothing.

### 13.5 Predicates

```text
{ "operand": "<path>", "op": "<op>", "value": <json or { "$ref": "<path>" }> }
{ "allOf": [ <predicate>, … ] }   true iff all are true (empty: true)
{ "anyOf": [ <predicate>, … ] }   true iff one is true (empty: false)
{ "not": <predicate> }
```

**Paths.** A root followed by segments separated by `.`. A plain segment matches `[A-Za-z0-9_$/-]+`, so qualified tag namespaces are plain (`node.tags.zod/schemas.strict`). Other segments use brackets with a JSON string serialised as in JCS (`node.props["a.b"]`); array indices use `[n]`.

| Root | Available in | Meaning |
|---|---|---|
| `node` | node rules; edge context of node rules | The subject node. |
| `caller`, `callee`, `edge` | edge context; `on: "edge"` | The two end nodes and the edge. In outgoing forms `caller` is `node`; in incoming forms `callee` is `node`. |
| `target` | edge context of call forms | The end that is not `node`. |
| `rule` | node rules | The rule being evaluated. `rule.subjects` is defined below; `rule.id` is the rule's id. |
| `declaration` | `on: "declaration"`; node rules | The declaration (node rules: the node's declaration). |
| `file` | every kind except `repo`, `package`, `ignoreEntry` | The subject's file (edges: the file of `from`). |
| `import`, `output`, `ignoreEntry`, `package` | the matching `on` | The subject. `ignoreEntry` includes `matched` and `status` (§14.4). |
| `repo` | all | The IR document (`repo.derived`, `repo.tags`). |

**Caller aggregates.** In a node rule evaluated on a subject node (not in edge context), `caller.count` and `caller.ids` read the subject's `derived.callers` (§12). `caller.nodeType` resolves to the type shared by all callers: it is present exactly when the subject has at least one caller and every caller has that type. In edge context, `caller` keeps the table meaning above.

**Rule subjects.** `rule.subjects` is the set of all nodes matching the rule's subject selectors, materialized once per rule. Node order is (`file`, `range.start`, backbone-id). Paths: `rule.subjects.count` is the set size; any further segment sequence reads over the set in node order — `rule.subjects.type` is the array of subject types, `rule.subjects.props.<path>` is the array of values at that props path (subjects lacking it omitted), and `rule.subjects.derived.<path>` likewise. This enables uniqueness checks across a rule's types, for example `{ "not": { "operand": "rule.subjects.props.ID", "op": "containsOnce", "value": { "$ref": "node.props.ID" } } }` under an exists guard on `node.props.ID`.

**Operators** (closed set):

| Op | True when |
|---|---|
| `exists` / `notExists` | The path resolves / does not resolve to a value (a stored JSON `null` exists). |
| `equals` / `notEquals` | Both sides present and deeply equal (canonical JSON) / both present and not equal. If either side is absent, both are false. |
| `in` / `notIn` | `value` is an array; operand present and equal to an element / to none. Absent operand: false. |
| `matches` | Operand is a string and `value` is `{ "regex": "<RE2>" }` or `{ "glob": "<mask>" }` (§13.7.1, descendants included) and it matches. |
| `lt`, `lte`, `gt`, `gte` | Both sides are present numbers and compare so. |
| `contains` | Operand is an array containing `value`, a string containing it as a substring, or an object with it as a key. |
| `containsOnce` | Operand is an array containing `value` exactly once. |

`value` MAY be `{ "$ref": "<path>" }`, read in the same context. Type mismatches make a comparison false. "Must equal X" is written `{ "not": { "operand": p, "op": "equals", "value": X } }`, which is also true when `p` is absent.

Selectors and predicates are separate: selectors match nodes and declarations by structural terms; predicates read any IR path, including derived facts and tags.

A root not available in the context, an unknown operator, a malformed `matches` value or an invalid regex is `backbone/config/predicate-invalid`. A tag path naming a hook that is not configured is valid and resolves to absent (§19.11 reports it).

### 13.6 Placeholders

| Placeholder | Value |
|---|---|
| `{id}` | The subject's identity (its **key**): backbone-id; declaration id; file path; edge key; import key; output path; ignore entry id; package path; `repo`. |
| `{name}` | Node: its declaration name, else its backbone-id. Declaration: its name. File: its base name. Others: as `{id}`. |
| `{type}` | The node type of the subject node (or of the node a declaration is part of); empty otherwise. |
| `{file}` | The subject's file; empty if none. |
| `{rule}` | The id of the rule or directory entry that produced the result. |
| `{from}`, `{to}`, `{kind}` | The edge, in edge contexts. |
| `{value:<path>}` | The value at `<path>` (§13.5): strings as-is, other values as canonical JSON, `<absent>` if absent. |

**Keys.** The **edge key** and **import key** are defined in §1 and used in results (`target.key`), ignore entries, tag targets (§19.6) and `{id}`. Imports of the same specifier in one file share a key; their results differ by `range`, and one ignore entry covers all of them.

An unknown placeholder or one unavailable in the rule's context (`{from}` outside edge contexts, a `{value:…}` path with an unavailable root) is `backbone/config/rule-invalid`.

### 13.7 Directories

Each directory entry governs the files its mask matches. Entries are path-only: `path` is relative to the repo root, optionally with globs. Conditions over facts or tags are written as rules. Context: the node types of Appendix B.

```json
"directories": [
  { "id": "migrations", "path": "src/db/migrations", "ignore": true },
  { "id": "app-routes", "path": "src/app",
    "canContain": ["Functionality", "EntryPoint", "languagePrimitives.ts.type", "languagePrimitives.ts.import", "languagePrimitives.ts.directive"] },
  { "id": "type-files", "path": "src/**/*.types.*",
    "canContain": ["languagePrimitives.ts.type", "languagePrimitives.ts.import", "languagePrimitives.ts.reexport"] },
  { "id": "core", "path": "src/backbone", "canNotContain": [] },
  { "id": "features", "path": "src/features", "canNotContain": [] },
  { "id": "domain", "path": "src/features/*/domain",
    "canNotContain": ["languagePrimitives.ts.directive"] }
]
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | Rule id of results from this entry (§5.3). |
| `path` | req | Mask (§13.7.1). |
| `ignore` \| `canContain` \| `canNotContain` | exactly one | Containment mode (otherwise `backbone/config/directories-mode-invalid`). `ignore` MUST be `true`. `canNotContain: []` means no containment restriction. |

Containment results have severity `error` (§5.4) and the fixed message `'{name}' is not allowed in '{file}' ({rule}).` Directory entries carry no import policy, inheritance, severity, message, or command (§13.7.3, §13.8).

Semantics:

- `ignore: true`: files governed by this entry are not in the scan set (§6.1). Because the governing entry decides, a more specific non-`ignore` entry inside an ignored area brings its files back, and an `ignore` entry inside a scanned area removes its files. Ignore entries never start a walk.
- `canContain: S`: every declaration of the file MUST be matched by a selector in *S*; each unmatched declaration is one violation.
- `canNotContain: S`: each declaration matched by a selector in *S* is one violation.
- Containment results carry `file`, `range` and `declaration` (and `backbone-id` if the declaration is part of a node).

#### 13.7.1 Masks

- A mask is a normalised path of `/`-separated segments. `*` inside a segment matches any characters except `/`; `*` alone matches exactly one segment; `**` MUST be a whole segment and matches zero or more segments.
- Every mask, with or without wildcards, matches the paths it names and everything below them: `src/app` and `src/features/*/domain` both govern files at any depth below the matched directories.
- A directory-entry mask without `/` that contains a wildcard (`*.types.*`) matches the base name at any depth: it is normalised to `**/<mask>` before matching and ranking. Output masks (§6.1) are never normalised, so `{key}.md` gives `*.md`, which matches only at the repo root.
- Character classes, braces and negation are not supported.
- Two entries with identical normalised masks are `backbone/config/directories-duplicate`; two masks differing only in letter case are `backbone/config/directories-case-conflict`.

#### 13.7.2 Specificity

For a file path *p*, let *M* be the entries whose mask matches *p*. The **governing entry** is the maximum of *M* under this tuple, compared lexicographically (higher wins at each position):

1. **literalSegments**: mask segments without wildcards.
2. **lastSegmentKind**: 0 if the mask's last segment is `**` or matches an ancestor of *p* (whatever its form); otherwise literal = 3, wildcard with at least one literal character = 2, `*` = 1.
3. **anchoredDepth**: segments before the first `**` (masks without `**` count as 1244).
4. **literalChars**: non-wildcard characters in the mask, `/` included.
5. **wildcardCount**: occurrences of `*` and `**`; fewer wins.
6. **order**: the entry later in the lowered `directories` array wins, and the configuration warning `backbone/config/directories-tie` names both entries.

Worked example for `src/app/foo/bar.types.ts`: `src/app/**/*.types.*` (2, 2, 2) ranks first, `src/app` (2, 0, 1249) second, `src/app/**` (2, 0, 2) third, `*.types.*` (0, 2, 0) fourth.

#### 13.7.3 `extends` *(removed)*

Directory entries do not inherit constraints from other entries. The governing entry alone decides (§13.7.2); its `canContain`/`canNotContain` sets apply as written.

### 13.8 Import rules *(removed)*

Directory entries carry no import policy. Import facts remain in the IR (§11.8) and stay usable through rules with `on: "import"` (§13.2, §17); layering restrictions that were directory import rules are expressed as such rules or not at all.

## 14. Ignore list

The ignore list suppresses specific results for specific subjects. It never changes the IR or the evaluation of rules.

### 14.1 Entries

Context: the rules `leaf-db-backing` and `no-foreign-db`, directory entry `src-root`, and the hook `pipeline`.

```json
"ignore": [
  { "id": "mail-send-no-db", "declaration": { "file": "internal/features/mail/send.go", "name": "SendFn" }, "rules": ["leaf-db-backing"],
    "reason": "SMTP util, no DB work." },
  { "id": "auth-billing-edge", "declaration": { "file": "internal/features/auth/login.go", "name": "LoginFn" }, "rules": ["no-foreign-db"],
    "edgeTo": "Functionality+prop:ID=billing.plans", "reason": "Residual edge; removed with WS-K." },
  { "id": "slugify-existing", "declaration": { "file": "internal/core/strings.go", "name": "Slugify" },
    "rules": ["src-root"], "reason": "Existing bare export, being converted." },
  { "id": "generated-parse", "file": "internal/legacy/generated_parser.go", "rules": ["backbone/ts/ts1128"],
    "reason": "Vendored parser with a known syntax quirk." },
  { "id": "health-route", "target": { "kind": "route", "key": "GET /health" }, "rules": ["hook/pipeline"],
    "reason": "Adapter glue, not a unit." }
]
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | Unique among ignore entries (§5.3). |
| subject | exactly one | `declaration` (`{ file, name }`); `file` (a mask, §13.7.1, so `internal/legacy` also covers everything below it); `target` (`{ kind, key }`; `key` omitted only for kind `repo`). |
| `rules` | req | Non-empty list of exact rule ids: config rules and directory entries, `hook/<hookName>`, or kernel diagnostic ids (§25). No wildcards. |
| `edgeTo` | opt | Selector; restricts to results whose `edge.to` matches. |
| `reason` | req | Non-empty rationale. |
| `downgradeTo` | opt | `warning` \| `info`: instead of suppressing, re-emit the result at this severity if that is lower. |

### 14.2 Matching

A result *r* is matched by entry *i* iff `r.ruleId` ∈ `i.rules`; the subject matches (`declaration`: (`r.file`, `r.declaration`); `file`: its mask matches `r.file`; `target`: `r.target` exactly); and `edgeTo`, if set, matches the node `r.edge.to` by selector (§13.4; specific nodes are addressed by `prop:` terms). A result matched by several entries is suppressed once, lists all of them in `ignoreIds`, and counts as a match for each.

### 14.3 Policy and validation

- Kernel diagnostics marked non-ignorable in §25 (`backbone/kernel-fault`) cannot be ignored; an entry naming one is the tool error `backbone/ignore/forbidden`.
- **Renames never break the run.** A rule id in `rules` that exists nowhere (not in the lowered config, not `hook/<configured hook>`, not a kernel diagnostic id of §25 or a broken-code id pattern of §15.3) produces the warning `backbone/config/stale-reference` naming the entry and the id; that id is inert for matching. An entry whose ids are all stale matches nothing. An exact `declaration` that is not in the IR gives the entry the status `unreachable` (§14.4); it is not an error.

### 14.4 Ignore-entry facts

§16) the kernel computes, per entry, `matched` (results matched, suppressed or downgraded) and `status`:

| Status | When |
|---|---|
| `used` | `matched ≥ 1`. |
| `stale` | `matched = 0` in a full run, and not `unreachable`. |
| `unreachable` | `matched = 0`, and the exact subject (declaration, or file path without wildcards) is not in the IR or lies in a file whose harvest failed (an error entry of class `kernel`, `backbone/harvest/unreadable`, or an error entry with `syntax: true`, §11.11). Other broken-code entries (missing dependencies, type errors) do not make an entry unreachable. Takes precedence over `stale`. |

Order: (1) suppress all results except those of `on: "ignoreEntry"` rules, using the entries whose subject is not an `ignoreEntry` target (**ordinary entries**); (2) compute the facts of the ordinary entries; (3) evaluate `on: "ignoreEntry"` rules over the ordinary entries only; (4) suppress those results with the entries whose subject is `target: { "kind": "ignoreEntry", "key": "<entry id>" }` (**meta entries**) and compute the meta entries' facts. Each fact is computed once, so `ignoreStatus` agrees with the results. Partial runs (LSP buffers, `--file`, `--node`) MUST NOT compute `stale` or evaluate rules that read it, and list in `ignoreStatus` only entries that are `used` or `unreachable`. The facts go to the evaluation output (§17) and `backbone ignore list`.

### 14.5 Listing

`backbone ignore list [--rule <id>] [--stale]` prints every entry with status and match count. `backbone check --format json` prints the evaluation output, whose unsuppressed results can be turned into entries by hand or by script.

---

## 15. Diagnostics, failures and exit codes

### 15.1 Result classes

| Class (`class` in results) | Origin | Rule ids |
|---|---|---|
| `rule` | Config rules and directory entries (§13). | Their ids. |
| `hook` | Results submitted by hooks (§19.7). | `hook/<hookName>`. |
| `brokenCode` | Kernel diagnostic: a user-fixable problem in source or setup (§1, §15.3). | `backbone/<lang>/…`, `backbone/harvest/…`. |
| `kernelFault` | Kernel diagnostic: a contained Backbone bug in the kernel or an adapter (§15.4). | `backbone/kernel-fault`. |
| `diagnostic` | Kernel diagnostic about adapters, hooks, plugins or non-fatal configuration issues. | `backbone/adapter/…` (except `crash`), `backbone/hook/…`, `backbone/plugin/…`, `backbone/config/…` (warnings). |

Kernel diagnostics need no config rule. They follow the severity precedence of §5.4 and the ignore list (§14), except where §25 marks them non-ignorable.

### 15.2 Tool errors

A **tool error** means the tool cannot complete the run. It is not a result, cannot be configured or ignored, and exits with code 2. Its ids are those of class tool error in §25 (`backbone/tool/io`: a read or write the kernel needs fails); `backbone/tool/crash` (an uncontained crash outside IR building and graph rendering) also writes a crash report.

On a tool error the kernel prints `backbone: error <id>: <message>` (prefixed with `path:line:col` when known) to stderr and stops: it terminates running hooks, deletes `artifacts/run/<runId>/`, deletes `ir.json`, the graph files, the config artifacts, `types/repo.d.ts`, `NOTE.md` and `reports/` of earlier runs (earlier hook logs stay, except those this run already replaced), writes an evaluation output whose `toolError` is set and whose result arrays are empty, and releases the lock. That evaluation output carries `configHash` only if lowering succeeded. Housekeeping already done stays, including the config-line removal (§3.4 item 2). The `ir` command writes none on a tool error either. Unparseable user source and unsupported files are never tool errors.

### 15.3 Broken code

Broken-code diagnostics come from the native toolchains, limited as in §6.7, and from the kernel's own source checks:

| Id | When |
|---|---|
| `backbone/ts/ts<N>` | A TypeScript diagnostic with code `TS<N>` (e.g. `TS1005` gives `backbone/ts/ts1005`). |
| `backbone/go/syntax` | A `go/scanner` or `go/parser` error. |
| `backbone/go/type` | A `go/types` error (only with `typeErrors: "report"`). |
| `backbone/go/load` | A `go/packages` package or module error (invalid `go.mod`, import cycle). |
| `backbone/dart/<code>` | A Dart analyzer error, code lower-cased (profile `dart`). |
| `backbone/harvest/unreadable` | A scanned file cannot be read (its `contentHash` is `"unreadable"`), or a file of an enabled language is not valid UTF-8 (hashed normally; no declarations; the error entry has `syntax: true`). The adapter detects both for its files; the kernel detects the first for `other` and `adapter-missing` files. |
| `backbone/harvest/dependency-missing` | §6.7. |

Each diagnostic produces an error entry of class `code` on its file, or a document-level entry when it has no scanned file (§11.11), and one result with `ruleId` = `code` = the id, `file` and `range` (for `backbone/harvest/dependency-missing`, every per-file diagnostic gets its error entry, but only the first per (language, specifier) gets a result, §6.7), a message (non-canonical, §11.1; for example `"TypeScript reports TS1005 here."`) and the toolchain's text in `detail`. Human output prints `detail` when present (§22.1). Declarations, nodes and edges that the adapter could recover from a broken file are kept.

### 15.4 Kernel faults

A kernel fault is a Backbone bug contained during harvesting, derivation or graph rendering: an adapter failure (`backbone/adapter/crash`, §6.4), a violated internal invariant (`backbone/kernel/invariant`), or a graph rendering failure (`backbone/graph/render-failed`).

- The fault is recorded as an error entry of class `kernel` on the file it concerns, or as a document-level entry (§11.3); rendering faults go only to the graph files (§18.4). The rest of the IR is still built; the run continues.
- **Total failure.** If a fault outside any single file (such as one in derivation) prevents building the IR, the kernel writes a minimal IR (`irVersion`, `configHash`, empty `files`, `nodes`, `edges`, `imports`, `derived` with zero counts, a document-level `errors` array, `meta`) and a graph showing the errors (§18).
- Each fault is appended to the run's crash report (§15.5).
- The run produces exactly **one** result `backbone/kernel-fault` (class `kernelFault`, no subject fields) with the message `"Backbone kernel fault: this is a bug in Backbone, not in your code. See the crash report."` and a `detail` giving the fault count, the kernel version and the crash report path. It cannot be ignored; its severity is set by `failures.kernelFault`.

### 15.5 Crash report

For each run with at least one kernel fault or an uncontained crash, the kernel writes `.backbone/artifacts/crash/<runId>.json`. Example context: the TS adapter exits with status 2 while harvesting `src/x.ts`:

```json
{
  "faults": [
    { "id": "backbone/adapter/crash", "file": "src/x.ts",
      "detail": { "message": "adapter exited with status 2", "stderr": "panic: nil pointer dereference in member walker …",
                  "adapter": { "language": "ts", "adapterVersion": "1.4.0" } } }
  ],
  "meta": { "kernel": { "name": "backbone", "version": "3.9.0" }, "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5" }
}
```

`faults` is sorted by (`file`, `range.start`, `id`), absent values first; `file` and `range` are present when known. `runId` appears only in `meta` and in the file name; it is unique per run. The canonical body (`faults` without `detail`) is deterministic. Here `detail` is an object; everywhere else (§11.11, §17) it is a string.

### 15.6 Failure severities

```json
"failures": { "brokenCode": "warning", "kernelFault": "error" }
```

- `brokenCode`: `warning` (default) \| `error` \| `info` \| `off`. It sets the class default severity of every broken-code diagnostic (§5.4 step 2). `off` drops those results; the IR error entries and graph markers remain.
- `kernelFault`: `error` (default) \| `warning`.
- Individual broken-code ids are tuned with ignore entries (subject `file`).

### 15.7 Exit codes

The **fail threshold** is `error`, or the level given by `--fail-on <error|warning|info>`. The exit code is:

1. **2** if a tool error occurred;
2. otherwise **3** if the unsuppressed `backbone/kernel-fault` result has a final severity at or above the threshold;
3. otherwise **1** if any unsuppressed result has a final severity at or above the threshold;
4. otherwise **0**.

Suppressed results never affect the exit code.

---

## 16. Lifecycle and commands

### 16.1 States

| # | State | Input → output | Writes |
|---|---|---|---|
| S0 | **Housekeeping** | Acquire the run lock (§3.8); §3.3–§3.5, except the config-line removal. | `.gitignore`, generated config |
| S1 | **Config** | Config modules → lowered, validated config; compiled masks (§6.1), selectors, predicates (§4, §5); then the config-line removal (§3.4 item 2). | `.gitignore` |
| S2 | **Harvest** | Scan set (§6.1–§6.3) → adapter requests (§6.4, §6.5) → files, declarations, nodes, edges, imports, packages, error entries (§7–§11). | — |
| S3 | **Derive** | IR → derived facts (§12). | — |
| S4 | **Hooks** | Write the hook-stage IR (§11.15); run hooks; collect tags, hook results and hook diagnostics; merge accepted tags (§19). | `run/<runId>/ir.hooks.json`, hook logs |
| S5 | **Graph** | Final IR → graph files (§18), written in S8; rendering failures become kernel faults (§15.4). | — |
| S6 | **Evaluate** | IR + rules → raw results (§13); plus hook results and kernel diagnostics; severity steps 1–3 (§5.4). Rules disabled at severity step 3 are not evaluated. | — |
| S7 | **Suppress** | Raw results + ignore list → results, suppressed results, ignore-entry facts (§14.4). | — |
| S8 | **Emit** | Config artifacts and `types/repo.d.ts`, final IR (the only write of `ir.json`), graph files, evaluation output, crash report, reports (`report` only), `NOTE.md` (§3.7), console output, exit code; terminate remaining hook processes (§19.4); delete `run/<runId>/`; release the lock. | `.backbone/` |

### 16.2 Commands

| Command | States | Notes |
|---|---|---|
| `backbone check` | S0–S4 (status), S5–S8 | Options: `--fail-on`, `--severity <ruleId>=<level\|off>`, `--format text\|json`, `--file <mask>`, `--node <backbone-idGlob>` (filter results in console output, the evaluation output, `summary` and the exit code; partial run, §14.4), `--show-suppressed` (§22.1), `--no-cache`, `--no-housekeeping`, `--root`. |
| `backbone prep` | as `check` | Behaves exactly like `check` in this version (§20). |
| `backbone report` | as `check` | Also writes `.backbone/reports/` (§22.2). |
| `backbone ir` | S0–S4 (status), S5, S8 | Writes the final IR and the graph and prints the final IR (canonical JSON, one line) to stdout, also when the IR is empty. No rule evaluation and no evaluation output; the only result it considers is `backbone/kernel-fault`. `--fail-on` as for `check`. Exit 2 on a tool error; otherwise 3 if a kernel fault occurred and `failures.kernelFault` is at or above the fail threshold; otherwise 0. |
| `backbone ignore list` | as `check` | §14.5. |
| `backbone lsp` | §22.3 | LSP over stdio. |

**Run order details.**

- The LSP server follows §22.3; buffer runs take no lock.

---

## 17. Evaluation output

`.backbone/artifacts/eval/evaluation.json` (canonical, §11.1). Context: the directory entry `{ "id": "src-root", "path": "src/core", "canContain": ["Util"] }`, a node type `Util`, the ignore entry `slugify-existing` of §14.1 alone, and `src/core/strings.ts` whose only lines are two empty lines and then `export function slugify(s: string) { return s; }` and `export const titleCase = (s: string) => s;`:

```json
{
  "configHash": "sha256:5f1c0a9e3b7d2c4f6a8e0b1d3f5a7c9e2b4d6f8a0c1e3b5d7f9a2c4e6b8d0f1a",
  "ignoreStatus": [ { "id": "slugify-existing", "matched": 1, "status": "used" } ],
  "irVersion": "1.0",
  "meta": { "kernel": { "name": "backbone", "version": "3.9.0" }, "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5",
            "adapters": [ { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 2, "toolchain": { "name": "tsgo", "version": "7.0.2" } } ] },
  "results": [
    { "class": "rule", "code": "src-root", "declaration": "titleCase", "file": "src/core/strings.ts",
      "message": "'titleCase' is not allowed in 'src/core/strings.ts' (src-root).", "range": { "start": [4, 1], "end": [4, 43] },
      "ruleId": "src-root", "severity": "error", "source": "backbone.config.mts#default" }
  ],
  "summary": { "error": 1, "info": 0, "suppressed": 1, "warning": 0 },
  "suppressed": [
    { "class": "rule", "code": "src-root", "declaration": "slugify", "file": "src/core/strings.ts", "ignoreIds": ["slugify-existing"],
      "message": "'slugify' is not allowed in 'src/core/strings.ts' (src-root).", "range": { "start": [3, 1], "end": [3, 49] },
      "ruleId": "src-root", "severity": "error", "source": "backbone.config.mts#default" }
  ]
}
```

Fields are typed in A.3. `results` holds unsuppressed results (downgraded ones included), `suppressed` the others with sorted `ignoreIds`; `ignoreStatus` is sorted by `id`; `summary` counts `results` by final severity, plus `suppressed`; `toolError` is §15.2. In a result, `severity` is final, `message` has its placeholders rendered, `declaration` is a name, `data` is hook-supplied JSON and `originalSeverity` marks a downgrade.

**Subjects by origin.**

| Origin | Subject fields |
|---|---|
| Node rule (`where`) | `backbone-id`, `file`, `range` of the node |
| Call form; `on: "edge"` | `backbone-id` (the subject node; for `on: "edge"` the `from` node), `edge`, `file` and `range` of the edge's first location (for an indirect one, the call site in the `from` node, with its `through` hops in `detail`) |
| `on: "declaration"`; directory containment | `file`, `range`, `declaration`, and `backbone-id` if the declaration is part of a node |
| `on: "file"` | `file` |
| `on: "import"`; import rules | `file`, `range`, `target` `{ "kind": "import", "key": <import key> }` (§13.6) |
| `on: "package"` / `"ignoreEntry"` / `"repo"` | `target` with kind `package` (key: path), `ignoreEntry` (key: entry id), `repo` (no key) |
| Broken code | `file`, `range` |
| Kernel fault | none |
| Hook diagnostics | `target` `{ "kind": "hook", "key": "<hookName>" }`; `backbone/hook/files-changed` has `file` and no `target`; plugin warnings `target` `{ "kind": "rule", "key": "<ruleId>" }` |
| Configuration warnings | `target` `{ "kind": "config", "key" }`: the id or name of the item concerned, else its lowered-config path in §13.5 syntax (`no-directories`: `directories`; `stale-reference`: the referencing key, e.g. `ignore[0].rules`; a segment uses brackets only if it is not a plain segment); for two items (`node-type-overlap`, `directories-tie`) both keys, sorted, joined by `|`; from the CLI (§5.4) `{ "kind": "cli", "key": "<id>" }`. When the item's origin position in its config file is determinable, the result also carries that `file` and `range`. |
| Adapter warnings | `target` `{ "kind": "adapter", "key": "<language>" }` |
| Hook results | as submitted (§19.7) |

**Location invariant.** Every result whose subject has a location carries `file` and `range`. The locationless kinds are exactly those whose table row lists none: `on: "file"` (file only), `"package"`, `"ignoreEntry"`, `"repo"`, kernel faults, hook diagnostics (except files-changed), adapter warnings, and configuration warnings whose origin position is not determinable.

**Order.** `results` and `suppressed` are sorted by (`file`, `range.start`, `range.end`, `ruleId`, `backbone-id`, `declaration`, `edge.from`, `edge.to`, `edge.kind`, `target.kind`, `target.key`, `message` for rule and hook results, then the JCS form of the result's canonical part, §11.1); an absent value sorts before every present value.

---

## 18. Graph artifacts

The kernel writes three files under `.backbone/artifacts/graph/` on every run that reaches S5 (§2.3 for an empty configuration). They are always written, even when rendering fails partly or wholly.

**Vertices** are the nodes plus one **error vertex** `error:<path>` per file with error entries. **Edges** are the resolved edges. Vertices are sorted by `id` (string order); edges by (`from`, `to`, `kind`). Vertex *i* (0-based, in that order) has the local name `v<i>` in `.mmd` and `.dot`.

### 18.1 `graph.json`

`{ "irVersion", "vertices": [...], "edges": [...], "errors"?: [...], "meta" }`. Vertex: `id` (req), `kind` (req: the node type, or `error`), `label` (req: the node id, or `<path>` for error vertices), `file` (req), `class` (error vertices: `code`, or `kernel` if any kernel entry), `derived` (node vertices only: `callers.count`, `inCycle`). Edge: `from`, `to`, `kind`, `sources` (req). `errors`: document-level and graph-rendering error entries `{ class, id, file? }` sorted as in §11.13.

### 18.2 `graph.mmd` (exact form)

Example for the nodes `decl:internal/core/money.go#FormatPrice` (a primitive node), `decl:internal/features/billing/plans.go#Fn` (Functionality) and its nested node `decl:internal/features/billing/plans.go#Fn~Tools.util`, and the broken file `internal/broken/broken.go`, with no document-level errors (each would add a `%% error` line after line 2):

```text
flowchart LR
%% backbone graph irVersion=1.0
  v0["decl:internal/core/money.go#FormatPrice"]
  v1["decl:internal/features/billing/plans.go#Fn"]
  v2["decl:internal/features/billing/plans.go#Fn~Tools.util"]
  v3{{"error: internal/broken/broken.go"}}
  v1 -->|call| v0
  v1 -.->|contains| v2
```

Line 1 is `flowchart LR`; line 2 is `%% backbone graph irVersion=<irVersion>`; then one `%% error [<class>] <id>` line per `errors` entry (in `errors` order); then one line per vertex: two spaces, `v<i>`, and `["<label>"]` for nodes or `{{"error: <label>"}}` for error vertices; then one line per edge in edge order: two spaces, `v<i>`, ` -->|<kind>| ` if `sources` contains `observed` (else ` -.->|<kind>| `), `v<j>`. Labels are escaped by replacing `#` with `#35;` and then `"` with `#quot;`. LF line endings, one final LF, no other lines. Edges sort by (`from`, `to`, `kind`) on ids, so the `call` edge to `decl:internal/core/money.go#FormatPrice` comes before the `contains` edge to the nested node.

### 18.3 `graph.dot` (exact form)

```text
digraph backbone {
  // backbone graph irVersion=1.0
  rankdir=LR;
  v0 [label="decl:internal/core/money.go#FormatPrice"];
  v1 [label="decl:internal/features/billing/plans.go#Fn"];
  v2 [label="decl:internal/features/billing/plans.go#Fn~Tools.util"];
  v3 [label="error: internal/broken/broken.go", color=red];
  v1 -> v0 [label="call"];
  v1 -> v2 [label="contains", style=dashed];
}
```

Line order as in §18.2 (header comment, error comments, `rankdir=LR;`, vertices, edges, closing brace). Vertices: `[label="…"]` for nodes, `[label="error: …", color=red]` for error vertices. Edges: `[label="<kind>"]`, plus `, style=dashed` when `sources` lacks `observed`. Labels escape `\` as `\\` and `"` as `\"`. Two-space indentation, LF line endings, one final LF.

### 18.4 Empty graph and rendering failures

- **Empty graph.** With no vertices, `graph.json` has empty `vertices` and `edges`, `graph.mmd` is exactly its two header lines, and `graph.dot` is exactly `digraph backbone {`, the header comment, `  rankdir=LR;` and `}`.
- **Rendering failures.** If a vertex or edge cannot be rendered, it is omitted from all three files, a document-level error `backbone/graph/render-failed` (class `kernel`) is added to `graph.json` `errors` and to the comment lines, and the fault is reported per §15.4. If nothing can be rendered, the files contain only the header, the error lines and (DOT) `rankdir` and the braces. Rendering faults never enter `ir.json`, whose canonical body is complete before S5; they appear in `graph.json`, the crash report and the `backbone/kernel-fault` result.

# Part II. Extensions

## 19. Hooks, plugins and tags *(deferred)*

The plugin flow (§19–§21) is deferred to a later version. v0.0.1 has no `hooks` configuration: the kernel runs no hook commands, has no hook runner, and writes no hook-stage IR; no element carries hook tags and no hook results exist. The rest of this section is the intended design of the feature for the version that undeferrs it, and is normative for that version. References elsewhere in this document to hooks, tags and hook results (for example §11.15, §15.1 and §22.2) apply only with the plugin flow.

### 19.1 Model

- After building and deriving the IR, the kernel writes it to `.backbone/artifacts/run/<runId>/ir.hooks.json` (hook stage, §11.15) and runs the configured **hooks**: user commands that may read the IR and the sources and do anything the command can do. A plugin is simply a hook; there is no plugin API beyond the IR file and the control lines (§19.4). The plugin flow has two edges of one feature: the kernel **wakes** each plugin by running its configured command (§19.3, §21), and the **hook runner** listens to the plugin on its stdout control channel (§19.4–§19.7). Plugins cannot trigger commands: nothing a plugin emits causes the kernel to execute anything (§21).
- The kernel neither inspects nor restricts hooks, and treats their output only as data in their own namespace; it reports what it observes (§19.10, §19.11).
- A hook never changes kernel facts. It **tags** nodes, declarations, edges, files or the repo in its own namespace `tags.<hookName>` (§19.6) and MAY submit results (§19.7). Rules and reports read tags like any IR path.

### 19.2 Configuration

```json
"hooks": [
  { "name": "team-owners",
    "command": ["node", "tools/backbone/team-owners.mjs", "--token", "{backboneToken}"],
    "timeout": 30, "onTimeout": "warn-and-continue", "runIn": "cli",
    "env": { "OWNERS_FILE": "CODEOWNERS" } }
]
```

| Field | Req. | Meaning |
|---|---|---|
| `name` | req | `^[a-z][a-z0-9-]*$` (§5.3). The hook's identity: its result rule id `hook/<name>` and its tag namespace. |
| `command` | req | Argv, executed without a shell, CWD = repo root. Placeholders in any element: `{backboneToken}` (the hook's token), `{repoRoot}` (absolute repo root). `command[0]` is looked up on `PATH` unless it contains `/` (Windows: §19.12). |
| `timeout` | opt | Seconds from start until the hook must be finished. Default 60. |
| `onTimeout` | opt | `warn-and-continue` (default) \| `fail` (§19.5). |
| `runIn` | opt | `cli` (default) \| `lsp` \| `both`: whether the hook runs in CLI commands, in the LSP server's full runs (§22.3), or both. Only a cost option. |
| `env` | opt | Extra environment variables. MUST NOT set `BACKBONE_*` variables (`backbone/config/invalid`). |

A hook's results are dropped with `--severity hook/<name>=off` (§5.4 step 3).

### 19.3 Execution

- Hooks run in S4 (§16). All hooks are started in parallel, in lowered order, each with a fresh token and an empty stdin.
- Starting a configured hook command is the kernel waking a plugin, the command edge of the plugin flow (§21). It is the only execution the plugin flow performs: a plugin cannot ask the kernel to run anything else.
- The kernel leaves S4 when every hook is finished (§19.5).

### 19.4 Control channel

**Transport.** The hook process's **stdout**, which the kernel captures.

**Framing.**

- Stdout is read as UTF-8 lines terminated by `\n` (a preceding `\r` is dropped). After the process exits, the kernel reads stdout to EOF before handling the exit; a final line without `\n` counts as a line.
- A line is a **control line** iff it starts with `backbone:`. Every other stdout line, and every stderr line, is log output, written to `.backbone/artifacts/hooks/<hookName>.log` (stdout and stderr lines prefixed `out ` / `err `). Stderr is never parsed.
- A line longer than `limits.controlLineBytes` (default 2 MiB) is discarded whole; if it started with `backbone:` it counts as malformed.
- Child processes that inherit stdout MAY emit control lines. Each line MUST be written with a single write; interleaved lines are invalid or malformed.

```ebnf
line  = "backbone:" verb { " " arg } [ " " json ] ;
verb  = "wait" | "continue" | "tagIR" | "result" ;
arg   = key "=" value ;                (* key: [a-z]+ ; value: one or more characters other than space and "{" *)
json  = a single-line JSON object starting with "{" ;
```

**Tokens.** For each run the kernel generates a random 128-bit token per hook (32 lower-case hex characters), passed in `BACKBONE_TOKEN` and through the `{backboneToken}` placeholder. Every control line MUST carry `token=<token>`. A line is attributed to the hook whose stdout carried it, and only that hook's token is valid there. Tokens filter stray output; they are not a security boundary.

- A control line without a token, or with a token other than that of the hook whose stdout carried it (including another hook's token), is ignored and counted for `backbone/hook/token-invalid` (one warning per hook whose stdout carried such lines, with the count and first line number in `detail`).
- A control line with a valid token but an unknown verb, unknown or repeated argument, missing or invalid JSON, or invalid payload is ignored and counted for `backbone/hook/control-malformed` (one warning per hook).
- The kernel never replies.

**Environment.**

| Variable | Value |
|---|---|
| `BACKBONE_REPO_ROOT` | Absolute repo root. |
| `BACKBONE_IR` | Absolute path of the hook-stage IR, `artifacts/run/<runId>/ir.hooks.json`. |
| `BACKBONE_HOOK_NAME` | The hook's name. |
| `BACKBONE_TOKEN` | The hook's token. |
| `BACKBONE_COMMAND` | `check` \| `prep` \| `report` \| `ir` \| `ignore` \| `lsp`. |

**Messages.**

| Line | Effect |
|---|---|
| `backbone:wait token=<t> [timeout=<s>]` | Start acknowledgement: the hook is alive and working. With `timeout` (*s*: decimal seconds, `[0-9]+(\.[0-9]+)?`) it also sets a deadline: the hook MUST finish by min(time of this line + *s*, hook start + its `timeout`); missing a deadline set this way is `backbone/hook/wait-timeout`, handled like a hook timeout (§19.5). At most one `wait` per hook; a second one is malformed. |
| `backbone:continue token=<t>` | The hook is finished. The kernel stops waiting for it; it keeps draining and discarding the process's stdout and stderr so the process never blocks on a full pipe, ignores later control lines, and terminates the process (and its process group or job) at S8 if it is still running. |
| `backbone:tagIR token=<t> <json>` | Attaches a tag: `{ "target": "<target>", "value": <json> }` (§19.6). |
| `backbone:result token=<t> <json>` | Submits a result (§19.7). |

`tagIR` and `result` are accepted from the hook's start until it is finished, with or without a prior `wait`.

### 19.5 Hook lifecycle

1. **Finishing.** The kernel stays in S4 until every hook is finished. A hook is **finished** when it sends `continue`, when its process exits (after draining stdout; an exit without `continue` counts as `continue`), or when it times out.
2. **Exit status.** A hook that cannot be started, or exits non-zero before `continue`, produces `backbone/hook/failed` (default `error`); the hook's tags and results are discarded.
3. **Timeout.** When the hook's `timeout` (or a `wait` timeout) elapses before it is finished, the kernel terminates the process and its process group (Windows: job object, §19.12). With `warn-and-continue` the accepted tags and results are kept and the kernel emits `backbone/hook/timeout` (or `backbone/hook/wait-timeout`), default `warning`. With `fail` the run stops with the tool error `backbone/hook/timeout` (§15.2), for a `wait` deadline too.
4. **Activity.** The kernel records whether each hook sent at least one control line with its valid token (any verb). This drives the plugin health warnings (§19.11).
5. **Expectation.** Every hook is expected to send `wait` promptly after it starts; a hook that sends no valid-token line causes any false `backbone/plugin/may-not-be-functional` warning itself.

### 19.6 Tags

```text
backbone:tagIR token=6f1e0c2b9a8d7e6f5a4b3c2d1e0f9a8b {"target":"decl:src/billing/plans.ts#plans","value":{"inputSchema":{"type":"object"},"strict":true}}
```

| Target | Element |
|---|---|
| `node:<backbone-id>` | A node. |
| `<declaration id>` | A declaration (the id already starts with `decl:`, e.g. `decl:src/a.ts#helper`). Stored on the declaration in its file entry; for a declaration that is part of a node, the tag is stored on the node, as if targeted with `node:`. |
| `edge:<edge key>` | A resolved edge (key §1). |
| `file:<path>` | A file entry (path unescaped; the target is split at its first `:`). |
| `repo` | The IR document (top-level `tags`). |

- Tags are stored on the element, under `tags` keyed by hook name. The namespace is always the hook whose stdout carried the line; `tags` is the only place hooks write.
- **Merge within a namespace**, in arrival order: if the stored value and the new value are both objects, the new value replaces per top-level key; otherwise it replaces the stored value.
- **Checks.** The kernel checks only: the token; well-formed JSON with `target` and `value` (otherwise malformed); that the target exists (otherwise the tag is dropped and counted for `backbone/hook/tag-target-unknown`, one warning per hook with the count and first targets in `detail`); and the size limits (§19.9). Tag values are not validated.
- Accepted tags are merged after S4. The final IR contains them (§11.15).

### 19.7 Results from hooks

The `result` payload is `{ "severity", "message", "code"?, "backboneId"?, "declaration"?, "file"?, "range"?, "edge"?, "target"?, "data"? }` with the meanings of §17. The kernel sets `ruleId` = `hook/<name>`, `class` = `hook`, `code` (default: the rule id) and `source`. A payload with an invalid severity, an empty message, a non-normalised path or a `backboneId` that is not a node is malformed. Results carry no command: plugins cannot trigger commands (§21), so a result never asks the kernel to run anything. `target.kind` is free-form in hook results. Hook results go through evaluation and suppression (S6, S7) like all results. Alternatively a hook only tags, and config rules decide what is a violation.


### 19.8 Determinism

Hooks MUST be deterministic with respect to the IR and sources if their tags and results are to be reproducible. The kernel guarantees that, for the same accepted control lines in the same per-hook order, namespace isolation and merging are deterministic.

### 19.9 Limits

```json
"limits": { "tagBytesPerTarget": 1048576, "tagBytesPerHook": 67108864, "controlLineBytes": 2097152, "adapterTimeout": 600 }
```

These are the defaults. Tag limits apply per target per hook and per hook in total, as canonical JSON bytes of the stored values after merge; `adapterTimeout` is seconds per adapter request (§6.4). A `tagIR` that would exceed a tag limit is dropped (the stored value stays) and the kernel emits `backbone/hook/tag-size-exceeded` (one warning per hook and limit, with counts in `detail`).

### 19.10 File changes during a run

- **Snapshot.** The IR of S2–S4 never sees file changes made while hooks run.
- **Convention.** Hooks SHOULD NOT modify files other than their state directory and their own configuration files.
- **Detection.** Before starting hooks, the kernel records path, size and modification time of every walked file (§6.1), of every config module inside the repo (§4.6), and of every file under `.backbone/` except the files the kernel itself writes during the run and the hook state directories `.backbone/hooks/<hookName>/`, which each hook MAY use freely. After S4 it walks and records again. Each file added, removed, or with a different size or modification time produces one `backbone/hook/files-changed` warning (`file` = the path, `detail` = added/removed/modified). The check runs only when a hook ran and never affects the IR.

### 19.11 Plugin health warnings

For each rule whose predicates or placeholders reference a tag namespace `tags.<name>`:

- if no hook `<name>` is configured: `backbone/plugin/not-registered`;
- if hook `<name>` is configured but disabled, or ran without sending any valid-token control line: `backbone/plugin/may-not-be-functional`.

The rule is still evaluated, with the tags absent. A hook skipped because of its `runIn` (§19.2) is not "disabled": in such a run, rules whose predicates or placeholders reference its namespace are not evaluated and no health warning is emitted for it, so the LSP never shows tag-dependent results computed without the tags. Each warning is emitted once per (rule, namespace), with `target: { "kind": "rule", "key": "<ruleId>" }`.

### 19.12 Process model on Windows

- **Lookup.** If `command[0]` contains no `/` or `\`, it is searched on `PATH`, trying each extension of `PATHEXT` when it has none. `.cmd` and `.bat` files are run as `cmd.exe /d /s /c "<quoted argv>"`; all other files are started directly.
- **Process tree.** Each hook is started in its own job object; terminating a hook (timeout, S8) terminates the job. This replaces the POSIX process group.
- **Encoding.** Stdout and stderr are read as UTF-8 regardless of the console code page; the kernel sets no code page.
- Adapters (§6.4) are started the same way.


---

## 20. Code generation *(deferred)*

Code generation is deferred to a later version. v0.0.1 has no `generators` configuration: no builtin, command, or external generators run, no outputs are planned or written, and the IR has no `outputs`. The `backbone codegen` command does not exist in this version. `prep` (§16.2) therefore behaves exactly like `check`.


## 21. Commands *(deferred)*

Commands are deferred with the plugin flow (§19) to a later version. In the intended design, commands are the kernel-side edge of that flow: the configured hook commands the kernel runs right after the IR is built and derived, in S4 (§19.3). Running a command is how the kernel wakes a plugin and hands it the hook-stage IR. The hook runner (§19.4–§19.7) is the other edge of the same feature: how the kernel listens to the plugin (control lines, tags, results). There is no separate `commands` configuration and no other command surface; a hook's `command` argv (§19.2) is the command.

Plugins cannot trigger commands. Nothing a plugin emits — no control line, tag, or result — causes the kernel to execute anything, and results carry no command (§19.7). The kernel executes only the commands the configuration names, at the point the lifecycle names (S4). In particular there is no `backbone fix` command and no LSP quickfix actions: acting on results beyond tagging IR elements and submitting results (§19.6, §19.7) is out of scope. v0.0.1 therefore has neither half of the plugin flow: no commands run and nothing listens (§19).

---

# Part III. Tooling

## 22. Output, reports and LSP

### 22.1 Console output

- `--format text` (default) prints one line per unsuppressed result, in evaluation order: `<location> <severity> <ruleId>: <text>`, where `<location>` is `path:line:col` from the result's `file` and `range.start` (or the node's `file`/`range` when the result has only a `backbone-id`; `path` alone for file results; `-` without a location) and `<text>` is `detail` if present, else `message`. A summary line follows. `--show-suppressed` also prints suppressed results, marked `(suppressed: <ignoreIds>)`.
- `--format json` prints the evaluation output (§17).

### 22.2 Reports

`backbone report` writes `.backbone/reports/backbone-report.json` (the evaluation output plus `graph` counts and `hooks` summaries) and `backbone-report.md`, a readable rendering of the same content with links to the graph artifacts. Reports are not conformance artifacts.

### 22.3 LSP

`backbone lsp` speaks LSP over stdio.

- **Startup.** Housekeeping (S0) once (§3.5 applies), then a full run in the background.
- **Full runs** are S1–S8 without reports and console output, writing artifacts like `check` (with the lock and config-line removal of §3.8). They happen at startup, after each save and after a change to a config module, debounced by 1000 ms; a newer request cancels a running one that has not reached S8: the cancelled run terminates its hooks, deletes its run directory and writes no artifacts (hook logs and crash reports it already wrote remain). Only hooks with `runIn` `lsp` or `both` run. Full runs never use `overlays` (§6.5).
- **File-local results** are recomputed for an open buffer on change (debounced by 250 ms), using the buffer text (as an adapter overlay) and, from the last full IR, the nodes and ids of other files: broken-code syntax diagnostics, directory containment, and `on: "declaration"` / `on: "file"` rules whose predicates and placeholders read no `derived`, `tags`, `caller`, `callee`, `edge`, `rule` or `repo` paths. All other results are **graph-wide** and come from the last full run. When the buffer is a config module, the file-local run evaluates the configuration from the buffer text instead: an invalid edit publishes the configuration diagnostic on that document (and a later valid edit clears it), without waiting for a save.
- **Save sync.** The server advertises `textDocumentSync.save` so clients send `didSave`, which triggers the full run above; watched-file events alone do not fire for documents open in the editor.
- **Freshness.** For each open file, graph-wide diagnostics are shown according to `lsp.graphDiagnostics`: `"withholdStaleFiles"` (default; withheld while the buffer's content hash differs from the file's `contentHash` in the last full IR), `"showStale"` (shown with the suffix " (stale)"), or `"off"`. The server sends a `backbone/irStatus` notification with the age and freshness of the last full run.
- **Presentation.** Severity maps to LSP Error/Warning/Information; `code` = result `code`; `source` = `"backbone"`. Suppressed results are hidden unless `lsp.showSuppressed` is `true` (then Hint with tag `Unnecessary`). Partial-run rules apply (§14.4).
- Files outside the scan set get no diagnostics.

---

## 23. Performance and caching

- **Guarantee.** Caches are optional: the harvest cache below. A warm run’s artifacts MUST be byte-identical to a cold run’s (`--no-cache`, or `.backbone/cache/` deleted). An implementation may skip any cache.
- **Read set.** For each unit the adapter MUST report as `reads` (`[{ "path", "sha256" }]`) every file it read and every path it probed for the unit's records, wherever it lies (repo paths relative, others absolute), with `"sha256:<hex>"` of the bytes read or `null` if absent; a listed directory has a path ending in `/` and a hash over its sorted entry names joined by `\n`. This includes gitignored build outputs (`dist/*.d.ts`), `node_modules` files and configuration above the repo root (tsconfig `extends`, `go.mod`, `go.work`). The kernel drops entries below the `immutableRoots` of the adapter's `--describe` output (§6.4) and sorts the rest. An adapter that cannot observe or hash some read (such as one made by a toolchain subprocess) marks the unit `uncacheable: true`.
- **Harvest cache.** Adapter `file` records (with their diagnostics) are cached per unit. A unit's key is SHA-256 over its read set, the sorted paths of the full scan set, the canonical lowered configuration, the environment variables of §11.1, the absolute repo root, and the kernel, adapter and toolchain versions. A unit is cached only if its request ended with an `end` record, without crash, timeout or protocol violation, every member got a `file` record that is not `unreadable`, and the unit is not `uncacheable`. On a warm run the kernel recomputes each cached unit's key from disk (re-hashing every read path); `emit` holds the members of every unit whose key changed, plus scanned files in no cached unit. If the response's `unit` records differ from the ones used, the kernel sends one more request emitting the members of every differing unit. Overlay requests and request-level output are never cached.
- **Helpers.** Indirect occurrences (§10.4) are derived in every run from all file records, cached or fresh, and are never cached themselves. A helper's body is in its own file's record and a caller's record names only the helper's declaration id, so a changed helper re-emits the units whose read set contains it, and warm runs equal cold runs.
- **Audit** *(informative)*. Every input that can change adapter output, and what covers it: every file read anywhere, configuration and dependencies included (read set); files created where a probe failed (`null` entries); files added to a directory (listings); the toolchain, its standard library and the Go module cache (versions and `immutableRoots`; the module cache is checked against `go.sum`); reads an adapter cannot observe (`uncacheable`); which files are scanned (scan-set paths); helper bodies in other files (collapsed from current records, never cached); tracked types and `scope` (configuration); `GO*` and other consulted variables (environment); absolute paths (repo root); `emit` and batching (emit independence, §6.5); unsaved buffers and failed requests (never cached); time, OS, locale and scheduling (determinism, §6.5).
- **No full type check by default** (§6.7). Symbol resolution uses the checker lazily, only where classification, props extraction and references need it.
- **Hooks run once per run** (§16); file-change detection compares stat data (§19.10).
- **Targets** (SHOULD, on a scan set of 10 000 source files, excluding hook time): warm `check` with at most 1 % of files changed within 10 s; cold `check` within 2 minutes; LSP file-local diagnostics within 300 ms after the debounce; peak memory under 2 GB (kernel and adapters together).
- Parallelism MUST NOT change outputs.

## 24. Conformance

- The suite has two layers. **Adapter fixtures** are `{ request, source tree, adapter and toolchain version }` with the expected adapter output (§6.5) as golden NDJSON; an adapter conforms if its output matches after parsing each record as JSON. **Kernel fixtures** are `{ backbone.config.mts, source tree, pinned adapter versions }` with expected canonical bodies of `ir.json`, `evaluation.json`, `graph.json` and crash reports, exact `graph.mmd` and `graph.dot`, `.gitignore` and created config bytes where relevant, stdout of `backbone ir`, and the exit code.
- The kernel conforms if its outputs match byte for byte (canonical bodies for JSON artifacts, §11.1). Kernel fixtures MAY replay recorded adapter output instead of running adapters, so the kernel can be tested without toolchains.
- **Profiles.** `core` (§1–§18, §20, the TS and Go adapters), `hooks` (§19 deferred; with deterministic test hooks shipped with the suite when undeferred), optional builtin profiles (Appendix C; none in this version, §20), `lsp` (§22.3), `runtime` (Part IV), `dart` (when its catalog exists). Configs using an unimplemented builtin are rejected.
- **Required fixture areas.** Every normative rule of Parts I–III has at least one kernel fixture, and so has every example that states its context. The suite also covers these cross-cutting properties: warm runs equal cold runs after a change to each input in the §23 audit, including request-level output; emit independence (every record is identical when emitted alone or with all of `scope`); empty configuration for every command (§2.3); exit-code precedence (§15.7); tool-error artifact cleanup (§15.2); and reserved characters in every composite key (§1).
- **No rules, no results.** Kernel fixture with no `tsconfig.json` or `package.json` (fallback program, §6.6). The config tracks the `Feature` return type and declares no rules; `src/billing/feature.ts` imports its constructor from `"../backbone/define"`. The fixture asserts only: no results, exit code 0.

```text
backbone.config.mts   export default { nodeTypes: { feature: { type: "Feature" } } };
src/backbone/define.ts  export type Feature = { id?: string };
                        export const defineFeature = (p: Feature): Feature => p;
src/billing/feature.ts  export const billing = defineFeature({ id: "billing" });
```
- **Helper collapse.** The §10.5 example cold, and warm after each of: editing only `src/helpers.ts` so that `h1` calls `b` directly, and deleting `src/helpers.ts`; each warm run equals the cold run of the same tree.
- **No implicit rules.** Implementations MUST NOT apply any rule or hook the configuration does not include: a config without rules gives no rule results, even over cycles or orphans.

---

## 25. Code table

All kernel-emitted ids. "Threshold" means: affects the exit code when the final severity is at or above the fail threshold (§15.7). Severities are defaults (§5.4).

| Id | Class | Default severity | Exit effect | Ignorable | Section |
|---|---|---|---|---|---|
| `backbone/ts/ts<N>`, `backbone/go/syntax`, `backbone/go/load`, `backbone/dart/<code>` | brokenCode | `failures.brokenCode` (warning) | 1 at threshold | yes | §15.3 |
| `backbone/harvest/unreadable`, `backbone/harvest/dependency-missing` | brokenCode | `failures.brokenCode` (warning) | 1 at threshold | yes | §6.7, §15.3 |
| `backbone/kernel-fault` | kernelFault | `failures.kernelFault` (error) | 3 at threshold | no | §15.4 |
| `backbone/adapter/crash`, `backbone/kernel/invariant`, `backbone/graph/render-failed` | error-entry ids (class `kernel`), not results | — | via `backbone/kernel-fault` | — | §15.4 |
| `backbone/hook/failed` | diagnostic | error | 1 at threshold | yes | §19.5 |
| `backbone/hook/timeout` (`warn-and-continue`), `backbone/hook/wait-timeout` | diagnostic | warning | 1 at threshold | yes | §19.5 |
| `backbone/hook/token-invalid`, `backbone/hook/control-malformed` | diagnostic | warning | 1 at threshold | yes | §19.4 |
| `backbone/hook/tag-target-unknown`, `backbone/hook/tag-size-exceeded` | diagnostic | warning | 1 at threshold | yes | §19.6, §19.9 |
| `backbone/hook/files-changed` | diagnostic | warning | 1 at threshold | yes | §19.10 |
| `backbone/plugin/not-registered`, `backbone/plugin/may-not-be-functional` | diagnostic | warning | 1 at threshold | yes | §19.11 |
| `backbone/adapter/missing`, `backbone/adapter/incompatible` | diagnostic | warning | 1 at threshold | yes | §6.4 |
| `backbone/config/rule-vacuous`, `backbone/config/directories-tie` | diagnostic | warning | 1 at threshold | yes | §13.3, §13.7.2 |
| `backbone/config/no-directories`, `node-type-overlap`, `stale-reference`, `directory-symlink` | diagnostic | warning | 1 at threshold | yes | §2.3, §8.1, §5.3, §6.1, §6.7 |
| `backbone/config/invalid`, `unknown-key`, `not-static`, `syntax-error`, `import-cycle`, `import-not-found`, `parser-missing` | tool error | — | 2 | no | §4, §6.4, §6.5 |
| `backbone/config/duplicate-id`, `unknown-reference` | tool error | — | 2 | no | §5 |
| `backbone/config/rule-invalid`, `predicate-invalid`, `selector-invalid`, `selector-unknown-type` | tool error | — | 2 | no | §13 |
| `backbone/config/directories-mode-invalid`, `directories-duplicate`, `directories-case-conflict`, `directories-invalid` | tool error | — | 2 | no | §6.2, §13.7 |
| `backbone/ignore/forbidden` | tool error | — | 2 | no | §14.3 |
| `backbone/gitignore/markers-invalid` | tool error | — | 2 | no | §3.3 |
| `backbone/hook/timeout` (`onTimeout: "fail"`) | tool error | — | 2 | no | §19.5 |
| `backbone/tool/io`, `backbone/tool/usage`, `backbone/tool/crash` | tool error | — | 2 | no | §15.2 |

Ids in a row that start without `backbone/` continue the prefix of the first id in that row (`unknown-key` is `backbone/config/unknown-key`). Config rule results and hook results (`hook/<name>`) exit 1 at threshold and are ignorable.

---

# Appendix A. Schemas (normative)

The schemas use TypeScript type notation. A property marked `?` is optional and follows the omission rule of §11.2; every other property is required and always present. Constraints that types cannot express are stated in the referenced sections. The `backbone` package ships the same schemas as JSON Schema (draft 2020-12) in the repository’s `schema/` directory (`config.schema.json`, `ir.schema.json`, `evaluation.schema.json`, `crash.schema.json`, `graph.schema.json`), generated from the kernel’s Go types; a freshness test fails when the committed files are stale, and the conformance suite validates every artifact against them.

## A.1 Configuration

```ts
type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
type Severity = "error" | "warning" | "info";
type Selector = string;                                    // §13.4
type EdgeKind = "call" | "contains";
type Op = "exists" | "notExists" | "equals" | "notEquals" | "in" | "notIn"
        | "matches" | "lt" | "lte" | "gt" | "gte" | "contains" | "containsOnce";
type Predicate =
  | { operand: string; op: Op; value?: Json | { $ref: string } }   // value required except for exists/notExists
  | { allOf: Predicate[] } | { anyOf: Predicate[] } | { not: Predicate };

interface BackboneConfig {
  version?: 1;
  nodeTypes?: NodeTypeTree;
  directories?: DirectoryEntry[];
  rules?: Rule[];
  ignore?: IgnoreEntry[];
  hooks?: Hook[];
  lsp?: { graphDiagnostics?: "withholdStaleFiles" | "showStale" | "off"; showSuppressed?: boolean };
  limits?: { tagBytesPerTarget?: number; tagBytesPerHook?: number; controlLineBytes?: number; adapterTimeout?: number };
  failures?: { brokenCode?: Severity | "off"; kernelFault?: "error" | "warning" };
}                                                           // plus ignored "x-*" keys
type NodeTypeTree = { [segment: string]: NodeTypeTree | NodeTypeLeaf };
interface NodeTypeLeaf { type: string }                     // tracked type or "languagePrimitives.…"

interface Condition {
  canCall?: Selector[]; canNotCall?: Selector[]; canBeCalledBy?: Selector[]; canNotBeCalledBy?: Selector[];
  where?: Predicate; edges?: EdgeKind[]; source?: "declared" | "observed" | "any";
}
interface NodeRule {
  id: string; subject?: Selector | Selector[]; condition: Condition;
  result: { message: string; severity: Severity; code?: string };
}
interface Rule extends NodeRule {
  on?: "node" | "edge" | "file" | "declaration" | "import" | "ignoreEntry" | "package" | "repo";
}
interface DirectoryEntry {
  id: string; path: string;
  ignore?: true; canContain?: Selector[]; canNotContain?: Selector[];      // exactly one of the three
}
interface IgnoreEntry {
  id: string;
  declaration?: { file: string; name: string }; file?: string; target?: { kind: string; key?: string };  // exactly one
  rules: string[]; edgeTo?: Selector; reason: string; downgradeTo?: "warning" | "info";
}
interface Hook {
  name: string; command: string[]; timeout?: number;
  onTimeout?: "warn-and-continue" | "fail"; runIn?: "cli" | "lsp" | "both"; env?: { [k: string]: string };
}
```

The **lowered configuration** (`config.json`) has the shape of `BackboneConfig` without `version`, with the flattened node-types table keyed by leaf name (§5.1), resolved references, and `source: string` added to every rule, directory entry, ignore entry, hook and node type (§5.5).

## A.2 IR

```ts
type Pos = [number, number];                                // 1-based line, column (code points)
interface Range { start: Pos; end: Pos }                    // end exclusive
type Tags = { [hookName: string]: Json };

interface IR {
  irVersion: "1.0"; configHash: string;
  files: FileEntry[]; nodes: Node[]; edges: Edge[]; imports: Import[];
  packages?: Package[]; tags?: Tags;
  derived: { harvestErrorCount: number; brokenCodeCount: number; kernelFaultCount: number };
  errors?: (ErrorEntry & { file?: string })[];
  meta: Meta;
}
interface Meta {
  kernel: { name: "backbone"; version: string };
  adapters: AdapterInfo[];                                  // sorted by language
  runId: string; stage: "hooks" | "final";
}
interface AdapterInfo {
  language: "ts" | "go" | "dart"; adapter: string; adapterVersion: string; protocol: number;
  toolchain?: { name: string; version: string };            // omitted when the adapter found none
}
interface FileEntry {
  path: string; language: "ts" | "go" | "dart" | "other"; contentHash: string;
  declarations?: Declaration[]; generated?: true; skipped?: "build-constraints";
  unsupported?: { kind: string; range?: Range }[]; errors?: ErrorEntry[]; tags?: Tags;
  derived: { nodeCount: number; nodesByType?: { [t: string]: number }; covered: boolean;
              harvestError: boolean; brokenCode: boolean; kernelFault: boolean };
}
interface ErrorEntry { class: "code" | "kernel"; id: string; syntax?: true; range?: Range; detail?: string }
interface Declaration {
  id: string; name: string; primitive: string; exported: boolean; range: Range;
  member?: true; container?: string; component?: true; backboneId?: string; tags?: Tags;
}
interface NodeDerived {
  callers: { count: number; ids: string[] };
  callees: { count: number; ids: string[] }; callDepth: number;
  inCycle: boolean; cycleId?: string;
}
interface Node {
  "backbone-id": string; type: string; file: string; range: Range;
  props?: Json; tags?: Tags;
  derived: NodeDerived;
}
interface Edge {
  from: string; to: string; kind: "call" | "contains";
  sources: ("declared" | "observed")[];
  locations: { file: string; range: Range; via: "call" | "reference" | "declared"; through?: { declaration: string; range: Range }[] }[];
  tags?: Tags;
  derived: { unresolved: boolean; indirect?: boolean };
}
interface Import {
  file: string; range: Range; specifier: string;
  resolved?: string; external?: string; unresolved?: true; typeOnly?: true; reexport?: true;
}
interface Package { path: string; importPath?: string; name?: string; derived: { nodeCount: number; nodesByType?: { [t: string]: number } } }
```

`$expr` objects inside `props`: `{ $expr: Kind; range: Range; text: string; truncated?: true; ref?: string }` (§8.2). Declarations have no `derived`. In an empty IR (§2.3) the repo-level `derived` holds zero counts.

## A.3 Evaluation output

```ts
interface Evaluation {
  irVersion: "1.0"; configHash?: string;                   // absent only after an early tool error (§15.2)
  results: Result[]; suppressed: Result[];
  ignoreStatus: { id: string; status: "used" | "stale" | "unreachable"; matched: number }[];
  summary: { error: number; warning: number; info: number; suppressed: number };
  toolError?: { id: string; message: string; file?: string; range?: Range; detail?: string };
  meta: { kernel: { name: "backbone"; version: string }; adapters: AdapterInfo[]; runId: string };
}
interface Result {
  ruleId: string; code: string; class: "rule" | "hook" | "brokenCode" | "kernelFault" | "diagnostic";
  severity: Severity; message: string; detail?: string; source?: string;
  "backbone-id"?: string; declaration?: string; file?: string; range?: Range;
  edge?: { from: string; to: string; kind: string; sources: string[] };
  target?: { kind: string; key?: string };
  data?: Json; ignoreIds?: string[]; originalSeverity?: Severity;
}
```

## A.4 Crash report

```ts
interface CrashReport {
  faults: { id: string; file?: string; range?: Range;
            detail: { message: string; stack?: string; stderr?: string; adapter?: { language: string; adapterVersion: string } } }[];
  meta: { kernel: { name: "backbone"; version: string }; runId: string; adapters?: AdapterInfo[] };
}
```

## A.5 `graph.json`

```ts
interface Graph {
  irVersion: "1.0";
  vertices: { id: string; kind: string; label: string; file: string; class?: "code" | "kernel";   // kind: node type or "error"
              derived?: { callers: { count: number }; inCycle: boolean } }[];
  edges: { from: string; to: string; kind: string; sources: string[] }[];
  errors?: { class: "code" | "kernel"; id: string; file?: string }[];
  meta: { kernel: { name: "backbone"; version: string }; runId: string };
}
```

---

## A.6 Adapter protocol, version 2 (§6.5)

```ts
interface HarvestRequest {
  protocol: 2; op: "harvest"; repoRoot: string; language: "ts" | "go" | "dart";
  scope: string[]; emit: string[];                           // emit ⊆ scope, both sorted
  settings: Json;   // includes "trackedTypes" (§6.5)
  overlays?: { path: string; text: string }[];
}
type HarvestRecord = PackageRecord | UnitRecord | FileRecord | DiagnosticRecord | HarvestEnd;
interface UnitRecord { record: "unit"; members: string[]; reads: { path: string; sha256: string | null }[]; uncacheable?: true }
interface PackageRecord { record: "package"; path: string; importPath?: string; name?: string }
interface FileRecord {
  record: "file"; path: string; contentHash: string; generated: boolean; skipped?: "build-constraints";
  declarations: AdapterDeclaration[]; references: AdapterReference[];
  imports: Omit<Import, "file">[]; unsupported: { kind: string; range?: Range }[];
}
interface AdapterDeclaration {
  name: string; primitive: string; exported: boolean; range: Range;
  member?: true; container?: string; component?: true;
  props?: Json;                                             // §8.2, nested calls as { $expr: "node", constructor, range, text, props }
  tracked?: EntryRef;
  propRanges?: { [propsPath: string]: Range };              // §8.2
  boundTo?: string; boundToNested?: (string | number)[] | null; // R5
}
type EntryRef = { list: "trackedTypes"; index: number };
interface AdapterReference {
  from: string; fromNested: (string | number)[] | null; to: string;   // to: declaration id of a scoped file
  range: Range; via: "call" | "reference"; chain: number; index: number;
}
interface DiagnosticRecord { record: "diagnostic"; id: string; path?: string; range?: Range; syntax?: true; detail?: string }
interface HarvestEnd { record: "end"; files: number }

interface ParseRequest { protocol: 2; op: "parse"; files: string[] }   // absolute paths
type ParseRecord =
  | { record: "syntax"; path: string; tree: Json | null; errors: { range: Range; message: string }[] }
  | { record: "end"; files: number };
```

**Parse tree subset.** The kernel reads only these TypeScript-ESTree node types and fields: `Program` (`body`); `ImportDeclaration` (`importKind`, `specifiers`, `source`); `ImportDefaultSpecifier`, `ImportNamespaceSpecifier`, `ImportSpecifier` (`local`, `imported`, `importKind`); `ExportDefaultDeclaration` (`declaration`); `ExportNamedDeclaration` (`declaration`, `specifiers`, `source`, `exportKind`); `ExportSpecifier` (`local`, `exported`); `VariableDeclaration` (`kind`, `declarations`); `VariableDeclarator` (`id`, `init`); `Identifier` (`name`); `Literal` (`value`, `raw`, `regex`, `bigint`; numbers are converted from `raw`; a literal with `regex` or `bigint` is `backbone/config/not-static`); `TemplateLiteral` (`quasis`, `expressions`) and `TemplateElement` (`value.cooked`); `ObjectExpression` (`properties`); `Property` (`key`, `value`, `computed`, `shorthand`, `method`, `kind`); `SpreadElement` (`argument`); `ArrayExpression` (`elements`); `UnaryExpression` (`operator`, `argument`); `MemberExpression` (`object`, `property`, `computed`); `TSAsExpression`, `TSSatisfiesExpression`, `TSNonNullExpression`, `TSTypeAssertion` (`expression`); type-only declarations (`TSTypeAliasDeclaration`, `TSInterfaceDeclaration`, `TSDeclareFunction`, `TSModuleDeclaration`, kind `type`), which are skipped. `export { x as default }` counts as the default export.

# Appendix B. Presets

This version has no presets (§4). A later version may add simple configuration presets: explicit configuration always wins over a preset, and a preset cannot define `nodeTypes`.

# Appendix C. Builtin generator kinds

Code generation is deferred (§20); this version defines no builtin generator kinds.

## Open Items

None.

## Deferred

- **Cross-language edges.** How calls or imports between languages (e.g. Dart and Go) are resolved, and whether cross-language `call` edges exist.
- **Primitive catalogs beyond TS and Go**, starting with Dart/Flutter (widgets as components, `part` / `part of`, top-level getters). Dart declaration identity is sketched in §9.5; Dart files are recorded as unsupported until the catalog exists.
- **Imports in the graph visualisation.** Whether file imports appear as graph edges.

## Changelog

- **v3.9.** Open Item 1 decided: paths through untracked helpers collapse into node-to-node edges, and helpers are never nodes (§10.4, §10.5). Indirect contributions count as `observed`; their locations carry `through`; the edge fact `indirect` marks edges reached only through helpers. Adapter protocol unchanged (version 1); the recommended preset is unchanged.

- **v3.10.** Breaking simplification for v0.0.1. Removed: presets, the scan block, slots/edges/effects/groups/owners configuration, `defaultProps`, `select`, code generation (deferred, §20), overrides and `ignorePolicy`. Node types are a tree of tracked types and `languagePrimitives.…` primitives (§5.1, §8.1); node ids are structural backbone-ids (§8.5); edge kinds are `call` and `contains`; `caller`/`callee` aggregates and `rule.subjects` operands added (§13.5); the location invariant for results is stated in §17.4; lifecycle states renumbered S0–S8 (§16); the LSP is functional in this version (§22.3). Adapter protocol version 2.

- **v3.11.** Directory entries lose `imports`, `extends`, `severity`, `message` and `command` (§13.7, §13.7.3, §13.8): containment results carry the fixed severity `error` and the fixed message `'{name}' is not allowed in '{file}' ({rule}).`, and import restrictions are ordinary rules with `on: "import"`. Commands are removed from this version entirely and deferred with plugins (§21): no `commands` configuration, no command on results or directory entries, no `backbone fix` command, and no LSP quickfix actions. Section numbers are preserved.

- **v3.12.** Correction: the plugin flow (§19–§21) is one deferred feature with two edges, not a present hooks mechanism plus a later plugin-triggered commands mechanism. Commands are the kernel-side edge: the configured hook commands the kernel runs right after the IR is built and derived (S4), waking each plugin. The hook runner (§19.4–§19.7) is the other edge, how the kernel listens. Plugins cannot trigger commands, and hook result payloads (§19.7) lose the `command` field. §19 and §21 are deferred like code generation (§20): v0.0.1 runs no commands and has no hook runner. Section numbers are preserved.
