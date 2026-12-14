# HOC Backbone Specification (Draft v3.9)

Status: draft. Date: 2026-12-14. Package and CLI name: `backbone`.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are used as in RFC 2119. Sections and blocks marked *(informative)* are not normative; everything else is. JSON blocks show the JSON equivalent of `.mts` object literals or the canonical shape of artifacts, pretty-printed and with keys in reading order (files on disk are JCS, §11.2); a block that starts with `"key":` is a member of the config object. A normative example that states its context is a conformance fixture (§24) with exactly that context; other examples illustrate syntax. Hashes in examples are placeholders the fixture recomputes.

**Document map.**

| Part | Sections | Content |
|---|---|---|
| I. Core | §1–§18 | Configuration, scanning and adapters, nodes and edges, IR, rules, diagnostics, lifecycle, artifacts. |
| II. Extensions | §19–§21 | Hooks and tags, code generation, fix commands. |
| III. Tooling | §22–§25 | Output, reports and LSP, performance and caching, conformance, consolidated code table. |
| IV. Runtime | §RT1–§RT6 | Companion document `spec-v3-runtime.md`: the runtime execution state machine (separate conformance profile). |
| Appendices | A–C | Schemas and the `recommended` preset (normative), builtin generators. The prototype mapping (informative) is in `spec-v3-prototype-mapping.md`. |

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
| **Node** | A tracked entity of a node type: made by a constructor, or a declaration selected by a primitive node type (§8). |
| **Node type** | A user-defined name with config-defined semantics; there are no built-in node types (§8.1). |
| **Edge** | A directed relation between two nodes with a kind (`call`, `invokesTool`, `owns`, `composes`) and provenance (`declared`, `observed`) (§10). |
| **Helper** | An untracked function, method or class of a scanned file; paths through helpers collapse into node-to-node edges (§10.4). |
| **IR** | The canonical, versioned description of the scan set (§11). |
| **Rule** | A config-defined violation condition identified by a rule id (§13). Directory entries are rules too. |
| **Result** | A reported violation from a rule, a hook or a kernel diagnostic (§17); there are no "pass" results. |
| **Hook** | A configured user command the kernel runs after building the IR (§19). Identified by its **name**. |

**Positions and ranges.** A position is `[line, column]`, both 1-based, column counted in Unicode code points. A range is `{ "start": <pos>, "end": <pos> }` with `end` exclusive (the position just after the last code point). Positions compare lexicographically. Adapters convert from their native offsets (UTF-16 for TS, bytes for Go and Dart); the LSP converts to UTF-16.

**Paths.** Every path in config, IR, results and artifacts is normalised: relative to the repo root; no leading `/` or `./`; no `..` segments (a config path with `..` is a validation error; module specifiers are not config paths); separator `/` on every OS; no trailing `/`; Unicode NFC; `"."` names the repo root as a directory. A file outside the repo and not below a `node_modules` directory is written `outside:` + its real path relative to the repo root (`outside:../shared/preset.mts`), the only form with `..`. Paths come from directory listings; matching is case-sensitive, so a walk root must match the on-disk case.

**Symlinks.** Scanning never follows symlinks: a symlinked file or directory inside a declared directory is skipped and not listed. Module resolution (config modules, presets, and adapters resolving imports) follows symlinks, so pnpm and workspace links work; a resolved module is identified by its real path (§4.4).

**Composite keys and escaping.** Every key built from several parts uses one scheme. `esc_R(s)` replaces every `%` and every character of the reserved set *R* in *s* by `%` and two upper-case hex digits per UTF-8 byte (`#` → `%23`, `.` → `%2E`, `@` → `%40`, `|` → `%7C`, `[` → `%5B`, `]` → `%5D`, `~` → `%7E`, `%` → `%25`). Structural separators inserted by the kernel are never escaped; parts already built by this table (node ids, declaration ids) are inserted unchanged. Fields holding a path or specifier store it unescaped; every `name` field (IR, ignore entries, results, hook results) holds the escaped §9 name.

| Key | Form | Escaping of parts | Split rule | Defined in |
|---|---|---|---|---|
| Declaration name | segments and structural parts (`import:`, `.`, `[i]`, `@k`, …) | segment: `esc` with `{ # @ | ~ }`; member keys and Go map keys add `{ . [ ] }` | `@k` suffix = after the last `@` | §9.1 |
| Declaration id | `decl:` *P* `#` *N* | *P* = `esc` of the path with `{ # | ~ }`; *N* = the name | first `#` | §9.1 |
| Nested node id | *C* `~` *K₁* `.` *K₂* … | *C* = containing node id; *Kᵢ* = `esc` of a props key with `{ . ~ [ ] # | }`, or a decimal array index | first `~` (the outermost id in the chain: a top-level node or an authored nested id), last `~` (direct container) | §8.6 |
| Edge key | *F* `|` *T* `|` *kind* | *F*, *T* = node ids; an unresolved *T* (§10.6) is `esc` with `{ | }` | first and last `|` | §10.5 |
| Import key | *P* `#` *S* | *P* = `esc` of the importing path with `{ # | ~ }`; *S* = specifier, unescaped | first `#` | §11.8 |
| External reference | `ext:` *M* `#` *N* | *M* = `esc` of the module with `{ # | ~ }`; *N* = the exported name, `esc` with `{ # @ | ~ }` | first `#` | §8.2 |
| Tag target | `node:`*id* · *declaration id* · `edge:`*edge key* · `file:`*path* · `repo` | parts as above; *path* unescaped | first `:` | §19.6 |

Authored node ids match `^[^\s:#|%~*+]+$` (§8.6), and every other node id is a declaration id or a nested id, so node ids never contain `|`, an unescaped `%` or a `~` other than nested separators. Example: the import `import db from "#internal/db"` in `src/a~b.ts` has the declaration id `decl:src/a%7Eb.ts#import:%23internal/db` and the import key `src/a%7Eb.ts##internal/db`.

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
6. **Read-only check.** Only `prep`, `codegen --run` and invoked `fix` commands write the source tree (§3.8); housekeeping writes only `.gitignore` and a created config (§3.3–§3.4).
7. **Plugins are not policed.** Hooks are ordinary user commands; the kernel only namespaces their data and reports what it observes (§19).
8. **Explicit exceptions.** Suppressions are explicit, reasoned and scoped to rules and subjects (§14).
9. **Graceful failure.** Broken code, missing adapters and kernel faults are recorded in the artifacts and never prevent writing them (§15).

### 2.3 The empty-configuration rule (normative, stated once)

A configuration is **empty** when its lowered form (§4.5) has no keys, or when no `backbone.config.mts` exists. Emptiness needs the config to be read: a file whose bytes equal a template of §3.4 is empty without parsing; any other file is parsed through the TS adapter (§4.2). With an empty configuration, every command runs only S0, S1 and S11 (§16.1) and:

- scans **nothing** and runs no adapters, rules, codegen or hooks, so there are no results and no kernel diagnostics;
- deletes `types/repo.d.ts` and `reports/` and writes an **empty IR** (§11.3 with empty arrays and zero counts), the empty graph files (§18.4), `config.json` as `{}` and `inputs.json` listing the config file if it exists (§4.6), the note (§3.7), and, for commands that have an evaluation output (§16.2), one with empty result arrays;
- prints **nothing** except tool errors (§15.2) and the IR printed by `backbone ir`; the LSP publishes no diagnostics; the exit code is **0** unless a tool error occurs.

A **non-empty configuration without directories** (no `directories` entry other than `ignore` entries after merging) is valid but scans nothing: the kernel runs every state over an IR without files, writes the note, and reports `backbone/config/no-directories` (warning). A configuration whose directory entries match no files also has an empty scan set but gets neither the note nor that warning. With an empty scope a language gets no adapter request and no `constructor-unmatched` warnings. Every other part of the spec assumes a non-empty configuration.

## 3. Repository layout and housekeeping

### 3.1 Repo root

The repo root is the `--root` argument if given; otherwise the nearest ancestor of the working directory (inclusive) that contains `backbone.config.mts`; otherwise the nearest ancestor that contains `.git`; otherwise the working directory.

### 3.2 The `.backbone/` directory

Everything the kernel writes on its own, apart from §3.3–§3.4 and configured codegen outputs, goes under `.backbone/`:

| Path | Content |
|---|---|
| `NOTE.md` | Written when no directories are declared (§3.7); deleted otherwise. |
| `artifacts/config/config.json`, `inputs.json` | Lowered configuration and resolved config input files (§4.6). |
| `artifacts/ir/ir.json` | The final IR (§11). Written once per run, in S11. |
| `artifacts/run/<runId>/` | Per-run working files: `ir.hooks.json` (the IR handed to hooks), `ir.codegen.json` (the IR handed to command generators), `selection/<generatorId>.json`, `ir.fix.json` (§16.2, §21 item 3). Deleted at the end of the run. |
| `artifacts/eval/evaluation.json` | Evaluation output (§17). |
| `artifacts/graph/graph.json`, `graph.mmd`, `graph.dot` | Graph visualisation (§18). |
| `artifacts/gen/<generatorId>/` | Codegen scratch directories (§20.6). |
| `artifacts/crash/<runId>.json` | Crash report (§15.5). |
| `artifacts/hooks/<hookName>.log` | Captured hook log output (§19.4). |
| `hooks/<hookName>/` | Reserved state directory for each hook (§19.10). |
| `reports/backbone-report.json`, `backbone-report.md` | Reports (§22.2). |
| `types/repo.d.ts` | Generated repo-specific type unions (§3.6). |
| `cache/` | Caches (§23). Deleting it never changes outputs. |
| `lock` | Run lock (§3.8). |

In these paths a qualified generator id or hook name `p/g` is written `p%2Fg` (`artifacts/hooks/zod%2Fschemas.log`), so it never nests under a root `p`. Crash reports of earlier runs are kept; implementations MAY prune them to the 20 most recent.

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

- The config types (`BackboneConfig`, `Preset`, `Rule` and the rest of Appendix A.1) are shipped in the `backbone` npm package. Configs and presets import them from there: `import type { BackboneConfig } from "backbone"`. The config never imports from `.backbone/`.
- On every run with a non-empty configuration the kernel writes `.backbone/types/repo.d.ts`, a module augmentation that narrows names to the repo's lowered config:

```ts
declare module "backbone" {
  interface RepoNames { nodeType: "Functionality" | "Util"; hook: "team-owners" | "zod/schemas" }
}
export {};
```

- The package types use `RepoNames["nodeType"]` and `RepoNames["hook"]` where present and fall back to `string` otherwise. A repo opts in by adding `.backbone/types/*.d.ts` to a tsconfig `include`.

### 3.7 The note

When the merged configuration has no non-`ignore` directory entry (empty configuration, or no directories, §2.3), the kernel writes `.backbone/NOTE.md` in S11 with exactly these bytes (LF line endings); on every other completed run it deletes the file:

```text
# Backbone: nothing is scanned yet

Backbone scans only what backbone.config.mts declares. Add at least one
entry to "directories" and declare the node types to track in "nodeTypes"
(constructor-based or language primitives such as
"languagePrimitives.ts.function.exported").
```

### 3.8 Concurrency and write points

- A run holds an exclusive advisory lock on `.backbone/lock` from the start of S0 until the end of S11. A second run prints `backbone: waiting for lock` to stderr and waits, without timeout; the LSP cancels its own queued runs instead. The lock is released when its process dies. When housekeeping is skipped (§3.5) the lock is still taken.
- Every file the kernel writes (artifacts, `.gitignore`, the generated config) is written to a temporary file in the same directory and renamed into place, so readers never see a partial file.
- **Write points** are the "Writes" column of §16.1, plus the crash report of an uncontained crash, written when it happens. What a cancelled or failed run leaves: §22.3, §15.2. LSP full runs hold the lock from S1 and also perform the S1 config-line removal.
- Hooks and command generators read the per-run files under `artifacts/run/<runId>/`, never `ir.json`.

## 4. Configuration file

### 4.1 Location and shape

- The configuration MUST be the file `backbone.config.mts` at the repo root. No other name or format is supported.
- Its default export is the configuration object. The root configuration MUST NOT contain `name` (only presets do, §5; `backbone/config/invalid`).
- All top-level keys are OPTIONAL. Unknown top-level keys are the tool error `backbone/config/unknown-key`, except keys starting with `x-`, which are ignored and dropped during lowering. `version`, if present, MUST be `1`.

| Key | Section | Key | Section |
|---|---|---|---|
| `version` | §4.1 | `presets` | §5 |
| `scan` | §6 | `overrides` | §5.5 (root only) |
| `nodeTypes` | §8.1 | `commands` | §21 |
| `groups` | §8.7 | `generators` | §20 |
| `effects` | §8.9 | `ignore`, `ignorePolicy` | §14 |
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
- references to imported bindings and top-level consts, and property access with identifier or string-literal keys on statically known objects (`preset.rules`, `x["a-b"]`);
- spread in object literals (shallow, later properties win) and array literals, where the operand resolves to an object or array respectively.

Everything else is the tool error `backbone/config/not-static` (with file and range): calls (including `require`), `new`, conditionals and logical operators, template literals with substitutions, computed keys, shorthand methods and functions, `process` or environment access, side-effect imports, dynamic `import()`, `let`/`var`, and any other statement or expression.

### 4.3 Module resolution

- **Built-in presets.** `backbone/presets/<name>` resolves to the preset embedded in the kernel (Appendix B), before any lookup in `node_modules`.
- **Relative specifiers** (`./`, `../`) resolve against the importing file. If the specifier has no extension, the kernel tries, in order, `.mts`, `.ts`, `.mjs`, `.js`, then `/index` with the same extensions.
- **Package specifiers** resolve by looking for `node_modules/<package>` in the importing file's directory and its ancestors (up to the filesystem root), then applying the package's `package.json` `exports` map with the conditions `backbone`, `import`, `default` (Node.js resolution algorithm, conditions tried in that order); without `exports`, the subpath is resolved like a relative specifier from the package directory, and a bare package name uses `main`.
- The resolved file MUST have one of the extensions `.mts`, `.ts`, `.mjs`, `.js` and MUST be statically evaluable source. `tsconfig` path aliases are not used for config imports.
- Resolution follows symlinks (§1). Two specifiers that resolve to the same real path are the same module.
- Each module is evaluated once per run. An import cycle is `backbone/config/import-cycle`; an unresolvable import is `backbone/config/import-not-found`.

### 4.4 Source identity

Every module has a **source id**: `npm:<name>@<version>/<subpath>` if its real path has a `node_modules` segment (`<name>` and `<version>` from the nearest enclosing `package.json` with a `name`, `<subpath>` relative to its directory); otherwise its repo path, or its `outside:` path (§1); `backbone:presets/<name>` for built-in presets. An exported value's source id appends `#<export>` (`#default` for the default export). Two installs of the same package version at different real paths have the same source id and are treated as one module (the first in resolution order is used); if their bytes differ, the run stops with `backbone/config/invalid`.

### 4.5 Lowering and emptiness

Lowering turns the root module into one **lowered configuration** in these steps:

1. Evaluate the root module statically (§4.2).
2. Expand presets and merge them with the root configuration (§5.2–§5.4), qualifying preset ids and resolving references (§5.3).
3. Validate the result against Appendix A.1 and the per-section rules (selectors, predicates, masks, ids, references).
4. Add `source` to every identified item (§5.7). Drop `presets`, `name` and `x-` keys.
5. Normalise: drop `version`; drop every top-level key whose value is an empty array or empty object.

The configuration is **empty** iff the lowered configuration is `{}`. Thus `{}`, `{ version: 1 }` and `{ presets: [], rules: [] }` are empty; a root that imports a non-empty preset is not.

### 4.6 Config artifacts and `configHash`

- `.backbone/artifacts/config/config.json`: the lowered configuration in canonical JSON (§11.2).
- `.backbone/artifacts/config/inputs.json`: `[{ "source": "<source id of the module>", "sha256": "<hex>" }]` for every evaluated module, sorted by `source`. Informational.
- `configHash` = `"sha256:" + hex(SHA-256(canonical lowered config bytes, without the trailing LF))`. It is part of the IR's canonical body.

---

## 5. Presets and composition

### 5.1 Presets

- A **preset** is a statically evaluable config object with a REQUIRED `name` matching `^[a-z][a-z0-9-]*$`. The names `backbone` and `hook` are reserved (`backbone/config/invalid`).
- A config object (the root or a preset) MAY list presets in `presets`: an array of imported preset values. A preset MAY contain every top-level key except `overrides` (root only, otherwise `backbone/config/invalid`).
- The project ships presets in the `backbone` package (for example `backbone/presets/recommended`, preset name `recommended`, Appendix B). Packages that provide hooks usually ship a preset that registers the hook and rules over its tags. **Including a preset can therefore register hooks**, which run like any configured hook (§19); the kernel does not ask for a separate opt-in.
- A preset is applied only if a `presets` array includes it. There is no `extends` key.

### 5.2 Expansion order

- Presets are expanded depth-first: for each entry in array order, first that preset's own `presets` (recursively), then the preset itself. The root configuration comes last.
- A preset is identified by its source id (§4.4). A preset that appears more than once is included only at its first position.
- A preset that includes itself, directly or transitively, is `backbone/config/preset-cycle`. An entry that is not an object with a valid `name` is `backbone/config/invalid`.
- Two distinct presets (different source ids) with the same `name` are `backbone/config/preset-name-conflict`.

### 5.3 Namespacing

Every preset is a namespace. **Declared ids** in a preset (rule ids, also in `nodeTypes.<T>.rules`; directory entry, ignore entry, generator and command ids; hook names, also tag namespaces) are written unqualified and qualified by the kernel as `<presetName>/<id>` (`dag-cycle` in `recommended` → `recommended/dag-cycle`).

Ids declared in the root configuration stay unqualified. Unqualified ids MUST match `^[a-z0-9][a-z0-9._-]*$` (hook names: `^[a-z][a-z0-9-]*$`). The first segments `backbone/` and `hook/` are reserved for kernel diagnostics and hook results. Node type names are **not** namespaced: they are shared vocabulary (§5.4).

**References** inside a preset are resolved during lowering:

- References to ids (`result.command`, directory `command`, ignore `rules`, `ignorePolicy.forbid`): an unqualified reference `r` in preset `P` resolves to `P/r` if `P` declares an id `r` of that kind; otherwise it is used as written. Qualified references (containing `/`) are used as written. In the root configuration references are used as written.
- Tag paths: in preset `P`, in every tag path (predicate operands, `$ref` values, `{value:…}` placeholders), a path segment directly after `tags` that equals the name of a hook declared in `P` is rewritten to `P/<name>`.
- A reference that resolves to no existing id is the tool error `backbone/config/unknown-reference`, with three exceptions: tag paths simply resolve to absent values; and rule ids in ignore entries and `ignorePolicy.forbid`, and keys of `overrides` (§5.5), produce the warning `backbone/config/stale-reference` and the entry (or key) is inert.

The lowered configuration contains only qualified ids and resolved references. Results, ignore entries, overrides and reports always show qualified ids.

### 5.4 Merge rules

Presets are merged in expansion order, then the root configuration.

| Key | Merge |
|---|---|
| `rules`, `directories`, `ignore`, `hooks` | Concatenated in expansion order, root last. Ids MUST be unique after qualification (`backbone/config/duplicate-id`): rule ids and directory ids share one namespace; hook names, generator ids, command ids and ignore ids each have their own. |
| `nodeTypes` | Keyed by node type name, then per field: `rules` arrays are concatenated (presets in order, root last); `select` arrays are unioned (first occurrence order, duplicates dropped); `slots` merges per slot name and `edges` per props path, each under the conflict rule; `entry` falls under the conflict rule. A type that ends up with both `select` and a constructor is `backbone/config/invalid` (§8.1). |
| `scan.languages.<lang>.constructors`, `functionWrappers`, `factoryReturnTypes` | Arrays concatenated. Entries are identified by their match key (`module`+`export` for TS; `package`+`func` or `package`+`type` for Go constructors; `type` for `factoryReturnTypes`). Identical entries are kept once; entries with the same match key and different content fall under the conflict rule. |
| `commands`, `generators` | Keyed by qualified id; never collide across presets. |
| `ignorePolicy.forbid` | Union (sorted). |
| other objects: `scan` (remaining fields), `scan.languages.<lang>` (remaining fields), `groups`, `effects`, `limits`, `failures`, `lsp` | Merged per key under the conflict rule. |
| `overrides` | Root only. |

**Conflict rule.** If two presets give the same key different values (compared as canonical JSON), the configuration is invalid (`backbone/config/preset-conflict`, naming both sources), **unless the root configuration sets that key**, in which case the root value wins and no error is raised. The root configuration always wins per key over presets.

### 5.5 Overrides (root only)

`overrides` adjusts items from presets (or the root) without copying them:

