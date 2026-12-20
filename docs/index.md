---
layout: home
title: HOC Backbone
---

<p align="center"><img src="assets/logo-128.png" alt="HOC Backbone logo" width="128" height="128"></p>

# HOC Backbone

Structural analysis for Go, TypeScript and Dart repositories. You
declare your architecture in `backbone.config.mts`: which declarations
are nodes, where they may live, and what may call what. Backbone
harvests your code with per-language adapters, builds a graph of nodes
and edges, checks your rules against it, and can generate files (such
as docs pages) from it. Results appear in your editor as you type and
in CI on every push.

Version on `master`: **0.0.2**, not tagged yet. Until the `v0.0.2`
release exists, `@v0.0.2` pins in these docs do not resolve; the
latest release is `v0.0.1`.

## Install

- **VS Code:** [Backbone on the Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone).
- **Cursor and other VS Code forks:** [Backbone on Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone),
  or the VSIX for your platform from the
  [latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest).
- **CI:** `uses: huseyinonalcom/hoc-backbone@v0.0.2`; see
  [GitHub Actions](github-action.md).

Then follow [Getting started](getting-started.md).

## Documentation

- [Getting started](getting-started.md): install, first config, what Backbone writes.
- [Configuration](configuration.md): node types, selectors, directories, rules, ignore entries.
- [Code generation](codegen.md): template generators, fill regions, results.
- [Results](results.md): result classes, ids and tool errors.
- [LSP and editor](lsp-and-editor.md): the extension and the language server.
- [GitHub Actions](github-action.md): running Backbone in CI.
- [Adapters](adapters.md): transport, the bridge, and the Go, TypeScript and Dart adapters.
- [Harvest cache](cache.md): unit keys, warm runs, file-local runs.
- [Architecture](architecture.md): components, pipeline, schemas, versioning.

What comes next is in the
[roadmap](https://github.com/huseyinonalcom/hoc-backbone/blob/master/ROADMAP.md).
