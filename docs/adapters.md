---
title: Adapters
---

# Adapters

An adapter harvests one language: it reads source files and reports
their declarations, references, imports, and diagnostics. Backbone
has three adapters (Go, TypeScript, and Dart), each a separate
program that the language server talks to over NDJSON (adapter
protocol 2).

## Transport

The server writes one JSON request to the adapter's stdin. The adapter
streams ordered records on stdout (`package`, `unit`, `file`,
`diagnostic`, and a final `end`), and the server keeps its stderr,
capped in size, for error reports.

- A harvest request is abandoned after `limits.adapterTimeout`
  seconds (default 600). The `--describe` and `--payload-hash` probes
  are abandoned after 60 seconds.
- On a timeout or a cancelled run, the server kills the adapter's
  whole process tree, including the payload started by the bridge.
- If an adapter crashes mid-stream, the records already received are
  kept and the language is reported with `backbone/adapter/crash`.

The protocol types live in the `protocol` Go module. The JSON Schema
`schema/adapter-protocol.schema.json` is generated from them, and the
TypeScript and Dart adapters' wire types are generated from that
schema (`node scripts/gen-adapter-protocol.mjs`).

## The bridge

The server never runs an adapter directly. It groups the scanned files
by language (from a directory's `languages`, otherwise by extension)
and hands each group to one program, `adapter-bridge`. The bridge
takes the language as its first argument (`go`, `ts` or `dart`; any
other language exits 2), starts the payload under `adapters/<lang>/`
next to itself, passes the remaining arguments and its stdin and
stdout through unchanged, and exits with the payload's exit code. It
parses no request and filters no files.

| Language | Payload |
|---|---|
| `go` | `adapters/go/backbone-adapter-go[.exe]` |
| `ts` | `node adapters/ts/dist/cli.js` |
| `dart` | `adapters/dart/backbone-adapter-dart[.exe]`, or `dart adapters/dart/bin/backbone_adapter_dart.dart` when no compiled binary exists |

The payloads support `--describe`, `harvest` and `signatureAt`, and
the TypeScript adapter also supports `parse`. The bridge answers
`--payload-hash` itself, with a hash of the payload files, which feeds
the [harvest cache](cache.md) key.

The server looks for the bridge in this order:

1. `BACKBONE_ADAPTER_BRIDGE`, which must be an absolute path.
2. `adapter-bridge[.exe]` next to the server executable.
3. `adapter-bridge` on `PATH` (using `PATHEXT` on Windows).

Before harvesting a language, the server runs the payload's
`--describe` and checks the reply. No answer (for example, the payload
is not built) gives the warning `backbone/adapter/missing`. An error,
a protocol mismatch, or the wrong language gives
`backbone/adapter/incompatible`. In both cases that language is
skipped.

## Toolchains at run time

Building an adapter needs its toolchain, and running one may too:

- The Go adapter calls the `go` command through `go/packages`.
- The TypeScript adapter runs on `node`.
- The Dart adapter needs `dart` only for the source fallback.

All three come from the server's `PATH`. The editor extension puts the
directory of each toolchain it resolved first on that `PATH`, so
harvests use the same toolchains as the builds. See
[LSP and editor](lsp-and-editor.md).

## Go adapter

`adapters/go` is its own Go module. It loads the scanned packages with
`go/packages` and `go/types` and reports:

- declarations (`function`, `method`, `init`, `type`, `interface`,
  `const`, `var`, `import`, and `node` for tracked-type bindings);
- tracked-type constructors, with props read from the call's argument;
- references and calls, following props references to named functions;
- imports, packages, and diagnostics: `backbone/go/syntax` for syntax
  errors and `backbone/go/load` for package load errors. Type errors
  are not reported: the Go toolchain and your editor already report
  them, and every adapter reports syntax errors only.

The adapter groups the scanned files by their nearest `go.mod` (at or
below the repository root) and loads each module with one
`go/packages` call from inside it, so a repository with several
modules works without a `go.work`. A `go.work` at the repository root
is used when present, and then all files load in one call. The build
context is fixed: `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0`, no
build tags, `-mod=readonly`, and `GOPROXY=off`. Because of
`GOPROXY=off`, the module cache must already hold your dependencies
(run `go mod download` in each module).

## TypeScript adapter

`adapters/ts` runs on the pinned `typescript@7.1.1-rc` API. The pin is
exact by design, and upgrades are deliberate pin changes.

- Declarations: `function` (including object literal members, marked
  as members, and components, marked with the component flag),
  `class`, `type` (type aliases and interfaces), `const`, `var`,
  `enum`, `import`, `node`, `statement`, `directive` and `reexport`.
- Tracked types: a binding initialised by a call whose declared return
  type name is a tracked type is a `node`, with props from the call's
  object literal argument.
- References with call chains, and resolved imports.
- Diagnostics: syntax errors as `backbone/ts/ts<N>`, imports that
  resolve to no file and no ambient module (`declare module "fs"` in
  `@types/node` counts as resolved) as
  `backbone/harvest/dependency-missing`, and tsconfig problems as
  `backbone/ts/tsconfig`.

Programs come from the root `tsconfig.json` and the projects it
references. A file none of them includes is compiled with its nearest
`tsconfig.json` between its directory and the repository root, so a
repository with several TypeScript projects needs no root config.
Files with no config at all are compiled with default options.

The `parse` operation returns syntax trees for the config's static
subset. The server does not use it: config evaluation never involves
an adapter.

## Dart adapter

`adapters/dart` harvests with the analyzer's element model:

| Category | Declarations |
|---|---|
| `function` | Top-level functions; getters by `name`, setters by `name=`. |
| `class` | Classes. |
| `mixin` | Mixins. |
| `enum` | Enums. |
| `type` | `typedef X = …` aliases and extension types. |
| `extension` | Extensions; unnamed ones are named `extension`. |
| `const` / `var` | Top-level variables, one declaration per name. |
| `node` | Top-level variables initialised by a tracked-type constructor call. |
| `import` | `import:<uri>` directives. |
| `reexport` | `reexport:<uri>` directives. |
| `directive` | `part:<uri>`, `partof`, `library`. |

A name that repeats within a library gets an `@<n>` suffix. A name is
exported when it does not start with `_`. Class members are not
declarations. References resolve through the element model
(constructors resolve to their type, accessors to their variable,
function or enclosing type). Units are libraries, so a `part of` file
joins its library's unit. Syntax errors are reported as
`backbone/dart/<code>`. A file the analyzer cannot resolve is reported
as `backbone/dart/analysis-failed`, and a harvest without a Dart SDK
fails instead of returning empty files.

A tracked call's props are its named arguments as an object (keys
starting with `$` are stored with a second `$`), or its first
positional argument when it has no named ones. Literals, lists, maps
with constant string keys and constants are inlined; other map entries
go under `$dynamic`; nested tracked calls are `node` expressions with
their own `constructor` and `props`; everything else is a `$expr`
object (`function`, `call`, `new`, `ref`, `template`, `bigint`,
`other`). The tracked callee is not a reference. References inside
props carry `fromNested`, the props path of the innermost nested node.
`signatureAt` answers with the return-type name of the function,
method or constructor at the cursor.

## Units and reads

Each `unit` record lists its member files and a read set: every path,
with its SHA-256, whose contents can change the unit's records. A
directory read (a path ending in `/`) covers the sorted names in the
directory. Read sets drive the [harvest cache](cache.md).

## Signature lookup

`signatureAt` returns the tracked-type signature of the declaration at
a position. It powers the editor command **Track Functions With This
Signature** (Go and TypeScript; the Dart adapter always answers with
an error).