```json
"overrides": {
  "rules":      { "recommended/orphan-node": "off", "zod/strict-input": "warning", "backbone/hook/files-changed": "info" },
  "hooks":      { "zod/schemas": { "timeout": 60, "runIn": "cli" } },
  "generators": { "catalog": "off" }
}
```

Context: the presets `recommended` (Appendix B) and `zod` (§5.8), and the `catalog` generator of §20.2.

- `overrides.rules` (a restricted or malformed key is `backbone/config/invalid`) maps a rule id (any rule or directory entry), a kernel diagnostic id from the code table (§25), or a hook result id `hook/<hookName>` to `"off"` or a severity. `off` disables the rule entirely: it is not evaluated (or, for diagnostics and hook results, the result is dropped before suppression). `backbone/kernel-fault`, broken-code ids and tool-error ids are not allowed here (use `failures`, §15.6, for the first two); `backbone/hook/timeout` here means its diagnostic form.
- `overrides.hooks` maps a hook name to `"off"` (the hook does not run) or an object with any of `timeout`, `onTimeout`, `runIn`, `env`, which replace those fields (`env` replaces per variable).
- `overrides.generators` maps a generator id to `"off"` (not planned, not drift-checked; its outputs are no longer claimed, but its output mask still excludes files from the scan set, §6.1).
- A key that names no existing item is the warning `backbone/config/stale-reference` and is ignored (§5.3).

### 5.6 Severity precedence

The final severity of a result is computed in this order; each step replaces the previous value:

1. **Base**: the rule's `result.severity`, the directory entry's `severity` (default `error`), the severity a hook gives its result, or the kernel diagnostic's default (§25).
2. **Class default** for broken-code and kernel-fault diagnostics: `failures.brokenCode` / `failures.kernelFault` (§15.6).
3. `overrides.rules[<ruleId>]`.
4. CLI `--severity <ruleId>=<level|off>` (repeatable), with the same restrictions as `overrides.rules` (§5.5); a restricted id is `backbone/tool/usage`, an unknown id `backbone/config/stale-reference` (§17; not checked with an empty configuration, §2.3).
5. The ignore list (§14): suppression, or `downgradeTo`, which can only lower the severity.

### 5.7 Source tracking

Every rule, directory entry, ignore entry, hook, generator, command and constructor in the lowered configuration carries `"source": "<source id>#<binding>"` of the object that declared it, where `<binding>` is the export name (`default` for the default export), or the top-level `const` name for a literal in a non-exported `const`; a node type carries the `source` of the first module (in merge order) that declared it, and its merged fields carry none (for values reached through spread or const references, the module that wrote the literal). Results carry the `source` of their rule or hook. Kernel diagnostics carry no `source`.

### 5.8 Examples *(informative)*

A package-shipped preset. The hook path is resolved relative to the preset with the `{presetDir}` placeholder (§19.2); the types come from the `backbone` package:

```ts
// node_modules/backbone-plugin-zod/preset.mts
import type { Preset } from "backbone";

export default {
  name: "zod",
  hooks: [{ name: "schemas", command: ["node", "{presetDir}/hook.mjs", "--token", "{backboneToken}"], timeout: 30 }],
  rules: [
    { id: "strict-input", on: "node",
      condition: { where: { allOf: [
        { operand: "node.tags.schemas", op: "exists" },
        { not: { operand: "node.tags.schemas.strict", op: "equals", value: true } } ] } },
      result: { message: "'{id}' must declare a strict zod input schema.", severity: "error" } },
  ],
} satisfies Preset;
```

## 6. Scan scope and language adapters

### 6.1 The scan set and the three tiers

Nothing is scanned unless the configuration declares it. The **scan set** is the set of regular files *p* such that:

1. *p* is **reached** by the walk of at least one non-`ignore` directory entry (§13.7) whose mask matches *p*: the walk starts at the entry's **walk root** (its leading wildcard-free segments; the empty path for a mask that starts with a wildcard) and descends, skipping excluded paths (§6.2) and symlinks (§1);
2. the governing entry of *p* (§13.7.2) is not an `ignore` entry;
3. *p* is not a config module evaluated in this run (§4), not under `.backbone/`, and does not match the **output mask** of a generator without `feedsHarvest` (including one turned off, §5.5). The output mask is computed in S1 from `output.path` (or `output.dir` followed by `/**`) by replacing every placeholder `{…}` with `*`; since substituted values never contain `/` (§20.2), every planned output matches it. (`src/features/{group}/generated/mcp.ts` → `src/features/*/generated/mcp.ts`).

If a walk root or one of its ancestors below the repo root is a symlink, that entry walks nothing and the kernel reports `backbone/config/directory-symlink` (warning). A mask such as `*.types.*` (normalised to `**/*.types.*`) walks from the repo root. If the merged `directories` contain no non-`ignore` entry, the scan set is empty (§2.3).

**Tiers.** The kernel and adapters touch files in exactly three ways:

| Tier | Files | Access | Appears in the IR |
|---|---|---|---|
| **Scanned** | The scan set. | Read, hashed, harvested. | `files` entries and everything derived from them. |
| **Walked** | Every file and directory the walks visit (directory entries and `inputs.files` masks, §20.2), including files removed by rules 2–3; plus the `.gitignore` files of §6.3 and the `go.mod` probe of §6.2. | Directory listing, stat (size, modification time), and the first 1 KiB of a file for the backbone header (§20.2). | Only as `outputs` paths (§20.5). |
| **Resolution** | Any file inside or outside the repo: config modules and presets (§4.3), tsconfig chains, `package.json` files and `node_modules`, `go.mod`/`go.sum`/`go.work` and the Go module cache, unscanned repo sources that define types, imported modules or inlined constants (§8.2), existing codegen outputs compared in S6, and codegen inputs: files matched by `inputs.files` and argv elements naming repo files (§20.6). | Read as needed. | Only as `imports[].resolved` (a repo path, possibly outside the scan set) and `external`, `ext:` references, inlined constant values in `props`, and `outputs` status. |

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

- **Enabled languages.** If `scan.languages` is absent, `ts` and `go` are enabled with defaults. If present, exactly the listed languages are enabled. `dart` is enabled only when listed. `scan.languages.<lang>.extensions` replaces the default extensions. A scanned file whose extension belongs to no enabled language gets `"language": "other"` and no declarations.
- **Location.** For language `<lang>` the kernel uses the first of: the absolute path in the environment variable `BACKBONE_ADAPTER_<LANG>` (upper case); `adapters/backbone-adapter-<lang>` (`.exe` on Windows) next to the kernel executable; `backbone-adapter-<lang>` on `PATH` (with `PATHEXT` on Windows). The kernel MAY link an adapter into its own process instead; it MUST then behave exactly like the executable, including its `--describe` output.
- **Versioning.** `backbone-adapter-<lang> --describe` prints one JSON object and exits 0:

```json
{ "adapter": "backbone-adapter-go", "adapterVersion": "1.4.0", "protocol": 1,
  "language": "go", "toolchain": { "name": "go", "version": "go1.24.3" } }
```

  `protocol` is the major version of the adapter protocol (§6.5); the kernel MUST use only adapters whose `protocol` equals its own. `toolchain` is `null` when the adapter cannot find its toolchain. Optional `immutableRoots`: absolute directories whose contents are fixed by the versions (the toolchain installation, the Go module cache); reads below them leave the read set (§23). The other values are recorded in `meta.adapters` (§11.12), where a `null` toolchain is omitted.
- **Distribution.** Every kernel distribution includes the TS adapter, because config modules are parsed by it (§4.2). The Go and Dart adapters MAY be separate downloads.
- **Missing or incompatible adapter.** If an enabled language with at least one scanned file has no adapter at any location, or `--describe` fails, reports a different `protocol`, or reports `toolchain: null`: every scanned file of that language gets no declarations and `unsupported: [{ "kind": "adapter-missing" }]`, and the kernel reports one warning for the language, `backbone/adapter/missing` (not found, or no toolchain) or `backbone/adapter/incompatible` (describe failed or protocol mismatch), with the locations tried in `detail`. If a config file must be parsed (it is not a template, §2.3) and the TS adapter is missing or incompatible, the run stops with the tool error `backbone/config/parser-missing`.
- **Adapter failure.** An adapter that, during a request, exits non-zero, writes invalid output, violates §6.5, or exceeds `limits.adapterTimeout` (default 600 s) is a kernel fault `backbone/adapter/crash` (§15.4): each file in `emit` that has no valid file record gets an error entry of class `kernel`; valid records already received are kept. A failed `parse` request is the tool error `backbone/tool/crash`.
- Generic parsers such as tree-sitter MUST NOT be used by adapters.

### 6.5 Adapter protocol (version 1)

**Transport.** The kernel runs the adapter with one argument, the operation (`harvest` or `parse`), writes one JSON request to its stdin and closes stdin. The adapter writes NDJSON (one JSON object per line, UTF-8, LF) to stdout and free-form log text to stderr (kept in the crash report on failure, otherwise discarded). The working directory is the repo root. Exit code 0 means the output is complete. Unknown fields are ignored; a missing required field, a record out of order or a missing `end` record is a protocol violation (§6.4).

**Harvest request.**

```json
{ "protocol": 1, "op": "harvest", "repoRoot": "/work/app", "language": "ts",
  "scope": ["src/core/money.ts", "src/features/billing/plans.ts"],
  "emit": ["src/core/money.ts", "src/features/billing/plans.ts"],
  "settings": { "extensions": [".ts", ".tsx", ".mts", ".cts"], "tsconfig": ["tsconfig.json"], "functionWrappers": [], "bindNamedImplementations": false,
                "constructors": [ { "module": "@/backbone/define_functionality", "export": "defineFunctionality", "nodeType": "Functionality", "propsArg": 0 } ] },
  "typeErrors": "syntax" }
```

- `scope`: every scanned file of that language, sorted. References and `ref` values may name declarations of any file in `scope`; a reference to anything else is a protocol violation (§6.4).
- `emit`: the files to produce records for, a sorted subset of `scope` (all of it on a cold run; the members of changed units on a warm run, §23; one buffer in an LSP buffer run, §22.3).
- **Emit independence.** The record of a file MUST depend only on that file, `scope`, `settings`, `typeErrors`, `overlays` and the input closure (§11.1), never on which other files are in `emit`. Warm, cold and LSP runs therefore produce identical records.
- **Request-level output.** `package` and `unit` records, diagnostics with no scanned file in `path`, and `end.unresolvedConstructors` depend only on `scope`, `settings`, `typeErrors`, `overlays` and the input closure; the adapter writes them on every request. A warm run with an empty `emit` still sends one request per language whose `scope` is non-empty.
- `settings`: the lowered `scan.languages.<lang>` object (A.1) with `source` removed from every entry and these defaults filled in: `extensions` (§6.4), `tsconfig` (§6.6), `goos`, `goarch`, `cgo`, `buildTags` (§6.6), `bindNamedImplementations` (R5), `[]` for absent lists that exist for the language (A.1: `constructors`; TS `functionWrappers`; Go `factoryReturnTypes`), and `propsArg: 0` on each constructor; `modules` and `defaultProps` stay absent when not given. Constructor, wrapper and factory entries are referred to by their index in it.
- `overlays` (optional, LSP buffer runs only): `[{ "path", "text" }]`, unsaved editor contents that replace those files' bytes.

**Harvest output**, in this order: zero or more `package` records (sorted by `path`), zero or more `unit` records, one `file` record per file in `emit` (in `emit` order), zero or more `diagnostic` records (sorted by `path`, `range.start`, `id`; file-less ones first), then exactly one `end` record.

