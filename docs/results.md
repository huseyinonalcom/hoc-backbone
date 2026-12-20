---
title: Results
---

# Results

Every finding of a run is a result with a rule id, a severity
(`error`, `warning` or `info`), a message, and a location: a file
range, a file, or a node. The editor shows results as diagnostics, and
the CI check prints them and sets the exit code (see
[GitHub Actions](github-action.md)).

## Classes

| Class | Ids | Severity |
|---|---|---|
| Rule results | Your rule, directory and generator ids, and `backbone/codegen/*` | From the rule (`result.severity`), the generator (`severity`), or always `error` for directory violations. |
| Broken code | `backbone/ts/ts<N>`, `backbone/ts/tsconfig`, `backbone/go/syntax`, `backbone/go/load`, `backbone/dart/<code>`, `backbone/harvest/unreadable`, `backbone/harvest/dependency-missing` | `failures.brokenCode`, default `warning`. `off` drops them. |
| Kernel fault | `backbone/kernel-fault` | `failures.kernelFault`, default `error`. Cannot be ignored. |
| Config warnings | `backbone/adapter/missing`, `backbone/adapter/incompatible`, and the `backbone/config/*` warnings below | `warning`. |

Ignore entries can suppress or downgrade every result except the kernel
fault (see [Configuration](configuration.md#ignore-entries)).

### Config warnings

| Id | Meaning |
|---|---|
| `backbone/adapter/missing` | A language's adapter did not answer `--describe` (usually not built). That language is skipped. |
| `backbone/adapter/incompatible` | An adapter answered with an error, another protocol, or another language. That language is skipped. |
| `backbone/config/no-directories` | No non-ignore directory entry, so nothing is scanned. |
| `backbone/config/directories-tie` | Two equally specific directory entries govern one file; the later one wins. |
| `backbone/config/directory-symlink` | A directory entry's walk root is reached through a symbolic link and walks nothing. |
| `backbone/config/node-type-overlap` | Two primitive leaves match one declaration; the first leaf by name wins. |
| `backbone/config/rule-vacuous` | A rule can never report, such as a `canNotCall` with an empty list. |
| `backbone/config/stale-reference` | An ignore entry names a rule id that does not exist. |

### Kernel faults

When Backbone itself fails (an adapter crash, an internal invariant
violation, or a failed graph render), the run still reports what it
can, and adds one `backbone/kernel-fault` result. Its detail points to
the crash report at `.backbone/artifacts/crash/<runId>.json`, which
lists each cause (`backbone/adapter/crash`, `backbone/kernel/invariant`,
`backbone/graph/render-failed`). An adapter crash is listed per
affected file, plus once per adapter with its error and captured
stderr (a Go panic's stack, for example). A kernel fault at or above `fail-on`
makes the CI check exit 3.

## Tool errors

A tool error stops the run: no results are produced, and the CI check
exits 2. In the editor, config errors appear on `backbone.config.mts`.

| Id | Meaning |
|---|---|
| `backbone/config/syntax-error`, `not-static` | The config cannot be parsed, or uses TypeScript outside the static subset. |
| `backbone/config/import-cycle`, `import-not-found` | A config import is circular or cannot be resolved. |
| `backbone/config/invalid`, `unknown-key` | The config's shape is wrong: not an object, a root `name` key, `version` other than 1, or an unknown key. |
| `backbone/config/duplicate-id`, `unknown-reference` | Two items share an id, or a name is not bound. |
| `backbone/config/rule-invalid`, `predicate-invalid` | A rule or predicate is malformed, or uses a root its `on` does not offer. |
| `backbone/config/selector-invalid`, `selector-unknown-type` | A selector is malformed, or names an unknown node type. |
| `backbone/config/directories-mode-invalid`, `directories-duplicate`, `directories-case-conflict`, `directories-invalid` | A directory entry is malformed or conflicts with another. |
| `backbone/config/ignore-invalid` | An ignore entry is malformed. |
| `backbone/config/generator-invalid` | A generator or its template is malformed. |
| `backbone/ignore/forbidden` | An ignore entry names `backbone/kernel-fault`. |
| `backbone/gitignore/markers-invalid` | The managed `.gitignore` block's markers are damaged. |
| `backbone/tool/io`, `usage`, `crash` | A file could not be read or written, bad command-line usage, or an unexpected crash before results existed. |
