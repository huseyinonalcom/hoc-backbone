# HOC Backbone

Starter repository for [HOC Backbone](docs/spec-v3.md) (Draft v3.9), a structural-analysis tool for code repositories. One Go kernel drives per-language adapters. This tree is a CLI and libraries. It is not a hosted app.

The normative spec is `docs/spec-v3.md`. `docs/spec-v3-runtime.md` is the runtime companion (Part IV). `docs/spec-v3-prototype-mapping.md` is background only.

## Layout

| Path | Spec |
|---|---|
| `cmd/backbone` | Kernel CLI, `backbone` (§16.2). |
| `internal/config` | Config file, templates, Appendix A.1 types (§4, §5). |
| `internal/housekeeping` | `.gitignore` block, generated config, lock, `NOTE.md` (§3). |
| `internal/scan` | Scan set and the three file tiers (§6.1–§6.3). |
| `internal/adapterclient` | Adapter protocol client (§6.4–§6.5, A.6). |
| `internal/ir` | IR, evaluation, crash report, `graph.json` shapes (A.2–A.5). |
| `internal/graph` | Edges, including v3.9 untracked-helper collapse, and graph files (§10, §18). |
| `internal/rules` | Rules, preset id qualification, overrides (§5.3, §5.5, §13). |
| `internal/selector` | Selectors (§13.4). |
| `internal/ignore` | Ignore list (§14). |
| `internal/hooks` | Hook stdout control lines (§19). |
| `internal/codegen` | Generators and the Appendix C builtin table (§20). |
| `internal/cache` | Harvest cache and generator cache (§23). |
| `internal/fix` | Fix commands (§21). |
| `internal/lsp` | Language server (§22.3). |
| `internal/artifacts` | Atomic writes and canonical hashes (§3.8, §4.6, §11.2). |
| `internal/canon` | RFC 8785 JSON (§11.2). |
| `internal/exitcode` | Exit codes 0 / 1 / 2 / 3 (§15.7). |
| `internal/diagnostics` | Result classes and the §25 code table. |
| `internal/lifecycle` | S0, S1, and empty-configuration S11 (§2.3, §16). |
| `presets/recommended.json` | The `recommended` preset, embedded in the kernel (Appendix B, §4.3). |
| `schema/` | Starter JSON Schemas for the Appendix A documents and the adapter handshake. |
| `npm/backbone` | Config TypeScript types shipped as the `backbone` package (§3.6). |
| `adapters/backbone-adapter-ts` | TypeScript adapter skeleton, built on tsgo (§6.4). |
| `adapters/backbone-adapter-go` | Go adapter skeleton, built on `go/packages` (§6.4). |
| `adapters/backbone-adapter-dart` | Dart adapter skeleton. The catalog is deferred (§6.6, §9.5). |
| `runtime/` | Runtime library skeleton (RT1–RT6). The kernel does not import it. |
| `conformance/` | §24 fixture layout and a harness skeleton. |

## What works

- `backbone check`, `prep`, `report`, `ir`, `fix`, `ignore list`, `codegen`, and `lsp` accept the flags in §16.2.
- An empty configuration (missing `backbone.config.mts`, or a file whose bytes are a §3.4 template) runs S0, S1, and S11 only (§2.3):
  - no scan, adapters, rules, codegen, or hooks;
  - `.backbone/NOTE.md` with the §3.7 bytes;
  - `config.json` is `{}`, `inputs.json` lists the config file when it exists;
  - empty IR (`ir.json`), empty `graph.json` / `graph.mmd` / `graph.dot`;
  - an evaluation file with empty result arrays for commands that have one (`ir` and `codegen` do not write one);
  - `backbone ir` prints that IR as one canonical JSON line;
  - other commands print nothing;
  - exit code 0.