| Record / field | Meaning |
|---|---|
| `package`: `path`, `importPath`?, `name`? | A Go package directory with its import path and package name (§6.6; `p` when `p` and `p_test` share the directory). Other adapters emit none. |
| `file`: `path`, `contentHash` | The path and `"sha256:<hex>"` of the bytes read (overlay text when overlaid); `"unreadable"` if the bytes cannot be read (then every other field is empty or `false`, and the file gets a `backbone/harvest/unreadable` diagnostic). |
| `generated`, `skipped`? | `generated`: the Go header of §7.4 (always `false` for other languages). `skipped`: `"build-constraints"` for Go files outside the build context (no declarations then). |
| `declarations` | In source order. `name` is the final, escaped §9 name with `@k` suffixes. `primitive` is the catalog category (§7.3, §7.4; `node` for R2 and `factoryReturnTypes` matches). `exported` (R6), `range` (§9.4), optional `member` and `container` (the container's name, R7), `component`, `constructor` (the matching entry), `props` and `propRanges` (§8.2, only with `constructor`), `boundTo` and `boundToNested` (for an R5 implementation, the declaration and nested props path of its node, as `from` and `fromNested` of `references`). |
| `props` values | Plain JSON and `$expr` objects as in §8.2, with one adapter-level form: a nested constructor call is `{ "$expr": "node", "constructor", "range", "text", "props" }`; the kernel creates the nested node, sets `ref` to its id and drops `constructor` and `props`. A `ref` holds a declaration id of a scoped file or an `ext:` reference (§8.2); the kernel replaces a declaration id by its node id when the declaration is part of a node. |
| `references` | The occurrences of §10.4 whose target (after rules 1–3) is a declaration of a scoped file, in every declaration, tracked or not (helpers, §10.4), sorted by `range.start`: `from` = the name of the innermost declaration (member or top-level) containing the occurrence; `fromNested` = the props path (array of stored keys, §8.2, and indices, relative to the declaration's props) of the innermost nested constructor call containing it, or `null`; `to` = the target declaration id; `range` of the name token; `via`. `chain` numbers, from 0, the property-access chains of the file that contain a reported reference, in order of each chain's first occurrence; an occurrence outside any chain is a chain of its own; `index` is the 0-based position within the chain, left to right. |
| `imports` | §11.8 fields except `file`. |
| `unsupported` | `[{ "kind", "range"? }]` (§6.7). |
| `unit`: `members`, `reads`, `uncacheable`? | Request-level, sorted by first member: one per resolution unit (TS program, Go package variant, §6.6) with a scoped file. `members`: its scoped files (each in exactly one unit). `reads`, `uncacheable`: §23. |
| `diagnostic`: `id`, `path`?, `range`?, `syntax`?, `detail`? | `syntax: true` marks a diagnostic that means the file could not be parsed (TS syntactic diagnostics, `go/parser` errors, Dart parse errors; §14.4). A broken-code diagnostic (§15.3), `backbone/harvest/dependency-missing` (one per file and specifier, at its first occurrence in that file, §6.7), or `backbone/go/load`. `path` is absent or names a non-scanned file (a `tsconfig.json`, a `go.mod`) for diagnostics that belong to no scanned file. `detail` is the toolchain's text. Diagnostics of files outside `emit` are not written. |
| `end`: `files`, `unresolvedConstructors` | The number of file records written, and the `{ "list", "index" }` of every `constructors`, `functionWrappers` or `factoryReturnTypes` entry whose module (or package) or export cannot be resolved in any program or module of `scope` (independent of `emit`). |

**Parse request** (TS adapter only): `{ "protocol": 1, "op": "parse", "files": [<absolute paths>] }`. Output: one `{ "record": "syntax", "path", "tree", "errors" }` per file in request order, then `{ "record": "end", "files": <n> }`. `errors` lists syntax errors as `{ "range", "message" }`; if it is non-empty, `tree` is `null` and the kernel stops with the tool error `backbone/config/syntax-error` at the first error (source id, range; message in `detail`). `tree` is the TypeScript-ESTree tree with `range` fields in §1 form. The kernel reads only the node types and fields listed in A.6; type-only declarations are skipped. Every other node is emitted with `type` and `range` only; meeting one where a value is needed is `backbone/config/not-static`.

**Division of work.** Adapters do everything that needs the language's tooling and report it in the records above; the kernel does everything else (nodes and their ids, edge assembly, facts, rules and artifacts).

**Determinism.** For identical requests and input closure, an adapter MUST write identical output, independent of time, parallelism, OS and locale.

### 6.6 Language settings

**TypeScript programs.**

- `scan.languages.ts.tsconfig`: an ordered list of tsconfig paths. Default: `["tsconfig.json"]` if that file exists at the repo root, otherwise `[]`.
- Each listed tsconfig defines a program; its project `references` are followed depth-first in declaration order and appended after it (each tsconfig at most once).
- A scanned `ts` file belongs to the **first** program (in that order) whose root file names (after `files`, `include` and `exclude`) contain it; the program's other files are those it loads through imports. Scanned files that belong to no program are processed in one **fallback program** with the compiler options `{ "strict": true, "target": "es2022", "module": "esnext", "moduleResolution": "bundler", "jsx": "preserve", "allowJs": false, "skipLibCheck": true }` rooted at the repo root.
- Module resolution, path aliases (`paths`, `baseUrl`) and JSX settings come from the file's program. Constructor `module` specifiers (§7.5) are resolved per program as if imported from a file at the repo root.
- `.d.ts` files yield only `type`, `import` and `reexport` declarations.

**Go modules and build context.**

- **Modules.** If `go.work` exists at the repo root, its `use` directives define the modules. Otherwise the nearest `go.mod` at or above each scanned Go file defines its module. `scan.languages.go.modules` (list of module directories) replaces discovery and sets `GOWORK=off`. A Go file with no module gets `backbone/go/load`.
- **Packages.** The adapter loads the packages of the scoped files with tests included, with `GOFLAGS=-mod=readonly`, `GOPROXY=off` and `GOWORK` set to the root `go.work` or `off`.
- **Test variants.** Of the variants `go/packages` returns for a directory, the adapter uses `p [p.test]` (or `p` if the package has no in-package tests) for the files of package `p`, and `p_test [p.test]` for the files of the external test package; the synthetic `p.test` main package is skipped. Each file is reported once. References from `p_test` into `p` resolve to the same declaration ids.
- **Build context.** Fixed defaults, independent of the host: `goos: "linux"`, `goarch: "amd64"`, `cgo: false`, `buildTags: []`, all configurable under `scan.languages.go`. Files excluded by build constraints in this context get `"skipped": "build-constraints"` and no declarations.

**Dart.** Profile `dart`: the catalog is deferred (§9.5). When `dart` is enabled, the Dart adapter reports diagnostics only and every `.dart` file gets `"language": "dart"` and `unsupported: [{ "kind": "catalog" }]`.

**Helpers** (§10.4) need no adapter support beyond reporting the occurrences of untracked declarations; the kernel collapses them. TS helpers are `function` (members included) and `class` declarations, Go helpers `function` and `method` declarations (so an unexported function, or a method called on a value of a scanned type, is collapsed); Dart files have no declarations, so nothing collapses there.

### 6.7 Missing dependencies, type checking and unsupported input

- **Missing dependencies.** Nothing is downloaded. Imports of external modules that cannot be resolved (missing `node_modules`, missing Go module cache entries) produce no per-use diagnostics; the adapter emits one broken-code diagnostic `backbone/harvest/dependency-missing` per file and specifier (module specifier or import path) at its first occurrence in that file, and the kernel records every one as an error entry but gives a result only to the first per (language, specifier) in (`path`, `range.start`) order (§15.3).
- **Constructors.** After a full harvest (not an LSP buffer run), for each language whose adapter ran without `backbone/adapter/missing`, `incompatible` or `crash`, the kernel reports `backbone/config/constructor-unmatched` (warning) once per `constructors` or `factoryReturnTypes` entry that produced no node, and once per `functionWrappers` entry listed in `unresolvedConstructors`; `detail` says whether the entry was unresolved or resolved but unused.
- **Type checking.** Adapters always use the type checker for symbol resolution. Diagnostics follow `scan.typeErrors`: `"syntax"` (default) emits only syntactic diagnostics (§6.5) and unreadable files; `"report"` adds the semantic diagnostics of scanned files (never of other files). Load failures (`backbone/go/load`, tsconfig diagnostics) are emitted in both modes; without a scanned file they become document-level error entries (§11.11).
- **Unsupported input** is recorded in the IR and never produces a result, except the per-language adapter warning of §6.4: files whose extension belongs to no enabled language (`"language": "other"`); files whose adapter is missing (`adapter-missing`); constructs an adapter does not recognise, classified as `statement` (§7.3) and listed in the file's `unsupported` array as `{ "kind": "<adapter-defined kind>", "range" }`.

---

## 7. Classification

### 7.1 Two axes

Every declaration *d* is classified on two independent axes:

1. **Node axis:** `nodeType(d)` is the node type if *d* is produced by a configured constructor (§7.5), else none.
2. **Primitive axis:** `primitive(d)` is exactly one category from the language catalog (§7.3, §7.4).

### 7.2 Classification rules

- **R1. Value kind, not keyword.** The category is determined by the kind of value the declaration binds. `export const foo = (a: any) => a` is `ts.function`, not `ts.const`. `var Handle = func(ctx context.Context) error { … }` is `go.function`.
- **R2. Constructor-wrapped values are nodes.** If the bound value is a call to (or a composite literal of) a configured constructor, `nodeType(d)` is the constructor's node type and `primitive(d)` is the reserved category `node`, even if the constructor's argument is a function. Destructured bindings are never nodes.
- **R3. Wrapper unwrapping.** Before classifying, adapters strip parentheses, TS `as`/`satisfies`/non-null `!`/angle-bracket assertions and Go `&` on composite literals. They do not look through other calls: `export const f = memoize((x) => x)` is `ts.const` unless `memoize` is a constructor or listed in `scan.languages.ts.functionWrappers` (then `ts.function`).
- **R4. Nested code belongs to its enclosing declaration.** Closures, class methods, callbacks and inline handlers are not separate declarations (members, R7, excepted). The same attribution applies to edges (§10.3).
- **R5. Named implementations.** If `scan.languages.<lang>.bindNamedImplementations` is `true`, a top-level function referenced exactly once in its file, and that reference is inside the props of a constructor call in the same file (`Handler: handle`), becomes **part of the node of the innermost such call** (a nested node when that call is nested, §8.5): it gets `nodeType` of the node, primitive `node`, and its declaration's `nodeId` is the node's id. Defaults: `go` `true`, `ts` `false`.
- **R6. Export status.** `exported` is `true` for TS declarations with an `export` modifier, `export default`, or named in a same-file `export { … }` clause without `from`; for Go identifiers starting with an upper-case letter (methods: the method name). Members inherit the container's export status.
- **R7. Members of top-level literals.** These are **members**, each its own declaration with category `function` and `"member": true`: in TS, direct properties of a top-level object literal (the unwrapped initializer of a top-level `const`/`let`/`var` binding or of `export default`) that are method definitions, getters, setters, or properties whose unwrapped value is an arrow or function expression; in Go, direct fields of a top-level composite literal (the value of a package-level `var` spec, including struct literals that are direct elements of a top-level slice, array or map literal) whose value is a func literal. Properties with computed keys and properties of nested literals are not members. If the container is a node (R2), its properties are not members: they are props (§8.2). Properties defined by reference (`{ run: someFn }`) are not members; `someFn` is classified on its own. The container keeps its own category.

### 7.3 Catalog: `ts`

| Category | Declarations |
|---|---|
| `function` | Function declarations (incl. async, generator, overloads, `export default function`); bindings whose unwrapped initializer is an arrow or function expression; `export default` of an arrow or function expression; bindings initialised by a configured function wrapper; members (R7). A `function` declaration whose name is PascalCase (first character an upper-case letter) and that syntactically returns JSX additionally carries `"component": true`: a concise arrow body, or the expression of a `return` statement of the function itself (not of nested functions), is, after R3 unwrapping, a JSX element or fragment, or a conditional (`?:`) or logical (`&&`, `||`, `??`) expression with such an operand. |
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
| `node` | Reserved: produced by a constructor (R2, R5, `factoryReturnTypes`). |

Selector-only pseudo-categories: `anythingbutfunction` (every category except `function` and `method`) and `all`. Members only exist in category `function`; a member modifier on any category other than `function` or `all` is `backbone/config/selector-invalid`.

A file whose header (before the `package` clause) contains a line matching `^// Code generated .* DO NOT EDIT\.$` gets `"generated": true`. Test files are not special in any language; repos govern them with `directories` entries.

### 7.5 Constructors

```json
"scan": {
  "languages": {
    "ts": {
      "constructors": [
        { "module": "@/backbone/define_functionality", "export": "defineFunctionality", "nodeType": "Functionality" },
        { "module": "@/host/define_page", "export": "definePage", "nodeType": "Functionality",
          "defaultProps": { "entryKind": "ssr" } }
      ],
      "functionWrappers": [ { "module": "lodash", "export": "memoize" } ],
      "bindNamedImplementations": false
    },
    "go": {
      "constructors": [
        { "package": "example.com/app/internal/backbone", "func": "DefineFunctionality", "nodeType": "Functionality" },
        { "package": "example.com/app/internal/backbone", "type": "Util", "nodeType": "Util" }
      ],
      "factoryReturnTypes": [ { "type": "*example.com/app/internal/backbone.Util", "nodeType": "Util" } ],
      "bindNamedImplementations": true
    }
  }
}
```

| Field | Req. | Meaning |
|---|---|---|
| `module` + `export` (TS) | MUST | The constructor is the exported binding `export` of the module that `module` resolves to (§6.6). A call matches if the callee symbol, after following import aliases and re-exports, is that binding. Local aliases do not matter. |
| `package` + exactly one of `func` / `type` (Go) | MUST | `func`: a call of the package-level function. `type`: a composite literal of the named type (or `&T{…}`). Matched through `go/types` objects. |
| `nodeType` | MUST | A key of `nodeTypes` (`backbone/config/selector-unknown-type` otherwise). |
| `propsArg` | MAY | Zero-based index of the argument extracted as props (§8.2). Default `0`. Ignored for `type` constructors (the literal itself is the props). |
| `defaultProps` | MAY | JSON object merged under the extracted props per top-level key (extracted keys win). Only applied when the extracted props are an object or the argument is absent. |

- `functionWrappers` (TS): calls of these bindings classify the binding as `function` (R3). They never produce nodes.
- `factoryReturnTypes` (Go): `type` is `[*]<import path>.<TypeName>` (e.g. `*example.com/app/internal/backbone.Util`). A top-level `func` without receiver whose single result type is that type (the pointer marker is significant) is classified as a node of `nodeType` (primitive `node`). If its body is exactly one `return` of a constructor call or literal, that expression supplies the props; otherwise the node has no props.
- Code that defines the constructors themselves is governed with ordinary `directories` entries; the kernel has no special cases for it.

---

## 8. Nodes

### 8.1 Node types

`nodeTypes` maps each user-defined node type name (`^[A-Z][A-Za-z0-9]*$`) to its properties and rules. The kernel attaches no meaning to the names:

```json
"nodeTypes": {
  "Feature":       { "entry": false },
  "Functionality": {
    "slots": { "id": "id", "effect": "effect", "owner": "feature" },
    "edges": { "calls": "call", "children": "composes", "tools": "owns" },
    "rules": []
  },
  "EntryPoint":    { "slots": { "id": "id" }, "entry": true }
}
```

| Field | Req. | Meaning |
|---|---|---|
| `slots` | MAY | Maps kernel slots to props paths (§8.3). |
| `edges` | MAY | Maps props paths to edge kinds; values found there become declared edges (§8.4). |
| `entry` | MAY | `true`: nodes of this type are roots for reachability facts (§12). Default `false`. |
| `select` | MAY | Makes this a **primitive node type**: a non-empty list of language-primitive selectors (§13.4, `languagePrimitives.…` terms only). |
| `rules` | MAY | Rules whose subjects are the nodes of this type (§13.1). |

A node type `{}` is valid: its nodes carry props and observed edges only.

**Constructor node types and primitive node types.** A node type gets its nodes in exactly one way:

- **Constructor-based** (the default): from the constructors in `scan.languages.<lang>.constructors` and `factoryReturnTypes` that name it (§7.5).
- **Primitive** (with `select`): every declaration in the scan set that matches at least one selector of `select` and is not already part of a node (R2, R5) becomes a node of this type. Its id is the declaration id (§9.1), it has no props, the declaration keeps its catalog primitive (it does not become `node`), and the declaration's `nodeId` is set. `slots`, `edges` and `group` do not apply (no props); `entry` and `rules` do.

A type named by a constructor and also having `select` is `backbone/config/invalid`. A declaration matched by several primitive node types belongs to the first by type name (code-point order), and the kernel reports `backbone/config/node-type-overlap` (warning) once per pair of types.

```json
"nodeTypes": {
  "PublicFunction": { "select": ["languagePrimitives.ts.function.exported", "languagePrimitives.go.function.exported"] },
  "Handler":        { "select": ["languagePrimitives.go.method.exported"], "entry": true }
},
"directories": [ { "id": "core", "path": "src/core", "canNotContain": [] } ]
```

With this config, every exported TS or Go function under `src/core` is a `PublicFunction` node (e.g. `decl:src/core/money.ts#formatPrice`); unexported helpers stay untracked declarations (§10.1).

### 8.2 Props extraction

The **props** of a node are the extracted value of its props argument (argument `propsArg` of a call constructor; the literal itself for a Go `type` constructor), merged over `defaultProps` (§7.5). A call without that argument has `defaultProps` as its props, or none. Extraction is a total, deterministic function *X* from an expression (after R3 unwrapping) to JSON.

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
| `node` | Call or literal of a configured constructor: creates a nested node (§8.5); `ref` is its id. |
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

**Value ranges.** With `props` the adapter reports `propRanges`: for every value below the props root that is not inside a `$expr` (a nested call's props included, its paths continuing the call's path), its props path (§8.3, with indices) and the range of the expression that produced it; a value inlined from a reference gets that reference's range. Values from `defaultProps` have none. "The value's range" means that entry, a `$expr`'s own `range`, else the node's range.

**Key escaping.** Source keys starting with `$` are stored with one extra leading `$` (`$x` becomes `$$x`), so `$expr` and `$dynamic` never collide with user keys. Predicates read escaped keys (`node.props.$$x`).

### 8.3 Slots

Slots connect props to kernel semantics. Each slot value is a **props path**: segments in the path syntax of §13.5 (plain segments joined by `.`, `["…"]` for any other key, `[n]` for array indices) over stored keys (`$$x`, §8.2). `$dynamic` entries are not addressable. Slots, `edges` (without indices), `prop:` selectors and `groupBy: "prop:…"` all use props paths.

| Slot | Expected value | Effect |
|---|---|---|
| `id` | string | The node's authored id (§8.6). |
| `effect` | string | The node's effect, used by `derived.ownerEffect` and the effect facts (§8.9, §12). |
| `owner` | string, or a `ref`/`node` `$expr` (whatever its `ref` names) | A declared `owns` edge from that node to this node. |

A slot whose path is absent or holds a value of another type is unset. An `id` that is present but invalid produces a diagnostic (§8.6). An `owner` value of the expected type that names no node (an unknown string, an untracked declaration, an `ext:` reference) creates no edge and produces the broken-code diagnostic `backbone/node/unresolved-owner` at the value's range; an unresolved `owner` never produces an edge with an unresolved `from`. If the `owner` path is also a key of the type's `edges`, that mapping alone governs the path: an unknown target gives an unresolved edge (§10.6) and no `unresolved-owner` diagnostic.

### 8.4 Edge fields

`edges` maps a props path without indices (§8.3) to one of `call`, `invokesTool`, `owns`, `composes`. The value at that path is walked recursively: a string is a target node id; a `$expr` of kind `ref` or `node` targets its `ref`; arrays and plain objects are walked element by element (object values in JCS key order); every other value is skipped. A value below a longer mapped path is walked only by that mapping. Each target yields a declared edge from the node to the target with that kind. A target that is not a node (an unknown string, a declaration id of an untracked declaration, an `ext:` reference) yields an unresolved edge (§10.6): a declared edge must target a tracked node.

### 8.5 Nested nodes

A configured constructor call (or Go constructor literal) that props extraction reaches as a `node` `$expr` (§8.2) inside the props of node *N* creates a **nested node** *M*: its type comes from the constructor, its `file` is *N*'s file, its `range` is the call's range, its props are extracted from the call, and it has no declaration. If the call's props path, with array indices removed, starts with a path mapped in the `edges` of *N*'s type, the longest such mapping supplies the edge (§8.4); otherwise the kernel adds a declared `owns` edge *N* → *M*. Nested nodes nest recursively. Constructor calls that extraction does not reach (inside function bodies, other `$expr` kinds such as `call` or `new`, or `$dynamic` entries) are not nodes, nor is a top-level constructor call that does not initialise a declaration (R2); `export default <constructor call>` initialises the declaration `default`.

### 8.6 Node ids

1. **Authored id.** If the `id` slot holds a string matching `^[^\s:#|%~*+]+$` (non-empty; no `:`, `#`, `|`, `%`, `~`, `*`, `+` or character with the Unicode `White_Space` property), it is the node id. A present but invalid value produces the broken-code diagnostic `backbone/node/invalid-id` at the value's range and the fallback applies.
2. **Fallback, top-level node:** the node's declaration id (§9), e.g. `decl:src/core/strings.ts#slugifyUtil`.
3. **Fallback, nested node:** `<containing node id>~<props path of the call>`: the props path's stored keys joined by `.`, each key escaped as in §1, array indices as decimal segments (0-based): `billing.plans~tools.util`, `billing.plans~validators.0`, `billing.plans~v1%2Elist` (key `v1.list`). Authored ids exclude `~` and declaration ids escape it, so the first `~` separates the id before it (a top-level node, or a nested node with an authored id) from a props path.
4. **Duplicates.** If several nodes share an id, the first in (file, range.start, name) order keeps it; every later one takes its fallback id and gets `backbone/node/duplicate-id` at its range.

A declaration-form node id names the same entity as the declaration; it cannot collide with other declarations, whose names differ.

### 8.7 Groups

```json
"groups": { "idSegments": 1, "nodeType": "Feature" }
```

- With `groups` configured, a node whose id does not start with `decl:` gets a group computed from the part of its id before the first `~` (the whole id if none): if that part has at least `idSegments` dot-separated segments, `"group"` = its first `idSegments` segments. Other nodes have no group.
- If `nodeType` is set, `derived.groupKnown` (§12) states whether a node of that type exists whose id equals the group.
- Without `groups`: nodes have no `group`; `group:` selector terms, the `{group}` placeholder and `groupBy: "group"` are validation errors (`backbone/config/selector-invalid`).

### 8.8 Entry roots

Reachability facts (§12) start from **roots**: the nodes of every type with `entry: true`. If no node type has `entry: true`, the roots are the nodes whose declaration is exported (nested nodes: whose top-level node's declaration is exported) and that have no incoming *R* edges (§12).

### 8.9 Effects

```json
"effects": {
  "write":     ["write", "read", "telemetry", "pure"],
  "read":      ["read", "telemetry", "pure"],
  "telemetry": ["read", "telemetry", "pure"],
  "pure":      ["pure"]
}
```

`effects` maps a caller effect value to the callee effect values it may call. A node's effect is its `effect` slot value; nodes without that slot (including all primitive nodes) have none. Without `effects`, the effect facts of §12 are absent. Effect values are arbitrary strings; the kernel has no built-in effect vocabulary.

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
| `call` | declared or observed | `from` calls or references the callable `to`, directly or through helpers (§10.4). |
| `invokesTool` | declared or observed | Like `call`, where `from` owns `to` (declared `owns` edge) or declares `invokesTool` to it. |
| `owns` | declared | `from` owns `to`. |
| `composes` | declared | `to` is a composition child of `from`. |

Endpoints are **node ids**. Only nodes are tracked: declarations that are not part of a node have no edges, and a declaration that is part of a node (R2, R5, or selected by a primitive node type) is represented by its node. Edges from a node to itself are never created.

### 10.2 Declared edges

Declared edges come from `edges` fields (§8.4), `owner` slots (§8.3) and nested nodes (§8.5).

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

**Filter.** An occurrence is **eligible** only if its target declaration is part of a node, and that node is constructor-based or its declaration's primitive is `function` (incl. members and components), `method` or `class`. References to untracked declarations, and to primitive nodes over types, constants, variables, enums, interfaces and imports, create no edges.

**One edge per chain.** A property-access chain is a maximal run of property accesses (`a.b.c`); a call, index or other expression ends it, so `a.b().c` has the chains `a.b` and `c`. In a chain, only the rightmost eligible occurrence produces an edge. For example `plans.run(x)`, where `plans` is a node and `run` is a method of an external library type, produces one edge to `plans`.

**Via.** Each occurrence has `via` = `call` if it lies in the callee expression of a call (TS call, `new`, tagged template, decorator, JSX tag; Go call, incl. `go` and `defer`), otherwise `reference`. Both create edges.

**Exclusions.** The callee of a node's own defining constructor call is not an occurrence, nor is an occurrence attributed to a node (§10.3) inside a props value that node's `edges` or `owner` slot consumes (§8.3, §8.4): the declared edge stands for it. Dynamic forms create no edges: computed member access (`o[k]()`), `eval`, reflection, dynamic `import()`, calls through interface values or function-typed variables and fields.

**Helpers.** A **helper** is a declaration of a scanned file with primitive `function`, `method` or `class` that is not part of a node and not contained (R7) in a declaration that is. Its **body** is the occurrences with no source node (§10.3) whose innermost declaration (`from`) is the helper or contained in it. An occurrence that has a source node or lies in a body, and whose target declaration is a helper, is **followed** if its chain has no eligible occurrence and it is the chain's rightmost helper occurrence; excluded occurrences and dynamic forms (above) are never followed. Following an occurrence *o* of helper *H*₁ gives one **indirect occurrence** of each node *B* reached through a sequence *o*₁ … *o*ₖ (*k* ≥ 1) where *o*ᵢ lies in the body of *H*ᵢ, each *o*ᵢ with *i* < *k* is a followed occurrence of *H*ᵢ₊₁, the helpers are pairwise distinct, and *o*ₖ is an eligible occurrence of *B* (rightmost in its chain, as above). The indirect occurrence has the range and `via` of *o* and `through` = `[{ "declaration": <id of Hᵢ>, "range": <range of oᵢ> }, …]` in path order, for the shortest such sequence; among equally short ones, the first when comparing the *o*ᵢ in turn by (file, `range.start`). Distinctness bounds every walk, so cycles among helpers terminate; a breadth-first walk with a visited set per followed occurrence, expanding each body in (file, `range.start`) order, computes exactly this. Only the scanned tier is walked: references never target files outside the scan set (rule 4). Helpers are never nodes and have no edges or facts of their own.

### 10.5 Edge assembly

- For each pair (source node, target node) with at least one eligible or indirect occurrence (§10.4), the kind is `invokesTool` if a declared `invokesTool` edge from the source to the target exists, or a declared `owns` edge does and no declared `call` edge does; else `call`.
- Declared and observed contributions with the same (`from`, `to`, `kind`) form one edge whose `sources` is the union of `declared` and `observed`. Indirect occurrences are observed contributions, so direct and indirect paths between the same pair give one edge.
- `locations` lists every contribution as `{ "file", "range", "via" }`: observed occurrences with `via` `call` or `reference` and the range of the occurrence's name token; declared contributions with `via` `declared` and the range of the target value (§8.2), or the call's range for the `owns` edge of a nested node (§8.5). The location of an indirect occurrence also has `through` (§10.4); an occurrence has one target, so it gives at most one location per edge. Locations are sorted by (`file`, `range.start`, `range.end`, `via`), exact duplicates removed.

Context: no `tsconfig.json` (fallback program, §6.6), the config `{ nodeTypes: { Fn: { slots: { id: "id" } } }, directories: [{ id: "src", path: "src", canNotContain: [] }], scan: { languages: { ts: { constructors: [{ module: "./src/define", export: "defineFn", nodeType: "Fn" }] } } } }`, and these files (`h1` and `h2` call each other):

```text
src/define.ts   export const defineFn = (p: any) => p;
src/b.ts        import { defineFn } from "./define";
                export const b = defineFn({ id: "b" });
src/helpers.ts  import { b } from "./b";
                export function h1() { h2(); }
                export function h2() { h1(); b(); }
src/a.ts        import { defineFn } from "./define";
                import { h1 } from "./helpers";
                import { b } from "./b";
                export const a = defineFn({ id: "a", handler: () => { h1(); b(); } });
src/c.ts        import { defineFn } from "./define";
                import { h2 } from "./helpers";
                export const c = defineFn({ id: "c", handler: () => h2() });
```

The `edges` of `ir.json` are exactly these: `a` → `b` merges the indirect path with the direct call, `c` → `b` is indirect only.

```json
"edges": [
  { "from": "a", "kind": "call", "sources": ["observed"], "to": "b",
    "locations": [
      { "file": "src/a.ts", "range": { "start": [4, 55], "end": [4, 57] }, "via": "call",
        "through": [ { "declaration": "decl:src/helpers.ts#h1", "range": { "start": [2, 24], "end": [2, 26] } },
                     { "declaration": "decl:src/helpers.ts#h2", "range": { "start": [3, 30], "end": [3, 31] } } ] },
      { "file": "src/a.ts", "range": { "start": [4, 61], "end": [4, 62] }, "via": "call" } ],
    "derived": { "indirect": false, "unresolved": false } },
  { "from": "c", "kind": "call", "sources": ["observed"], "to": "b",
    "locations": [
      { "file": "src/c.ts", "range": { "start": [3, 53], "end": [3, 55] }, "via": "call",
        "through": [ { "declaration": "decl:src/helpers.ts#h2", "range": { "start": [3, 30], "end": [3, 31] } } ] } ],
    "derived": { "indirect": true, "unresolved": false } }
]
```

### 10.6 Unresolved declared targets

A declared target that is not a node (§8.4) gives an edge whose `to` is that string or `ref` value and whose `derived.unresolved` is `true`. Unresolved edges are excluded from every graph fact of §12 and from the graph visualisation; rules can still read them (`on: "edge"`).

### 10.7 Known limitations

Observed edges follow statically resolvable references only. The following produce no edge, or an edge to a coarser target:

- **TS class methods on instances.** `svc.run()` where `svc` is an instance of a scanned class resolves to a class member reached through a property access (rule 4): no edge. A reference to the class itself (`new Service()`, `Service.create()`) gives an edge to the class's node.
- **Interface dispatch.** Calls through TS interfaces or Go interface values are not resolved to implementations.
- **Dependency injection and registries.** Values obtained from containers, maps or registries at run time.
- **Function-typed variables, fields and parameters.** Calls through them are not followed to the function that was assigned.
- **Code outside the scan set.** Helpers there (libraries, unscanned repo files) are not followed (§10.4); scan them or declare the edge.

Declared edges (`edges`, `owner`) state such relations explicitly.


---

## 11. IR

### 11.1 Canonical body and meta

Every JSON artifact the kernel writes (IR, evaluation output, `graph.json`, crash report) is one JSON object with two parts:

- the **canonical body**: the document without its top-level `meta` member, without every member named `detail` in kernel-defined objects, and without `toolError.message` and the `message` of results whose `class` is `brokenCode`, `kernelFault` or `diagnostic`; members inside `props` values, `$expr` objects, tag values and hook-supplied `data` are user data and are never removed;
- the **meta** part: `meta`, `detail` fields and kernel messages, which MAY differ between runs.

**Input closure.** The input closure of a run is: the bytes of the config modules and the lowered config; everything in the three tiers of §6.1 that the run touched; the adapter and toolchain versions (§6.4); the command and its options; and the environment variables the kernel and adapters consult (`BACKBONE_*`, `CI`, `PATH` and `PATHEXT` for lookup, and the Go variables `GOROOT`, `GOPATH`, `GOMODCACHE`, `GOFLAGS` and `GOWORK` before the adapter's overrides). Hook and command-generator behaviour is outside it (§19.8, §20.6).

**Determinism.** For an identical input closure the kernel MUST produce byte-identical canonical bodies, serialised per §11.2, across runs and machines. `graph.mmd` and `graph.dot` have no meta part and MUST be byte-identical as a whole. Conformance compares canonical bodies (§24).

### 11.2 Serialization

- Canonical JSON per RFC 8785 (JCS): UTF-8, object keys sorted by UTF-16 code units, no insignificant whitespace. Files on disk end with one LF.
- **String order** everywhere in this specification (array sorting, tie-breaks, smallest id) is the JCS order: comparison by UTF-16 code units.
- **Required fields** (marked "req" in the tables and non-optional in Appendix A) are always present, even when their value is an empty array or `false`.
- **Optional fields** are omitted when absent, and MUST be omitted when their value would be an empty string, an empty array, an empty object, or `false`. User data is exempt: `props` (present iff the props argument is present or `defaultProps` applies), tag values and hook `data` are written as given. Kernel-defined fields never hold `null`.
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
| `outputs` | opt | Generated outputs (§11.10). |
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
| `generated` | opt | `true` for Go files with the §7.4 header and for scanned files matching the output mask (§6.1) of a `feedsHarvest` generator. |
| `generator` | opt | Generator id, for scanned codegen outputs (§20.3): the smallest generator id whose output mask matches. |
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
| `nodeId` | opt | The node this declaration is part of (R2, R5, primitive node types). |
| `tags` | opt | Declaration tags, keyed by hook name (§19.6). |

Declarations carry no derived facts; facts about a tracked declaration are on its node.

### 11.6 Node

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | §8.6. |
| `type` | req | Node type. |
| `file`, `range` | req | The defining declaration's file and range, or the nested constructor call's. |
| `declaration` | opt | Declaration id (absent for nested nodes). For primitive nodes it equals `id`. |
| `props` | opt | §8.2 (never for primitive nodes). |
| `group` | opt | §8.7. |
| `owner` | opt | The `from` of the node's only resolved incoming `owns` edge (absent if none or several). |
| `parents` | opt | The sorted `from` ids of the node's resolved incoming `composes` edges. |
| `tags` | opt | §19.6. |
| `derived` | req | §12. |

### 11.7 Edge

| Field | Req. | Meaning |
|---|---|---|
| `from`, `to` | req | Node ids (§10.1); `to` MAY be an unresolved string (§10.6). |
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

`{ "generator", "path", "derived": { "status" } }` for every planned or found output (§20.5). All three fields are required.

### 11.11 Error entries

`{ "class", "id", "syntax"?, "range"?, "detail"? }` on a file: `class` is `code` (broken code) or `kernel` (kernel fault); `id` is the diagnostic id (§15, §25); `syntax` is `true` when the file could not be parsed (an adapter diagnostic with `syntax: true`, §6.5, or `backbone/harvest/unreadable`); `detail` is the toolchain's or kernel's message text (not canonical). A diagnostic whose `path` is absent or names a non-scanned file (`backbone/go/load`, tsconfig errors) is a **document-level** entry (§11.3), with `"file"` set to that path when present; its result carries that `file` and no `range` unless one is given.

### 11.12 Meta

```json
"meta": {
  "kernel": { "name": "backbone", "version": "3.9.0" },
  "adapters": [
    { "language": "go", "adapter": "backbone-adapter-go", "adapterVersion": "1.4.0", "protocol": 1, "toolchain": { "name": "go", "version": "go1.24.3" } },
    { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 1, "toolchain": { "name": "tsgo", "version": "7.0.2" } }
  ],
  "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5",
  "stage": "final"
}
```

`adapters` lists every adapter whose `--describe` succeeded (incompatible ones included), sorted by `language`; `--describe` runs only for enabled languages with scanned files. `stage` is `hooks`, `codegen` or `final` (§11.15). Implementations MAY add fields to `meta`.

### 11.13 Array order

| Array | Order |
|---|---|
| `files` | `path` |
| `declarations` | (`range.start`, `name`) |
| `nodes` | `id` |
| `edges` | (`from`, `to`, `kind`) |
| `imports` | (`file`, `range.start`, `specifier`) |
| `packages`, `outputs` | `path` |
| file `errors` | (`range.start`, `class`, `id`); entries without a range first |
| document `errors` | (`file`, `range.start`, `class`, `id`); absent values first |
| `unsupported` | (`range.start`, `kind`) |
| `locations` | §10.5 |
| string sets (`sources`, `callers.ids`) | string order |
| `props` arrays, tag arrays | as written |

### 11.14 Example

Config: the constructor-based type `Functionality` with the `scan.languages.ts` settings of the §6.5 request and `slots: { "id": "id", "effect": "effect" }`, `groups: { "idSegments": 1 }`, the primitive type `PublicFunction` of §8.1, and the directory entries `{ "id": "core", "path": "src/core", "canNotContain": [] }` and `{ "id": "features", "path": "src/features", "canNotContain": [] }`; no type has `entry: true`; `tsconfig.json` is `{ "compilerOptions": { "module": "esnext", "moduleResolution": "bundler", "paths": { "@/*": ["./src/*"] } }, "include": ["src"] }` and there is no `package.json`; `src/core/money.ts` has the three lines `export function formatPrice(amount: number): string {`, `  return amount.toFixed(2);`, `}`; `src/backbone/define_functionality.ts` is `export function defineFunctionality<T>(props: T): T { return props; }`. `src/features/billing/plans.ts` is:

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
    { "from": "billing.plans", "kind": "call", "sources": ["observed"], "to": "decl:src/core/money.ts#formatPrice",
      "locations": [ { "file": "src/features/billing/plans.ts", "range": { "start": [9, 12], "end": [9, 23] }, "via": "call" } ],
      "derived": { "unresolved": false } }
  ],
  "files": [
    { "path": "src/core/money.ts", "language": "ts", "contentHash": "sha256:0d4b4e8c9a1f2e3d4c5b6a7980f1e2d3c4b5a69788f9e0d1c2b3a4958677e8f9",
      "declarations": [ { "id": "decl:src/core/money.ts#formatPrice", "name": "formatPrice", "primitive": "function", "exported": true,
                          "nodeId": "decl:src/core/money.ts#formatPrice", "range": { "start": [1, 1], "end": [3, 2] } } ],
      "derived": { "brokenCode": false, "covered": true, "harvestError": false, "kernelFault": false, "nodeCount": 1, "nodesByType": { "PublicFunction": 1 } } },
    { "path": "src/features/billing/plans.ts", "language": "ts", "contentHash": "sha256:7e2f1d0c9b8a7f6e5d4c3b2a1908f7e6d5c4b3a29180f7e6d5c4b3a2918f7e6d",
      "declarations": [ { "id": "decl:src/features/billing/plans.ts#import:../../core/money", "name": "import:../../core/money", "primitive": "import", "exported": false,
                          "range": { "start": [1, 1], "end": [1, 48] } },
                        { "id": "decl:src/features/billing/plans.ts#import:%40/backbone/define_functionality", "name": "import:%40/backbone/define_functionality",
                          "primitive": "import", "exported": false, "range": { "start": [2, 1], "end": [2, 71] } },
                        { "id": "decl:src/features/billing/plans.ts#plans", "name": "plans", "primitive": "node", "exported": true,
                          "nodeId": "billing.plans", "range": { "start": [4, 1], "end": [11, 4] } } ],
      "derived": { "brokenCode": false, "covered": true, "harvestError": false, "kernelFault": false, "nodeCount": 1, "nodesByType": { "Functionality": 1 } } }
  ],
  "imports": [
    { "file": "src/features/billing/plans.ts", "range": { "start": [1, 1], "end": [1, 48] }, "resolved": "src/core/money.ts", "specifier": "../../core/money" },
    { "file": "src/features/billing/plans.ts", "range": { "start": [2, 1], "end": [2, 71] }, "resolved": "src/backbone/define_functionality.ts",
      "specifier": "@/backbone/define_functionality" }
  ],
  "irVersion": "1.0",
  "meta": { "kernel": { "name": "backbone", "version": "3.9.0" }, "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5", "stage": "final",
            "adapters": [ { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 1, "toolchain": { "name": "tsgo", "version": "7.0.2" } } ] },
  "nodes": [
    { "id": "billing.plans", "type": "Functionality", "file": "src/features/billing/plans.ts", "range": { "start": [4, 1], "end": [11, 4] },
      "declaration": "decl:src/features/billing/plans.ts#plans", "group": "billing",
      "props": { "effect": "read", "handler": { "$expr": "function", "range": { "start": [7, 12], "end": [10, 4] },
                   "text": "async ({ input }) => { const amount = input.amount; return formatPrice(amount); }" }, "id": "billing.plans" },
      "derived": { "callDepth": 1, "callees": { "count": 1 }, "callers": { "count": 0, "ids": [], "sameGroupCount": 0 }, "inCycle": false, "isLeaf": false,
                   "owned": { "count": 0 }, "owners": { "count": 0 }, "reachableFromEntry": true, "depthFromEntry": 0 } },
    { "id": "decl:src/core/money.ts#formatPrice", "type": "PublicFunction", "file": "src/core/money.ts", "range": { "start": [1, 1], "end": [3, 2] },
      "declaration": "decl:src/core/money.ts#formatPrice",
      "derived": { "callDepth": 0, "callees": { "count": 0 }, "callers": { "count": 1, "ids": ["billing.plans"] }, "inCycle": false, "isLeaf": true,
                   "owned": { "count": 0 }, "owners": { "count": 0 }, "reachableFromEntry": true, "depthFromEntry": 1 } }
  ],
  "packages": [
    { "path": "src/core", "derived": { "nodeCount": 1, "nodesByType": { "PublicFunction": 1 } } },
    { "path": "src/features/billing", "derived": { "nodeCount": 1, "nodesByType": { "Functionality": 1 } } }
  ],
  "derived": { "brokenCodeCount": 0, "harvestErrorCount": 0, "kernelFaultCount": 0 }
}
```

### 11.15 IR stages

- **Hook-stage IR** (`meta.stage: "hooks"`), written in S4 (§16) to `artifacts/run/<runId>/ir.hooks.json` before hooks start: everything of §11.3 except `outputs`, `tags` and `derived.codegenConverged`. Derived facts are present.
- **Codegen-stage IR** (`meta.stage: "codegen"`), written to `artifacts/run/<runId>/ir.codegen.json` after S4 only if command generators are configured: the hook-stage content plus accepted tags (§19.6). After a reharvest (S7) it is rewritten from the new IR with the re-attached tags before S5 runs again.
- **Final IR** (`meta.stage: "final"`), written once, in S11, to `artifacts/ir/ir.json`: the IR of the last harvest (S2, or S7 after a reharvest) plus accepted tags, `outputs` and all derived facts. `ir.json` is never written in any other state; this is what it contains after every completed run and what `backbone ir` prints.
- Ignore-entry facts are never part of the IR; they are in the evaluation output (§17).

## 12. Derived facts

The kernel computes derived facts after each harvest (S3, §16), from kernel facts only (never from tags), and stores them under `derived` on the element they describe. Facts never produce results; only rules do. Within `derived`, every fact applicable to the element is present (§11.2).

**Graphs.** Only resolved edges count. *C* (call graph) = edges of kind `call` ∪ `invokesTool`. *Y* (cycle graph) = *C* ∪ `composes`. *R* (reach graph) = *C* ∪ `owns` ∪ `composes`. The vertices of every graph are the nodes; untracked declarations have no facts.

| Element | Fact | Applies to | Definition |
|---|---|---|---|
| node | `callers.count`, `callers.ids` | all | Distinct sources of incoming *C* edges; ids sorted. |
| | `callers.sameGroupCount` | nodes with a `group` | Callers that are nodes with the same group. |
| | `callees.count` | all | Distinct targets of outgoing *C* edges (fan-out). |
| | `isLeaf` | all | `callees.count = 0`. |
| | `callDepth` | all | Longest path from the node's strongly connected component in the condensation of *C*, counting edges between distinct components; `0` if none. |
| | `inCycle` | all | The node's strongly connected component in *Y* has at least two members. |
| | `cycleId` | `inCycle` nodes | Smallest node id (string order) in that component. |
| | `reachableFromEntry` | all | Reachable from a root (§8.8) through *R*; roots are reachable. |
| | `depthFromEntry` | reachable nodes | Fewest *R* edges from any root. |
| | `owners.count` | all | Incoming resolved `owns` edges. |
| | `owned.count` | all | Outgoing resolved `owns` edges. |
| | `owned.byType` | `owned.count > 0` | Owned nodes per node type. |
| | `groupKnown` | nodes with a group, when `groups.nodeType` is set | A node of type `groups.nodeType` with id = group exists. |
| | `ownerEffect` | nodes with an `owner` that has an effect | The owner's effect. |
| edge | `unresolved` | all | `to` is not a node (§10.6). |
| | `indirect` | edges with a `through` location | Every location has `through` (§10.4). |
| | `effectAllowedImmediate` | *C* edges, `effects` configured, both ends have effects | `to.effect ∈ effects[from.effect]` (a missing key gives `false`). |
| | `effectAllowedChain` | *C* edges, `effects` configured, `to` has an effect, *E*(`from`) non-empty | For every effect *v* in *E*(`from`): `to.effect ∈ effects[v]`. *E*(*x*) is the set of effects of *x* and of every node that reaches *x* through *C*. |
| file | `nodeCount` | all | Nodes whose `file` is this file. |
| | `nodesByType` | `nodeCount > 0` | Per node type. |
| | `covered` | all | The file contains a node, or a declaration matched by a `canContain` selector of its effective directory chain (§13.7). |
| | `harvestError`, `brokenCode`, `kernelFault` | all | The file has any error entry / one of class `code` / one of class `kernel`. |
| package | `nodeCount`, `nodesByType` | all / `nodeCount > 0` | Nodes in the package's files. |
| repo | `harvestErrorCount`, `brokenCodeCount`, `kernelFaultCount` | always | Files with any error / with a `code` error / with a `kernel` error. |
| | `codegenConverged` | final IR of `prep` runs with `feedsHarvest` generators | `false` if the reharvest did not reach a fixpoint (§16). |
| output | `status` | all | §20.5. |
| ignore entry | `matched`, `status` | evaluation output only | §14.4. |

---

## 13. Rules

### 13.1 Where rules live

- `nodeTypes.<T>.rules`: rules whose subjects are the nodes of type `T` (`on: "node"` implied; `on` MUST NOT be set).
- Top-level `rules`: rules over any subject kind (`on`).
- `directories`: containment and import rules (§13.7, §13.8).

Rule ids and directory ids share one namespace (§5.4). A rule states a **violation condition**: each subject (or edge) for which it holds produces one result. Rules are independent; a subject may receive results from several rules.

### 13.2 Rule shape

Context: a node type `Util` and the command `promote` of §21.

```json
{
  "id": "leaf-calls-nothing",
  "subject": "Util",
  "condition": { "canCall": [], "edges": ["call", "invokesTool"], "source": "any" },
  "result": { "message": "'{id}' cannot call other units; promote it.", "severity": "error", "command": "promote" }
}
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | §5.3. Used in results, ignore entries, overrides and `fix --rule`. |
| `on` | opt | Top-level rules only: `node` (default) \| `edge` \| `file` \| `declaration` \| `import` \| `output` \| `ignoreEntry` \| `package` \| `repo`. |
| `subject` | opt | A selector or array of selectors (any may match) narrowing the subjects; only for `on: "node"` and `on: "declaration"`. Default: all nodes of `T` (in `nodeTypes.<T>.rules`) or all subjects of the kind. |
| `condition` | req | §13.3. |
| `condition.edges` | opt | Edge kinds examined by call forms. Default `["call"]`. |
| `condition.source` | opt | `declared` \| `observed` \| `any` (default). |
| `result.message` | req | Message with placeholders (§13.6). |
| `result.severity` | req | `error` \| `warning` \| `info`. |
| `result.command` | opt | Id of a `commands` entry (§21). |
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
          | "id:" idGlob                                     (* node ids; "*" one segment, "**" zero or more *)
          | "node:" nodeId                                   (* one exact node id, any form *)
          | "group:" ( "self" | "other" | groupName )
          | "prop:" propsPath "=" scalar                     (* scalar: any characters except "+" *)
          | "relation:" ( "self" | "parent" | "child" | "ancestor" | "descendant" | "sibling" | "owner" | "owned" )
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
| `id:` | Nodes whose id is not declaration-form (does not start with `decl:`) and matches the glob; ids are split into segments at `.` and `~`, and `*` inside a segment matches any characters of that segment (`id:billing.read_*`). Declaration-form nodes are selected with type or `languagePrimitives.` terms. |
| `node:` | The node with exactly that id (the rest of the selector; no `+` follows it); in `edgeTo` also an unresolved `edge.to` equal to it. |
| `group:` | Nodes in the subject's group (`self`), in another group (`other`), or in the named group. Requires `groups`. |
| `prop:p=v` | Split at the first `=` outside `["…"]`. Nodes whose props value at `p` is the string `v`, or a number, boolean or `null` whose canonical JSON is `v`. |
| `relation:` | Relative to the subject node: `parent`/`child`/`ancestor`/`descendant`/`sibling` over resolved `composes` edges through any chain (`parents` fields; siblings share a parent and differ from the subject), `owner`/`owned` over `owns` edges, `self` the subject. |
| `languagePrimitives.` | Declarations of that category (node declarations: category `node`; pseudo-categories §7.3, §7.4). `exported`/`unexported` filter R6; `member`/`toplevel` filter R7 and are allowed only with `function`, `component` and `all`. At most one modifier of each kind, export modifier first. |

| Context | Allowed terms |
|---|---|
| `subject` of node rules | all except `languagePrimitives.` |
| `subject` of declaration rules; directory `canContain` / `canNotContain` | all except `relation:` and `group:self`/`group:other` |
| call forms | all (`relation:` and `group:self`/`other` are relative to the rule's subject) |
| generator `select`, ignore `edgeTo` | all except `relation:` and `group:self`/`group:other` |
| node type `select` (§8.1) | `languagePrimitives.` only, no pseudo-category `all` |

A term outside its context, an unknown node type or category, an invalid modifier or a `group:` term without `groups` is `backbone/config/selector-invalid` (unknown node type: `backbone/config/selector-unknown-type`). A term for a language that is not enabled is valid and matches nothing.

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
| `owner`, `parent` | node rules | The subject's owner / its parent if `parents` has exactly one entry. |
| `declaration` | `on: "declaration"`; node rules | The declaration (node rules: the node's declaration). |
| `file` | every kind except `repo`, `package`, `ignoreEntry` | The subject's file (edges: the file of `from`). |
| `import`, `output`, `ignoreEntry`, `package` | the matching `on` | The subject. `ignoreEntry` includes `matched` and `status` (§14.4). |
| `repo` | all | The IR document (`repo.derived`, `repo.tags`). |

**Operators** (closed set):

| Op | True when |
|---|---|
| `exists` / `notExists` | The path resolves / does not resolve to a value (a stored JSON `null` exists). |
| `equals` / `notEquals` | Both sides present and deeply equal (canonical JSON) / both present and not equal. If either side is absent, both are false. |
| `in` / `notIn` | `value` is an array; operand present and equal to an element / to none. Absent operand: false. |
| `matches` | Operand is a string and `value` is `{ "regex": "<RE2>" }` or `{ "glob": "<mask>" }` (§13.7.1, descendants included) and it matches. |
| `lt`, `lte`, `gt`, `gte` | Both sides are present numbers and compare so. |
| `contains` | Operand is an array containing `value`, a string containing it as a substring, or an object with it as a key. |

`value` MAY be `{ "$ref": "<path>" }`, read in the same context. Type mismatches make a comparison false. "Must equal X" is written `{ "not": { "operand": p, "op": "equals", "value": X } }`, which is also true when `p` is absent.

Selectors and predicates are separate: selectors match nodes and declarations by structural terms; predicates read any IR path, including derived facts and tags.

A root not available in the context, an unknown operator, a malformed `matches` value or an invalid regex is `backbone/config/predicate-invalid`. A tag path naming a hook that is not configured is valid and resolves to absent (§19.11 reports it).

### 13.6 Placeholders

| Placeholder | Value |
|---|---|
| `{id}` | The subject's identity (its **key**): node id; declaration id; file path; edge key; import key; output path; ignore entry id; package path; `repo`. |
| `{name}` | Node: its declaration name, else its id. Declaration: its name. File: its base name. Others: as `{id}`. |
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
  { "id": "core", "path": "src/backbone", "canNotContain": [],
    "imports": { "forbid": [ { "target": "src/features", "reason": "core is host-free" } ] } },
  { "id": "features", "path": "src/features", "canNotContain": [] },
  { "id": "domain", "path": "src/features/*/domain", "extends": true,
    "canNotContain": ["languagePrimitives.ts.directive"],
    "imports": { "forbid": [ { "target": "next/server", "external": true, "reason": "domain is framework-free" } ] } }
]
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | Rule id of results from this entry (§5.3). |
| `path` | req | Mask (§13.7.1). |
| `ignore` \| `canContain` \| `canNotContain` | exactly one | Containment mode (otherwise `backbone/config/directories-mode-invalid`). `ignore` MUST be `true`. `canNotContain: []` means no containment restriction. |
| `imports` | opt | Import rules (§13.8). Not with `ignore`. |
| `extends` | opt | `true`: inherit from the next matching entry (§13.7.3). Not with `ignore`. |
| `severity` | opt | Default `error`. |
| `message`, `command` | opt | As in rule `result`. Default message: `"'{name}' is not allowed in '{file}' ({rule})."` for containment and `"Import '{value:import.specifier}' is forbidden here."` for imports, followed by `: <reason>` of the matching forbid entry. |

Semantics:

- `ignore: true`: files governed by this entry are not in the scan set (§6.1). Because the governing entry decides, a more specific non-`ignore` entry inside an ignored area brings its files back, and an `ignore` entry inside a scanned area removes its files. Ignore entries never start a walk.
- `canContain: S`: every declaration of the file MUST be matched by a selector in *S*; each unmatched declaration is one violation.
- `canNotContain: S`: each declaration matched by a selector in *S* is one violation.
- Containment results carry `file`, `range` and `declaration` (and `nodeId` if the declaration is part of a node).

#### 13.7.1 Masks

- A mask is a normalised path of `/`-separated segments. `*` inside a segment matches any characters except `/`; `*` alone matches exactly one segment; `**` MUST be a whole segment and matches zero or more segments.
- Every mask, with or without wildcards, matches the paths it names and everything below them: `src/app` and `src/features/*/domain` both govern files at any depth below the matched directories.
- A directory-entry or import-rule mask without `/` that contains a wildcard (`*.types.*`) matches the base name at any depth: it is normalised to `**/<mask>` before matching and ranking. Output masks (§6.1) are never normalised, so `{key}.md` gives `*.md`, which matches only at the repo root.
- Character classes, braces and negation are not supported.
- Two entries with identical normalised masks are `backbone/config/directories-duplicate`; two masks differing only in letter case are `backbone/config/directories-case-conflict`.

#### 13.7.2 Specificity

For a file path *p*, let *M* be the entries whose mask matches *p*. The **governing entry** is the maximum of *M* under this tuple, compared lexicographically (higher wins at each position):

1. **literalSegments**: mask segments without wildcards.
2. **lastSegmentKind**: 0 if the mask's last segment is `**` or matches an ancestor of *p* (whatever its form); otherwise literal = 3, wildcard with at least one literal character = 2, `*` = 1.
3. **anchoredDepth**: segments before the first `**` (masks without `**` count as +∞).
4. **literalChars**: non-wildcard characters in the mask, `/` included.
5. **wildcardCount**: occurrences of `*` and `**`; fewer wins.
6. **order**: the entry later in the lowered `directories` array wins, and the configuration warning `backbone/config/directories-tie` names both entries.

Worked example for `src/app/foo/bar.types.ts`: `src/app/**/*.types.*` (2, 2, 2) ranks first, `src/app` (2, 0, +∞) second, `src/app/**` (2, 0, 2) third, `*.types.*` (0, 2, 0) fourth.

#### 13.7.3 `extends`

If the governing entry has `extends: true`, its constraints combine with the next entry in *M* by rank, recursively, until an entry without `extends`. An `ignore` entry stops the chain and is not inherited. With allowed set *A* (from `canContain`, else everything) and denied set *D* (from `canNotContain`, else empty) per entry: effective *A* = intersection, effective *D* = union. A declaration not matched by effective *A*, or matched by effective *D*, is a violation carrying the `id` of the most specific entry that contributed the failing constraint. `imports.forbid` lists are unioned; `imports.allow` applies as in §13.8.

### 13.8 Import rules

```json
"imports": {
  "forbid": [ { "target": "src/host", "reason": "core is host-free" },
              { "target": "react", "external": true, "reason": "core is not a UI layer", "typeOnly": "allow" } ],
  "allow":  [ "src/host/types", { "target": "react/jsx-runtime", "external": true } ]
}
```

- Import rules apply to every IR import (§11.8) of the governed file: imports, type-only imports and re-exports alike, so a forbidden layer cannot be re-exported. A forbid entry with `"typeOnly": "allow"` does not match type-only imports and re-exports (default `"forbid"`).
- An internal `target` is a mask (§13.7.1) matched against the import's `resolved` path, which may lie outside the scan set. An external target (`external: true`) matches when the import's `external` equals the target or starts with `target + "/"`. Unresolved imports match no target.
- An `allow` element is an internal mask (a string) or `{ "target", "external": true }`.
- An import matched by a `forbid` entry of the effective chain is one violation, unless an `allow` entry of the chain of the same kind (internal or external) matches it and is more specific: more `/`-separated segments in its target, or the same target from a more specific directory entry.
- Results carry `ruleId` = the id of the directory entry that declares the matching `forbid` entry (with `extends`, the ancestor that declares it), `file`, `range` and `target: { "kind": "import", "key": <import key> }` (§13.6).

## 14. Ignore list

The ignore list suppresses specific results for specific subjects. It never changes the IR or the evaluation of rules.

### 14.1 Entries

Context: the `recommended` preset; nodes `mail.send` and `authentication.login`; the rule `no-foreign-db` and directory entry `src-root`; the hook `pipeline`.

```json
"ignore": [
  { "id": "mail-send-no-db", "node": "mail.send", "rules": ["recommended/leaf-db-backing"],
    "reason": "SMTP util, no DB work." },
  { "id": "auth-billing-edge", "node": "id:authentication.*", "rules": ["no-foreign-db"],
    "edgeTo": "id:billing.read_plan", "reason": "Residual edge; removed with WS-K." },
  { "id": "slugify-existing", "declaration": { "file": "src/core/strings.ts", "name": "slugify" },
    "rules": ["src-root"], "reason": "Existing bare export, being converted." },
  { "id": "generated-parse", "file": "src/legacy/generated_parser.ts", "rules": ["backbone/ts/ts1128"],
    "reason": "Vendored parser with a known syntax quirk." },
  { "id": "health-route", "target": { "kind": "route", "key": "GET /health" }, "rules": ["hook/pipeline"],
    "reason": "Adapter glue, not a unit." }
]
```

| Field | Req. | Meaning |
|---|---|---|
| `id` | req | Unique among ignore entries (§5.3). |
| subject | exactly one | `node` (an exact node id, or a glob written as an `id:` term); `declaration` (`{ file, name }`); `file` (a mask, §13.7.1, so `src/legacy` also covers everything below it); `target` (`{ kind, key }`; `key` omitted only for kind `repo`). |
| `rules` | req | Non-empty list of exact rule ids: config rules and directory entries, `hook/<hookName>`, or kernel diagnostic ids (§25). No wildcards. |
| `edgeTo` | opt | Selector; restricts to results whose `edge.to` matches. |
| `reason` | req | Non-empty rationale. |
| `owner` | opt | Person or team responsible. |
| `downgradeTo` | opt | `warning` \| `info`: instead of suppressing, re-emit the result at this severity if that is lower. |

### 14.2 Matching

A result *r* is matched by entry *i* iff `r.ruleId` ∈ `i.rules`; the subject matches (`node`: `r.nodeId`, for edge results the subject node; `declaration`: (`r.file`, `r.declaration`); `file`: its mask matches `r.file`; `target`: `r.target` exactly); and `edgeTo`, if set, matches the node `r.edge.to`. A result matched by several entries is suppressed once, lists all of them in `ignoreIds`, and counts as a match for each.

### 14.3 Policy and validation

- `ignorePolicy.forbid` lists rule ids that MUST NOT be ignored; an entry naming one is the tool error `backbone/ignore/forbidden`. Kernel diagnostics marked non-ignorable in §25 (`backbone/kernel-fault`) are always forbidden.
- **Renames never break the run.** A rule id in `rules` that exists nowhere (not in the lowered config, not `hook/<configured hook>`, not a kernel diagnostic id of §25 or a broken-code id pattern of §15.3) produces the warning `backbone/config/stale-reference` naming the entry and the id; that id is inert for matching. An entry whose ids are all stale matches nothing. An exact `node` id or `declaration` that is not in the IR gives the entry the status `unreachable` (§14.4); it is not an error.

### 14.4 Ignore-entry facts

During suppression (S10, §16) the kernel computes, per entry, `matched` (results matched, suppressed or downgraded) and `status`:

| Status | When |
|---|---|
| `used` | `matched ≥ 1`. |
| `stale` | `matched = 0` in a full run, and not `unreachable`. |
| `unreachable` | `matched = 0`, and the exact subject (node id without `*`, declaration, or file path without wildcards) is not in the IR or lies in a file whose harvest failed (an error entry of class `kernel`, `backbone/harvest/unreadable`, or an error entry with `syntax: true`, §11.11). Other broken-code entries (missing dependencies, node ids, type errors) do not make an entry unreachable. Takes precedence over `stale`. |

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
| `brokenCode` | Kernel diagnostic: a user-fixable problem in source or setup (§1, §15.3). | `backbone/<lang>/…`, `backbone/harvest/…`, `backbone/node/…`. |
| `kernelFault` | Kernel diagnostic: a contained Backbone bug in the kernel or an adapter (§15.4). | `backbone/kernel-fault`. |
| `diagnostic` | Kernel diagnostic about adapters, hooks, plugins or non-fatal configuration issues. | `backbone/adapter/…` (except `crash`), `backbone/hook/…`, `backbone/plugin/…`, `backbone/config/…` (warnings). |

Kernel diagnostics need no config rule. They follow the severity precedence of §5.6 and the ignore list (§14), except where §25 marks them non-ignorable.

### 15.2 Tool errors

A **tool error** means the tool cannot complete the run. It is not a result, cannot be configured or ignored, and exits with code 2. Its ids are those of class tool error in §25 (`backbone/tool/io`: a read or write the kernel needs fails); `backbone/tool/crash` (an uncontained crash outside IR building and graph rendering) also writes a crash report.

On a tool error the kernel prints `backbone: error <id>: <message>` (prefixed with `path:line:col` when known) to stderr and stops: it terminates running hooks, deletes `artifacts/run/<runId>/`, deletes `ir.json`, the graph files, the config artifacts, `types/repo.d.ts`, `NOTE.md` and `reports/` of earlier runs (earlier hook logs stay, except those this run already replaced), writes an evaluation output whose `toolError` is set and whose result arrays are empty, and releases the lock. That evaluation output carries `configHash` only if lowering succeeded. Generated outputs already written by `prep` stay. Housekeeping already done stays, including the config-line removal (§3.4 item 2). Commands without evaluation output (`ir`, `codegen`) write none on a tool error either. Unparseable user source and unsupported files are never tool errors.

### 15.3 Broken code

Broken-code diagnostics come from the native toolchains, limited by `scan.typeErrors` (§6.7), and from the kernel's own source checks:

| Id | When |
|---|---|
| `backbone/ts/ts<N>` | A TypeScript diagnostic with code `TS<N>` (e.g. `TS1005` gives `backbone/ts/ts1005`). |
| `backbone/go/syntax` | A `go/scanner` or `go/parser` error. |
| `backbone/go/type` | A `go/types` error (only with `typeErrors: "report"`). |
| `backbone/go/load` | A `go/packages` package or module error (invalid `go.mod`, import cycle). |
| `backbone/dart/<code>` | A Dart analyzer error, code lower-cased (profile `dart`). |
| `backbone/harvest/unreadable` | A scanned file cannot be read (its `contentHash` is `"unreadable"`), or a file of an enabled language is not valid UTF-8 (hashed normally; no declarations; the error entry has `syntax: true`). The adapter detects both for its files; the kernel detects the first for `other` and `adapter-missing` files. |
| `backbone/harvest/dependency-missing` | §6.7. |
| `backbone/node/unresolved-owner` | §8.3. |
| `backbone/node/invalid-id`, `backbone/node/duplicate-id` | §8.6. |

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

- `brokenCode`: `warning` (default) \| `error` \| `info` \| `off`. It sets the class default severity of every broken-code diagnostic (§5.6 step 2). `off` drops those results; the IR error entries and graph markers remain.
- `kernelFault`: `error` (default) \| `warning`.
- Individual broken-code ids are tuned with ignore entries (subject `file`), not with `overrides`.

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
| S1 | **Config** | Config modules → lowered, validated config; compiled masks (including output masks, §6.1), selectors, predicates (§4, §5); then the config-line removal (§3.4 item 2). | `.gitignore` |
| S2 | **Harvest** | Scan set (§6.1–§6.3) → adapter requests (§6.4, §6.5) → files, declarations, nodes, edges, imports, packages, error entries (§7–§11). | — |
| S3 | **Derive** | IR → derived facts (§12), except output status and `codegenConverged`. | — |
| S4 | **Hooks** | Write the hook-stage IR (§11.15); run hooks; collect tags, hook results and hook diagnostics; merge accepted tags (§19). | `run/<runId>/ir.hooks.json`, hook logs |
| S5 | **Codegen plan** | IR (with derived facts and tags) + generators → plan `[{generator, path, bytes}]` (§20). | scratch directories |
| S6 | **Codegen apply / status** | `prep`: write the plan to disk. Other commands: compare the plan with disk. Both record `outputs` (§20.5). | `prep`: source tree |
| S7 | **Reharvest** (`prep` only) | If a `feedsHarvest` output changed in S6: repeat S2, S3, S5, S6 once, without re-running hooks; accepted tags and hook results are **carried over** to targets that still exist (tags on vanished targets are dropped with `backbone/hook/tag-target-unknown`, results silently), and hook activity and `runIn` status keep their first-run values (§19.11). The repeated S6 writes again (`prep`) and its `outputs` statuses are final; if its plan differs from the first, `codegenConverged` is `false`. | source tree |
| S8 | **Graph** | Final IR → graph files (§18), written in S11; rendering failures become kernel faults (§15.4). | — |
| S9 | **Evaluate** | IR + rules → raw results (§13); plus hook results and kernel diagnostics; severity steps 1–4 (§5.6). Overridden-off rules are not evaluated. | — |
| S10 | **Suppress** | Raw results + ignore list → results, suppressed results, ignore-entry facts (§14.4). | — |
| S11 | **Emit** | Config artifacts and `types/repo.d.ts`, final IR (the only write of `ir.json`), graph files, evaluation output, crash report, reports (`report` only), `NOTE.md` (§3.7), console output, exit code; terminate remaining hook processes (§19.4); delete `run/<runId>/`; release the lock. In `fix`'s first run S11 terminates hook processes, writes any crash report and `run/<runId>/ir.fix.json`, and keeps `run/<runId>/` and the lock until the commands finish; only with `--dry-run` does it also write the other artifacts and output (§16.2). | `.backbone/` |

### 16.2 Commands

| Command | States | Notes |
|---|---|---|
| `backbone check` | S0–S6 (status), S8–S11 | Options: `--fail-on`, `--severity <ruleId>=<level\|off>`, `--format text\|json`, `--file <mask>`, `--node <idGlob>` (filter results in console output, the evaluation output, `summary` and the exit code; partial run, §14.4), `--show-suppressed` (§22.1), `--no-cache`, `--no-housekeeping`, `--root`. |
| `backbone prep` | S0–S6 (apply), S7, S8–S11 | Writes generated outputs, then evaluates like `check`. |
| `backbone report` | as `check` | Also writes `.backbone/reports/` (§22.2). |
| `backbone ir` | S0–S6 (status), S8, S11 | Writes the final IR and the graph and prints the final IR (canonical JSON, one line) to stdout, also when the IR is empty. No rule evaluation and no evaluation output; the only result it considers is `backbone/kernel-fault`. `--fail-on` as for `check`. Exit 2 on a tool error; otherwise 3 if a kernel fault occurred and `failures.kernelFault` is at or above the fail threshold; otherwise 0. |
| `backbone fix` | as `check`, then §21 | `--rule`, `--node`, `--file`, `--dry-run`. |
| `backbone ignore list` | as `check` | §14.5. |
| `backbone codegen` | S0–S6, S8, S11 | `--list` prints the generators and their output status; `--run <id>` (repeatable, incl. `trigger: "manual"` and external generators) applies the plan of the named generators in S6 and records status for the rest; there is no S7, so after a `feedsHarvest` output changes, `ir.json` describes the sources before the write and has no `codegenConverged`. `--fail-on` as for `check`. No rule evaluation and no evaluation output; artifacts, printing and exit code as for `backbone ir`, except that the IR is not printed. |
| `backbone lsp` | §22.3 | LSP over stdio. |

**Run order details.**

- `backbone fix` runs `check` (with S11 as in §16.1), applies the fix commands (§21), then re-runs S1–S3 and S5–S11 once, holding the lock throughout; the re-run runs no hooks and carries over the first run's tags, hook results and hook status as in S7.
- The LSP server follows §22.3; buffer runs take no lock.

---

## 17. Evaluation output

`.backbone/artifacts/eval/evaluation.json` (canonical, §11.1). Context: the directory entry `{ "id": "src-root", "path": "src/core", "canContain": ["Util"], "severity": "warning", "message": "Exported function '{name}' is not a backbone node.", "command": "wrap-in-util" }`, the command `wrap-in-util` of §21, a node type `Util`, the ignore entry `slugify-existing` of §14.1 alone, and `src/core/strings.ts` whose only lines are two empty lines and then `export function slugify(s: string) { return s; }` and `export const titleCase = (s: string) => s;`:

```json
{
  "configHash": "sha256:5f1c0a9e3b7d2c4f6a8e0b1d3f5a7c9e2b4d6f8a0c1e3b5d7f9a2c4e6b8d0f1a",
  "ignoreStatus": [ { "id": "slugify-existing", "matched": 1, "status": "used" } ],
  "irVersion": "1.0",
  "meta": { "kernel": { "name": "backbone", "version": "3.9.0" }, "runId": "01JF3W6Q2V8Z6R0K4M9T7XQ1C5",
            "adapters": [ { "language": "ts", "adapter": "backbone-adapter-ts", "adapterVersion": "1.4.0", "protocol": 1, "toolchain": { "name": "tsgo", "version": "7.0.2" } } ] },
  "results": [
    { "class": "rule", "code": "src-root", "declaration": "titleCase", "file": "src/core/strings.ts",
      "message": "Exported function 'titleCase' is not a backbone node.", "range": { "start": [4, 1], "end": [4, 43] },
      "ruleId": "src-root", "severity": "warning", "source": "backbone.config.mts#default", "command": "wrap-in-util" }
  ],
  "summary": { "error": 0, "info": 0, "suppressed": 1, "warning": 1 },
  "suppressed": [
    { "class": "rule", "code": "src-root", "declaration": "slugify", "file": "src/core/strings.ts", "ignoreIds": ["slugify-existing"],
      "message": "Exported function 'slugify' is not a backbone node.", "range": { "start": [3, 1], "end": [3, 49] },
      "ruleId": "src-root", "severity": "warning", "source": "backbone.config.mts#default", "command": "wrap-in-util" }
  ]
}
```

Fields are typed in A.3. `results` holds unsuppressed results (downgraded ones included), `suppressed` the others with sorted `ignoreIds`; `ignoreStatus` is sorted by `id`; `summary` counts `results` by final severity, plus `suppressed`; `toolError` is §15.2. In a result, `severity` is final, `message` has its placeholders rendered, `declaration` is a name, `data` is hook-supplied JSON and `originalSeverity` marks a downgrade.

**Subjects by origin.**

| Origin | Subject fields |
|---|---|
| Node rule (`where`) | `nodeId`, `file`, `range` of the node |
| Call form; `on: "edge"` | `nodeId` (the subject node; for `on: "edge"` the `from` node), `edge`, `file` and `range` of the edge's first location (for an indirect one, the call site in the `from` node, with its `through` hops in `detail`) |
| `on: "declaration"`; directory containment | `file`, `range`, `declaration`, and `nodeId` if the declaration is part of a node |
| `on: "file"` | `file` |
| `on: "import"`; import rules | `file`, `range`, `target` `{ "kind": "import", "key": <import key> }` (§13.6) |
| `on: "output"` / `"package"` / `"ignoreEntry"` / `"repo"` | `target` with kind `output` (key: path), `package` (key: path), `ignoreEntry` (key: entry id), `repo` (no key) |
| Broken code | `file`, `range` |
| Kernel fault | none |
| Hook diagnostics | `target` `{ "kind": "hook", "key": "<hookName>" }`; `backbone/hook/files-changed` has `file` and no `target`; plugin warnings `target` `{ "kind": "rule", "key": "<ruleId>" }` |
| Configuration warnings | `target` `{ "kind": "config", "key" }`: the id or name of the item concerned, else its lowered-config path in §13.5 syntax (`no-directories`: `directories`; `constructor-unmatched`: e.g. `scan.languages.ts.constructors[0]`; `stale-reference`: the referencing key, e.g. `overrides.hooks.zod/old`; a segment uses brackets only if it is not a plain segment); for two items (`node-type-overlap`, `directories-tie`) both keys, sorted, joined by `|`; from the CLI (§5.6) `{ "kind": "cli", "key": "<id>" }` |
| Adapter warnings | `target` `{ "kind": "adapter", "key": "<language>" }` |
| Hook results | as submitted (§19.7) |

**Order.** `results` and `suppressed` are sorted by (`file`, `range.start`, `range.end`, `ruleId`, `nodeId`, `declaration`, `edge.from`, `edge.to`, `edge.kind`, `target.kind`, `target.key`, `message` for rule and hook results, then the JCS form of the result's canonical part, §11.1); an absent value sorts before every present value.

---

## 18. Graph artifacts

The kernel writes three files under `.backbone/artifacts/graph/` on every run that reaches S8 (§2.3 for an empty configuration). They are always written, even when rendering fails partly or wholly.

**Vertices** are the nodes plus one **error vertex** `error:<path>` per file with error entries. **Edges** are the resolved edges. Vertices are sorted by `id` (string order); edges by (`from`, `to`, `kind`). Vertex *i* (0-based, in that order) has the local name `v<i>` in `.mmd` and `.dot`.

### 18.1 `graph.json`

`{ "irVersion", "vertices": [...], "edges": [...], "errors"?: [...], "meta" }`. Vertex: `id` (req), `kind` (req: the node type, or `error`), `label` (req: the node id, or `<path>` for error vertices), `file` (req), `class` (error vertices: `code`, or `kernel` if any kernel entry), `derived` (node vertices only: `callers.count`, `inCycle`). Edge: `from`, `to`, `kind`, `sources` (req). `errors`: document-level and graph-rendering error entries `{ class, id, file? }` sorted as in §11.13.

### 18.2 `graph.mmd` (exact form)

Example for the nodes `billing.plans` (Functionality), its nested node `billing.plans~tools.util`, the primitive node `decl:src/core/money.ts#formatPrice`, and the broken file `src/broken.ts`, with no document-level errors (each would add a `%% error` line after line 2):

```text
flowchart LR
%% backbone graph irVersion=1.0
  v0["billing.plans"]
  v1["billing.plans~tools.util"]
  v2["decl:src/core/money.ts#35;formatPrice"]
  v3{{"error: src/broken.ts"}}
  v0 -.->|owns| v1
  v0 -->|call| v2
```

Line 1 is `flowchart LR`; line 2 is `%% backbone graph irVersion=<irVersion>`; then one `%% error [<class>] <id>` line per `errors` entry (in `errors` order); then one line per vertex: two spaces, `v<i>`, and `["<label>"]` for nodes or `{{"error: <label>"}}` for error vertices; then one line per edge in edge order: two spaces, `v<i>`, ` -->|<kind>| ` if `sources` contains `observed` (else ` -.->|<kind>| `), `v<j>`. Labels are escaped by replacing `#` with `#35;` and then `"` with `#quot;`. LF line endings, one final LF, no other lines. Edges sort by (`from`, `to`, `kind`) on ids, so the `owns` edge to `billing.plans~tools.util` comes before the `call` edge to `decl:…`.

### 18.3 `graph.dot` (exact form)

```text
digraph backbone {
  // backbone graph irVersion=1.0
  rankdir=LR;
  v0 [label="billing.plans"];
  v1 [label="billing.plans~tools.util"];
  v2 [label="decl:src/core/money.ts#formatPrice"];
  v3 [label="error: src/broken.ts", color=red];
  v0 -> v1 [label="owns", style=dashed];
  v0 -> v2 [label="call"];
}
```

Line order as in §18.2 (header comment, error comments, `rankdir=LR;`, vertices, edges, closing brace). Vertices: `[label="…"]` for nodes, `[label="error: …", color=red]` for error vertices. Edges: `[label="<kind>"]`, plus `, style=dashed` when `sources` lacks `observed`. Labels escape `\` as `\\` and `"` as `\"`. Two-space indentation, LF line endings, one final LF.

### 18.4 Empty graph and rendering failures

- **Empty graph.** With no vertices, `graph.json` has empty `vertices` and `edges`, `graph.mmd` is exactly its two header lines, and `graph.dot` is exactly `digraph backbone {`, the header comment, `  rankdir=LR;` and `}`.
- **Rendering failures.** If a vertex or edge cannot be rendered, it is omitted from all three files, a document-level error `backbone/graph/render-failed` (class `kernel`) is added to `graph.json` `errors` and to the comment lines, and the fault is reported per §15.4. If nothing can be rendered, the files contain only the header, the error lines and (DOT) `rankdir` and the braces. Rendering faults never enter `ir.json`, whose canonical body is complete before S8; they appear in `graph.json`, the crash report and the `backbone/kernel-fault` result.

# Part II. Extensions

## 19. Hooks, plugins and tags

### 19.1 Model

- After building and deriving the IR, the kernel writes it to `.backbone/artifacts/run/<runId>/ir.hooks.json` (hook stage, §11.15) and runs the configured **hooks**: user commands that may read the IR and the sources and do anything the command can do. A plugin is simply a hook; there is no plugin API beyond the IR file and the control lines (§19.4).
- The kernel neither inspects nor restricts hooks, and treats their output only as data in their own namespace; it reports what it observes (§19.10, §19.11).
- A hook never changes kernel facts. It **tags** nodes, declarations, edges, files or the repo in its own namespace `tags.<hookName>` (§19.6) and MAY submit results (§19.7). Rules, generators and reports read tags like any IR path.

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
| `name` | req | `^[a-z][a-z0-9-]*$`, qualified in presets (§5.3). The hook's identity: its result rule id `hook/<name>` and its tag namespace. |
| `command` | req | Argv, executed without a shell, CWD = repo root. Placeholders in any element: `{backboneToken}` (the hook's token), `{repoRoot}` (absolute repo root), `{presetDir}` (absolute real directory of the module that wrote the `command` literal, after following spreads and const references; the repo root for literals in the root config; built-in presets declare no hooks). `command[0]` is looked up on `PATH` unless it contains `/` (Windows: §19.12). |
| `timeout` | opt | Seconds from start until the hook must be finished. Default 60. |
| `onTimeout` | opt | `warn-and-continue` (default) \| `fail` (§19.5). |
| `runIn` | opt | `cli` (default) \| `lsp` \| `both`: whether the hook runs in CLI commands, in the LSP server's full runs (§22.3), or both. Only a cost option. |
| `env` | opt | Extra environment variables. MUST NOT set `BACKBONE_*` variables (`backbone/config/invalid`). |

A hook is disabled with `overrides.hooks[<name>]: "off"` (§5.5).

### 19.3 Execution

- Hooks run in S4 (§16). All hooks are started in parallel, in lowered order, each with a fresh token and an empty stdin (as are command and external generators).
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
| `BACKBONE_COMMAND` | `check` \| `prep` \| `report` \| `ir` \| `fix` \| `ignore` \| `codegen` \| `lsp`. |

**Messages.**

| Line | Effect |
|---|---|
| `backbone:wait token=<t> [timeout=<s>]` | Start acknowledgement: the hook is alive and working. With `timeout` (*s*: decimal seconds, `[0-9]+(\.[0-9]+)?`) it also sets a deadline: the hook MUST finish by min(time of this line + *s*, hook start + its `timeout`); missing a deadline set this way is `backbone/hook/wait-timeout`, handled like a hook timeout (§19.5). At most one `wait` per hook; a second one is malformed. |
| `backbone:continue token=<t>` | The hook is finished. The kernel stops waiting for it; it keeps draining and discarding the process's stdout and stderr so the process never blocks on a full pipe, ignores later control lines, and terminates the process (and its process group or job) at S11 if it is still running. |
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
backbone:tagIR token=6f1e0c2b9a8d7e6f5a4b3c2d1e0f9a8b {"target":"node:billing.plans","value":{"inputSchema":{"type":"object"},"strict":true}}
```

| Target | Element |
|---|---|
| `node:<nodeId>` | A node. |
| `<declaration id>` | A declaration (the id already starts with `decl:`, e.g. `decl:src/a.ts#helper`). Stored on the declaration in its file entry; for a declaration that is part of a node, the tag is stored on the node, as if targeted with `node:`. |
| `edge:<edge key>` | A resolved edge (key §1). |
| `file:<path>` | A file entry (path unescaped; the target is split at its first `:`). |
| `repo` | The IR document (top-level `tags`). |

- Tags are stored on the element, under `tags` keyed by hook name. The namespace is always the hook whose stdout carried the line; `tags` is the only place hooks write.
- **Merge within a namespace**, in arrival order: if the stored value and the new value are both objects, the new value replaces per top-level key; otherwise it replaces the stored value.
- **Checks.** The kernel checks only: the token; well-formed JSON with `target` and `value` (otherwise malformed); that the target exists (otherwise the tag is dropped and counted for `backbone/hook/tag-target-unknown`, one warning per hook with the count and first targets in `detail`); and the size limits (§19.9). Tag values are not validated.
- Accepted tags are merged after S4. If command generators are configured, the kernel then writes `ir.codegen.json` with the tags (`meta.stage: "codegen"`) before S5. The final IR contains them (§11.15).

### 19.7 Results from hooks

The `result` payload is `{ "severity", "message", "code"?, "nodeId"?, "declaration"?, "file"?, "range"?, "edge"?, "target"?, "command"?, "data"? }` with the meanings of §17. The kernel sets `ruleId` = `hook/<name>`, `class` = `hook`, `code` (default: the rule id) and `source`. A payload with an invalid severity, an empty message, a non-normalised path, a `nodeId` that is not a node or a `command` that is not a configured command is malformed; a hook defined in a preset may name its preset's commands unqualified (resolved as in §5.3). `target.kind` is free-form in hook results. Hook results go through evaluation and suppression (S9, S10) like all results. Alternatively a hook only tags, and config rules decide what is a violation.


### 19.8 Determinism

Hooks MUST be deterministic with respect to the IR and sources if their tags and results are to be reproducible. The kernel guarantees that, for the same accepted control lines in the same per-hook order, namespace isolation and merging are deterministic.

### 19.9 Limits

```json
"limits": { "tagBytesPerTarget": 1048576, "tagBytesPerHook": 67108864, "controlLineBytes": 2097152, "adapterTimeout": 600 }
```

These are the defaults. Tag limits apply per target per hook and per hook in total, as canonical JSON bytes of the stored values after merge; `adapterTimeout` is seconds per adapter request (§6.4). A `tagIR` that would exceed a tag limit is dropped (the stored value stays) and the kernel emits `backbone/hook/tag-size-exceeded` (one warning per hook and limit, with counts in `detail`).

### 19.10 File changes during a run

- **Snapshot.** The IR of S2–S4 never sees file changes made while hooks run; S5–S7 read the disk afresh.
- **Convention.** Hooks SHOULD NOT modify files other than their state directory and their own configuration files.
- **Detection.** Before starting hooks, the kernel records path, size and modification time of every walked file (§6.1), of every config module inside the repo (§4.6), and of every file under `.backbone/` except the files the kernel itself writes during the run and the hook state directories `.backbone/hooks/<hookName>/`, which each hook MAY use freely. After S4 it walks and records again. Each file added, removed, or with a different size or modification time produces one `backbone/hook/files-changed` warning (`file` = the path, `detail` = added/removed/modified). The check runs only when a hook ran and never affects the IR.

### 19.11 Plugin health warnings

For each rule whose predicates or placeholders reference a tag namespace `tags.<name>`:

- if no hook `<name>` is configured: `backbone/plugin/not-registered`;
- if hook `<name>` is configured but disabled, or ran without sending any valid-token control line: `backbone/plugin/may-not-be-functional`.

The rule is still evaluated, with the tags absent. A hook skipped because of its `runIn` (§19.2) is not "disabled": in such a run, rules whose predicates or placeholders reference its namespace are not evaluated and no health warning is emitted for it, so the LSP never shows tag-dependent results computed without the tags. Each warning is emitted once per (rule, namespace), with `target: { "kind": "rule", "key": "<ruleId>" }`.

### 19.12 Process model on Windows

- **Lookup.** If `command[0]` contains no `/` or `\`, it is searched on `PATH`, trying each extension of `PATHEXT` when it has none. `.cmd` and `.bat` files are run as `cmd.exe /d /s /c "<quoted argv>"`; all other files are started directly.
- **Process tree.** Each hook is started in its own job object; terminating a hook (timeout, S11) terminates the job. This replaces the POSIX process group.
- **Encoding.** Stdout and stderr are read as UTF-8 regardless of the console code page; the kernel sets no code page.
- Adapters (§6.4) are started the same way.


---

## 20. Code generation

### 20.1 Principles

- Builtin generators consume the IR (with derived facts and tags) and declared inputs; they never re-parse source. Command generators receive the IR and SHOULD use it; they MAY read sources (for example template files).

### 20.2 Configuration

Context: `groups` and the node types `Functionality`, `Feature` and `EntryPoint` of Appendix B.

```json
"generators": {
  "feature-aggregator": {
    "kind": "builtin:go-blank-imports", "select": ["Functionality"],
    "output": { "path": "internal/features/all/all.go", "header": "go", "format": "gofmt" },
    "feedsHarvest": true
  },
  "catalog": {
    "kind": "builtin:catalog-json", "select": ["Functionality", "Feature"],
    "output": { "path": "backbone/catalog.generated.json", "header": "json" }, "freshness": "semantic"
  },
  "mcp-registry": {
    "kind": "command", "run": ["node", "tools/codegen/mcp_registry.mjs"],
    "select": ["EntryPoint+prop:entryKind=mcp"], "groupBy": "group",
    "output": { "path": "src/features/{group}/generated/mcp.ts", "header": "ts" },
    "skipWhenEmpty": true, "timeout": 60, "inputs": { "files": ["tools/codegen/templates/**"] }
  },
  "db-types": {
    "kind": "external", "run": ["npx", "kysely-codegen", "--out-file", "src/db/dbtypes.ts"],
    "output": { "path": "src/db/dbtypes.ts" },
    "trigger": "manual", "freshness": "none", "unchecked": true
  }
}
```

| Field | Req. | Meaning |
|---|---|---|
| key | req | Generator id (§5.3). |
| `kind` | req | `builtin:<name>` (Appendix C), `command` (§20.6) or `external` (§20.7). |
| `select` | req for `command` and the builtins marked in Appendix C; otherwise not allowed | Selectors (§13.4) over nodes and declarations; a declaration that is part of a selected node is represented only by the node. |
| `groupBy` | opt | `none` (default) \| `group` \| `nodeType` \| `prop:<path>`. One output per group key: the node's group, type or props value (strings as-is, numbers, booleans and `null` as canonical JSON; other values give an empty key); empty for selected plain declarations and nodes lacking it. `output.targets` multiply outputs, not groups. |
| `run` | req for `command`, `external` | Argv, no shell, placeholders `{repoRoot}` and `{presetDir}` (§19.2). |
| `inputs` | opt | `{ "files"?: [masks], "env"?: [names] }`: files copied by `builtin:copy`; for `command`, the inputs that invalidate its cache (§20.6); other kinds ignore it. Masks are enumerated like directory entries (walk root, §6.2 exclusions, symlinks skipped); the matched files are read in the resolution tier (§6.1). |
| `timeout` | opt | `command`/`external`: seconds before the process is killed (default 120). |
| `output.path` / `output.dir` | exactly one | `path`: repo-relative output path with placeholders `{group}` (`groupBy: "group"`), `{nodeType}` (`groupBy: "nodeType"`), `{key}` (`groupBy: "prop:…"`, the value as a string), `{name}` (`builtin:copy`: input base name), `{target}` (each `output.targets` element). A `groupBy` other than `none` without its placeholder is `backbone/config/invalid`. Every substituted value MUST be non-empty and contain no `/` (`backbone/codegen/path-invalid` otherwise, e.g. for a selected node without a group). `dir` (`command` only, same placeholders): a directory the command fills with any files. Both define the output mask (§6.1). |
| `output.targets` | opt | Strings substituted for `{target}`; one output per target. |
| `output.header` | req if `feedsHarvest` (`backbone/config/invalid` otherwise), else opt | `go` → `// Code generated by backbone <id>. DO NOT EDIT.`; `ts` → `/** @generated by backbone <id> — do not edit. */`; `json` → top-level `"$generated": "backbone <id>"`. Inserted by the kernel: `go`/`ts` as the first line; for `json` the kernel parses the output, adds the key and re-serialises it as JCS plus LF, so `bytes` freshness compares that form. A file carries a header if its first line is the `go`/`ts` text with some `<id>` matching `[^\s]+`, or it starts with `{"$generated":"backbone <id>"`. A `json` output that is not an object, or has a top-level key sorting before `$generated`, is `backbone/codegen/conflict`. |
| `output.format` | opt | `none` (default) \| `gofmt` (the kernel formats Go output with `go/format`, the formatter it is built with). |
| `skipWhenEmpty` | opt | `true`: emit nothing for an empty selection (an existing output becomes `orphan`). |
| `trigger` | opt | `prep` (default) \| `manual` (applied only by `backbone codegen --run`; planned in every run, so its outputs get a status and never become `orphan`). |
| `freshness` | opt | `bytes` (default) \| `semantic` (canonical JSON comparison ignoring `$generated`) \| `none`. |
| `unchecked` | opt | MUST be `true` iff `freshness` is `none` (`backbone/codegen/unchecked-required` otherwise). |
| `feedsHarvest` | opt | `true` if the output changes what harvesting sees (Go aggregators); enables S7. The output is scanned only if a directory entry reaches it (§6.1). |
| `cache` | opt | `command` only: default `true` (§20.6). |

### 20.3 Ownership

- Each output path is claimed by exactly one generator (`backbone/codegen/path-conflict`).
- Outputs of `feedsHarvest` generators are scanned when a directory entry reaches them, and then appear in `files` with `generated: true` and `generator`.
- A planned output path MUST NOT name an existing file in the scan set that is not itself an output of this generator (`backbone/codegen/overwrites-source`). An existing file there without this generator's header (§20.2) is user source.

### 20.4 Determinism

Generated bytes MUST NOT depend on file-system order, map iteration order, locale, time zone or clock: iterate in IR order, use LF line endings, end with one LF, write no timestamps.

### 20.5 Output status

In S6 the kernel records an `outputs` entry (§11.10) for every planned output and every orphan:

| `derived.status` | When |
|---|---|
| `fresh` | Disk content equals the planned bytes (or, with `semantic`, the planned value). In `prep`, every written output. |
| `stale` | Disk content differs. |
| `missing` | The planned output does not exist. |
| `orphan` | A walked file (§6.1) whose first 1 KiB carries a backbone header (§20.2; outputs without a header never become orphans) naming no active generator, or naming a generator whose plan no longer contains that path. Files outside every walk are never orphans. |
| `unchecked` | `freshness: "none"`. |

Codegen never emits results; rules with `on: "output"` or `on: "repo"` decide (Appendix B). A builtin that rejects its input is the tool error `backbone/codegen/conflict`; an unknown or unimplemented builtin is `backbone/codegen/unsupported`.

### 20.6 Command generators

- The kernel runs `run` with CWD = repo root and the environment `BACKBONE_REPO_ROOT`, `BACKBONE_IR` (path of `artifacts/run/<runId>/ir.codegen.json`, the IR with tags, §11.15), `BACKBONE_GENERATOR` (id), `BACKBONE_SELECTION` (path of `artifacts/run/<runId>/selection/<id>.json`, `{ "groups": [{ "key": "<group key or empty>", "ids": [<node and declaration ids, sorted>] }] }`) and `BACKBONE_OUT` (the empty scratch directory `.backbone/artifacts/gen/<id>/`). Command generators have no control channel.
- The command writes exactly the planned paths (for `output.path`) or any files under the relative `output.dir`, inside `BACKBONE_OUT`, and exits 0. Failure to start, non-zero exit, timeout, missing or unexpected paths are the tool error `backbone/codegen/command-failed` (for external generators too).
- The kernel reads the scratch outputs into the plan and inserts headers; in `prep` it copies them to the repo, otherwise it compares (§20.5). The kernel, not the command, writes repo files.
- **Cache.** Unless `cache: false`, outputs are cached under `.backbone/cache/gen/` keyed by: the lowered generator config, the SHA-256 of the canonical body of the IR passed in, the content hashes of files matching `inputs.files`, the values of `inputs.env`, and the content hashes of argv elements that are relative paths of existing repo files, and the kernel version. A cache hit skips running the command. The cache is correct only if `inputs.files` covers everything the command reads besides the IR (its own source and imported modules included); a command that cannot declare that MUST set `cache: false`.

### 20.7 External generators

External generators wrap third-party tools that write repo files themselves (database introspection, `buf`). They MUST use `freshness: "none"` (hence `unchecked: true`). `check` never runs them. `prep` runs those with `trigger: "prep"` in S6, after writing the other outputs, in generator-id order; `backbone codegen --run <id>` runs any of them in S6; both with CWD = repo root. They cannot be `feedsHarvest` (`backbone/config/invalid`). Their declared outputs are recorded as `unchecked`.

---

## 21. Fix commands

`result.command` and directory `command` name an entry of `commands`:

```json
"commands": {
  "regen":       { "kind": "builtin", "builtin": "prep" },
  "remove-ignore-entry": { "kind": "builtin", "builtin": "remove-ignore" },
  "wrap-in-util": { "kind": "cli", "run": ["node", "tools/backbone/wrap-in-util.mjs"], "title": "Wrap in defineUtil" },
  "promote":     { "kind": "lsp", "lspCommand": "hoc.promoteToFunctionality", "title": "Promote" }
}
```

1. Commands run only when explicitly invoked: `backbone fix` or a user-selected LSP code action. Never during `check`, `prep` or `report`.
2. `kind`: `builtin` (`prep`, run once per `fix` after the other commands as S1–S7 of `prep` without hooks, tags carried over; `add-ignore`, `remove-ignore`; the last two edit only the array literal of the `ignore` key in the root module's default export object: `add-ignore` appends `{ id: "<ruleId with / replaced by ->-<n>", <subject>, rules: ["<ruleId>"], reason: "TODO" }` (smallest free *n* ≥ 1; the result's `ruleId`, else its `code`; subject `declaration` if the result has one, else `node` with the exact `nodeId` (plus `edgeTo: "node:<edge.to>"` for edge results), else `target`, else `file`; keys in this order, strings as JSON, on one line after the last element with its indentation, or the `ignore` key's indentation plus two spaces, and a trailing comma; without an `ignore` key it adds the line `ignore: [<entry>],` as the object's last property, indented like the others (an empty object: two spaces deeper than its line); kernel-fault results fail), `remove-ignore` removes the entry named by an `ignoreEntry` result; if `ignore` is not such a literal, or the entry comes from a preset, a spread or another module, the command fails with a message and changes nothing), `cli` (argv without shell, CWD = repo root, placeholders `{repoRoot}` and `{presetDir}`), `lsp` (returned to the client as an LSP `Command`).
3. Input: `{ "irVersion", "result": <result>, "repoRoot": ".", "configPath": "backbone.config.mts", "dryRun": <bool> }` on stdin (`cli`) or as `arguments[0]` (`lsp`). Environment for `cli`: `BACKBONE_REPO_ROOT`, `BACKBONE_IR` (under `backbone fix`: `artifacts/run/<runId>/ir.fix.json`, the first run's final IR, written before the commands run and deleted after them, also with `--dry-run`; from an LSP code action: `ir.json` of the last full run), `BACKBONE_DRY_RUN` (`1` or unset).
4. With `dryRun` a command MUST NOT write and SHOULD print a unified diff. Exit 0 means success.
5. Commands MUST be idempotent. `fix` invokes a command once per matching result, in result order, at most one command per result, then re-runs the states given in §16.2 (re-reading the configuration, without hooks) and reports which results are gone. It prints one line per invoked command (`<command> <ruleId> <file>: ok | failed | skipped`; `lsp` commands are skipped) and then the second run's output, and exits with the second run's exit code; a failed command (including one that cannot be started) does not stop the others; commands MUST NOT invoke `backbone`, whose lock `fix` holds. With `--dry-run` the first run is a complete `check` (artifacts, output and exit code), followed by the commands' diffs, and there is no re-run.

---

# Part III. Tooling

## 22. Output, reports and LSP

### 22.1 Console output

- `--format text` (default) prints one line per unsuppressed result, in evaluation order: `<location> <severity> <ruleId>: <text>`, where `<location>` is `path:line:col` from the result's `file` and `range.start` (or the node's `file`/`range` when the result has only `nodeId`; `path` alone for file results; `-` without a location) and `<text>` is `detail` if present, else `message`. A summary line follows. `--show-suppressed` also prints suppressed results, marked `(suppressed: <ignoreIds>)`.
- `--format json` prints the evaluation output (§17).

### 22.2 Reports

`backbone report` writes `.backbone/reports/backbone-report.json` (the evaluation output plus `graph` counts, `hooks` and `outputs` summaries) and `backbone-report.md`, a readable rendering of the same content with links to the graph artifacts. Reports are not conformance artifacts.

### 22.3 LSP

`backbone lsp` speaks LSP over stdio.

- **Startup.** Housekeeping (S0) once (§3.5 applies), then a full run in the background.
- **Full runs** are S1–S11 without reports and console output, writing artifacts like `check` (with the lock and config-line removal of §3.8). They happen at startup, after each save and after a change to a config module, debounced by 1000 ms; a newer request cancels a running one that has not reached S11: the cancelled run terminates its hooks, deletes its run directory and writes no artifacts (hook logs and crash reports it already wrote remain). Only hooks with `runIn` `lsp` or `both` run. Full runs never use `overlays` (§6.5).
- **File-local results** are recomputed for an open buffer on change (debounced by 250 ms), using the buffer text (as an adapter overlay) and, from the last full IR, the nodes and ids of other files and duplicate-id resolution: broken-code syntax diagnostics, directory containment and import rules, and `on: "declaration"` / `on: "file"` rules whose predicates and placeholders read no `derived`, `tags`, `caller`, `callee`, `edge`, `owner`, `parent` or `repo` paths. All other results are **graph-wide** and come from the last full run.
- **Freshness.** For each open file, graph-wide diagnostics are shown according to `lsp.graphDiagnostics`: `"withholdStaleFiles"` (default; withheld while the buffer's content hash differs from the file's `contentHash` in the last full IR), `"showStale"` (shown with the suffix " (stale)"), or `"off"`. The server sends a `backbone/irStatus` notification with the age and freshness of the last full run.
- **Presentation.** Severity maps to LSP Error/Warning/Information; `code` = result `code`; `source` = `"backbone"`; results with `command` offer `quickfix` code actions (§21). Suppressed results are hidden unless `lsp.showSuppressed` is `true` (then Hint with tag `Unnecessary`). Partial-run rules apply (§14.4).
- Files outside the scan set get no diagnostics.

---

## 23. Performance and caching

- **Guarantee.** Caches are optional: the harvest cache below and the command-generator cache (§20.6). A warm run's artifacts MUST be byte-identical to a cold run's (`--no-cache`, or `.backbone/cache/` deleted), provided command generators declare complete `inputs` (§20.6). An implementation may skip any cache.
- **Read set.** For each unit the adapter MUST report as `reads` (`[{ "path", "sha256" }]`) every file it read and every path it probed for the unit's records, wherever it lies (repo paths relative, others absolute), with `"sha256:<hex>"` of the bytes read or `null` if absent; a listed directory has a path ending in `/` and a hash over its sorted entry names joined by `\n`. This includes gitignored build outputs (`dist/*.d.ts`), `node_modules` files and configuration above the repo root (tsconfig `extends`, `go.mod`, `go.work`). The kernel drops entries below the `immutableRoots` of the adapter's `--describe` output (§6.4) and sorts the rest. An adapter that cannot observe or hash some read (such as one made by a toolchain subprocess) marks the unit `uncacheable: true`.
- **Harvest cache.** Adapter `file` records (with their diagnostics) are cached per unit. A unit's key is SHA-256 over its read set, the sorted paths of the full scan set, the canonical lowered configuration, the environment variables of §11.1, the absolute repo root, and the kernel, adapter and toolchain versions. A unit is cached only if its request ended with an `end` record, without crash, timeout or protocol violation, every member got a `file` record that is not `unreadable`, and the unit is not `uncacheable`. On a warm run the kernel recomputes each cached unit's key from disk (re-hashing every read path); `emit` holds the members of every unit whose key changed, plus scanned files in no cached unit. If the response's `unit` records differ from the ones used, the kernel sends one more request emitting the members of every differing unit. Overlay requests and request-level output are never cached.
- **Helpers.** Indirect occurrences (§10.4) are derived in every run from all file records, cached or fresh, and are never cached themselves. A helper's body is in its own file's record and a caller's record names only the helper's declaration id, so a changed helper re-emits the units whose read set contains it, and warm runs equal cold runs.
- **Audit** *(informative)*. Every input that can change adapter output, and what covers it: every file read anywhere, configuration and dependencies included (read set); files created where a probe failed (`null` entries); files added to a directory (listings); the toolchain, its standard library and the Go module cache (versions and `immutableRoots`; the module cache is checked against `go.sum`); reads an adapter cannot observe (`uncacheable`); which files are scanned (scan-set paths); helper bodies in other files (collapsed from current records, never cached); settings, constructors, `typeErrors` and `scope` (configuration); `GO*` and other consulted variables (environment); absolute paths (repo root); `emit` and batching (emit independence, §6.5); unsaved buffers and failed requests (never cached); time, OS, locale and scheduling (determinism, §6.5).
- **No full type check by default** (§6.7). Symbol resolution uses the checker lazily, only where classification, props extraction and references need it.
- **Hooks run once per run** (§16); file-change detection compares stat data (§19.10). **Command generators** are cached (§20.6).
- **Targets** (SHOULD, on a scan set of 10 000 source files, excluding hook and command-generator time): warm `check` with at most 1 % of files changed within 10 s; cold `check` within 2 minutes; LSP file-local diagnostics within 300 ms after the debounce; peak memory under 2 GB (kernel and adapters together).
- Parallelism MUST NOT change outputs.

## 24. Conformance

- The suite has two layers. **Adapter fixtures** are `{ request, source tree, adapter and toolchain version }` with the expected adapter output (§6.5) as golden NDJSON; an adapter conforms if its output matches after parsing each record as JSON. **Kernel fixtures** are `{ backbone.config.mts, source tree, pinned adapter versions }` with expected canonical bodies of `ir.json`, `evaluation.json`, `graph.json` and crash reports, exact `graph.mmd` and `graph.dot`, generated files, `.gitignore` and created config bytes where relevant, stdout of `backbone ir`, and the exit code.
- The kernel conforms if its outputs match byte for byte (canonical bodies for JSON artifacts, §11.1). Kernel fixtures MAY replay recorded adapter output instead of running adapters, so the kernel can be tested without toolchains.
- **Profiles.** `core` (§1–§18, §21, the TS and Go adapters), `hooks` (§19, with deterministic test hooks shipped with the suite), `codegen-core` (`builtin:catalog-json`, `builtin:copy`, command generators, status), optional builtin profiles (Appendix C), `lsp` (§22.3), `runtime` (Part IV), `dart` (when its catalog exists). Configs using an unimplemented builtin are rejected (`backbone/codegen/unsupported`).
- **Required fixture areas.** Every normative rule of Parts I–III has at least one kernel fixture, and so has every example that states its context. The suite also covers these cross-cutting properties: warm runs equal cold runs after a change to each input in the §23 audit, including request-level output; emit independence (every record is identical when emitted alone or with all of `scope`); empty configuration for every command (§2.3); exit-code precedence (§15.7); tool-error artifact cleanup (§15.2); and reserved characters in every composite key (§1).
- **Recommended preset is silent on a correct repo.** Kernel fixture with no `tsconfig.json` or `package.json` (fallback program, §6.6). Each `src/billing/` file imports its constructor from `"../backbone/define"`; every props object also ends with `documentation: { summary: "S" }`. The fixture asserts only: no results, exit code 0.

```text
backbone.config.mts   import recommended from "backbone/presets/recommended";
                      export default { presets: [recommended], directories: [{ id: "src", path: "src", canNotContain: [] }],
                        scan: { languages: { ts: { constructors: [ /* for T in Feature, Artifact, DbFunction, Functionality, EntryPoint: */
                          { module: "./src/backbone/define", export: "defineT", nodeType: "T" } ] } } } };
src/backbone/define.ts  export const defineT = (p: any) => p;   (one line per T, in the order above)
src/billing/feature.ts  export const billing = defineFeature({ id: "billing" });
src/billing/terms.ts    export const terms = defineArtifact({ id: "billing.terms", feature: "billing" });
src/billing/rows.ts     export const rows = defineDbFunction({ id: "billing.rows", effect: "read" });
src/billing/plans.ts    import { rows } from "./rows";
                        export const plans = defineFunctionality({ id: "billing.plans", effect: "read", feature: "billing",
                          inputSchema: {}, outputSchema: {}, tools: [rows], handler: () => rows() });
src/billing/api.ts      import { plans } from "./plans";
                        export const api = defineEntryPoint({ id: "billing.api", target: plans });
```
- **Helper collapse.** The §10.5 example cold, and warm after each of: editing only `src/helpers.ts` so that `h1` calls `b` directly, and deleting `src/helpers.ts`; each warm run equals the cold run of the same tree.
- **No implicit rules.** Implementations MUST NOT apply any rule, preset, generator or hook the configuration does not include: a config without rules gives no rule results, even over cycles, orphans or stale outputs.

---

## 25. Code table

All kernel-emitted ids. "Threshold" means: affects the exit code when the final severity is at or above the fail threshold (§15.7). Severities are defaults (§5.6).

| Id | Class | Default severity | Exit effect | Ignorable | Section |
|---|---|---|---|---|---|
| `backbone/ts/ts<N>`, `backbone/go/syntax`, `backbone/go/type`, `backbone/go/load`, `backbone/dart/<code>` | brokenCode | `failures.brokenCode` (warning) | 1 at threshold | yes | §15.3 |
| `backbone/harvest/unreadable`, `backbone/harvest/dependency-missing` | brokenCode | `failures.brokenCode` (warning) | 1 at threshold | yes | §6.7, §15.3 |
| `backbone/node/invalid-id`, `backbone/node/duplicate-id`, `backbone/node/unresolved-owner` | brokenCode | `failures.brokenCode` (warning) | 1 at threshold | yes | §8.3, §8.6 |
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
| `backbone/config/no-directories`, `node-type-overlap`, `stale-reference`, `directory-symlink`, `constructor-unmatched` | diagnostic | warning | 1 at threshold | yes | §2.3, §8.1, §5.3, §6.1, §6.7 |
| `backbone/config/invalid`, `unknown-key`, `not-static`, `syntax-error`, `import-cycle`, `import-not-found`, `parser-missing` | tool error | — | 2 | no | §4, §6.4, §6.5 |
| `backbone/config/preset-cycle`, `preset-name-conflict`, `preset-conflict`, `duplicate-id`, `unknown-reference` | tool error | — | 2 | no | §5 |
| `backbone/config/rule-invalid`, `predicate-invalid`, `selector-invalid`, `selector-unknown-type` | tool error | — | 2 | no | §13 |
| `backbone/config/directories-mode-invalid`, `directories-duplicate`, `directories-case-conflict`, `directories-invalid` | tool error | — | 2 | no | §6.2, §13.7 |
| `backbone/ignore/forbidden` | tool error | — | 2 | no | §14.3 |
| `backbone/gitignore/markers-invalid` | tool error | — | 2 | no | §3.3 |
| `backbone/codegen/path-conflict`, `path-invalid`, `overwrites-source`, `unchecked-required`, `conflict`, `command-failed`, `unsupported` | tool error | — | 2 | no | §20 |
| `backbone/hook/timeout` (`onTimeout: "fail"`) | tool error | — | 2 | no | §19.5 |
| `backbone/tool/io`, `backbone/tool/usage`, `backbone/tool/crash` | tool error | — | 2 | no | §15.2 |

Ids in a row that start without `backbone/` continue the prefix of the first id in that row (`unknown-key` is `backbone/config/unknown-key`). Config rule results and hook results (`hook/<name>`) exit 1 at threshold and are ignorable unless `ignorePolicy.forbid` lists them.

---

# Appendix A. Schemas (normative)

The schemas use TypeScript type notation. A property marked `?` is optional and follows the omission rule of §11.2; every other property is required and always present. Constraints that types cannot express are stated in the referenced sections. The `backbone` package ships the same schemas as JSON Schema (draft 2020-12) under `backbone/schemas/` (`config.schema.json`, `ir.schema.json`, `evaluation.schema.json`, `crash.schema.json`, `graph.schema.json`), generated from these definitions; the conformance suite validates every artifact against them.

## A.1 Configuration

```ts
type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
type Severity = "error" | "warning" | "info";
type Selector = string;                                    // §13.4
type EdgeKind = "call" | "invokesTool" | "owns" | "composes";
type Op = "exists" | "notExists" | "equals" | "notEquals" | "in" | "notIn"
        | "matches" | "lt" | "lte" | "gt" | "gte" | "contains";
type Predicate =
  | { operand: string; op: Op; value?: Json | { $ref: string } }   // value required except for exists/notExists
  | { allOf: Predicate[] } | { anyOf: Predicate[] } | { not: Predicate };

interface BackboneConfig {
  version?: 1;
  presets?: Preset[];
  scan?: Scan;
  nodeTypes?: { [nodeType: string]: NodeType };            // keys: ^[A-Z][A-Za-z0-9]*$
  groups?: { idSegments: number; nodeType?: string };       // idSegments >= 1
  effects?: { [callerEffect: string]: string[] };
  directories?: DirectoryEntry[];
  rules?: Rule[];
  overrides?: Overrides;                                    // root only
  commands?: { [id: string]: Command };
  generators?: { [id: string]: Generator };
  ignore?: IgnoreEntry[];
  ignorePolicy?: { forbid?: string[] };
  hooks?: Hook[];
  lsp?: { graphDiagnostics?: "withholdStaleFiles" | "showStale" | "off"; showSuppressed?: boolean };
  limits?: { tagBytesPerTarget?: number; tagBytesPerHook?: number; controlLineBytes?: number; adapterTimeout?: number };
  failures?: { brokenCode?: Severity | "off"; kernelFault?: "error" | "warning" };
}                                                           // plus ignored "x-*" keys
interface Preset extends Omit<BackboneConfig, "overrides"> { name: string }   // ^[a-z][a-z0-9-]*$

interface Scan {
  typeErrors?: "syntax" | "report";
  languages?: { ts?: TsLanguage; go?: GoLanguage; dart?: { extensions?: string[] } };
}
interface TsLanguage {
  extensions?: string[]; tsconfig?: string[];
  constructors?: { module: string; export: string; nodeType: string; propsArg?: number; defaultProps?: { [k: string]: Json } }[];
  functionWrappers?: { module: string; export: string }[];
  bindNamedImplementations?: boolean;
}
interface GoLanguage {
  extensions?: string[]; modules?: string[];
  goos?: string; goarch?: string; cgo?: boolean; buildTags?: string[];
  constructors?: { package: string; func?: string; type?: string; nodeType: string; propsArg?: number; defaultProps?: { [k: string]: Json } }[];
  factoryReturnTypes?: { type: string; nodeType: string }[];   // type: [*]<import path>.<TypeName>
  bindNamedImplementations?: boolean;
}
interface NodeType {                                        // constructor-based, or primitive with select (§8.1)
  select?: Selector[];                                      // languagePrimitives.… terms only
  slots?: { id?: string; effect?: string; owner?: string };
  edges?: { [propsPath: string]: EdgeKind };
  entry?: boolean;
  rules?: NodeRule[];
}
interface Condition {
  canCall?: Selector[]; canNotCall?: Selector[]; canBeCalledBy?: Selector[]; canNotBeCalledBy?: Selector[];
  where?: Predicate; edges?: EdgeKind[]; source?: "declared" | "observed" | "any";
}
interface NodeRule {
  id: string; subject?: Selector | Selector[]; condition: Condition;
  result: { message: string; severity: Severity; command?: string; code?: string };
}
interface Rule extends NodeRule {
  on?: "node" | "edge" | "file" | "declaration" | "import" | "output" | "ignoreEntry" | "package" | "repo";
}
interface DirectoryEntry {
  id: string; path: string;
  ignore?: true; canContain?: Selector[]; canNotContain?: Selector[];      // exactly one of the three
  imports?: { forbid?: { target: string; external?: boolean; reason: string; typeOnly?: "forbid" | "allow" }[];
              allow?: (string | { target: string; external: true })[] };
  extends?: boolean; severity?: Severity; message?: string; command?: string;
}
interface IgnoreEntry {
  id: string;
  node?: string; declaration?: { file: string; name: string }; file?: string; target?: { kind: string; key?: string };  // exactly one
  rules: string[]; edgeTo?: Selector; reason: string; owner?: string; downgradeTo?: "warning" | "info";
}
interface Hook {
  name: string; command: string[]; timeout?: number;
  onTimeout?: "warn-and-continue" | "fail"; runIn?: "cli" | "lsp" | "both"; env?: { [k: string]: string };
}
type Command =
  | { kind: "builtin"; builtin: "prep" | "add-ignore" | "remove-ignore"; title?: string }
  | { kind: "cli"; run: string[]; title?: string }
  | { kind: "lsp"; lspCommand: string; title?: string };
interface Generator {
  kind: string;                                             // "builtin:<name>" | "command" | "external"
  select?: Selector[]; groupBy?: string; run?: string[];
  inputs?: { files?: string[]; env?: string[] }; timeout?: number;
  output: { path?: string; dir?: string; targets?: string[]; header?: "go" | "ts" | "json" /* required when feedsHarvest */; format?: "none" | "gofmt" };
  skipWhenEmpty?: boolean; trigger?: "prep" | "manual"; freshness?: "bytes" | "semantic" | "none";
  unchecked?: boolean; feedsHarvest?: boolean; cache?: boolean;
}
interface Overrides {
  rules?: { [ruleId: string]: Severity | "off" };
  hooks?: { [hookName: string]: "off" | { timeout?: number; onTimeout?: "warn-and-continue" | "fail"; runIn?: "cli" | "lsp" | "both"; env?: { [k: string]: string } } };
  generators?: { [generatorId: string]: "off" };
}
```

The **lowered configuration** (`config.json`) has the shape of `BackboneConfig` without `presets` and `version`, with qualified ids, resolved references, and `source: string` added to every rule, directory entry, ignore entry, hook, generator, command, constructor and node type (§5.7).

## A.2 IR

```ts
type Pos = [number, number];                                // 1-based line, column (code points)
interface Range { start: Pos; end: Pos }                    // end exclusive
type Tags = { [hookName: string]: Json };

interface IR {
  irVersion: "1.0"; configHash: string;
  files: FileEntry[]; nodes: Node[]; edges: Edge[]; imports: Import[];
  packages?: Package[]; outputs?: Output[]; tags?: Tags;
  derived: { harvestErrorCount: number; brokenCodeCount: number; kernelFaultCount: number; codegenConverged?: boolean };
  errors?: (ErrorEntry & { file?: string })[];
  meta: Meta;
}
interface Meta {
  kernel: { name: "backbone"; version: string };
  adapters: AdapterInfo[];                                  // sorted by language
  runId: string; stage: "hooks" | "codegen" | "final";
}
interface AdapterInfo {
  language: "ts" | "go" | "dart"; adapter: string; adapterVersion: string; protocol: number;
  toolchain?: { name: string; version: string };            // omitted when the adapter found none
}
interface FileEntry {
  path: string; language: "ts" | "go" | "dart" | "other"; contentHash: string;
  declarations?: Declaration[]; generated?: true; generator?: string; skipped?: "build-constraints";
  unsupported?: { kind: string; range?: Range }[]; errors?: ErrorEntry[]; tags?: Tags;
  derived: { nodeCount: number; nodesByType?: { [t: string]: number }; covered: boolean;
              harvestError: boolean; brokenCode: boolean; kernelFault: boolean };
}
interface ErrorEntry { class: "code" | "kernel"; id: string; syntax?: true; range?: Range; detail?: string }
interface Declaration {
  id: string; name: string; primitive: string; exported: boolean; range: Range;
  member?: true; container?: string; component?: true; nodeId?: string; tags?: Tags;
}
interface NodeDerived {
  callers: { count: number; ids: string[]; sameGroupCount?: number };
  callees: { count: number }; isLeaf: boolean; callDepth: number;
  inCycle: boolean; cycleId?: string; reachableFromEntry: boolean; depthFromEntry?: number;
}
interface Node {
  id: string; type: string; file: string; range: Range;
  declaration?: string; props?: Json; group?: string; owner?: string; parents?: string[]; tags?: Tags;
  derived: NodeDerived & {
    owners: { count: number }; owned: { count: number; byType?: { [t: string]: number } };
    groupKnown?: boolean; ownerEffect?: string };
}
interface Edge {
  from: string; to: string; kind: "call" | "invokesTool" | "owns" | "composes";
  sources: ("declared" | "observed")[];
  locations: { file: string; range: Range; via: "call" | "reference" | "declared"; through?: { declaration: string; range: Range }[] }[];
  tags?: Tags;
  derived: { unresolved: boolean; indirect?: boolean; effectAllowedImmediate?: boolean; effectAllowedChain?: boolean };
}
interface Import {
  file: string; range: Range; specifier: string;
  resolved?: string; external?: string; unresolved?: true; typeOnly?: true; reexport?: true;
}
interface Package { path: string; importPath?: string; name?: string; derived: { nodeCount: number; nodesByType?: { [t: string]: number } } }
interface Output { generator: string; path: string; derived: { status: "fresh" | "stale" | "missing" | "orphan" | "unchecked" } }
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
  nodeId?: string; declaration?: string; file?: string; range?: Range;
  edge?: { from: string; to: string; kind: string; sources: string[] };
  target?: { kind: string; key?: string };
  command?: string; data?: Json; ignoreIds?: string[]; originalSeverity?: Severity;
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

## A.6 Adapter protocol, version 1 (§6.5)

```ts
interface HarvestRequest {
  protocol: 1; op: "harvest"; repoRoot: string; language: "ts" | "go" | "dart";
  scope: string[]; emit: string[];                           // emit ⊆ scope, both sorted
  settings: Json; typeErrors: "syntax" | "report";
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
  constructor?: EntryRef;
  props?: Json;                                             // §8.2, nested calls as { $expr: "node", constructor, range, text, props }
  propRanges?: { [propsPath: string]: Range };              // §8.2
  boundTo?: string; boundToNested?: (string | number)[] | null; // R5
}
type EntryRef = { list: "constructors" | "functionWrappers" | "factoryReturnTypes"; index: number };
interface AdapterReference {
  from: string; fromNested: (string | number)[] | null; to: string;   // to: declaration id of a scoped file
  range: Range; via: "call" | "reference"; chain: number; index: number;
}
interface DiagnosticRecord { record: "diagnostic"; id: string; path?: string; range?: Range; syntax?: true; detail?: string }
interface HarvestEnd { record: "end"; files: number; unresolvedConstructors: EntryRef[] }

interface ParseRequest { protocol: 1; op: "parse"; files: string[] }   // absolute paths
type ParseRecord =
  | { record: "syntax"; path: string; tree: Json | null; errors: { range: Range; message: string }[] }
  | { record: "end"; files: number };
```

**Parse tree subset.** The kernel reads only these TypeScript-ESTree node types and fields: `Program` (`body`); `ImportDeclaration` (`importKind`, `specifiers`, `source`); `ImportDefaultSpecifier`, `ImportNamespaceSpecifier`, `ImportSpecifier` (`local`, `imported`, `importKind`); `ExportDefaultDeclaration` (`declaration`); `ExportNamedDeclaration` (`declaration`, `specifiers`, `source`, `exportKind`); `ExportSpecifier` (`local`, `exported`); `VariableDeclaration` (`kind`, `declarations`); `VariableDeclarator` (`id`, `init`); `Identifier` (`name`); `Literal` (`value`, `raw`, `regex`, `bigint`; numbers are converted from `raw`; a literal with `regex` or `bigint` is `backbone/config/not-static`); `TemplateLiteral` (`quasis`, `expressions`) and `TemplateElement` (`value.cooked`); `ObjectExpression` (`properties`); `Property` (`key`, `value`, `computed`, `shorthand`, `method`, `kind`); `SpreadElement` (`argument`); `ArrayExpression` (`elements`); `UnaryExpression` (`operator`, `argument`); `MemberExpression` (`object`, `property`, `computed`); `TSAsExpression`, `TSSatisfiesExpression`, `TSNonNullExpression`, `TSTypeAssertion` (`expression`); type-only declarations (`TSTypeAliasDeclaration`, `TSInterfaceDeclaration`, `TSDeclareFunction`, `TSModuleDeclaration`, kind `type`), which are skipped. `export { x as default }` counts as the default export.

# Appendix B. The `recommended` preset (normative)

`backbone/presets/recommended` (preset name `recommended`) is embedded in the kernel exactly as below (§4.3). Constructors are repo-specific and added by the repo (§7.5). All ids are qualified as `recommended/<id>` after lowering.

```json
{
  "name": "recommended",
  "nodeTypes": {
    "Feature":       { "slots": { "id": "id" },
                       "rules": [ { "id": "feature-executes-nothing", "condition": { "canCall": [], "edges": ["call", "invokesTool"] },
                                    "result": { "message": "Feature '{id}' must not execute anything.", "severity": "error" } } ] },
    "Functionality": { "slots": { "id": "id", "effect": "effect", "owner": "feature" },
                       "edges": { "calls": "call", "children": "composes", "tools": "owns", "validators": "owns" } },
    "Validator":     { "slots": { "id": "id", "effect": "effect" } },
    "DbFunction":    { "slots": { "id": "id", "effect": "effect" } },
    "Util":          { "slots": { "id": "id", "effect": "effect" } },
    "EntryPoint":    { "slots": { "id": "id" }, "edges": { "target": "call" }, "entry": true },
    "Artifact":      { "slots": { "id": "id", "owner": "feature" } }
  },
  "groups": { "idSegments": 1, "nodeType": "Feature" },
  "effects": {
    "write": ["write", "read", "telemetry", "pure"], "read": ["read", "telemetry", "pure"],
    "telemetry": ["read", "telemetry", "pure"], "pure": ["pure"]
  },
  "commands": {
    "regen": { "kind": "builtin", "builtin": "prep" },
    "remove-ignore-entry": { "kind": "builtin", "builtin": "remove-ignore" }
  },
  "rules": [
    { "id": "effect-chain", "on": "edge", "condition": { "where": { "operand": "edge.derived.effectAllowedChain", "op": "equals", "value": false } }, "result": { "message": "'{from}' ({value:caller.props.effect}) may not reach '{to}' ({value:callee.props.effect}).", "severity": "error" } },
    { "id": "owned-effect", "on": "node", "subject": ["Validator", "DbFunction", "Util"], "condition": { "where": { "anyOf": [{ "allOf": [{ "operand": "node.derived.ownerEffect", "op": "in", "value": ["read", "telemetry"] }, { "operand": "node.props.effect", "op": "equals", "value": "write" }] }, { "allOf": [{ "operand": "node.derived.ownerEffect", "op": "equals", "value": "pure" }, { "not": { "operand": "node.props.effect", "op": "equals", "value": "pure" } }] }] } }, "result": { "message": "'{id}' has a stronger effect than its owner.", "severity": "error" } },
    { "id": "internal-visibility", "on": "node", "subject": "prop:visibility=internal", "condition": { "canBeCalledBy": ["relation:ancestor", "relation:descendant", "relation:sibling"] }, "result": { "message": "'{from}' may not call internal '{to}'.", "severity": "error" } },
    { "id": "tool-single-owner", "on": "node", "subject": ["Validator", "DbFunction", "Util"], "condition": { "where": { "not": { "operand": "node.derived.owners.count", "op": "equals", "value": 1 } } }, "result": { "message": "'{id}' must have exactly one owner.", "severity": "error" } },
    { "id": "tool-called-only-by-owner", "on": "node", "subject": ["Validator", "DbFunction", "Util"], "condition": { "canBeCalledBy": ["relation:owner"], "edges": ["call", "invokesTool"] }, "result": { "message": "'{from}' may not call '{to}', which it does not own.", "severity": "error" } },
    { "id": "util-pure", "on": "node", "subject": "Util", "condition": { "where": { "not": { "operand": "node.props.effect", "op": "equals", "value": "pure" } } }, "result": { "message": "Util '{id}' must be pure.", "severity": "error" } },
    { "id": "dbfunction-effect", "on": "node", "subject": "DbFunction", "condition": { "where": { "not": { "operand": "node.props.effect", "op": "in", "value": ["read", "write"] } } }, "result": { "message": "DbFunction '{id}' must be read or write.", "severity": "error" } },
    { "id": "leaf-db-backing", "on": "node", "subject": "Functionality", "condition": { "where": { "allOf": [{ "operand": "node.derived.isLeaf", "op": "equals", "value": true }, { "not": { "operand": "node.props.effect", "op": "equals", "value": "pure" } }, { "operand": "node.derived.owned.byType.DbFunction", "op": "notExists" }] } }, "result": { "message": "Leaf '{id}' has an effect but owns no DbFunction.", "severity": "warning" } },
    { "id": "schemas-declared", "on": "node", "subject": "Functionality", "condition": { "where": { "anyOf": [{ "operand": "node.props.inputSchema", "op": "notExists" }, { "operand": "node.props.outputSchema", "op": "notExists" }] } }, "result": { "message": "'{id}' must declare input and output schemas.", "severity": "warning" } },
    { "id": "docs-summary", "on": "node", "subject": ["Feature", "Functionality", "Validator", "DbFunction", "Util", "EntryPoint", "Artifact"], "condition": { "where": { "operand": "node.props.documentation.summary", "op": "notExists" } }, "result": { "message": "'{id}' has no documentation summary.", "severity": "info" } },
    { "id": "dag-cycle", "on": "node", "condition": { "where": { "operand": "node.derived.inCycle", "op": "equals", "value": true } }, "result": { "message": "'{id}' is part of a cycle ({value:node.derived.cycleId}).", "severity": "error" } },
    { "id": "orphan-node", "on": "node", "subject": ["Functionality", "Validator", "DbFunction", "Util"], "condition": { "where": { "operand": "node.derived.reachableFromEntry", "op": "equals", "value": false } }, "result": { "message": "'{id}' is not reachable from an entry point.", "severity": "warning" } },
    { "id": "unknown-group", "on": "node", "condition": { "where": { "operand": "node.derived.groupKnown", "op": "equals", "value": false } }, "result": { "message": "'{id}' belongs to an unknown feature.", "severity": "error" } },
    { "id": "undeclared-call", "on": "edge", "condition": { "where": { "allOf": [{ "operand": "edge.kind", "op": "equals", "value": "call" }, { "operand": "edge.sources", "op": "equals", "value": ["observed"] }] } }, "result": { "message": "'{from}' calls '{to}' without declaring it.", "severity": "warning" } },
    { "id": "unused-call-edge", "on": "edge", "condition": { "where": { "allOf": [{ "operand": "edge.kind", "op": "equals", "value": "call" }, { "operand": "edge.sources", "op": "equals", "value": ["declared"] }, { "operand": "edge.derived.unresolved", "op": "equals", "value": false }, { "operand": "caller.type", "op": "equals", "value": "Functionality" }] } }, "result": { "message": "'{from}' declares a call to '{to}' it never makes.", "severity": "warning" } },
    { "id": "stale-call-ref", "on": "edge", "condition": { "where": { "operand": "edge.derived.unresolved", "op": "equals", "value": true } }, "result": { "message": "'{from}' declares '{to}', which is not a node.", "severity": "error" } },
    { "id": "one-functionality-per-package", "on": "package", "condition": { "where": { "operand": "package.derived.nodesByType.Functionality", "op": "gt", "value": 1 } }, "result": { "message": "Package '{id}' has more than one Functionality.", "severity": "warning" } },
    { "id": "codegen-stale", "on": "output", "condition": { "where": { "operand": "output.derived.status", "op": "in", "value": ["stale", "missing"] } }, "result": { "message": "Generated output '{id}' is {value:output.derived.status}.", "severity": "error", "command": "regen" } },
    { "id": "codegen-orphan", "on": "output", "condition": { "where": { "operand": "output.derived.status", "op": "equals", "value": "orphan" } }, "result": { "message": "Generated output '{id}' has no generator.", "severity": "warning" } },
    { "id": "codegen-unchecked", "on": "output", "condition": { "where": { "operand": "output.derived.status", "op": "equals", "value": "unchecked" } }, "result": { "message": "Generated output '{id}' is not checked.", "severity": "info" } },
    { "id": "codegen-not-converged", "on": "repo", "condition": { "where": { "operand": "repo.derived.codegenConverged", "op": "equals", "value": false } }, "result": { "message": "Code generation did not converge.", "severity": "error" } },
    { "id": "ignore-stale", "on": "ignoreEntry", "condition": { "where": { "operand": "ignoreEntry.status", "op": "equals", "value": "stale" } }, "result": { "message": "Ignore entry '{id}' matches nothing.", "severity": "warning", "command": "remove-ignore-entry" } },
    { "id": "ignore-unreachable", "on": "ignoreEntry", "condition": { "where": { "operand": "ignoreEntry.status", "op": "equals", "value": "unreachable" } }, "result": { "message": "Ignore entry '{id}' cannot be checked.", "severity": "info" } }
  ]
}
```

# Appendix C. Builtin generator kinds

| Kind | Profile | `select` | Output |
|---|---|---|---|
| `builtin:catalog-json` | codegen-core | req | Canonical JSON `{ "nodes": [ { "id", "type", "file", "range", "group"?, "props"? } ] }` of the selected nodes in IR order (plus `$generated` with `header: "json"`). |
| `builtin:copy` | codegen-core | — | Byte copies of the files matching `inputs.files` (in path order) to each expanded `output.path`. |
| `builtin:inventory-json` | optional | — | Canonical JSON `{ "files": [ { "path", "language", "nodeCount", "covered" } ] }` of all IR files. |
| `builtin:docs-json` | optional | req | Canonical JSON of the selected nodes' `props.documentation` values, keyed by node id. |
| `builtin:missing-docs-stubs` | optional | req | One Markdown file per group key with a stub per selected node without `props.documentation.summary`; e.g. `groupBy: "nodeType"` and `output.path` `docs/stubs/{nodeType}.md`. |
| `builtin:go-blank-imports` | optional | req | A Go file blank-importing the packages that define the selected nodes, sorted by import path. |
| `builtin:go-register-tests` | optional | req | Per-group `register_test.go` files (`groupBy: "group"`). |
| `builtin:go-chi-adapters`, `builtin:grpc-compose` | optional | req | chi route mounts (from `props.route`) / a gRPC compose list for the selected nodes. |

Optional profiles define their exact output bytes with conformance fixtures.

---
## Open Items

None.

## Deferred

- **Cross-language edges.** How calls or imports between languages (e.g. Dart and Go) are resolved, and whether cross-language `call` edges exist.
- **Primitive catalogs beyond TS and Go**, starting with Dart/Flutter (widgets as components, `part` / `part of`, top-level getters). Dart declaration identity is sketched in §9.5; Dart files are recorded as unsupported until the catalog exists.
- **Imports in the graph visualisation.** Whether file imports appear as graph edges.

## Changelog

- **v3.9.** Open Item 1 decided: paths through untracked helpers collapse into node-to-node edges, and helpers are never nodes (§10.4, §10.5). Indirect contributions count as `observed`; their locations carry `through`; the edge fact `indirect` marks edges reached only through helpers. Adapter protocol unchanged (version 1); the recommended preset is unchanged.
