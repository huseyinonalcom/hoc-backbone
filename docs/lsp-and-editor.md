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

Install **Backbone** from the
[Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone).
In Cursor and other VS Code forks, install it from
[Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone),
or install the VSIX for your platform from the
[latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest).

The extension (an LSP client; source in `editors/vscode`) activates
in workspaces containing `backbone.config.mts`. It bundles the
kernel and bridge, and builds the adapter for each language in the
workspace on first activation, using the Go toolchain, Node.js, or
the Dart SDK. The **Backbone Adapters** view in the Explorer shows
which adapters built, which failed (with the error), and which
toolchains are missing, with Retry and Locate Toolchain actions.

Settings:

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
