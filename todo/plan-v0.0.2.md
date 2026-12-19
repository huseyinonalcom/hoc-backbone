# Plan — v0.0.2

Status: planned (2026-12-19). Branch `v0.0.2-DEV`.

v0.0.1 shipped on 2026-12-18: [GitHub release](https://github.com/huseyinonalcom/hoc-backbone/releases/tag/v0.0.1)
and the VS Code Marketplace (publisher `huseyinonalcom`, uploaded by
hand). The composite action runs in mevzuat-rag CI and is green.

v0.0.2 is the first release that goes through the full pipeline:
PR → green CI → merge → stable tag → GitHub release → Marketplace and
Open VSX publish without stored tokens. Its theme is **distribution
and release hygiene, plus the main known performance gap**. No new
spec features: the plugin flow (§19+§21) and codegen (§20) stay
deferred.

Release flow (decided): dev tags (`v*-*`) are free bookmarks and
trigger nothing; a stable tag on `master` after a merged, green PR is
a release. Published tags are never moved.

Steps marked **[owner]** need the repository owner (accounts, web
settings, decisions); everything else can be done on the branch.

## Next steps

In order; each line names the section item it comes from.

1. **Commit the work so far** on `v0.0.2-DEV` and push: docs refresh,
   MIT license, Dart `lowerCaseName`, this plan. Add a one-line
   License section (MIT) to the root README in the same commit.
2. **Line endings and roadmap encoding** (A1, D16): `.gitattributes`
   `* text=auto eol=lf` + renormalize; decode `roadmap.md` once. Then
   fix the stale roadmap lines this plan already knows about: Dart
   "ignores overlays", the license, and the macOS and string-reference
   decisions.
3. **Small hygiene batch** (A2, A3, D17, D18): CI on push to `master`,
   action major bumps, dead code (`Qualify`, `Tier`, preset comment,
   `prep` help text), mark `migration-mevzuat-rag.md` historical.
   Gate: `make test` and `check-versions` green locally and in PR CI.
4. **[owner] Open VSX setup** (B5–B7), in parallel with 2–3: Publisher
   Agreement, namespace, hand-publish the four v0.0.1 VSIXes, revoke
   the token, register the trusted publisher.
5. **Open VSX publish step and docs** (B8, B9) once step 4 is done.
6. **Performance, first slice** (C11): multi-package benchmark layout
   and profile. **Stop for review** with the numbers before C12–C14.
7. **Dart overlay test** (C15): can run any time; small.
8. **Performance, rest** (C12 → C13 → C14) as the profile dictates;
   whatever is unfinished moves to v0.0.3.
9. **Release:** version bump (A4), PR, green CI, merge, tag `v0.0.2`,
   watch both registry publishes (B10).
10. **After release** (D19, D20): repository description/topics and
    GitHub Pages [owner]; pin mevzuat-rag to `@v0.0.2`; delete the
    local `V0.0.1-DEV` branch.

Cross-repo, not blocking v0.0.2: mevzuat-rag switches `Calls` from ID
strings to references (decision in E). Plan it in mevzuat-rag's own
TODO; it needs no kernel change.

## Already on `v0.0.2-DEV`

- `release.yml` publishes all four VSIXes through Marketplace Trusted
  Publishing (`id-token: write`, `vsce publish --oidc`, vsce ≥ 4.1.0).
  The policy is active for `huseyinonalcom/hoc-backbone` with
  `release.yml`; it has not been used yet.
- Docs refresh: the README and `docs/` lead with installing from the
  Marketplace, the release archives, and the action (`@v0.0.1`); new
  `docs/github-action.md`; the extension README (the Marketplace page)
  gained a getting-started example and requirements, and its build
  notes moved to `editors/vscode/DEVELOPMENT.md`; `package.json`
  gained `homepage` and `bugs` links. The Marketplace page picks these
  up with the v0.0.2 publish.
- Dart adapter: diagnostic ids use `DiagnosticCode.lowerCaseName`
  (the deprecated `name` is gone; ids are lower-case as §-table
  `backbone/dart/<code>` requires). `dart analyze` is clean.
- License: switched to MIT (`LICENSE`, `editors/vscode/LICENSE`,
  `editors/vscode/package.json`).

## A. Release hygiene

1. **LF line endings everywhere.** With `core.autocrlf=true`, Windows
   checkouts get CRLF copies of the generated protocol files
   (`adapters/ts/src/protocol.ts`, `adapters/dart/lib/protocol.dart`,
   `adapters/go/internal/protocol/protocol.go`), so
   `node scripts/check-versions.mjs` reports them stale locally while
   Linux CI passes. The same class of bug already hit the conformance
   fixture hashes.
   - Replace `.gitattributes` with `* text=auto eol=lf`, plus explicit
     `binary` lines for `*.png`, `*.vsix`, `*.tar.gz`, and
     `binaries/**`. Keep the fixture rule (it is then implied; keep the
     comment explaining why fixtures need it).
   - Run `git add --renormalize .` and commit whatever it reports
     (expected: nothing or a handful of files; the index is LF today).
   - Gate: a fresh Windows clone passes `check-versions` and
     `go test ./...` with no manual normalization.
2. **CI on push to `master`.** `ci.yml` runs only on `pull_request`.
   Add `push: branches: [master]`, so the merge commit itself is
   tested before it gets a tag.
3. **Action runtime deprecations.** `actions/upload-artifact@v4`,
   `actions/download-artifact@v4`, and `softprops/action-gh-release@v2`
   run on a forced newer Node with a deprecation warning. Bump each to
   its current major and check the input names did not change.
4. **Version bump to 0.0.2** — last commit before the PR. Update
   `VERSION`, then every manifest `check-versions` enforces (kernel
   constant, npm packages, adapters, VS Code extension, describe
   literals); update the `@v0.0.1` pins in the README and docs to
   `@v0.0.2`. Gate: `check-versions` and `make test` green.

## B. Open VSX

Cursor, VSCodium, Windsurf, and other VS Code forks install from
[Open VSX](https://open-vsx.org), where the extension is not listed;
today their users install the VSIX by hand. Open VSX now supports
[trusted publishing](https://github.com/eclipse-openvsx/openvsx/wiki/Trusted-Publishing)
(OIDC, no stored token), with one catch: the extension must already
exist with an active version, so the first publish uses a token.

5. **[owner] Account and namespace.** Sign in at open-vsx.org with
   GitHub, link an Eclipse account, and sign the Publisher Agreement
   (required for any publishing). Create an access token in the user
   settings, then create the namespace:
   `npx ovsx create-namespace huseyinonalcom -p <token>`. Trusted
   publishing needs namespace **ownership**, not only membership; if
   the settings page does not show you as owner, claim it per the
   Open VSX "Namespace Access" wiki page.
6. **[owner] First publish by hand.** Publish the four v0.0.1 VSIXes
   from the [v0.0.1 release](https://github.com/huseyinonalcom/hoc-backbone/releases/tag/v0.0.1):
   `npx ovsx publish --packagePath backbone-0.0.1-<target>.vsix -p <token>`
   for `win32-x64`, `linux-x64`, `darwin-x64`, `darwin-arm64`. Then
   revoke the token; nothing stores it.
7. **[owner] Register the trusted publisher.** Open VSX → Settings →
   Trusted Publishers → namespace `huseyinonalcom`, provider GitHub
   Actions: owner `huseyinonalcom`, repository `hoc-backbone`,
   workflow `release.yml`, no environment (same shape as the
   Marketplace policy).
8. **Publish step in `release.yml`.** After the Marketplace step, in
   the same job (it already has `id-token: write`):
   ```bash
   for t in win32-x64 linux-x64 darwin-x64 darwin-arm64; do
     npx --yes ovsx@<pinned> publish --trusted-publishing \
       --packagePath "release-assets/backbone-$version-$t.vsix"
   done
   ```
   Pin `ovsx` to the first version that has `--trusted-publishing`
   (check the CLI changelog; 1.4.0 has it). Run the step with
   `if: ${{ !cancelled() }}` so a Marketplace failure does not
   also skip Open VSX; each registry can be re-published by hand from
   the release assets. No `OVSX_PAT` anywhere: `ovsx` prefers a token
   when one is set.
9. **Docs.** Replace "not on Open VSX yet" in the README,
   `docs/getting-started.md`, `docs/index.md`, and
   `docs/lsp-and-editor.md` with the Open VSX link
   (`https://open-vsx.org/extension/huseyinonalcom/backbone`).
10. **First automated publish (both registries).** Watch the `v0.0.2`
    release run; both publish steps must exchange the OIDC token and
    upload four targets. Fallback for either: publish the release
    assets by hand, then fix the policy before v0.0.3.

## C. Performance (roadmap Phase 4/5 residual)

Targets (§23, 10 000 files): warm ≤ 10 s, cold ≤ 2 min, LSP local
≤ 300 ms. Measured: cold 70.6 s (met), warm 125.5 s, LSP local 2.0 s.

Findings from reading the code (`internal/lifecycle/harvest.go`):
- A warm run starts the adapter **twice**: a probe with empty `emit`
  (to get unit records and read sets), then an emit run for the
  changed units. Each start loads the whole scope, so warm costs about
  two cold loads — which is why warm (125 s) is slower than cold
  (70 s).
- LSP edits (`internal/lsp/lsp.go` `runLocal` → `FullRunLSP`) run the
  whole pipeline with the cache disabled whenever overlays are present.
- The benchmark repo (`internal/lifecycle/cache_bench_test.go`) puts
  all 10 000 files in **one Go package**. Go units are packages, so
  any edit invalidates the only unit; no cache design can make that
  case fast. It is a worst case, not a typical repo.

11. **Benchmark shape and profile first.** Add a multi-package layout
    to the benchmarks (for example 200 packages × 50 files, with
    cross-package calls) and keep the single-package one as the
    documented worst case. Profile warm and LSP runs on both and record
    where the time goes (adapter load, per-file record building, read
    rehashing, assembly, evaluation) in `roadmap.md`. Targets apply to
    the multi-package layout.
12. **Harvest manifest: skip the probe.** After each cached harvest,
    store a per-language manifest (the request-level `package` and
    `unit` records with their read sets), keyed like unit keys minus
    the read set (scope, settings, adapter/toolchain identity, lowered
    config, environment). On a warm run, rehash the manifest's reads:
    - every unit unchanged → replay from the cache with **no adapter
      process at all**;
    - some units changed → one adapter call with `emit` = those
      units' members (its request-level records replace the manifest),
      instead of probe + emit.
    If the fresh unit records disagree with the manifest for a unit
    that was not emitted (membership moved), emit those too in a
    follow-up call. Gates: `TestTransportWarmEqualsCold` and the
    helper-collapse warm-edit/warm-delete conformance fixtures stay
    green; a new test counts bridge invocations (zero on an unchanged
    tree, one after a one-file edit).
13. **Adapters build records only for emitted files.** The roadmap
    notes adapters harvest every file before filtering by `emit`.
    Move the filter before per-file record building in the Go, TS, and
    Dart adapters (the load and type check still cover the scope).
    Gate: the `emit-independence` conformance fixture (subset records
    byte-identical to all-emit records) stays green.
14. **LSP runs use the cache.** Let overlay runs keep the cache on:
    `rehashReads` hashes the overlay bytes instead of disk for
    overlaid paths, so only units that read an edited buffer miss; do
    not store overlay-derived entries (they would only churn the
    store). Gate: `BenchmarkLSPLocal` ≤ 300 ms on the multi-package
    layout, plus an edit-one-file test asserting unchanged units are
    not re-harvested.
15. **Dart overlays: prove and correct the record.** The Dart harvest
    already reads unsaved buffers through the analyzer's
    `OverlayResourceProvider` (`adapters/dart/lib/harvest.dart`), but
    no test covers it and `roadmap.md` still says Dart ignores
    overlays. Add an adapter test (overlay adds a function that is not
    on disk; its declaration must appear) and fix the roadmap line.

C is the largest section. Ship A + B + D as v0.0.2 if C is not done;
whatever is finished in C ships, the rest moves to v0.0.3.

## D. Cleanup

16. **Repair the `roadmap.md` encoding.** About 290 `§` signs (and
    dashes and arrows) are double-encoded (`Â§`, `â€”`, `â‰¤`). Decode
    once (read as UTF-8, encode as Windows-1252, decode as UTF-8) and
    diff-check that only those sequences changed. Do this before any
    other roadmap edit, including items 11 and 15.
17. **Remove dead code left by deferrals.**
    - `rules.Qualify` (`internal/rules/rules.go`) and
      `qualify_test.go`: presets are gone; nothing calls it.
    - The `""` for built-in presets comment in
      `internal/config/evaluate.go`.
    - The `scan.Tier` type and constants (`internal/scan/tiers.go`):
      unused outside their file.
    - `prep` help text promises "generated outputs" (`cmd/backbone/cli.go`,
      `docs/cli.md`); codegen is deferred, so describe what `prep`
      does today. If it equals `check`, say so.
18. **Stale todo docs.** `migration-mevzuat-rag.md` describes the v3.9
    pilot (presets, generators, hooks). Mark it historical at the top,
    with one paragraph on the current state (mevzuat-rag runs the
    action in CI with a signature-only config).
19. **[owner] Repository metadata and docs site.** Set the repository
    description and topics. `docs/` already has a Jekyll `_config.yml`
    but GitHub Pages is off; enabling it is free for public repos
    (Settings → Pages → deploy from `master`, `/docs`). Then set the
    repository homepage to the site URL.
20. **mevzuat-rag pin.** After v0.0.2 is out, move mevzuat-rag's
    workflow from `@v0.0.1-DEV` to `@v0.0.2`, and delete the local
    `V0.0.1-DEV` branch here.

## E. Decisions

Decided:
- **License:** MIT (done on `v0.0.2-DEV`).
- **macOS:** no macOS CI build job. Kernel and bridge already
  cross-compile, and adapters are built on the client (the darwin
  VSIXes already work this way).
- **String-prop references:** mevzuat-rag will switch `Calls` to
  references instead of teaching the kernel to follow string IDs.
  Track that in mevzuat-rag, not here.

Still open (owner):
- **Tracked binaries.** `binaries/*` and `editors/vscode/backbone.vsix`
  are still committed (9 files, about 27 MB each). Releases now ship
  every artifact. Stop tracking them (and rewrite `install.sh` /
  `install.ps1` to install from a release archive or a local
  `make binaries`)? Breaking only for local workflows that read those
  paths.

## Later (not v0.0.2)

- Plugin flow (§19 hook runner + §21 commands) and the adapter bridge
  as plugin host.
- Codegen (§20 + Appendix C builtins).
- Remaining conformance fixtures: exit-code precedence, reserved
  composite keys, no-implicit-rules over cycles/orphans.
- Adapter protocol `omitempty` deviation (required zeros omitted):
  needs discriminated record types in the protocol source of truth.
- Kernel-side filesystem watcher for edits made outside the editor.
- A queued LSP run cannot be cancelled while it waits on the §3.8
  lock.
- Bundling the extension (vsce warns about 1064 files / 408 JS).
- Spec text questions: the §24 example leaf `feature` vs the §5.1 name
  rule, the §13.7.2 sentinel value, the missing §25 `backbone/go/type`
  row, and nested unknown keys (§4.1).
