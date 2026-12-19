# HOC Backbone

[![VS Code Marketplace](https://img.shields.io/visual-studio-marketplace/v/huseyinonalcom.backbone?label=VS%20Code%20Marketplace)](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone)
[![Release](https://img.shields.io/github/v/release/huseyinonalcom/hoc-backbone)](https://github.com/huseyinonalcom/hoc-backbone/releases/latest)

HOC Backbone is a structural-analysis tool for Go, TypeScript, and Dart repositories. You declare the architecture of your code in `backbone.config.mts`: node types, the directories they may live in, and rules about what may call what. Backbone harvests your declarations with per-language adapters, assembles them into a graph, and reports every rule violation in the editor, on the command line, and in CI.

One Go kernel (`backbone`) drives the language adapters over NDJSON, statically evaluates the config, builds the IR, and evaluates rules against it. The behaviour is specified in [todo/spec-v3.md](todo/spec-v3.md) (Draft v3.12).

## Install

### VS Code

Install **Backbone** from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone), or from the command line:

```bash
code --install-extension huseyinonalcom.backbone
```

The extension activates in workspaces that contain a `backbone.config.mts` file. It bundles the kernel and builds the adapters it needs on first activation, so it needs the toolchain of each language in the workspace: Go, Node.js, or the Dart SDK. See [LSP and editor](docs/lsp-and-editor.md).

### Cursor and other VS Code forks

Install **Backbone** from [Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone), the registry Cursor, VSCodium, and Windsurf use: search for "Backbone" in the Extensions view. To install offline, download the VSIX for your platform (`win32-x64`, `linux-x64`, `darwin-x64`, or `darwin-arm64`) from the [latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest) and install it:

```bash
cursor --install-extension backbone-<version>-<platform>.vsix
```

### Command line

Each [release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest) carries a self-contained archive for `linux-x64` and `windows-x64`: the kernel, the adapter bridge, and prebuilt adapters. Extract it into a directory and add that directory to your `PATH`:

```bash
mkdir -p ~/.local/backbone
tar -xzf backbone-<version>-linux-x64.tar.gz -C ~/.local/backbone
export PATH="$HOME/.local/backbone:$PATH"
backbone check
```

At run time the TypeScript adapter needs Node.js, and the Dart adapter needs a Dart SDK (`DART_SDK` or `dart` on `PATH`). There is no macOS archive, because the Dart adapter cannot be cross-compiled for macOS; on macOS, use the extension or [build from source](#development). Every release also has a SHA-256 checksums file.

### GitHub Actions

Run Backbone in CI with the composite action in this repository. It builds the kernel and only the adapters your workspace needs, then runs `backbone check`; a violation fails the job.

```yaml
- uses: actions/checkout@v7
- uses: huseyinonalcom/hoc-backbone@v0.0.2
  with:
    adapters: auto # or an explicit list such as "go" or "go,ts"
```

See [GitHub Actions](docs/github-action.md) for the inputs.

## Quick start

Create `backbone.config.mts` at the repository root:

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

Then run `backbone check`. Exit code 0 means no violations, 1 means violations at or above the `--fail-on` level, and 2 means a tool or config error. Without a config file, the run is empty and exits 0.

## Documentation

- [Getting started](docs/getting-started.md): install, first run, artifacts.
- [Configuration](docs/configuration.md): `backbone.config.mts` keys, node types, rules.
- [CLI reference](docs/cli.md): commands, flags, exit codes.
- [GitHub Actions](docs/github-action.md): running Backbone in CI.
- [LSP and editor](docs/lsp-and-editor.md): the language server and the VS Code extension.
- [Adapters](docs/adapters.md): transport, the bridge, Go/TS/Dart harvest.
- [Harvest cache](docs/cache.md): unit keys, warm runs, `--no-cache`.
- [Architecture](docs/architecture.md): pipeline, schemas, versioning.

## Releases

A stable tag `v<VERSION>` on `master` is a release: [release.yml](.github/workflows/release.yml) checks the tag against [VERSION](VERSION), builds everything from source, publishes the GitHub Release (archives, per-platform VSIXes, checksums), and publishes the extension to the Marketplace. Tags with a suffix, such as `v0.0.2-DEV`, are development bookmarks and trigger nothing. Changes reach `master` through pull requests with green CI.

The root [VERSION](VERSION) file is the single source of truth for the version; `node scripts/check-versions.mjs` enforces that the kernel constant, every package manifest, and the adapter describe literals all match it.

## Development

Building needs Go, Node.js, and (for the Dart adapter) the Dart SDK.

```bash
make build          # kernel + bridge, adapters, and the VS Code extension (.vsix)
make vsix           # VS Code extension for this machine, under dist/vsix/
make build-client   # kernel + bridge and the VS Code extension only (no adapters)
make build-kernel   # kernel + bridge only, staged under bin/
make build-adapters # Go/TS/Dart adapters only, staged under bin/adapters/
make test           # version check, go test, typecheck, npm tests
make analyze-dart   # dart pub get + dart analyze when the SDK is installed
```

`make build` stages one self-contained tree:

```
bin/
  backbone[.exe]
  adapter-bridge[.exe]              routes by language
  adapters/go/                      Go adapter binary
  adapters/ts/                      dist/cli.js + vendored node_modules (run with node)
  adapters/dart/                    backbone-adapter-dart[.exe] binary + Dart sources (dart fallback)
```

The kernel finds the bridge beside its own executable (after `BACKBONE_ADAPTER_BRIDGE`, before `PATH`; §6.4). The bridge is never staged inside the adapters folder: it sits beside the kernel, and the payloads sit under the sibling `adapters/<lang>/` folders.

`make binaries` builds release trees for every platform under `binaries/`, and `./install.sh` (Windows: `.\install.ps1`) copies the tree for your platform into `~/.local/backbone` (Windows: `%LOCALAPPDATA%\Programs\backbone`; `PREFIX=<dir>` overrides it). Nothing under `binaries/` is tracked in git; release builds compile everything from source on CI.

### Building the extension locally

`node scripts/build-vsix.mjs` (or `make vsix`) packages the extension for this machine as `dist/vsix/backbone-<version>-<target>.vsix`. It needs Go and Node.js; the extension builds the adapters itself on first activation. Pass a target (`win32-x64`, `linux-x64`, `darwin-arm64`, ...) to cross-package, and `--install <editor>` to install the result:

```bash
node scripts/build-vsix.mjs --install code     # VS Code
node scripts/build-vsix.mjs --install cursor   # Cursor (also codium, windsurf)
make vsix INSTALL=cursor TARGET=win32-x64
```

### Layout

| Path | What |
|---|---|
| `cmd/backbone` | Kernel CLI: `check`, `prep`, `report`, `ir`, `ignore`, `lsp`, `schema`, `root`. |
| `internal/config` | Config loading and the §4.2 static evaluator. The kernel parses the config itself; the TS adapter `parse` operation exists in the protocol but the kernel does not use it for config. |
| `internal/scan` | Scan set and file tiers (§6.1–§6.3). |
| `internal/adapterclient` | Adapter locate/describe/harvest/parse transport (§6.4–§6.5), with timeouts and crash-keeps-records. |
| `internal/assemble`, `internal/derive` | Node/edge assembly from unit records and derived facts (§7–§12). |
| `internal/rules`, `internal/selector`, `internal/ignore` | Rule evaluation, selectors, suppression (§13–§14). |
| `internal/cache` | §23 harvest cache: unit keys from rehashed read sets, per-unit store, `--no-cache` for cold runs. |
| `internal/lifecycle` | Pipeline stages S0–S11, reports, exit codes. |
| `internal/lsp` | Language server (§22.3). |
| `internal/ir`, `internal/graph`, `internal/canon`, `internal/schemaemit` | IR and graph shapes, canonical JSON, generated schemas. |
| `internal/housekeeping`, `internal/artifacts`, `internal/diagnostics`, `internal/exitcode`, `internal/mask`, `internal/root`, `internal/stub`, `internal/version` | `.backbone/` housekeeping and locks, atomic writes, diagnostic ids, exit codes, output masks, version identity. |
| `adapters/go` | Go adapter module: standalone adapter binary (NDJSON shell over `adapters/go/internal/harvest`). Adapter wire types for every language are generated from `schema/adapter-protocol.schema.json`. |
| `adapters/ts` | TypeScript adapter on the pinned `typescript@7.1.1-rc` API: harvest with tracked return types, references, imports, diagnostics, plus the `parse` operation. |
| `adapters/dart` | Dart adapter on the analyzer element model: the §9.5 catalog harvest. Selectors use `languagePrimitives.dart.*`. |
| `adapter-bridge` | Kernel-side router staged beside the kernel binary; sends each `<lang> <op>` request to the payload under `adapters/<lang>/` beside it. |
| `editors/vscode` | VS Code extension (LSP client, bundled server staging, on-client adapter builds). |
| `npm/backbone` | `backbone` npm package: config TypeScript types. |
| `runtime/` | TypeScript runtime library (Part IV); the kernel does not import it. |
| `schema/` | JSON Schemas generated from the Go types (`internal/schemaemit`); freshness is test-enforced. |
| `conformance/` | §24 fixtures and the harness. |
| `action.yml`, `scripts/build-for-ci.mjs` | The composite GitHub Action and its build script. |
| `todo/` | Spec, roadmap, and release plans. |

## Status

Implemented and tested: config evaluation and lowering, scan, NDJSON adapter transport for Go/TS/Dart, the Dart catalog harvest, TS tracked types and `parse`, harvest cache, assembly, derived facts, rules, suppression, exit codes, IR/graph/report output, LSP, the VS Code extension, and the GitHub Action.

Deferred by the spec: the plugin flow (§19 hook runner and §21 commands), codegen (§20), and conformance goldens beyond harness presence checks. See [todo/roadmap.md](todo/roadmap.md) and the next release plan in [todo/plan-v0.0.2.md](todo/plan-v0.0.2.md).

## License

MIT; see [LICENSE](LICENSE).
