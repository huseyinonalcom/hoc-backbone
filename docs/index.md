---
layout: home
title: HOC Backbone
---

<p align="center"><img src="assets/logo-128.png" alt="HOC Backbone logo" width="128" height="128"></p>

# HOC Backbone

Structural analysis for Go, TypeScript, and Dart repositories. One Go
kernel (`backbone`) statically evaluates `backbone.config.mts`, scans
the repository, harvests declarations with per-language adapters,
assembles nodes and edges into an IR, and evaluates rules against
that graph.

Current release: **v0.0.2**. The normative text is the spec
(Draft v3.12, `todo/spec-v3.md` in the repository); the runtime
spec (`todo/spec-v3-runtime.md`) covers the TypeScript runtime
library.

## Install

- **VS Code:** [Backbone on the Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone).
- **Cursor and other VS Code forks:** [Backbone on Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone),
  or the VSIX for your platform from the
  [latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest).
- **Command line:** the linux-x64 or windows-x64 archive from the
  [latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest).
- **CI:** `uses: huseyinonalcom/hoc-backbone@v0.0.2`; see
  [GitHub Actions](github-action.md).

Then, in a repository root, run `backbone check`. With no config
file, a run is empty: housekeeping writes `.backbone/` and empty
artifacts, and the exit code is 0. See
[Getting started](getting-started.md) for the full first run.

## Documentation

- [Getting started](getting-started.md) — install, first check, artifacts.
- [Configuration](configuration.md) — `backbone.config.mts` keys, node types, rules.
- [CLI reference](cli.md) — commands, flags, exit codes.
- [GitHub Actions](github-action.md) — running Backbone in CI.
- [Adapters](adapters.md) — transport, locate order, Go/TS/Dart harvest.
- [Harvest cache](cache.md) — unit keys, warm runs, `--no-cache`.
- [LSP and editor](lsp-and-editor.md) — language server and the VS Code extension.
- [Architecture](architecture.md) — pipeline, schemas, versioning.

## Status

Implemented in v0.0.1: kernel-owned config parsing, NDJSON
adapter transport behind the bridge router, the §23 harvest cache,
TS tracked types, the Dart catalog harvest, assembly, derived facts,
rules, suppression, IR/graph/report artifacts, LSP, and the VS Code
extension.

Planned for later: the plugin flow (hook runner and post-IR
commands), codegen, runtime-library phases beyond the skeleton, and
conformance goldens. The working roadmap lives in `todo/roadmap.md`
in the repository.
