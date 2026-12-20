# HOC Backbone

[![VS Code Marketplace](https://img.shields.io/visual-studio-marketplace/v/huseyinonalcom.backbone?label=VS%20Code%20Marketplace)](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone)
[![Release](https://img.shields.io/github/v/release/huseyinonalcom/hoc-backbone)](https://github.com/huseyinonalcom/hoc-backbone/releases/latest)

HOC Backbone is structural analysis for Go, TypeScript and Dart
repositories, delivered as an editor extension and a GitHub Action.
You declare your architecture in `backbone.config.mts`: which
declarations are nodes, the directories they may live in, and what may
call what. Backbone harvests your code with per-language adapters,
builds a graph of nodes and edges, checks your rules against it, and
can generate files from it. Results appear in the editor as you type
and in CI on every push.

## Install

### VS Code

Install **Backbone** from the
[Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone):

```bash
code --install-extension huseyinonalcom.backbone
```

The extension activates in workspaces that contain
`backbone.config.mts`. It bundles the language server and builds the
adapters it needs on first activation, so it needs the toolchain of
each language in the repository: Go, Node.js, or the Dart SDK. See
[LSP and editor](docs/lsp-and-editor.md).

### Cursor and other VS Code forks

Install **Backbone** from
[Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone), the
registry Cursor, VSCodium and Windsurf use. To install offline,
download the VSIX for your platform (`win32-x64`, `linux-x64`,
`darwin-x64` or `darwin-arm64`) from the
[latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest):

```bash
cursor --install-extension backbone-<version>-<platform>.vsix
```

### GitHub Actions

```yaml
- uses: actions/checkout@v7
- uses: huseyinonalcom/hoc-backbone@v0.0.2
  with:
    adapters: auto # the languages the config scans, or a list such as "go,ts"
```

The action builds the server and only the adapters your repository
needs, then runs the check. A result at or above `fail-on` fails the
job. See [GitHub Actions](docs/github-action.md).

## Quick start

Create `backbone.config.mts` at the repository root:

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

Open the repository in your editor: every exported Go function under
`internal/` is reported. Backbone scans only the directories you list.

## Documentation

- [Getting started](docs/getting-started.md): install, first config, what Backbone writes.
- [Configuration](docs/configuration.md): node types, selectors, directories, rules, ignore entries.
- [Code generation](docs/codegen.md): template generators, fill regions, results.
- [Results](docs/results.md): result classes, ids and tool errors.
- [LSP and editor](docs/lsp-and-editor.md): the extension and the language server.
- [GitHub Actions](docs/github-action.md): running Backbone in CI.
- [Adapters](docs/adapters.md): transport, the bridge, and the Go, TypeScript and Dart adapters.
- [Harvest cache](docs/cache.md): unit keys, warm runs, file-local runs.
- [Architecture](docs/architecture.md): components, pipeline, schemas, versioning.
- [Roadmap](ROADMAP.md): what comes next.

## Development

Building needs Go and Node.js, plus the Dart SDK for the Dart adapter.

```bash
make build          # server + bridge, adapters, and the VSIX
make build-client   # server + bridge and the VSIX (no adapters)
make build-server   # server + bridge only, under bin/
make build-adapters # Go/TS/Dart adapters only, under bin/adapters/
make vsix           # VSIX for this machine, under dist/vsix/
make test           # version check, go vet/test in every module, typecheck, npm and extension tests, dart analyze
make analyze-dart   # dart pub get + dart analyze + smoke test, when a Dart SDK is found
```

`make build` stages one self-contained tree:

```
bin/
  backbone-server[.exe]
  adapter-bridge[.exe]   routes requests by language
  adapters/go/           backbone-adapter-go[.exe]
  adapters/ts/           dist/cli.js + node_modules (run with node)
  adapters/dart/         backbone-adapter-dart[.exe] (when a Dart SDK is found) + Dart sources
```

The server finds the bridge through `BACKBONE_ADAPTER_BRIDGE`, then
next to its own executable, then on `PATH`. The bridge finds each
payload under the sibling `adapters/<lang>/` folder.

### Building the extension

`node scripts/build-vsix.mjs` (or `make vsix`) packages the extension
for this machine as `dist/vsix/backbone-<version>-<target>.vsix`. It
needs Go and Node.js; the extension builds the adapters itself on first
activation. Pass a target (`win32-x64`, `win32-arm64`, `linux-x64`,
`linux-arm64`, `darwin-x64`, `darwin-arm64`) to cross-package, and
`--install <editor>` to install the result:

```bash
node scripts/build-vsix.mjs --install code     # VS Code
node scripts/build-vsix.mjs --install cursor   # Cursor (also codium, windsurf)
make vsix INSTALL=cursor TARGET=win32-x64
```

See [editors/vscode/DEVELOPMENT.md](editors/vscode/DEVELOPMENT.md) for
the step-by-step build.

### Generated files

- `schema/*.json`: `go run ./cmd/schemaemit` (a test fails when stale).
- Adapter wire types: `node scripts/gen-adapter-protocol.mjs` (run by
  the build targets).

### Layout

The code follows the layered, one-function-per-unit rules in
[Architecture](docs/architecture.md#code-layout), and the repository
checks itself with them.

| Path | What |
|---|---|
| `cmd/backbone-server` | The language server bundled with the extension. Takes no command. |
| `cmd/backbone-internal` | One-shot runner for the GitHub Action and the conformance harness. Not shipped with the extension. |
| `cmd/schemaemit` | Developer tool that regenerates `schema/*.json`. |
| `internal/frontend` | The language server (`lsp`) and schema generation. |
| `internal/pipeline` | The one-shot runner (`check`), server start and runs, the pipeline run, artifact emission and housekeeping. |
| `internal/stage` | Config loading, scan, harvest, assemble, derive, graph, evaluate, diagnostics, codegen, watched files, suppression. |
| `internal/lib` | Single-function helpers (selectors, masks, the predicate engine, templates, the bridge transport, canonical JSON, lock, atomic writes, ...). |
| `internal/model` | Types and constants only: config, IR, diagnostics, exit codes, scan set, run output, version. |
| `protocol` | Adapter protocol types (Go module), with escaping and id builders in `esc`, `declid` and `extref`. |
| `adapter-bridge` | The bridge (Go module). |
| `adapters/go`, `adapters/ts`, `adapters/dart` | The language adapters. |
| `editors/vscode` | The VS Code extension. |
| `npm/hoc-backbone` | `hoc-backbone` npm package: config types and schemas. |
| `schema/` | Generated JSON Schemas. |
| `conformance/` | Fixture repositories and the harness. |
| `action.yml`, `scripts/build-for-ci.mjs` | The GitHub Action and its build script. |

## Releases

A stable tag `v<VERSION>` on `master` is a release:
[release.yml](.github/workflows/release.yml) checks the tag against
[VERSION](VERSION), builds from source, attaches one VSIX per target
(`win32-x64`, `linux-x64`, `darwin-x64`, `darwin-arm64`) and a checksums
file to the GitHub Release, and publishes the extension to the Visual
Studio Marketplace and Open VSX. Tags with a suffix, such as
`v0.0.2-DEV`, are development bookmarks and trigger nothing. Changes
reach `master` through pull requests with green CI.

[VERSION](VERSION) is the single source of truth for the version;
`node scripts/check-versions.mjs` checks that the server constant,
every package manifest, and the adapters' describe replies match it.

## License

MIT; see [LICENSE](LICENSE).
