---
title: Adapters
---

# Adapters

Adapters harvest one language over NDJSON transport (spec §6.4–§6.6):
the kernel sends one JSON request on stdin, the adapter streams
ordered records (`package`, `unit`, `file`, `diagnostic`, `end`) on
stdout, and stderr is captured for transport errors. Requests carry a
hard timeout (default 600s, tunable per call); if an adapter crashes
mid-stream, records already received are kept and the language is
marked crashed.

## The bridge

The kernel never names an adapter payload. It scans the
repository, groups candidate filepaths by language (declared per
directory in the config, otherwise by extension), and hands each
group to one program: the adapter bridge (`adapter-bridge/`,
kernel-side staging machinery rather than an adapter). The bridge
is a pure request router: it reads the language from its first
argument, maps it to a payload under the sibling
`adapters/<lang>/` directory, forwards its remaining
arguments (`harvest`, `parse`, `--describe`) and stdio unchanged,
and propagates the payload's exit code. It parses no request,
walks nothing, and filters nothing — an adapter reads every file
it can read and ignores the rest.

The kernel locates only the bridge, trying in order:

1. `BACKBONE_ADAPTER_BRIDGE` (absolute path).
2. `adapter-bridge[.exe]` beside the kernel executable (the bridge is
   staged beside the kernel, never inside the adapters folder; its
   payloads live under the sibling `adapters/<lang>/` folders).
3. `adapter-bridge` on `PATH` (with `.exe`/`PATHEXT` on Windows).

Before harvesting a language, the kernel asks the bridge to run
that payload's `--describe` and gates on its reply (protocol 2,
language, toolchain). There is no in-process path for any
language; the kernel always harvests through the bridge to the
external payload.

## Go adapter

`adapters/go` is its own module: a thin NDJSON shell over its
`harvest` package: scoped `go/packages` loads, tracked signature
constructors, references, imports, diagnostics, unit read sets. It
runs only as an external payload behind the bridge, like every
other language.

## TypeScript adapter

`adapters/ts` runs on the pinned
`typescript@7.1.1-rc` sync API. It emits the §7.3 categories,
tracked types by return-type name, references with call chains,
resolved imports, and syntactic plus dependency-missing
diagnostics. It also implements the protocol `parse` operation
(syntax trees for the static subset), which the kernel does not
use for config evaluation — config parsing is kernel-owned.

The pin is exact and pre-stable by design; upgrades are deliberate
pin changes with fixture re-recording.

## Dart adapter

`adapters/dart` harvests with the analyzer element
model. The §9.5 catalog:

| Category | Declarations |
|---|---|
| `function` | Top-level functions; getters by `name`, setters by `name=`. |
| `class` | Classes. |
| `mixin` | Mixins. |
| `enum` | Enums. |
| `type` | Typedefs and extension types. |
| `extension` | Extensions; unnamed ones are `extension` with `@k` suffixes. |
| `const` / `var` | Top-level variables, one declaration per name. |
| `import` | `import:<uri>` directives. |
| `reexport` | `export:<uri>` directives. |
| `directive` | `part:<uri>`, `partof`, `library`. |

Exported means the name does not start with `_`. Class members are
not declarations in this catalog. References resolve through the
element model (constructors unwrap to their type, accessors to their
variable/function or enclosing type); units are libraries, so a
`part of` file joins its library's unit. Dart defines no tracked
types in this version.

## Units and reads

Each `unit` record lists member files and a read set (path + SHA-256)
covering the files whose contents can change the unit's records.
Reads feed the [harvest cache](cache.md).
