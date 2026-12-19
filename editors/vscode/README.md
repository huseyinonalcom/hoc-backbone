# Backbone for VS Code

Structural analysis for Go, TypeScript, and Dart repositories. The
extension bundles the Backbone kernel and bridge binaries for your
platform, builds the adapter payloads it needs on your machine on
first activation, and activates in workspaces that contain a
`backbone.config.mts` file.

- Diagnostics from `backbone check` appear inline and in the
  Problems panel, with graph-wide results following the
  `lsp.graphDiagnostics` freshness setting from your configuration.
- Quickfix code actions run fix commands (for example, adding or
  removing ignore entries) through the server.
- The status bar shows whether the last full analysis is fresh or
  stale relative to your unsaved buffers, and warns when an adapter
  failed to build.

## Getting started

Add a `backbone.config.mts` at the root of your workspace, for
example:

```ts
export default {
  version: 1,
  nodeTypes: {
    Handler: { type: "languagePrimitives.go.function.exported" },
  },
  directories: [{ id: "internal", path: "internal", canNotContain: ["Handler"] }],
  rules: [],
};
```

The [configuration guide](https://github.com/huseyinonalcom/hoc-backbone/blob/master/docs/configuration.md)
covers node types, directories, and rules. The same analysis runs
on the command line and in CI through the
[GitHub Action](https://github.com/huseyinonalcom/hoc-backbone/blob/master/docs/github-action.md);
see the [repository](https://github.com/huseyinonalcom/hoc-backbone)
for release archives.

## Requirements

The extension builds an adapter only for the languages in your
workspace, with that language's toolchain: Go for Go files, Node.js
for TypeScript and JavaScript files, and the Dart SDK for Dart files.

## Adapter builds

The VSIX ships the kernel + bridge binaries and the adapter
sources, not prebuilt adapters. On first activation each needed
adapter is built into the extension's global storage, lazily per
language present in the workspace: Go via the Go toolchain,
TypeScript via Node.js + the bundled compiler, Dart via the Dart
SDK. Toolchains are discovered from the settings below, then
`PATH`, then common install locations; a wizard prompts for the
executable path when discovery fails.

The **Backbone Adapters** view in the Explorer lists every adapter
with its state (built, failed with the error in its tooltip,
toolchain missing, or not needed here), and the **Backbone
Adapters** output channel carries the full build log. Failed or
missing adapters offer **Retry** (rebuild; picked up by the running
server on its next harvest) and, when the toolchain is missing,
**Locate Toolchain** (saves the chosen executable to settings and
rebuilds). The status bar shows a warning count when any adapter
failed; clicking it opens the view.

## Configuration

- `backbone.serverPath`: path to a `backbone` binary. Leave empty
  to use the bundled kernel with on-client adapter builds; setting
  it skips the builds and uses the external server as-is.
- `backbone.toolchain.go` / `backbone.toolchain.node` /
  `backbone.toolchain.dart`: explicit toolchain executable paths
  for the on-client builds. Leave empty to auto-detect.
- `backbone.trace.server`: LSP trace level (`off`, `messages`,
  `verbose`).

## Development

Build instructions live in
[editors/vscode/DEVELOPMENT.md](https://github.com/huseyinonalcom/hoc-backbone/blob/master/editors/vscode/DEVELOPMENT.md).
