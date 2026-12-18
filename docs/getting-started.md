---
title: Getting started
---

# Getting started

## Prerequisites

- Go (kernel and Go adapter).
- Node.js (TypeScript adapter at build and run time; the adapter pins `typescript@7.1.1-rc` and release trees vendor its dependencies, including the native platform package).
- Dart SDK (optional; needed only for Dart repositories. Release trees carry a compiled Dart adapter binary, but its analyzer still needs a discoverable SDK at run time).

## Build

```bash
make build
make test
```

`make build` runs `build-client` (kernel, bridge, and extension) and `build-adapters` in order. It stages one self-contained tree:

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

## Install

Build the release binaries first (`make binaries`), then run the
install script for your platform from the repository root. It
copies the self-contained release tree built under `binaries/`
into `~/.local/backbone` (Windows:
`%LOCALAPPDATA%\Programs\backbone`), then you add that directory
to your PATH:

```bash
./install.sh
```

```powershell
.\install.ps1
```

`make binaries` builds the release trees under `binaries/` for
every platform (needs Go, Node.js, and the Dart SDK). The kernel
and bridge binaries in each platform folder are versioned in git;
the adapter payloads under `binaries/adapters/<platform>/` are
built locally and gitignored, and the install scripts merge the
platform folder with its adapters folder into the install
directory. Set `PREFIX=<dir>` to choose another install
directory. Built trees vendor the TypeScript adapter's
dependencies, including its native platform package, so they work
outside this repository. Node.js is needed at run time for that
adapter, and the Dart adapter binary needs a discoverable Dart SDK
at run time.

The editor extension (VSIX) takes the other route: it ships only
the kernel and bridge binaries plus the adapter sources, and
builds each adapter payload on your machine on first activation,
lazily per language present in the workspace (Go toolchain,
Node.js, Dart SDK respectively). Discovery checks the
`backbone.toolchain.go` / `.node` / `.dart` settings, then `PATH`,
then common install locations; a wizard prompts for the executable
path when discovery fails. The **Backbone Adapters** Explorer view
and output channel show which adapters built, which failed (with
the error), and which toolchains are missing, with Retry and
Locate Toolchain actions. The assembled server lives in the
extension's global storage; `backbone.serverPath` overrides it.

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
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  rules: [],
};
```

The config language is a static subset evaluated by the kernel's
own parser; adapters are never involved. See
[Configuration](configuration.md).
