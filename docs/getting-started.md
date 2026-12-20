---
title: Getting started
---

# Getting started

## Install

Backbone runs in two places: the editor extension gives you results
while you work, and the GitHub Action checks every push. Both run the
same analysis.

### Editor extension

Install **Backbone** from the
[Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone)
(`code --install-extension huseyinonalcom.backbone`). Cursor, VSCodium,
Windsurf and other VS Code forks install it from
[Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone).
Offline, download the VSIX for your platform from the
[latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest)
and run `<editor> --install-extension <file>.vsix`.

The extension builds the adapter for each language in your repository
on first activation, so it needs that language's toolchain: Go for Go
files, Node.js for TypeScript files, and the Dart SDK for Dart files.
The adapters also use these toolchains when they run. See
[LSP and editor](lsp-and-editor.md).

### GitHub Actions

See [GitHub Actions](github-action.md).

## First run

Add `backbone.config.mts` at the repository root:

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

This declares one node type (every exported Go function), scans
`cmd/` and `internal/`, and reports any `Handler` under `internal/`.
Backbone only scans the directories you list. See
[Configuration](configuration.md).

Open the repository in your editor. The extension activates, builds
the adapters it needs, and shows violations inline and in the
Problems panel. Results update as you type and on every save.

## What Backbone writes

When the server starts, it does some housekeeping in the repository
root:

- It adds a managed block to `.gitignore`, between
  `# >>> backbone (managed) >>>` and `# <<< backbone (managed) <<<`,
  that ignores `.backbone/`.
- If `backbone.config.mts` is missing, it writes an empty one
  (`export default {};`, or a typed version when the `hoc-backbone`
  package resolves). Until you edit it, the managed block also ignores
  the config file, so the placeholder is not committed by accident.

Housekeeping is skipped with `--no-housekeeping`, when
`BACKBONE_NO_HOUSEKEEPING` is set, and when `CI` is set to anything
but `0` or `false`, so it never runs in GitHub Actions.

Every full run writes under `.backbone/`:

| Path | Content |
|---|---|
| `artifacts/config/config.json`, `inputs.json` | The lowered config, and the config modules it was evaluated from. |
| `artifacts/ir/ir.json` | The IR: files, declarations, nodes, edges, derived facts. |
| `artifacts/graph/graph.json`, `graph.mmd`, `graph.dot` | The node graph as JSON, Mermaid and Graphviz. |
| `artifacts/eval/evaluation.json` | Every result of the run. |
| `types/repo.d.ts` | Narrows the `hoc-backbone` package's `NodeTypeName` to your node type names. |
| `cache/harvest/` | The [harvest cache](cache.md). |
| `artifacts/crash/<runId>.json` | A crash report, when the server hit an internal error. |
| `NOTE.md` | A hint, written while the config declares no directories. |
| `lock` | An advisory lock, so two servers on one repository take turns. |

Full runs also write generator outputs into the repository itself; see
[Code generation](codegen.md).

## Building from source

Building needs Go, Node.js, and the Dart SDK for the Dart adapter.

```bash
make build                                  # server, bridge, adapters, and the VSIX
node scripts/build-vsix.mjs --install code  # package and install the extension
```

See the repository [README](https://github.com/huseyinonalcom/hoc-backbone#development)
for the development targets.
