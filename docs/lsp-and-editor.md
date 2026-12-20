---
title: LSP and editor
---

# LSP and editor

Backbone runs inside your editor. The VS Code extension (also on
Open VSX for Cursor and other forks) starts the bundled
`backbone-server`, a language server that speaks LSP over stdio and
publishes Backbone's results as diagnostics.

## The extension

### Activation and root

The extension activates when the workspace contains a
`backbone.config.mts` at any depth. It runs the server on one
repository root: the first workspace folder with
`backbone.config.mts` directly inside it, or else the first workspace
folder. In a multi-root workspace, put the config at the root of the
folder Backbone should analyse.

### Adapter builds

The VSIX ships the server and bridge binaries for its platform plus
the adapter sources, not prebuilt adapters. On activation the
extension assembles a server tree in its global storage, starts the
server, and builds the adapter for each language the config scans:

```
<globalStorage>/backbone/
  backbone-server[.exe]
  adapter-bridge[.exe]
  adapters/go/     backbone-adapter-go[.exe]   (go build)
  adapters/ts/     dist/ + node_modules        (built with Node.js)
  adapters/dart/   backbone-adapter-dart[.exe] (dart compile) + sources
  .backbone-built.json                         build state
```

Every full run reports the languages of the scanned files in
`backbone/irStatus`. The extension builds the adapters for the ones it
has not built yet and, when it built one, sends `backbone/rerun`, so
the first run on a new machine reports `backbone/adapter/missing` until
the build finishes.

- Windows that share the global storage build one at a time
  (`build.lock` in the global storage; a lock left by a closed window
  is taken over).
- Successful builds are reused until the adapter sources or the
  resolved toolchain change. Failures are remembered until you retry.
- If the Dart compile fails, the bridge falls back to running the Dart
  sources with `dart`.
- If the running server binary is locked (Windows), an update is
  staged as `backbone-server-next` and used on the next start.
- A missing toolchain only disables its own language.

### Toolchains

Each toolchain is resolved in this order: the
`backbone.toolchain.go`, `backbone.toolchain.node` or
`backbone.toolchain.dart` setting; the newest install from a version
manager (Volta, nvm, fnm, asdf or mise for Node.js, FVM for Dart);
`PATH`; then common install locations. When nothing is found, a
prompt offers to locate the executable, and the choice is saved to
your user settings.

The extension starts the server with the resolved toolchains'
directories first on `PATH`, so harvests use the same `go`, `node` and
`dart` that built the adapters.

### What you see

- **Diagnostics** inline and in the Problems panel.
- **Status bar**: starting, running, building adapters, adapters
  failed (with a count), config error, or stale (the last full run is
  older than your unsaved edits). Clicking the adapter warning opens
  the adapters view.
- **Backbone Adapters** view (Explorer): each adapter's state (built,
  failed with the error in its tooltip, toolchain missing, or not
  needed), with **Retry** and **Locate Toolchain** actions. The
  **Backbone Adapters** output channel has the full build log, and
  the **Backbone** output channel has the server log.

### Commands

| Command | Effect |
|---|---|
| Backbone: Show Adapter Status | Opens the adapters view. |
| Backbone: Retry Adapter Build | Rebuilds failed or missing adapters. The running server picks them up on its next harvest. |
| Backbone: Locate Toolchain… | Picks a toolchain executable, saves it to user settings, and rebuilds. |
| Backbone: Track Functions With This Signature | Editor context menu. Asks the server for the tracked-type signature at the cursor, prompts for a PascalCase name, and adds `Name: { type: "<signature>" }` to the first `nodeTypes` object in `backbone.config.mts`. |

### Settings

| Setting | Effect |
|---|---|
| `backbone.serverPath` | A `backbone-server` binary to run instead of the bundled one. Setting it skips the adapter builds; that server must find its own bridge and adapters. |
| `backbone.toolchain.go`, `.node`, `.dart` | Toolchain executables. Empty auto-detects. |
| `backbone.trace.server` | LSP tracing: `off` (default), `messages`, or `verbose`. |

## The language server

```
backbone-server [--root <dir>] [--no-housekeeping] [--stdio]
```

The server takes no command. Without `--root` it uses the nearest
ancestor of its working directory that contains `backbone.config.mts`,
else one that contains `.git`, else the working directory itself.
`--stdio` is accepted for client compatibility (stdio is the only
transport). `--no-housekeeping` skips the startup housekeeping
described in [Getting started](getting-started.md#what-backbone-writes).

### Runs

The server runs the pipeline in two ways.

**Full runs** analyse the whole repository. They happen at startup, on
save, and when a watched file changes outside the editor: the config,
a scanned source file (or any created or deleted source file), a
generator template, or a generator output. Full runs are debounced by
one second, and a newer run cancels an older one. A full run writes
generator outputs and the artifacts under `.backbone/`, publishes
graph-wide results to every file that has them (open or not), and
clears files whose results are gone.

**File-local runs** analyse open buffers while you type, debounced by
250 ms per buffer. They use the [harvest cache](cache.md) read-only,
never write generator outputs, and only produce file-local results:
broken code, directory violations, and `on: "file"` or
`on: "declaration"` rules that read no graph roots. Graph-wide results
on an edited file follow `lsp.graphDiagnostics` (see
[Configuration](configuration.md#editor-options)).

Config errors are published as diagnostics on `backbone.config.mts`
and logged to the **Backbone** output channel.

### Protocol

The server advertises `positionEncoding` (UTF-8 when the client
offers it, else UTF-16) and full-text `textDocumentSync` with open,
close and save. It has no hover, go-to-definition, or code actions.
Beyond the standard document notifications it has:

| Message | Direction | Shape |
|---|---|---|
| `backbone/signatureAt` | request from client | `{ textDocument, position }` → `{ signature }` |
| `backbone/irStatus` | notification from server | `{ runId, ageMs, fresh, finishedAt, languages }`, or `{ fresh: false, error }` after a config error |
| `backbone/rerun` | notification from client | No params. Starts a full run (sent after building an adapter). |

The server also registers file watchers (registration id
`backbone/codegen-watch`) for generator templates and outputs, so
edits to them trigger full runs.
