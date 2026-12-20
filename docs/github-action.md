---
title: GitHub Actions
---

# GitHub Actions

The repository root is a composite action. It installs only the
toolchains your repository needs, builds the server, bridge, internal
check runner and the needed adapters from source at the ref you pin,
then runs the check. It downloads no release assets and needs no paid
GitHub features.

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

The check reports every result as one line,
`<file:line:col> <severity> <rule>: <message>`, followed by a count.
The job fails when the check exits non-zero:

| Exit code | Meaning |
|---|---|
| 0 | No unsuppressed result at or above `fail-on`. |
| 1 | At least one unsuppressed result at or above `fail-on`. |
| 2 | A tool error: an invalid config, an unreadable file, or bad usage. |
| 3 | The `backbone/kernel-fault` result is at or above `fail-on`: Backbone itself failed. |

The CI check reports generator outputs that are missing or stale
instead of writing them; see [Code generation](codegen.md).

## Inputs

| Input | Default | Effect |
|---|---|---|
| `adapters` | `auto` | Adapters to build. `auto` builds the languages your `backbone.config.mts` scans, the same set the editor builds. Otherwise, a comma- or space-separated list of `go`, `ts`, `dart`. |
| `fail-on` | `error` | `error`, `warning` or `info`: the lowest severity that fails the job. |
| `go-version` | empty | Go version for the builds and the harvest. Empty picks the higher of this repository's `go.mod` version and your root `go.mod` version. |
| `node-version` | `26` | Node.js version for the TypeScript adapter. |
| `dart-sdk` | `stable` | Dart SDK channel or version for the Dart adapter, when no scanned package depends on Flutter. |
| `flutter-version` | `stable` | Flutter branch or tag, cloned from `github.com/flutter/flutter` when Dart is built and a `pubspec.yaml` declares `sdk: flutter`. Flutter's bundled Dart SDK then builds the Dart adapter. |

The steps run with `GOTOOLCHAIN=auto`, so nested modules can switch
toolchains. Housekeeping (the `.gitignore` block and the template
config) never runs in CI.

## Pinning

Pin a release tag such as `@v0.0.2` (pending; the latest release is
`v0.0.1`). Release tags never move. Tags with
a suffix (`@v0.0.2-DEV`) are development bookmarks that can move
without notice.

## Repository requirements

- **Go.** The Go adapter loads packages with `GOPROXY=off`, so the
  action runs `go mod download` in every `go.mod` it finds before the
  check. The search goes four directories deep and skips
  `node_modules`, `.git`, `.backbone`, `bin`, `dist`, `build` and
  `.dart_tool`. Modules your
  `go.mod` reaches through a local `replace` directive must be checked
  out at that path first. For example, for
  `replace example.com/sdk => ../sdk`:

  ```yaml
  - uses: actions/checkout@v7
  - uses: actions/checkout@v7
    with:
      repository: example/sdk
      path: sdk
  - run: mv "$GITHUB_WORKSPACE/sdk" "$GITHUB_WORKSPACE/../sdk"
  - uses: huseyinonalcom/hoc-backbone@v0.0.2
  ```

- **Dart.** When Dart is built, the action runs `flutter pub get` in
  every package that declares `sdk: flutter` and `dart pub get` in the
  others, with the same search as for `go.mod`.
- **TypeScript.** Install your dependencies (`npm ci`) before the
  action, so the adapter can resolve imported types. Unresolved
  packages appear as `backbone/harvest/dependency-missing` results.

The action uses `bash` and works on Linux, Windows and macOS runners.
