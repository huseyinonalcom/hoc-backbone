---
title: GitHub Actions
---

# GitHub Actions

The repository root is a composite action. It installs only the
toolchains your workspace needs, builds the kernel, the adapter
bridge, and the requested adapters from source at the ref you pin,
then runs `backbone`. It downloads no release assets and needs no
paid GitHub features.

```yaml
name: Backbone

on:
  pull_request:
  push:
    branches: [main]

jobs:
  backbone:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: huseyinonalcom/hoc-backbone@v0.0.2
        with:
          adapters: auto
```

The job fails when `backbone check` exits non-zero: 1 for
diagnostics at or above the `--fail-on` level, 2 for tool or config
errors. See the [CLI reference](cli.md).

## Inputs

| Input | Default | Effect |
|---|---|---|
| `adapters` | `auto` | Adapters to build. `auto` detects them from marker files up to three directories deep: `go.mod` for Go, `tsconfig.json` or `package.json` for TypeScript, `pubspec.yaml` for Dart. Otherwise a comma- or space-separated list of `go`, `ts`, `dart`. |
| `args` | `check` | The `backbone` command and flags. The workspace root is appended as `--root`. For example `check --fail-on warning`. |
| `go-version` | empty | Go version for the build. Empty picks the higher of this repository's and your workspace's `go.mod` versions. |
| `node-version` | `26` | Node.js version for the TypeScript adapter. |
| `dart-sdk` | `stable` | Dart SDK channel or version for the Dart adapter. |

## Pinning

Pin a release tag such as `@v0.0.2`; release tags never move. Tags
with a suffix (`@v0.0.2-DEV`) are development bookmarks that can
move without notice.

## Workspace requirements

- **Go.** The Go adapter loads packages with `GOPROXY=off`, so the
  action runs `go mod download` in every `go.mod` it finds before
  running Backbone. Modules your `go.mod` reaches through a local
  `replace` directive must be checked out at that path first.
  For example, for `replace example.com/sdk => ../sdk`:

  ```yaml
  - uses: actions/checkout@v7
  - uses: actions/checkout@v7
    with:
      repository: example/sdk
      path: sdk
  - run: mv "$GITHUB_WORKSPACE/sdk" "$GITHUB_WORKSPACE/../sdk"
  - uses: huseyinonalcom/hoc-backbone@v0.0.2
  ```

- **TypeScript and Dart.** Install your dependencies (`npm ci`,
  `dart pub get`) before the action, so the adapters can resolve
  imported types; unresolved packages appear as dependency
  diagnostics.

The action uses `bash` and works on Linux, Windows, and macOS
runners.
