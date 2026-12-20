# Roadmap

Milestones are worked in order. Each one ends with a review before the
next one starts. The [docs](docs/index.md) describe what exists today;
this file only describes what comes next.

## 1. Backbone on the backbone

Run Backbone on this repository with rules as strict as the ones in
mevzuat-rag, so this repository is the reference implementation of a
Backbone-checked codebase. A first trial already found two tool bugs:
the Go adapter panicked when escaping ids (fixed), and it cannot load a
repository with several Go modules (below).

### Architecture (done)

The rules are in [Architecture](docs/architecture.md#code-layout) and
[backbone.config.mts](backbone.config.mts): one exported function per
unit and no exported methods, models hold data only, layers import only
downwards (`cmd` → `frontend` → `pipeline` → `stage` → `lib` →
`model`), and the separate modules never import the root module. Every
rule is at `error`, and the repository checks clean.

What moved:

- The old flat packages (`lifecycle`, `config`, `rules`, `codegen`,
  `adapterclient`, `cache`, `housekeeping`, `artifacts`, ...) now sit
  in the layers: six `pipeline` packages, eleven stages, 48
  single-function `lib` packages and ten models.
- The predicate engine (paths, contexts, evaluation, validation and the
  IR views it reads) is in `lib`, shared by the `evaluate` and
  `generate` stages, so stages no longer import each other.
- The language server goes through `pipeline/lsprun`; the files the
  generators read come back with each run (the `watch` stage).
- `protocol` and the Go adapter's copy keep their escaping in
  `esc`, `declid` and `extref`; the Go adapter's `describe`,
  `signature` and `records` are their own packages.
- TypeScript: `harvest.ts`, `toolchain.ts` and `trackSignatureCore.ts`
  split into one module per export. `extension.ts` keeps an ignore entry,
  because VS Code requires both `activate` and `deactivate`.

### Tool work (done)

- **Multi-module Go.** The Go adapter loads each module from inside
  it, grouping the scan by the nearest `go.mod`.
- **Crash reports with the cause.** The crash report lists each
  crashed adapter once with its error and stderr.
- **Several TypeScript projects.** A file no root project includes is
  compiled with its nearest `tsconfig.json`. Ambient modules
  (`declare module "fs"`) and resolved external packages no longer
  count as `backbone/harvest/dependency-missing`.
- **Staged TS adapter.** `make build-adapters` copied the new build
  into `bin/adapters/ts/dist/dist` on every rebuild, so the staged
  adapter never updated. It now clears the target first.
- **npm package name.** The types package is `hoc-backbone`
  (`npm/hoc-backbone`), and the template config imports from it.
- **Adapter detection.** The server reports the languages the config
  scans (`backbone/irStatus`), and the extension builds only those
  adapters, then asks for a rerun (`backbone/rerun`).
- **Orphan search and `.gitignore`.** The codegen orphan search skips
  gitignored paths.
- **Harvest cache.** Entries unused for 7 days are pruned. A unit's key
  covers only its own reads, which of them are scanned, and the
  environment that can change its output (not `PATH`), so adding a
  file or changing `PATH` no longer invalidates every unit.
- **Concurrent editor windows.** Adapter builds into the shared global
  storage are serialised with a lock file.
- **Go type errors.** Not reported: the Go toolchain and editor already
  report them, and every adapter reports syntax errors only.
- **Dart tracked types.** Dart bindings initialised by a tracked-type
  call are nodes with props, and `signatureAt` works for Dart. A Dart
  harvest without an SDK fails instead of returning empty files.
- **Action.** `adapters: auto` builds the languages the config scans
  (`backbone-internal --languages`). When a scanned Dart package
  depends on Flutter, the action clones Flutter instead of using
  `setup-dart`, and it runs `flutter pub get` or `dart pub get` in each
  package.
- **Conformance.** Warm runs equal cold runs after an edit, a deletion,
  an added file and an unchanged re-save; a `backbone` id is rejected
  for rules, directories, ignore entries and generators.

With these, a config that scans the whole repository (every Go module,
both TypeScript projects, the Dart adapter, and the conformance
fixtures) checks clean.

### Steps

1. Do the tool work above (done).
2. Add the root `backbone.config.mts` with the rules at `warning`, and
   a workflow that runs the action from the checked-out ref
   (`uses: ./`) (done: `.github/workflows/backbone.yml`). It reports 68
   warnings: 23 packages in no layer (the `unplaced-package` rule, kept
   as a guard), 20 packages and 4 TS modules with more than one
   exported function, and 21 exported methods.
3. Restructure layer by layer, from the bottom (`model`, `lib`) up,
   with tests green after every step (done).
4. Switch the rules to `error`, and update `docs/architecture.md` and
   the README layout table (done).

**Done when:** the repository checks clean with every rule at `error`,
in the editor and in CI on every pull request.

## 2. Replace the backbone in mevzuat-rag

mevzuat-rag already runs hoc-backbone (`backbone.config.mts`, and
`.github/workflows/backbone.yml` pinned to `@v0.0.1-DEV`), but it still
carries leftovers of its own earlier backbone tooling, and its runtime
package is also called `backbone`, so the name means two things there.
This milestone makes hoc-backbone the only backbone in that repository.
It is verified with a locally built extension
(`node scripts/build-vsix.mjs --install cursor`) and the internal check
runner; CI moves over in milestone 3.

### Rename the runtime package to `internal/core` (done)

- `internal/backbone` is now `internal/core` (package `core`), with
  every import and qualifier updated.
- `BackboneError` is `core.Error`, and error strings start with
  `core:`.
- Stale comments are fixed, including `registry.go`'s "(tests / prep)".
- In `backbone.config.mts` the `kernel` entry scans `internal/core`,
  and the node types use qualified names
  (`*github.com/huseyinonalcom/mevzuat-rag/internal/core.Functionality`
  and so on).

### Retire the old tooling's outputs (done)

- **Docs pages.** The `functionality-docs` generator rewrote the stale
  pages under `docs/functionalities/`, and every input and output field
  now has a description, so no fill region is reported.
- **`register_test.go` files.** Removed. Each Feature's
  `functionality_test.go` is now an external test package that imports
  the Functionality packages it runs and passes their `Fn` directly,
  instead of looking them up by id.
- **Docs.** `BACKBONE.md` separates the app runtime (`internal/core`)
  from the checks (`backbone.config.mts`, hoc-backbone) and links to
  the hoc-backbone docs. The README architecture section follows.

**Done when:** mevzuat-rag has no `internal/backbone` package and no
references to `backbone prep` or `backbone register-tests`, and the
local extension and `backbone-internal --check` both report a clean
run (no results except intended ones, and no stale codegen outputs).

## 3. Release v0.0.2

`VERSION` is 0.0.2, but the newest tag is `v0.0.1`, and the docs and
the action examples already pin `@v0.0.2`. Releasing after milestones 1 and 2
means the release already carries every fix they needed.

- Commit the working tree, including every file git does not track yet
  (the restructure adds most of `internal/`, the `protocol` and Go
  adapter subpackages, and the split TypeScript modules).
- Merge to `master` through a pull request with green CI, then tag
  `v0.0.2` and let `release.yml` publish.
- Ship all six extension targets: add `win32-arm64` and `linux-arm64`
  to the release matrix (`scripts/build-vsix.mjs` already builds them).
- In mevzuat-rag, pin `.github/workflows/backbone.yml` to `@v0.0.2` and
  confirm the check passes in CI.

**Done when:** the Marketplace and Open VSX serve 0.0.2,
`uses: huseyinonalcom/hoc-backbone@v0.0.2` resolves, and mevzuat-rag's
CI check passes on it.

## 4. Examples

Add self-contained example projects under `example/`. Each one is a
small, complete repository: its own `backbone.config.mts`, source code,
a README that explains what the example shows, and the expected
results.

Candidates:

- `example/go-layered-service`: handlers, services and stores with
  call-direction rules and directory containment.
- `example/go-tracked-types`: tracked-type constructors with props,
  declared edges, `on: "edge"` rules, and uniqueness checks.
- `example/ts-components`: TypeScript components, member functions, and
  import rules.
- `example/dart-package`: the Dart catalog and directory rules.
- `example/codegen-docs`: a generator with tokens, `#each` blocks and
  fill regions.
- `example/polyglot`: Go and TypeScript in one repository, with the
  `languages` directory option.

Each example doubles as a test: CI runs the check on every example
(`--root example/<name>`) and compares the results with the expected
ones, so the examples can never drift from the code.

**Done when:** every example opens cleanly in the editor and passes in
CI.

## 5. Plugins

Let a repository extend Backbone with its own programs. The earlier
hook design was removed without ever running; plugins start from a new
design.

Starting points:

- A plugin is an external program with a versioned protocol over
  stdio, like the adapters. It receives a view of the IR (nodes, edges,
  files, declarations) and returns tags on elements, results, or both.
- Tags land in the existing `tags` fields of the IR (nodes,
  declarations, files, the repo), so rules and generators can read
  them like any other path.
- Plugin results use their own id namespace, honour ignore entries,
  and count towards the exit code like rule results.
- Plugins run in both the editor and CI, with timeouts, process-tree
  kill, and caching keyed on their inputs.

Open questions: whether plugins run before or after rules (tags must
exist before the rules that read them), how plugins are declared and
pinned in the config, whether file-local runs call them, and how
results stay deterministic.

**Done when:** the design is agreed, and one real plugin (for example,
one that tags nodes from an external ownership file) runs in the editor
and in CI.
