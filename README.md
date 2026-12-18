# HOC Backbone

HOC Backbone v0.0.1 is a structural-analysis tool for code repositories, driven by the normative spec in [todo/spec-v3.md](todo/spec-v3.md) (Draft v3.12). One Go kernel (`backbone`) drives per-language adapters over NDJSON transport, statically evaluates `backbone.config.mts`, assembles nodes and edges into an IR, and evaluates rules against it. A VS Code extension and a TypeScript runtime library ship alongside.

The canonical release version is `0.0.1`. The root [VERSION](VERSION) file is the single source of truth; `node scripts/check-versions.mjs` enforces that the kernel constant, every package manifest, and the adapter describe literals all match it.

## Install in VS Code and Cursor

The release package is tracked at `editors/vscode/backbone.vsix`. From the repository root:

```bash
code --install-extension editors/vscode/backbone.vsix
cursor --install-extension editors/vscode/backbone.vsix
```

Run only the command for the editor you use. To rebuild the package:

```bash
make build-extension
```

The VSIX ships only the kernel and bridge binaries plus the adapter sources. On first activation the extension builds the adapter payloads it needs on your machine, lazily per language present in the workspace: the Go toolchain for Go files, Node.js for TypeScript/JavaScript files, and the Dart SDK for Dart files. Auto-discovery checks settings, then `PATH`, then common install locations; when it fails, a wizard prompts for the executable path and saves it to `backbone.toolchain.go`, `backbone.toolchain.node`, or `backbone.toolchain.dart`. Per-adapter results (built, failed with its error, or toolchain missing) appear in the **Backbone Adapters** view in the Explorer and the **Backbone Adapters** output channel, with Retry and Locate Toolchain actions; the status bar shows a warning when any adapter failed. The release trees below instead ship prebuilt adapters and need no Go toolchain. Setting `backbone.serverPath` uses an external server binary and skips on-client builds.

To install the kernel itself, first build the release binaries with `make binaries`, then run the install script for your platform from the repository root. It copies the self-contained release tree built under `binaries/` into `~/.local/backbone` (Windows: `%LOCALAPPDATA%\Programs\backbone`), then you add that directory to your PATH:

```bash
./install.sh
```

```powershell
.\install.ps1
```

Release binaries are built into `binaries/<platform>/` with `make binaries` (needs Go, Node.js, and the Dart SDK). The kernel and bridge binaries in each platform folder are versioned in git; the adapter payloads under `binaries/adapters/<platform>/` are built locally and gitignored, and the install scripts merge the platform folder with its adapters folder into the install directory. A built tree vendors the TypeScript adapter's JavaScript and complete dependencies, including its native platform package, so it runs outside this repo. Node.js is needed at run time for that adapter, and the Dart adapter binary needs a discoverable Dart SDK (`DART_SDK` or `dart` on PATH) at run time.

## Building

```bash
make build          # kernel + bridge, adapters, and the VS Code extension (.vsix)
make build-client   # kernel + bridge and the VS Code extension only (no adapters)
make build-kernel   # kernel + bridge only, staged under bin/
make build-adapters # Go/TS/Dart adapters only, staged under bin/adapters/
make test           # version check, go test, typecheck, npm tests
make analyze-dart   # dart pub get + dart analyze when the SDK is installed
node scripts/check-versions.mjs
```

## GitHub Actions and releases

Consumer repositories run backbone in CI through the composite action in this repo's root (`action.yml`). It installs only the toolchains the workspace needs, builds the kernel, bridge, and requested adapters from this repo at the pinned ref (`scripts/build-for-ci.mjs`), and runs `backbone` — no release download, no paid GitHub features:

```yaml
- uses: actions/checkout@v7
- uses: huseyinonalcom/hoc-backbone@v0.0.1-DEV
  with:
    adapters: auto # go.mod -> go, tsconfig.json/package.json -> ts, pubspec.yaml -> dart; or an explicit list such as "go"
    # args: check    # backbone command; the workspace root is appended as --root
```

