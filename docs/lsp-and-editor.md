---
title: LSP and editor
---

# LSP and editor

## Language server

```
backbone lsp
```

runs the language server over stdio (spec §22.3). It serves the
workspace the client opens: diagnostics from evaluation, and
navigation over the harvested declaration graph. Unsaved overlays
are hashed and harvested per file; known limits: overlay contents
feed hashes and per-file harvests, while full cross-file type
resolution still reads disk state for files the overlay did not
touch.

## VS Code extension

`editors/vscode` contains the Backbone extension (LSP client). It
activates on workspaces containing `backbone.config.mts`. Settings:

| Setting | Effect |
|---|---|
| `backbone.serverPath` | Path to the `backbone` server binary. Empty assembles the server in extension storage (bundled kernel + bridge, adapters built on first activation). |
| `backbone.toolchain.go` / `.node` / `.dart` | Explicit toolchain executable paths for the on-client adapter builds; empty auto-detects (a wizard prompts on failure). |
| `backbone.trace.server` | `off` (default), `messages`, or `verbose` LSP tracing. |

`npm run vscode:prepublish` compiles the extension and stages the
server bundle (`scripts/build-server.js`): the kernel and bridge
binaries beside each other under `bin/<platform>-<arch>/`, plus the
adapter sources under `sources/<platform>-<arch>/`. Adapter
payloads are built on the client into the sibling
`adapters/<lang>/` folders of the assembled server. See
[Getting started](getting-started.md).
The extension icon is the repository logo at 128×128
(`editors/vscode/icon.png`, sourced from `assets/logo.png`).
