# Backbone for VS Code

Structural analysis for Go, TypeScript and Dart repositories. Declare
your architecture in `backbone.config.mts` (which declarations are
nodes, where they may live, and what may call what) and Backbone
reports every violation inline as you type. It can also generate files,
such as docs pages, from your code and keep them up to date.

- Diagnostics inline and in the Problems panel. Results that depend on
  the whole graph come from the last full run (at startup, on save, and
  on outside changes); file-local results update as you type.
- Generator outputs are written and refreshed on every full run.
- The status bar shows whether the server is starting, running,
  building adapters, or stale relative to your unsaved edits, and warns
  about config errors and failed adapter builds.

## Getting started

Add a `backbone.config.mts` at the root of your repository, for
example:

```ts
export default {
  version: 1,
  nodeTypes: {
    Handler: { type: "languagePrimitives.go.function.exported" },
  },
  directories: [
    { id: "cmd", path: "cmd", canContain: ["languagePrimitives.go.all"] },
    { id: "internal", path: "internal", canNotContain: ["Handler"] },
  ],
  rules: [],
};
```

The [configuration guide](https://github.com/huseyinonalcom/hoc-backbone/blob/master/docs/configuration.md)
covers node types, directories, rules and ignore entries. The same
analysis runs in CI through the
[GitHub Action](https://github.com/huseyinonalcom/hoc-backbone/blob/master/docs/github-action.md).

In a multi-root workspace, Backbone analyses the first folder that has
`backbone.config.mts` at its root.

## Requirements

The extension builds an adapter only for the languages in your
repository, with that language's toolchain: Go for `.go` files,
Node.js for `.ts`, `.tsx`, `.mts` and `.cts` files, and the Dart SDK
for `.dart` files. The adapters use the same toolchains when they run.

## Adapter builds

The VSIX ships the server and bridge binaries and the adapter sources,
not prebuilt adapters. On first activation each needed adapter is
built into the extension's global storage. Toolchains are found from
the settings below, then the newest version-manager install (Volta,
nvm, fnm, asdf or mise for Node.js, FVM for Dart), then `PATH`, then
common install locations. When nothing is found, a prompt asks you to
locate the executable. The resolved toolchains are also put first on
the language server's `PATH`.

The **Backbone Adapters** view in the Explorer lists every adapter with
its state: built, failed (with the error in its tooltip), toolchain
missing, or not needed. The **Backbone Adapters** output channel has
the full build log. Failed or missing adapters offer **Retry**, and a
missing toolchain offers **Locate Toolchain**, which saves the chosen
executable to your user settings and rebuilds. Failures are remembered
until you retry.

## Commands

- **Backbone: Show Adapter Status** opens the adapters view.
- **Backbone: Retry Adapter Build** rebuilds failed or missing adapters.
- **Backbone: Locate Toolchain…** picks a toolchain executable.
- **Backbone: Track Functions With This Signature** (editor context
  menu, Go and TypeScript) adds a node type for the tracked-type
  signature under the cursor to `backbone.config.mts`.

## Settings

- `backbone.serverPath`: a `backbone-server` binary to run instead of
  the bundled one. Setting it skips the adapter builds.
- `backbone.toolchain.go`, `backbone.toolchain.node`,
  `backbone.toolchain.dart`: toolchain executables. Leave empty to
  auto-detect.
- `backbone.trace.server`: LSP trace level (`off`, `messages`,
  `verbose`).

## Development

Build instructions are in
[editors/vscode/DEVELOPMENT.md](https://github.com/huseyinonalcom/hoc-backbone/blob/master/editors/vscode/DEVELOPMENT.md).
