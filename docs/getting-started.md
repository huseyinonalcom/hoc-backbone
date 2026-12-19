---
title: Getting started
---

# Getting started

## Install

Pick the route that matches where you want results: in the editor,
on the command line, or in CI. All three run the same kernel.

### Editor extension

Install **Backbone** from the
[Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=huseyinonalcom.backbone)
(`code --install-extension huseyinonalcom.backbone`). Cursor and
other VS Code forks install it from
[Open VSX](https://open-vsx.org/extension/huseyinonalcom/backbone);
offline, download the VSIX for your platform from the
[latest release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest)
and install it with `<editor> --install-extension <file>.vsix`. To
build it from a checkout instead, run
`node scripts/build-vsix.mjs --install <editor>` (needs Go and
Node.js).

The extension ships the kernel and bridge binaries plus the adapter
sources, and builds each adapter on your machine on first
activation, only for the languages present in the workspace. That
needs the Go toolchain for Go files, Node.js for TypeScript and
JavaScript files, and the Dart SDK for Dart files. See
[LSP and editor](lsp-and-editor.md).

### Release archive

Each [release](https://github.com/huseyinonalcom/hoc-backbone/releases/latest)
carries `backbone-<version>-linux-x64.tar.gz` and
`backbone-<version>-windows-x64.tar.gz`, each a self-contained tree
with the kernel, the bridge, and prebuilt adapters. Extract it into
a directory and add that directory to your `PATH`:

```bash
mkdir -p ~/.local/backbone
tar -xzf backbone-<version>-linux-x64.tar.gz -C ~/.local/backbone
export PATH="$HOME/.local/backbone:$PATH"
```

```powershell
$dir = "$env:LOCALAPPDATA\Programs\backbone"
New-Item -ItemType Directory -Force $dir | Out-Null
tar -xzf backbone-<version>-windows-x64.tar.gz -C $dir
# then add $dir to your user PATH
```

At run time the TypeScript adapter needs Node.js, and the Dart
adapter needs a discoverable Dart SDK (`DART_SDK` or `dart` on
`PATH`). Verify the download against
`backbone-<version>-checksums.txt` from the same release. There is
no macOS archive; on macOS, use the extension or build from source.

### GitHub Actions

See [GitHub Actions](github-action.md).

### From source

Building needs Go, Node.js (the TypeScript adapter pins
`typescript@7.1.1-rc`), and the Dart SDK for the Dart adapter.

```bash
make build
make test
```

`make build` runs `build-client` (kernel, bridge, and extension) and
`build-adapters` in order. It stages one self-contained tree:

```
bin/
  backbone[.exe]
  adapter-bridge[.exe]              routes by language
  adapters/go/                      Go adapter binary
  adapters/ts/                      dist/cli.js + vendored node_modules (run with node)
  adapters/dart/                    backbone-adapter-dart[.exe] binary + Dart sources (dart fallback)
```

The kernel finds the bridge beside its own executable, or through
`BACKBONE_ADAPTER_BRIDGE`, or on `PATH`. See [Adapters](adapters.md).

To install from source, run `make binaries`, then `./install.sh`
(Windows: `.\install.ps1`) from the repository root. It copies the
release tree for your platform into `~/.local/backbone` (Windows:
`%LOCALAPPDATA%\Programs\backbone`; `PREFIX=<dir>` overrides it);
add that directory to your `PATH`.

## First run

In a repository root:

```bash
backbone check
```

- With no `backbone.config.mts`, the run is empty (see the housekeeping
  template flow in the spec §3.5): exit code 0, `.backbone/` written.
- With a config, the run evaluates rules and writes artifacts under
  `.backbone/artifacts/` (`config/`, `ir/`, `graph/`, `eval/`).
- `backbone ir` prints the final IR as one line of canonical JSON.
- `backbone report` additionally writes `.backbone/reports/`.

Useful flags: `--root <dir>`, `--no-cache`, `--no-housekeeping`,
`--fail-on <level>`, `--format text|json`. See the
[CLI reference](cli.md).

## Minimal config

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

This declares one node type, every exported Go function, and
reports any that live under `internal/`. The config language is a
static subset evaluated by the kernel's own parser; adapters are
never involved. See [Configuration](configuration.md).
