---
title: Architecture
---

# Architecture

## Components

| Component | Where it runs | What it does |
|---|---|---|
| `backbone-server` (`cmd/backbone-server`) | Started by the editor extension | Language server: runs the pipeline, publishes results, writes generator outputs. |
| `backbone-internal` (`cmd/backbone-internal`) | The GitHub Action and the conformance harness | One-shot runner over the same pipeline. Not shipped with the extension and not a user-facing CLI. |
| `adapter-bridge` | Next to the server | Routes each language's requests to its adapter payload. |
| Adapters (`adapters/go`, `adapters/ts`, `adapters/dart`) | Under `adapters/<lang>/` next to the bridge | Harvest one language over NDJSON ([Adapters](adapters.md)). |
| Extension (`editors/vscode`) | VS Code and its forks | LSP client; assembles the server tree and builds adapters on the machine ([LSP and editor](lsp-and-editor.md)). |
| Action (`action.yml`, `scripts/build-for-ci.mjs`) | GitHub Actions | Builds from source at the pinned ref and runs the check ([GitHub Actions](github-action.md)). |

## Pipeline

Each full run goes through these stages:

1. **Housekeeping.** Take the `.backbone/lock`. On server start, also
   maintain the managed `.gitignore` block and the template config
   ([Getting started](getting-started.md#what-backbone-writes)).
2. **Config.** Evaluate `backbone.config.mts` with Backbone's own
   static-subset parser, then lower it: flatten the node type tree,
   expand subtree references, compile selectors and masks, and collect
   config warnings.
3. **Scan.** Walk the directory entries' roots, honour `.gitignore`
   and the fixed exclusions, and group files by language.
4. **Harvest.** Send each language's files to its adapter through the
   bridge, replaying unchanged units from the [harvest cache](cache.md).
5. **Assemble.** Turn declarations into nodes (tracked-type bindings
   and primitive leaves), props references and calls into edges, and
   compute derived facts (callers, callees, call depth, cycles,
   coverage and counts).
6. **Evaluate.** Check directory containment, run the rules, and add
   broken-code, config-warning and kernel-fault results.
7. **Generate.** Run the codegen generators: write outputs (editor
   full runs) or report them (CI), and check fill regions and orphans
   ([Code generation](codegen.md)).
8. **Suppress.** Apply ignore entries, compute each entry's status,
   and run `on: "ignoreEntry"` rules.
9. **Emit.** Write the artifacts under `.backbone/artifacts/` and
   `.backbone/types/repo.d.ts`, render the graph, and publish the
   results.

File-local runs in the editor use the same stages on open buffers,
with a read-only cache and no generator writes.

## Code layout

The repository checks itself with Backbone
([backbone.config.mts](https://github.com/huseyinonalcom/hoc-backbone/blob/master/backbone.config.mts)),
with every architecture rule at `error`:

- **One exported function per unit, and no exported methods.** A unit
  is a Go package, a TypeScript module (file) or a Dart library. The
  function is the unit's entry point. Exported types and constants are
  allowed anywhere. The only exported methods are the ones an
  interface requires (`Error`, `Unwrap`, `String`, `MarshalJSON`,
  `UnmarshalJSON`, `Write`, `Len`, `Less`, `Swap`).
- **Models hold data only.** `internal/model` packages export types
  and constants, and no functions.
- **Layers import only downwards:** `cmd` → `frontend` → `pipeline` →
  `stage` → `lib` → `model`. Stages never import each other, and
  frontends reach stages only through the pipeline. `lib` packages may
  import other `lib` packages, and `pipeline` packages may import each
  other.
- **Modules stay separate.** `protocol`, `adapter-bridge` and the
  adapters never import the root module.
- Tests and generated wire types are exempt.

| Layer | Packages |
|---|---|
| `cmd` | `backbone-server`, `backbone-internal`, `schemaemit` |
| `internal/frontend` | `lsp` (the language server), `schema` (JSON Schema generation) |
| `internal/pipeline` | `check` (the one-shot runner), `lspstart` and `lsprun` (server start and runs), `execute` (scan through suppression), `emit` (every artifact write), `housekeep` (`.gitignore` block and template config), `languages` (the languages a config scans, for the action) |
| `internal/stage` | `load` (config), `scan`, `harvest`, `assemble`, `derive`, `graph`, `evaluate`, `diagnose`, `generate`, `watch` (files the generators read), `suppress` |
| `internal/lib` | Single-function helpers: selectors and their matching, masks, the predicate engine (`predpath`, `predctx`, `predeval`, `predvalidate`) and the IR views it reads, templates, the adapter bridge transport, canonical JSON, result sorting, the lock, atomic writes, and so on |
| `internal/model` | `config`, `ir`, `diagnostics`, `exitcode`, `scanset`, `runout` (one run's output), `warning`, `watchset`, `note`, `version` |

`protocol` (the adapter wire types) keeps its escaping and id builders
in single-function subpackages (`esc`, `declid`, `extref`); the Go
adapter mirrors them under `adapters/go/internal/protocol`.

## Determinism and schemas

The artifacts are canonical JSON (`internal/lib/canon`: sorted keys,
stable number formatting), and results are sorted by a fixed key
(file, range, rule id, then the rest), so identical inputs give
byte-identical output.

`schema/` holds JSON Schemas for the config, IR, graph, evaluation,
crash report and adapter protocol. They are generated from the Go
types by `go run ./cmd/schemaemit`, and a test fails when they are
stale. The `hoc-backbone` npm package (`npm/hoc-backbone`) ships the config
types and these schemas. The adapters' wire types are generated from
the adapter protocol schema by `node scripts/gen-adapter-protocol.mjs`.

## Conformance

`conformance/` holds fixture repositories with expected outputs
(`conformance/fixtures/manifest.json`), grouped into `kernel`,
`adapter` and `lsp` areas. The harness in `conformance/harness` builds
the binaries and runs kernel fixtures through `backbone-internal`,
adapter fixtures through the bridge, and LSP fixtures against
`backbone-server`, then compares the outputs. It runs with
`go test ./...`.

## Versioning

The root [VERSION](https://github.com/huseyinonalcom/hoc-backbone/blob/master/VERSION)
file is the single source of truth for the release version.
`node scripts/check-versions.mjs` checks that the server constant
(`internal/model/version`), every package manifest, and the adapters'
describe replies agree with it. The adapter protocol has its own
number (currently 2), which the server checks on every `--describe`.