Releases are cut from tags: push `v<VERSION>` (or `v<VERSION>-<suffix>` for a prerelease such as `v0.0.1-DEV`) and `.github/workflows/release.yml` verifies the tag against `VERSION`, then builds from source and publishes a GitHub Release with per-platform archives (`backbone-<version>-<platform>.tar.gz`, each a self-contained kernel + bridge + all adapters tree for windows-x64 and linux-x64; there are no macOS tarballs because Dart cannot cross-compile to macOS — macOS users install the darwin VSIX, whose extension builds the Dart adapter on the client's Mac), per-target VSIX files, and a SHA-256 checksums file. The tracked `binaries/<platform>/` kernel and bridge copies and `editors/vscode/backbone.vsix` are refreshed from the same source before tagging so repo-local installs stay current.

## Commands

```bash
backbone check --root <repo>
backbone ir --root <repo>
backbone lsp
```

With no config file (or an exact §3.4 template), runs are empty: housekeeping writes `.backbone/` and empty artifacts, and exit code is 0. `--no-cache` forces cold adapter harvests. `--no-housekeeping` (or `BACKBONE_NO_HOUSEKEEPING`) skips `.backbone/` management.

## Layout

| Path | What |
|---|---|
| `cmd/backbone` | Kernel CLI: `check`, `prep`, `report`, `ir`, `ignore`, `lsp`, `schema`, `root`. |
| `internal/config` | Config loading and the §4.2 static evaluator. The kernel lexer/parser evaluates the subset itself; the TS adapter `parse` operation exists in the protocol but the kernel does not use it for config. |
| `internal/scan` | Scan set and file tiers (§6.1–§6.3). |
| `internal/adapterclient` | Adapter locate/describe/harvest/parse transport (§6.4–§6.5), with timeouts and crash-keeps-records. |
| `adapters/go/internal/harvest` | Go harvest core in the Go adapter module. Adapter wire types for every language are generated from `schema/adapter-protocol.schema.json` (Go: `adapters/go/internal/protocol/`). |
| `internal/assemble`, `internal/derive` | Node/edge assembly from unit records and derived facts (§7–§12). |
| `internal/rules`, `internal/selector`, `internal/ignore` | Rule evaluation, selectors, suppression (§13–§14). |
| `internal/cache` | §23 harvest cache: unit keys from rehashed read sets, per-unit store, `--no-cache` for cold runs. |
| `internal/lifecycle` | Pipeline stages S0–S11, reports, exit codes. |
| `internal/lsp` | Language server (§22.3). |
| `internal/ir`, `internal/graph`, `internal/canon`, `internal/schemaemit` | IR and graph shapes, canonical JSON, generated schemas. |
| `internal/housekeeping`, `internal/artifacts`, `internal/diagnostics`, `internal/exitcode`, `internal/mask`, `internal/root`, `internal/stub`, `internal/version` | `.backbone/` housekeeping and locks, atomic writes, diagnostic ids, exit codes, output masks, version identity. |
| `adapters/go` | Go adapter module: standalone adapter binary (NDJSON shell over `harvest`). |
| `adapters/ts` | TypeScript adapter on the pinned `typescript@7.1.1-rc` API: harvest with tracked return types, references, imports, diagnostics, plus the `parse` operation. |
| `adapters/dart` | Dart adapter on the analyzer element model: the §9.5 catalog harvest (declarations by category, references, imports, library units and reads). Selectors use `languagePrimitives.dart.*`. |
| `adapter-bridge` | Kernel-side bridge staged beside the kernel binary; routes each `<lang> <op>` request to the payload under `adapters/<lang>/` beside it (binaries for Go, and for TS/Dart when the payload carries a compiled `backbone-adapter-<lang>` binary; otherwise node on `dist/cli.js` for TS and dart on the Dart sources). Kept separate from the adapters: it is staging machinery, and may later accept plugins for other language adapters. |
| `editors/vscode` | VS Code extension (LSP client, bundled server staging with adapters). |
| `npm/backbone` | `backbone` npm package: config TypeScript types. |
| `runtime/` | TypeScript runtime library (Part IV); the kernel does not import it. |
| `schema/` | JSON Schemas generated from the Go types (`internal/schemaemit`); freshness is test-enforced. |
| `conformance/` | §24 fixture layout and harness. |
| `todo/roadmap.md` | What in the spec is not yet implemented, phased. |

## Distribution layout

`make build` (or the VS Code `build-server` script) stages one self-contained tree:

```
bin/
  backbone[.exe]
  adapter-bridge[.exe]              routes by language
  adapters/go/                      Go adapter binary
  adapters/ts/                      dist/cli.js + vendored node_modules (run with node)
  adapters/dart/                    backbone-adapter-dart[.exe] binary + Dart sources (dart fallback)
```

The kernel finds the bridge beside its own executable (after `BACKBONE_ADAPTER_BRIDGE`, before `PATH`; §6.4), uniformly for every language. The bridge itself is never staged inside the adapters folder: it sits beside the kernel, and the payloads sit under the sibling `adapters/<lang>/` folders.

## Status

Implemented and tested: config evaluation and lowering, scan, NDJSON adapter transport for Go/TS/Dart, the Dart catalog harvest, TS tracked types and `parse`, harvest cache, assembly, derived facts, rules, suppression, exit codes, IR/graph/report output, LSP, and the VS Code extension.

Deferred by the spec, not implemented in v0.0.1: the plugin flow (§19 hook runner and §21 commands, two edges of one feature), codegen (§20), and conformance goldens beyond harness presence checks. See [todo/roadmap.md](todo/roadmap.md). User documentation lives in [docs/](docs/index.md).