- Housekeeping (§3.3–§3.5): managed `.gitignore` block, generated config (typed when `node_modules/backbone` exists), skip when `--no-housekeeping` is set, `BACKBONE_NO_HOUSEKEEPING` is non-empty, or `CI` is set to a value other than empty, `0`, or `false`.
- Advisory lock on `.backbone/lock` (§3.8).
- Tool errors print `backbone: error <id>: <message>`, exit 2, and follow the §15.2 cleanup. A config that is not a §3.4 template stops with `backbone/config/parser-missing` because static evaluation is not implemented.
- Exit-code precedence, including the brokenCode (exit 1) versus kernelFault (exit 3) split, is implemented and unit-tested (§15.7). The full evaluator that would produce those results is a stub, so exits 1 and 3 are not produced by a repository run yet.
- Canonical JSON (JCS) for artifacts (§11.2).
- Hook control-line parsing (§19.4).
- `backbone-adapter-go --describe` and `backbone-adapter-ts --describe` (protocol 1). The Go adapter reports the `go` toolchain version when `go` is on `PATH`.
- The runtime effect policy `allowed` / `callAllowed` (RT5) and frame construction (RT2).
- The Appendix B preset is data, embedded with `go:embed`, and unmarshals into the config types.

## What is stubbed

Each stub returns an error or exits non-zero and names the spec section in the message.

- Static evaluation, preset expansion, merge, and overrides (§4.2–§5).
- Scan walks, gitignore matching, and output masks (§6.1–§6.3).
- Adapter harvest and parse. The TS adapter does not call tsgo. The Go adapter does not call `go/packages`. The Dart adapter does not call the analyzer; Dart files stay `unsupported: catalog` until §9.5 exists.
- Node classification, props, declaration ids (§7–§9).
- Edge assembly and v3.9 helper collapse (§10.4–§10.5). The types include `through` and `derived.indirect`.
- Derived facts, rule evaluation, ignore matching (§12–§14).
- Hook processes, codegen, fix commands, LSP session, harvest cache (§19–§23).
- Non-empty graph rendering (§18).
- Runtime state machine and the RT6 scenario runner. `runtime/src/machine.ts` and `runtime/src/harness.ts` name the missing transitions.

`schema/*.schema.json` and `npm/backbone` cover the Appendix A shapes as starter schemas and TypeScript types. They do not encode every cross-field constraint.

## Commands

```bash
make test          # go test, tsc, runtime unit tests
make build         # bin/backbone, bin/backbone-adapter-go, npm build
make analyze-dart  # dart analyze when the Dart SDK is installed
```

```bash
go build ./...
go test ./...
backbone check --root <repo>
backbone ir --root <repo>
```

With no config file, `backbone check` creates `backbone.config.mts` (`export default {};`) unless housekeeping is skipped, writes `.backbone/`, and exits 0.

## Judgment calls

- Go module path: `github.com/hoc/backbone`. Kernel version string: `0.0.0-starter`.
- One Go module contains the kernel and the Go adapter.
- Empty detection without a parser accepts a missing file and the two §3.4 templates (with or without the final LF). Any other file is `backbone/config/parser-missing` (exit 2). `{ version: 1 }` is empty only after lowering (§4.5), which needs the parser, so this starter rejects it.
- The typed template is chosen when `node_modules/backbone` is a directory. Full Node `exports` resolution is part of the §4.3 stub.
- Run ids are 32 hex characters from `crypto/rand`. §15.5’s example is a ULID.
- `backbone lsp` on an empty configuration runs S0, S1, and S11 and exits 0, matching “every command” in §2.3. The long-running server is the §22.3 stub.
- `backbone report` on an empty configuration deletes `reports/`, as §2.3 says, and still writes `evaluation.json`.
- JSON Schemas are hand-written starters. The spec’s generated-from-the-types step is not done.
- The `recommended` preset has a single source file, `presets/recommended.json`. The npm package copies it to `dist/` at build time for the `backbone/presets/recommended` export.
- Conformance goldens for non-empty fixtures are not checked. The harness runs only the empty-config fixture end to end and checks that the other §24 areas are present on disk.
