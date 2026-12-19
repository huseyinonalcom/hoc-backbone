# HOC Backbone roadmap — spec v3.12 work not yet implemented

Status: audit of the working tree against `spec-v3.md` (Draft v3.12)
and `spec-v3-runtime.md` (Part IV, RT1–RT6), 2026-12-15.
The kernel in the working tree is far ahead of the committed starter:
config parsing and
lowering, scan, the in-process Go harvest, assembly, derived facts,
rules, suppression, exit codes, graph rendering, reports, and a
functional LSP server exist. What follows is only what is missing or
partial against the normative v3.12 text, phased by dependency.

Reading guide:

- **Missing** — no implementation; only types, table rows, or a stub.
- **Partial** — implemented with named deviations from the spec.
- **Deferred by spec** — v3.12 itself defers it (§19–§21 plugin flow
  and codegen, Appendix B/C, the Dart catalog, cross-language edges).
  These are not v3.12 defects;
  only their cleanup and, for Dart, the deferred-behavior records are
  listed.
- Each item names the spec section, the code surface to build, and a
  validation gate (test, fixture, or command).

Phase order is a dependency chain: config/scan/adapters (Phase 1) feed
nodes/edges/IR (Phase 2), which feed rules/evaluation (Phase 3), which
the cache consumes (Phase 4), which LSP, reports, and conformance
consume (Phase 5). The runtime (Phase 6) is an independent TypeScript
library with no kernel dependency. The plugin flow (§19+§21) is not in
this chain: it is deferred with codegen (§20), after v0.0.1.

## Locked for v0.0.1

**Status (2026-12-15): implemented.** NDJSON transport (binary locate,
describe gating, timeouts, crash-keeps-records) for the Go, TypeScript
(7.1.1-rc), and Dart adapters; the TS `parse` operation; the §23 cache
(`UnitKey`, per-unit store, warm emit, `--no-cache`); generalized assemble
over unit records. **Dart catalog (§9.5): implemented** (promoted into
v0.0.1 by decision 2026-12-15) — analyzer-based harvest emitting
declarations (function/class/mixin/enum/type/extension/const/var per
name, privacy-based exported flags), references, imports, library
units and reads; kernel selectors accept `languagePrimitives.dart.*`.
The plugin flow (§19+§21) and
codegen (§20) remain planned for later, explicitly not v0.0.1. The
kernel parses config itself (§4.2): a dedicated in-kernel
static-subset parser is the only config evaluator, and language
adapters are never involved in config evaluation (the former
TS-adapter `parse` route and its fallback were removed; what was
designed as the fallback is now the sole path).

Only two workstreams are v0.0.1 blockers. Everything else in Phases 1–6
is sequenced after them, and the plugin flow is not v0.0.1 at all:

- **Adapter transport (§6.4–§6.5) must finish in v0.0.1.** The NDJSON
  protocol (locate/describe gating, harvest `scope`/`emit`/settings/
  overlays, ordered records, `parse` for config) for TS, Go, and Dart —
  see Phase 0 for the one remaining implementation choice and Phase 1
  for the item list. No v0.0.1 claim about TS, caching, LSP file-local
  results, or conformance replay holds without it.
- **Harvest cache (§23) must finish in v0.0.1.** §23 permits an
  implementation to skip any cache in general; this implementation
  does not exercise that permission. The cache ships, built on the
  transport's `unit`/`reads` records (Phase 4). `--no-cache` is a real
  switch (cold run), not a no-op.

Explicitly **not** v0.0.1: the plugin flow (§19 hooks + §21 commands,
one deferred feature — commands are the kernel waking plugins right
after the IR is built, the hook runner is the kernel listening, and
plugins trigger nothing) and codegen (§20). Both sit in the deferred
section at the end, with the corrected definition. The §19.2–§19.12
work previously listed under Phase 4 lives there now.

## Phase 0 — adapter transport shape, settled before Phase 1

Transport must ship in v0.0.1 (see above). One implementation fork
remains, and it should be settled first:

- **Adapter transport (§6.4–§6.5).** Today Go harvest runs in-process
  (`adapters/go/harvest`, consumed directly by `internal/lifecycle`),
  while the external NDJSON transport is a stub on both sides
  (`internal/adapterclient` `Harvest`/`Parse` return `stub.TODO`;
  `adapters/ts/src/cli.ts` and
  `adapters/go/main.go` exit 1). Either (a) implement
  the §6.5 NDJSON protocol for real and move Go behind it too, or
  (b) amend the spec to bless the in-process library path for Go and
  keep NDJSON only where a process boundary exists (TS, Dart).
  Everything in §23 caching and the §24 adapter-fixture layer depends
  on this choice. Recommendation: (a) for TS/Dart now, and keep the Go
  library as the harvest core behind a thin protocol shell, so units,
  reads, and emit sets (needed by §23) have one producer.

## Phase 1 — config, scan, adapters

### Configuration and housekeeping (§2–§5)

- §2.3: **done** — a non-empty config with no non-ignore directory
  entry emits `backbone/config/no-directories` (target key
  `directories`) from `runPipeline`, alongside the §3.7 note;
  entries matching no files emit neither. Gate:
  `TestNoDirectoriesWarningAndNote`. `IsTemplate` is now exact-bytes
  only (no-trailing-LF variants no longer match).
- §3.2/§15.5: **done** — `NewRunID` returns 32 random hex
  characters (`internal/artifacts/write.go`); no ULID remains.
- §3.4/§4.3: **done** — `ResolveBackbonePackage` uses full §4.3
  package resolution (nearest `node_modules/backbone/package.json`
  in ancestors, exports/main entry must resolve), via the shared
  free `findPackage`. Gate: `TestResolveBackbonePackage` plus
  `TestEmptyConfigCheck` (nearest-wins pin) and exports fixtures.
- §3.7: **done** — `NOTE.md` bytes now match the spec exactly
  (`internal/housekeeping/templates.go`). Gate: exact-bytes
  assertion in `TestNoDirectoriesWarningAndNote`.
- §3.8: **done** — `lock_other.go` is an exclusive-create sentinel
  lock for exotic targets (plan9, js/wasm, wasip1), documented as
  not self-releasing on holder death. Gate: cross-builds for
  plan9/js/wasm/wasip1 compile `internal/housekeeping`;
  `TestAcquireBlocksUntilRelease` covers unix/windows.
- §4.1: **done (root)** — root `name` now yields
  `backbone/config/invalid` (checked before the unknown-key sweep).
  Residual: nested unknown keys are still silently ignored
  (`internal/config/lower.go`) — decide rejection vs tolerance
  (see §13.7.3 ambiguity note in Deferred). Gate:
  `TestLowerEmptyAndUnknownKey` incl. the `name` case.
- §4.2: **done** — the kernel's own lexer/parser (`lex.go`,
  `parse.go`) is the sole config evaluator; no adapter is consulted
  (`tree_eval.go` and the TS probe path are deleted, and the
  fallback-parser residuals were closed when the tests were ported:
  per-entry `type` imports are now discarded instead of resolved as
  values). Residuals to re-verify in the sole parser: heuristic
  `skipType`, destructuring classification (`syntax-error` vs
  `not-static`), `0b`/`0o` literals. Gate: `TestEvaluate*` in
  `internal/config`.
- §4.3: **done** — exports wildcards (longest-prefix, `*`
  substitution) and array fallbacks resolve in order;
  extensionless exact files never resolve (the resolved file must
  carry `.mts/.ts/.mjs/.js`); the root module is keyed by its
  symlink-resolved path so self-imports cycle immediately. Gate:
  `TestExportsWildcardAndArray`, `TestExtensionlessExactFileRejected`.
- §4.4: **done** — installs dedupe by source id (first in
  resolution order wins; differing bytes are
  `backbone/config/invalid`); a value already carrying another
  module's source keeps it, so re-exports never steal the binding;
  a `package.json` qualifies for `npm:` identity only with both
  name and version. Gate: `TestSameVersionInstallsDedupeAndConflict`,
  `TestReExportKeepsOriginIdentity`.
- §4.5: **partially done** — per-section validation now covers the
  Appendix A.1 enumerations consumers silently diverge on
  (`failures.brokenCode`/`kernelFault` closed sets, §15.6).
  Residual: full per-section shape validation against A.1 (nested
  unknown keys remain ignored; see §4.1 residual in Deferred).
  Gate: `TestIDValidationBatch` (failures cases).
- §5.1: **done (decided)** — the root object is a group, so
  `nodeTypes: {}` (a group with no leaves) is
  `backbone/config/invalid`, decided over the §4.5 empty-drop.
  Gate: `TestEmptyNodeTypesInvalid`.
- §5.2: **done** — declaration (tree) order is tracked by the
  evaluator (`EvalResult.Order`) and used by flattening and
  expansion; unknown type values expand to nothing and raise the
  selector unknown-type validation at lowering; single-object
  `canContain`/`canNotContain` expand like one-element lists.
  Gate: `TestExpansionOrderUnknownAndSingleObject`.
- §5.3: **done** — ignore-entry ids follow the rule-id shape;
  `backbone`/`hook` first segments are reserved in every namespace
  (hooks cannot be named `backbone`/`hook`); meta-entry targets
  resolving nowhere are `backbone/config/unknown-reference`.
  Gate: `TestIDValidationBatch`.
- §5.4: **done** — `--severity` applies to diagnostic warning ids
  in `DiagnosticResults`; restricted ids are `backbone/tool/usage`
  and unknown ids raise `stale-reference` at the pipeline level
  (§15.6 above). Broken-code/kernel-fault ids are deliberately not
  CLI-settable (§5.4 step 3). Empty configurations skip severity
  validation, per §2.3. Gate: rules + lifecycle severity tests.
- §5.5: **done (identity)** — re-exports keep the origin module's
  source (see §4.4); rule and directory results carry `Source`
  (kernel diagnostics carry none, per spec). Residual cosmetic:
  scalar values have no identity (containers, which carry every
  attributed item, do). Gate: `TestReExportKeepsOriginIdentity`.
- §3.6: **done (verified)** — `RepoNames` merging narrows
  `NodeTypeName`/`HookName` as designed: with the generated
  augmentation `"Feature"`/`"Util"` compile and `"Nope"` is
  rejected (TS2322); without it the fallback is plain `string`.
  Verified by hand with the pinned TS 7.1.1-rc against a built
  `npm/backbone`; no committed tsc gate (the package has no local
  typescript install).

### Scan (§6.1–§6.3)

The scan suite now exists (`internal/scan/scan_test.go`) and gates
every item below.

- §6.1–§6.3: **done** — scan-set membership requires a governing
  non-ignore entry (§6.1 rules 1–2; walked-only files stay out),
  `*.types.*` normalises to `**/*.types.*` (§13.7.1) before
  matching and ranking, symlinked walk roots walk nothing and emit
  `backbone/config/directory-symlink`, `Walked` includes entered
  directories, rule 2–3 removals, preloaded `.gitignore` files and
  the `go.mod` probe, a `.backbone` walk root is
  `backbone/config/directories-invalid`, the §6.2 opt-in disregard
  filter drops ancestor patterns matching the walk root (or its
  `/**` prefix) during preload, and the §6.3 preload loads the
  root-to-parent chain for every walk root (the old `baseDir="."`
  dead-rule bug is gone). Gate: `go test ./internal/scan/`.
  Residual cosmetic only: the `Tier` constants in `tiers.go` are
  still unused by callers.

### Adapter wiring and transport (§6.4–§6.5)

- §6.4: **done with a recorded deviation** — the kernel locates
  only the bridge (`LocateBridge`: `BACKBONE_ADAPTER_BRIDGE`,
  `adapter-bridge[.exe]` beside the kernel, PATH with
  PATHEXT) and gates each language through the bridge's routed
  `--describe` (protocol 2, language, toolchain). The §6.4 text's
  per-language executable location is superseded by the bridge
  boundary (see Deferred, kernel–bridge boundary); the spec text
  is not amended here. Enabled languages are the routing groups
  present in the scan (declared per directory, else extension).
  Adapter-missing uses `backbone/adapter/missing|incompatible`.
  Gate: adapterclient, lifecycle transport, and staged-layout
  smoke tests.
- §6.5 (missing transport): kernel `Harvest`/`Parse` stub; TS and Go
  binaries exit 1. Missing: stdin JSON + cwd, NDJSON record order
  (sorted packages → units → emitted files → diagnostics → single
  `end` with count), violation → `backbone/adapter/crash`, scope/emit
  validation, the settings builder, overlay sending. Gate: TS harvest
  fixture NDJSON replay (recorded in Phase 5).
- §6.5/§6.6 Go in-process deviations: no `unit`/`reads`/`uncacheable`
  records; package records missing for all-skipped directories; overlay
  text ignored for hash/text/ranges (disk bytes are used); `Skipped`
  value `unreadable` is outside the A.6 enum; diagnostics unsorted; a
  single common-prefix `loaderDir` instead of per-module dirs
  (`adapters/go/harvest/*`). Gate: `go test ./adapters/go/harvest/`
  extended (overlay, ranges, modules, diagnostics order).
- §6.4 Go binary: `--describe` version `0.0.0-starter` vs library
  `0.1.0`; neither emits `immutableRoots`; no adapter timeout; load
  failure becomes `backbone/go/load` instead of per-file
  `backbone/adapter/crash` with partial records kept
  (`adapters/go/main.go`). Gate: unified describe
  test, timeout/crash tests.

### TypeScript adapter (§6.6, §7.2, §7.3, §9.2) — largely done

The TS adapter harvests (tsconfig discovery, first-program
assignment, fallback program, tracked-by-return-type). Verified and
fixed against the spec this pass:

- §9.2 name forms all probed: namespaces (`A.B`, types-only→`type`),
  destructuring, overloads (merged, first-signature-to-implementation
  range), declaration merging `@k` (now by name across categories,
  including getter/setter member pairs), `export default` (named and
  anonymous→`default`), `export =`, `module:`/`global`,
  `import:` incl. `require`, `reexport:`, `directive:`,
  `statement:<n>`, member `container.key`.
- §7.3 catalog: interface = `type`; components flagged on JSX
  returns. §10.4: rule 2 (namespace-member plain identifier),
  JSX/decorator occurrences (`via: call`), type positions skipped,
  defining constructor callee excluded, `fromNested` props paths.
- §11.8: imports/reexports resolve (repo/`outside:`/external package
  name, linked-workspace realpath), `typeOnly` and `reexport` set,
  bare-unresolved → `external` + `unresolved`; `import = require()`
  is an import record, `import = A.B` is not.
- §8.2 extraction: nested tracked calls emit the §6.5
  `constructor`+`props` payload; `bigint`/`undefined`/`template`/
  `regex`/`jsx`/`new` kinds; `$`-key escaping; unary minus only on
  numeric literals; `$dynamic` appends instead of overwriting.
- §6.7: TS `dependency-missing` and syntactic-only diagnostics have
  producers.
Gates: `adapters/ts/test/smoke.test.mjs` (6 tests). Residuals:
§11.14 example IR golden (Phase 5), extraction
property-access-into-inlined-object navigation, `propRanges`
precision (§8.2 SHOULD; kernel falls back to $expr ranges).

### §6.7 kernel side — done

- First-per-(language, specifier) dedupe for `dependency-missing`
  results now lives in `internal/rules/rules.go`
  `DiagnosticResults` (path/range order, specifier unwrapped from
  the TS `Cannot resolve '…'` detail); the TS adapter also dedupes
  within a file.
- Go `dependency-missing` now fires for in-repo error-package
  (External) imports too (`modulePackageDirInRepo` in
  `adapters/go/internal/harvest/decls.go`).
- Kernel UTF-8/unreadable gate covers every language:
  `checkKernelFile` in `internal/assemble/assemble.go` replaces the
  dead `other`-only gate; IR paths, masks, config sets, and
  gitignore patterns are NFC-normalized (`golang.org/x/text`), and
  file/package sort keys use `ir.StringLess` (§11.13 invariant
  ordering). Gate: `TestScanNormalizesPathsToNFC`,
  `TestDependencyMissingDedupeAndMessage15_3`.

## Phase 2 — nodes, edges, IR, derived facts (§7–§12)

Exit criteria for this phase: new test suites under `internal/assemble`,
`internal/graph`, and `internal/derive` (none exist today), and the
§11.14 example IR producible end to end.

### Go classification and tracked constructors (§7.4, §7.5, §9.3–§9.4)

- §7.4: **done** — `func init()` is the `init` category
  (`init@2`, … via `finalName`).
- §7.2 R3 (Go): verified OK — parens + `&` is all §7.2 R3 asks of Go.
  R7: **done** — unkeyed struct fields yield members under their
  declared field names, and the member index is keyed by the full
  member name so slice/map elements no longer overwrite each other
  (refs resolve `V[i].F`/`V[k].F` by constant index, §10.4 rule 3).
- §7.5: **done** — `trackedMatch` unwraps aliases alternately with
  pointers (`types.Unalias` loop, so `Alias = *Thing` and `*Alias`
  both match); qualified forms split at the last `.` so slash-less
  paths (`*time.Time`) match; the qualified pointer marker is exact
  (pointer-ness must agree); the callee lookup requires a
  receiver-less `*types.Func`. Composite literals no longer become
  nodes (calls only). Gates: `TestHarvestTrackedTypes`,
  `TestHarvestTrackedCallRules`.
- §9.3/§9.4: **done** — a lone import takes the whole `GenDecl`
  range (keyword included); member ranges are the keyed (or
  unkeyed) element. The multi-name alphabetical order is §11.13
  (`range.start`, `name`), not a defect. Gate:
  `TestHarvestInitImportAndMemberRanges`.

### Nodes and props (§8)

- §8.1: **done** — kernel `anythingbutfunction` excludes `function`
  and `method` for Go (§7.4), `function` only for TS (§7.3);
  `go.init` is now a valid selector category. Gate:
  `TestGoAnythingButFunction`.
- §8.2: **done** — unary minus on numeric literals is plain
  (`negatedBasicLit`); integers outside ±2^53 are `bigint` $exprs
  (tri-state `basicLitValue`); the kernel transform stores
  `$dynamic` in props (no `Unsupported` entries) and remaps stored
  `ref`/`call` references from declaration id to node backbone-id
  (`remapExprRefs` after `mapDeclarations`); `calleeRef` resolves
  method callees via `Selections`. Gates:
  `TestHarvestPropsNumericLiterals`, `TestHarvestPropsMethodCalleeRef`,
  `TestTransformKeepsDynamic`, `TestRemapExprRefs`.
- §8.3/§10.2: declared edges now see the kept `$dynamic` refs and
  the remapped targets (the walk already resolved via
  `declNodeID`). Node-kind calls inside `$dynamic` are demoted to
  `call` (not nodes, §8.4). Gate: `TestTransformKeepsDynamic`.
- §8.4: **done** — an invalid constructor index strips the adapter
  `constructor`/`props` payload instead of leaking it. Gate:
  `TestTransformInvalidCtorIndexStripped`.

### Edges (§10)

- §10.3 (+ §10.1 endpoint mapping, §7.2 R5 kernel side): **done** —
  `nodeAtPath` descends plain objects/arrays and crosses nested-node
  boundaries for both R5 binding (`Validators.0`) and source
  attribution (`Input.Sub`); wire `float64` indices address arrays
  (`ir.GetPath`); members of node containers resolve source and
  target through the container. Gate: `TestNodeAtPathDescent`.
- §10.4: **done** — rule-3 member resolution uses the constant
  index/key (`TestHarvestMemberIndexRefs`); chain ids are renumbered
  0-based dense and references sorted by `range.start` in
  `normalizeRefs`; TS rule 2, JSX, decorators, and `import =`
  verified in the TS batch.
- §10.5/§12: **done** — the dead `internal/graph` `Collapse`/
  `Assemble` stubs are deleted (the BFS collapse in
  `internal/assemble/edges.go` is the implementation); the §10.5
  H1/H2 worked example passes end to end at assemble level
  (direct+indirect merge, shortest-path through). Gate:
  `TestHelperCollapse10_5`.

### IR (§11) and derived facts (§12)

- §11.1: **done** — `canon.CanonicalBody` strips top-level `meta`,
  kernel `detail` members, `toolError.message`, and the
  brokenCode/kernelFault/diagnostic result messages; `props`,
  `$expr` contents, and tag values pass through as user data. The
  §23 input closure is implemented in the cache keys (Phase 4).
  Conformance wiring is Phase 5. Gate: `TestCanonicalBody`.
- §11.2: **done** — numbers serialize per ECMAScript
  `Number::toString` (RFC 8785) in `internal/canon`; present empty
  map/`false`/`0` props survive `omitempty` (`Node.Props` is `any`).
  Gates: `TestNumberFormatting`, `TestPresentPropsSerialization`.
- §11.3: **done** — assembly sets `ir.IRVersion` (`"1.0"`) like the
  empty IR and the evaluation/graph documents. Gate: lifecycle and
  schemaemit suites.
- §11.4–§11.9: mostly stale — Go `Skipped` is only
  `"build-constraints"` (`"unreadable"` is the legal `contentHash`);
  TS and Dart adapters both harvest; assembly copies `component`;
  `tags` arrive with hooks (§19, deferred); files/packages and
  imports sort `StringLess` (§11.13). Remaining: TS
  imports/reexports/`typeOnly` (TS batch, §9.2). Gate: assemble
  file/package tests still to add.
- §11.11–§11.13: stale — meta adapters come from bridge
  `--describe` per language with scanned files and now sort by
  language; diagnostic records carry no class in §6.5, so the
  kernel's `code` classification is by construction. Gate: assemble
  order/meta tests still to add.
- §11.15: the hook-stage IR (`stage: "hooks"`, `ir.hooks.json` without
  tags) is missing — only the final IR is written and `doc.Tags` is
  never set. Deferred with the plugin flow (§19, S4) — not v0.0.1 work.
- §12: derived facts are otherwise implemented (callers/callees counts
  and ids, `callDepth` via SCC, `inCycle`/`cycleId`, file/package/repo
  counts). The mixed-edge `indirect` bug is **fixed**: the fact is
  present on edges with any `through` location and true exactly when
  every location has one. Gate: `internal/derive` tests (new suite)
  incl. mixed indirect; `covered` still awaits its own coverage test
  (and depended on the §6.1 governing fix, now done).
- §1 (paths): **done** — scan paths, masks, config sets, and
  gitignore patterns are NFC-normalized. Gate:
  `TestScanNormalizesPathsToNFC`. (LSP UTF-16 output is Phase 5.)

## Phase 3 — rules, directories, ignore, diagnostics (§13–§17)

### Rules and predicates (§13.3–§13.6)

- §13.3: **done** — unknown `condition.source` is `rule-invalid` in
  `evalNodeCondition`; placeholder validation runs before the vacuous
  `canNotCall` return; `on: "edge"` predicates are root-validated
  against `{caller, callee, edge, file, repo}` in `evalEdgeRule`.
  Gates: `TestSourceAndVacuousPlaceholder13_5`,
  `TestEdgePlaceholders13_6`.
- §13.4: **done** — term splitting is quote-aware (`prop:["a+b"]=5`);
  `edgeTo` validates against lowered node types at lowering
  (`selector-unknown-type`); `scalarEquals` compares canonical JSON
  (§11.2); dead `id:`/`node:`/`group:` kinds removed (unresolved
  edge targets match nothing); member/node `languagePrimitives`
  matching verified. Gates: `TestQuotedPlusAndScalarCanon`,
  `TestLangPrimMemberAndNodeMatching`, `TestIgnoreEdgeToUnknownType`.
- §13.5: **done** — combinators are presence-checked (`!= nil`), so
  empty `allOf` is true and empty `anyOf` is false; exactly-one-form
  is enforced; `contains` requires rhs-present; array projection was
  removed from `walkSegs`; `caller.ids` resolves over the always-set
  caller view list (`caller.count` is `0` when uncalled); `rule.id`
  is set in node/edge contexts; node subjects sort by (file,
  range.start, backbone-id) for `rule.subjects`. Gates:
  `TestPredicateForms13_5`, `TestContainsAbsentRef13_5`,
  `TestNoArrayProjection13_5`, `TestCallerViews13_5`.
- §13.6: **done** — placeholders are validated for every rule kind
  with per-kind simple-key allowlists (`validatePlaceholders`);
  available-but-unset simple keys render empty; `on: "edge"` `{name}`
  is the edge key and `{type}` renders empty. Gates:
  `TestEdgePlaceholders13_6`, `TestPlaceholderAvailability13_6`.

### Directories (§13.7)

- §13.7 mode table: **done** — presence-counted on the evaluated map
  in lowering (`ignore: false` counts as a mode and fails MUST-be-true);
  `backbone/config/directories-mode-invalid` emitted. Gate:
  `TestDirectoryModeInvalid`.
- §13.7.1: **done** — `mask.NormalizeDirectoryMask` (NFC + `**/`
  prefix) shared by scan and lowering; `directories-duplicate` and
  `directories-case-conflict` validated in lowering; `mask.Compile`
  rejects `?`, character classes, and braces. Gates:
  `TestDirectoryMaskDuplicateAndCaseConflict`, `TestNormalizeDirectoryMask`,
  `TestCompileRejectsUnsupported`. Specificity and tie-breaking
  (§13.7.2) were already implemented.

### Ignore list (§14)

- §14.1: **done** — `validateEntry` rejects a `downgradeTo` other
  than `warning`/`info`, an empty declaration file/name, a target
  without a kind, and a keyless non-`repo` target (all
  `backbone/config/ignore-invalid`, now registered in the §25 code
  table; the spec table still lacks the row — deviation for the
  Batch E §25 reconciliation). Gates: `TestValidateEntry14_1`.
  (§14.2 matching is implemented.)
- §14.3: **done** — the stale-reference key is `ignore[<i>].rules`;
  known-id checks use `diagnostics.IsKnownResultID` (non-tool §25
  rows plus broken-code patterns), so tool-error ids are stale;
  per-entry kernel-fault results cannot be named
  (`backbone/kernel-fault` is forbidden in `ignore.Match`, on top of
  the §15.4 aggregation). Gates: `TestIgnoreStaleReferenceKey14_3`,
  `TestForbiddenKernelFault14_3`.
- §14.4: **done** — `runPipeline` takes a partial flag (`--file` /
  `--node`, LSP buffer runs): `ignore.Match` omits stale from the
  status list and `on:"ignoreEntry"` rules are not evaluated.
  Gate: `TestPartialRunSkipsStale14_4`.
- §14.5: **done** — `ignore list` honours `--rule` and
  `--format json` (canonical array of `{id, status, matched}` rows);
  the listing is always a full run, so every entry carries a
  computed status (`-` only if a status is genuinely absent).
  Gate: `TestIgnoreListFlags14_5`.

### Diagnostics, faults, exit codes (§15, §17, §25)

- §15.2: **done** — `runPipeline` returns a partial output carrying
  the pipeline run id and configHash on post-lowering errors;
  `fail()` writes the tool-error evaluation with both (hash omitted
  only pre-lowering); an uncontained panic in the pipeline becomes
  `backbone/tool/crash` and `fail()` writes its crash report.
  Gates: `TestToolErrorEvaluationConfigHash15_2`,
  `TestToolCrashWritesCrashReport15_2`. Residual: panics during
  artifact emission (S8) are not contained.
- §15.3: **done** — broken-code results synthesize the message per
  id kind (`TypeScript reports TS<N> here.`, Go/Dart/harvest
  generics) and carry the toolchain text in `Detail`; the
  `dependency-missing` first-per-(language, specifier) dedupe is in
  `DiagnosticResults`. Gate:
  `TestDependencyMissingDedupeAndMessage15_3`.
- §15.4: **done (aggregation)** — kernel faults aggregate into
  exactly one `backbone/kernel-fault` result (class `kernelFault`,
  no subjects, fixed message, count+version+crash-path detail,
  non-ignorable via `ignore.Match`); per-entry results are gone.
  Gate: `TestKernelFaultAggregation`. Residual: the minimal-IR
  total-failure path has no producer today (`assemble.Build` and
  `derive.Derive` do not error), so an outside-file fault during
  IR building still surfaces as a tool error; build the minimal-IR
  writer when a producer exists.
- §15.5: **done** — `writeCrashReport` (lifecycle emit) writes
  `.backbone/artifacts/crash/<runId>.json` for runs with kernel
  faults: faults sorted by (file, range.start, id) with absent
  values first, canonical body, run id only in meta + filename,
  adapter info attached to `backbone/adapter/crash` faults. Gate:
  `TestWriteCrashReport` (schema validation of the fixture lands
  with the Phase 5 conformance goldens).
- §15.6: **done** — `brokenCode` defaults to `warning`; `"off"`
  drops broken-code results (IR entries remain); `kernelFault`
  defaults to `error`. CLI `--severity` applies to diagnostic
  warning ids; naming a restricted id (kernel-fault, broken-code,
  tool-error) is `backbone/tool/usage`; an unknown id is a
  `stale-reference` with a `cli` target (§5.4 step 3). Gate:
  `TestFailureSeverities`, `TestCliSeverityOnWarnings`,
  `TestSeverityRestrictedAndUnknown`. (§15.7 exit-code core was
  already implemented and unit-tested.)
- §16.1 S6: **done** — `evalTopRule` checks the off state before any
  dispatch or validation; `evalDirectories` skips selector
  compilation for off entries; the pre-v3.10 `RuleOverrides` /
  `ApplyOverrides` dead code is deleted (overrides were removed in
  spec v3.10). Gate: `TestOffRuleSkipped16_1`.
- §17: **done** — the message key applies to rule/hook results only;
  the final tie-break is the JCS form of the canonical part
  (`canon.CanonicalBody`, meta stripped). Kernel-fault results carry
  no subjects (§15.4) and adapter warnings carry
  `{kind: "adapter", key: "<language>"}` (§6.4). Gates:
  `TestSortMessageKeyRuleOnly17`, `TestSortCanonicalPartTieBreak17`,
  `TestSortAdapterTargets17`, `TestSortAbsentFirst17`.
- §25: **done** — phantom registrations removed from
  `diagnostics.Table`: `backbone/node/invalid-id|duplicate-id|
  unresolved-owner`, `backbone/config/constructor-unmatched`,
  `backbone/config/preset-*`, and `backbone/codegen/*` (deferred §20;
  re-add when codegen lands). They no longer count as known for
  stale-reference or severity restriction; deferred-plugin ids
  (`backbone/hook/*`, `backbone/plugin/*`) stay, as spec §25 lists
  them. `backbone/go/type` stays registered (code follows §15.3; the
  spec §25 first row omission is a spec-side inconsistency to fix
  there). Gates: `TestPhantomIDsNotRegistered25`,
  `TestKnownResultIDs25`.

## Phase 4 — harvest cache (§23, locked for v0.0.1)

The plugin flow (§19+§21) is not in this phase and not in v0.0.1: it is
one deferred feature (kernel runs configured commands right after the
IR is built, waking plugins; the hook runner listens on their control
channel; plugins trigger nothing). Its remaining work — runner stub
`internal/hooks` `Run` with zero callers, S4 wiring, control-channel
completeness, tags/results write side, limits, file-change snapshot,
plugin health, Windows process model — is inventoried in the deferred
section at the end, to be built when the spec undeferrs §19.

The cache (§23) is the other v0.0.1 lock (see top). It is committed
work, not an option: §23 permits skipping a cache in general, and
v0.0.1 does not skip.

- §23 cache build (locked): **done** — `cache.UnitKey` hashes the
  re-hashed read set, sorted scan set, lowered config, §11.1 env,
  repo root, and kernel/adapter/toolchain versions; the kernel
  probes with empty `emit`, loads hit units, emits changed/missing
  units, and stores freshly harvested units
  (`internal/lifecycle/harvest.go`). `--no-cache` is a real cold-run
  switch. Gates: `TestUnitKeyDeterministic`,
  `TestUnitKeyChangesWithRead`, `TestStoreRoundTrip`,
  `TestTransportWarmEqualsCold` (warm artifacts byte-identical to
  cold, incl. request-level records). Warm-hit verified by mtime
  probe: cache entries are not rewritten on a hit.
- §23 perf targets (10k files: warm ≤ 10 s, cold ≤ 2 min, LSP
  ≤ 300 ms, < 2 GB): benchmark harness added
  (`internal/lifecycle/cache_bench_test.go`; `BACKBONE_BENCH_FILES`
  overrides the 10 000 default). Two superlinear hot spots found by
  profiling and fixed: (1) the Go adapter loaded by per-file
  `file=` patterns (one `go list` per query in the go/packages
  driver; measured 58.9 s vs 0.47 s for one directory pattern at
  200 files) — now directory patterns with a `file=` fallback for
  uncovered files; (2) rule evaluation rebuilt JSON views of every
  subject and linearly scanned all declarations per edge context
  (106 s of 124 s at 3000 files) — views are now memoized on the
  evaluator. Cold at 3000 files: 124 s → 8.8 s. Remaining gap:
  warm still pays a full probe load (the adapter harvests every
  file before filtering by `emit`), and LSP overlay runs re-harvest
  the whole scope (cache disabled), so the warm ≤ 10 s and LSP
  ≤ 300 ms targets need probe/emit short-circuiting (Phase 5
  watching work). Measured on the dev machine (i5-10600K, Windows)
  at 10 000 files: cold 70.6 s (target ≤ 2 min: met), warm 125.5 s
  (target ≤ 10 s: missed — probe re-harvests internally plus
  read-set rehashing), LSP local 2.0 s (target ≤ 300 ms: missed —
  overlay runs re-harvest the full scope), kernel heap ~100 MB
  (target < 2 GB incl. adapters: kernel side only measured).
- §23 profile, v0.0.2 (2026-12-19; same machine, 10 000 files,
  `-benchtime=1x`, one benchmark per process). The benchmarks now
  have a multi-package layout (`...Multi`: 200 packages × 50 files,
  each package's `Entry` calling the next — a linear import chain,
  so transitive read sets are large) beside the single-package worst
  case, a warm-unchanged case, per-iteration edits in the warm case
  (the first 1% of files, i.e. 2 packages), and a `harvestObserver`
  hook reporting adapter calls and time per kind. "Rest" is scan,
  config, assembly, evaluation, and emit (ns/op minus the observed
  harvest time).

  | Run | Total | Adapter | Rehash + cache load | Rest |
  |---|---|---|---|---|
  | multi cold | 67.4 s | 62.5 s (1 full) | — | 4.9 s |
  | multi warm, 1% edited | 115.3 s | 22.9 s (probe 11.5 + emit 11.4) | 88.1 s | 4.2 s |
  | multi warm, unchanged | 97.7 s | 10.4 s (probe) | 82.9 s | 4.4 s |
  | multi LSP local | 13.4 s | 10.4 s (1 full, cache off) | — | 3.0 s |
  | single cold | 103.3 s | 98.6 s (1 full) | — | 4.7 s |
  | single warm, 1% edited | 119.9 s | 115.4 s (probe 58.8 + emit 56.6) | 0.8 s | 3.7 s |
  | single warm, unchanged | 64.4 s | 59.3 s (probe) | 0.9 s | 4.2 s |
  | single LSP local | 61.5 s | 58.6 s (1 full, cache off) | — | 2.9 s |

  Findings:
  - Multi-package warm runs are dominated by the kernel's
    `rehashReads`: every unit's read set lists its transitive
    imports' files, and the kernel re-reads and re-hashes each file
    once per unit (no per-run memo; the Go adapter has one). With
    the import chain that is ~10⁶ file reads per run. A per-run
    path→hash memo bounds it to one read per file.
  - An adapter call costs the same with empty `emit` as with full
    `emit` (multi: probe 10.4 s vs LSP full 10.4 s; single: 59.3 s
    vs 58.6 s). The time is package loading and type checking, not
    per-file record building, so C13 (filter before record
    building) has little to gain on these layouts.
  - Cold adapter time includes the Go build cache filling for a new
    tree (multi: 62.5 s cold vs ~10.4 s for any later load).
  - Skipping the probe (C12) removes one ~10 s load from edited warm
    runs and the only load from unchanged ones. LSP with the cache
    on (C14) still pays one full adapter load (~10 s) per edit: the
    300 ms target needs the adapter to load less than the whole
    scope (only the edited units and their imports) or to stay
    resident between runs.
  - The earlier LSP figure (2.0 s) does not reproduce: an overlay
    run is a full adapter load, which takes 58.6 s on the
    single-package layout.

## Phase 5 — lifecycle emit, graph, LSP, reports, conformance (§16, §18, §22, §24, Appendix A)

### Lifecycle and commands (§16)

- §16.1 S5/S8: **done** — graphs render at S5 inside `runPipeline`
  (before rule evaluation, so render faults aggregate per §15.4);
  S8 writes the pre-rendered bytes. The crash write landed in
  Phase 3 (§15.2/§15.5). (`run/<runId>/` deletion + hook termination
  arrive with the deferred plugin flow, §19 S4/S8.)
- §16.2: **done** — an invalid `--file` mask is a usage error at both
  the CLI and `lifecycle.Run`. Gates: `TestInvalidFileMaskCLI16_2`,
  `TestInvalidFileMaskUsage16_2`.
- §16.2: **done (decision recorded)** — the CLI pre-dispatches `lsp`
  to `lsp.Serve` (§16.2's server); `lifecycle.Run("lsp")` now returns
  a usage error instead of the discarded `parser-missing` stub. The
  dead `--list` flag (parsed, never in any flag set, never read) is
  removed. The `schema` command stays as the developer regeneration
  tool for `schema/*.json` — it is not a §16.2 user command; adding
  it to the §16.2 table is a spec-amend candidate for the user.
  Gate: `TestCLICommandTable16_2`.

### Graph artifacts (§18)

- §18.1: **done** — graph errors sort per §11.13 (file, range.start,
  class, id; absent first; JCS string order); the range sorts but is
  not emitted (`GraphError` stays `{class, id, file?}` per the §18.1
  schema). Gate: `TestGraphErrorOrder18_1`. (Vertex/edge forms and
  the empty graph are implemented.)
- §18.4: **done** — an unrenderable vertex (empty id) is omitted from
  all three files with a `backbone/graph/render-failed` document
  error flowing into the crash report and kernel-fault result, and
  stripped from ir.json at emit; a whole-graph marshal failure
  degrades to header-only files with the error lines (structural;
  unreachable with current value types). Gate:
  `TestRenderOmission18_4`, `TestEmptyGraph18_4`.

### Reports (§22.2)

- `backbone-report.json` carries `hooks: {}` — correct for v0.0.1,
  since the plugin flow is deferred; real hook summaries arrive with
  §19. The `.md` rendering now has locations (`file:line:col`),
  detail lines, a suppressed section, and ignore-entry facts
  (`writeReportResult` in `internal/lifecycle/nonempty.go`). Gate:
  `TestReportMarkdownLocations22_2` (hook summaries
  only when §19 undeferrs).

### LSP (§22.3)

The server exists and is wired (`internal/lsp`, `editors/vscode`).
Done: startup full run scheduled immediately (§22.3, not only on
`initialized`); `didChangeWatchedFiles` config-module trigger
(matches the last run's loaded config modules plus the root config
file, debounced full run); `FullRunLSP` takes the §3.8 lock before
loading configuration; cancellation stops harvest mid-flight
(bridge processes killed via context, between-language checks too),
not only at checkpoints; UTF-16/UTF-8 position conversion from
buffer lines with `positionEncodings` negotiation (utf-8 only when
offered); backbone-id-only results resolve file+range from the last
full IR's node/declaration; real `ageMs` aging with `irStatus` on
full-run completion and buffer open. Remaining deviations:

- File-local results still rerun the whole pipeline with the
  overlay (cache disabled while overlays are present) instead of
  overlay + last-full-IR evaluation (§22.3/§23 targets missed:
  whole-repo re-harvest per edit burst). Publishing filters to
  eligible classes, so results are correct but slow. Overlays are
  consumed by the Go, TS, and Dart harvests (TS parses buffer text
  checker-less via `createSourceFile`; Dart reads buffers through the
  analyzer's `OverlayResourceProvider`, covered by the overlay case in
  `adapters/dart/test/smoke.dart`).
- A queued run blocked on the §3.8 lock cannot be cancelled while
  waiting (cancellation applies once the pipeline starts).
- Exit/EOF waits unboundedly for in-flight runs to finish
  publishing (balanced WaitGroup); with harvest cancellation this
  is short in practice.
- No kernel-side filesystem watcher: edits outside the editor are
  noticed only when the client sends `didChangeWatchedFiles` (the
  VS Code client registers the config pattern) or the buffer is
  saved/reopened. Target flow: watch the scan set, invalidate only
  changed units, overlay runs reuse cached units. Gate:
  edit-one-file fixture asserting no re-harvest of unchanged units
  per edit burst.
- Gate: `internal/lsp` protocol tests (encoding, backbone-id,
  watched-config, startup-run covered) + the `lsp/startup`
  conformance fixture (scripted stdio golden, done).

### Conformance (§24)

**Done** — 15 implemented areas run goldens (record with `-update`,
verify without): empty-config for check/prep/report/ir/ignore-list
(canonical ir/evaluation/graph bodies, exact mmd/dot, `backbone ir`
stdout-vs-artifact), no-rules-no-results, helper-collapse (Go
fixture; golden pins the §10.5 collapsed edges A→B and C→B) plus
its warm-edit and warm-delete properties (warm artifacts equal cold
artifacts on the final tree), tool-error-cleanup (§15.2: absent
ir/graph/crash/NOTE, tool-error evaluation with configHash),
ts-harvest replay (protocol 2), emit-independence (§6.5: subset
records byte-identical to all-emit records), dart-catalog replay
(§9.5 analyzer catalog), lsp-startup (scripted stdio session;
volatile irStatus fields zeroed, temp-root URIs normalized,
transient empty publishes filtered), runtime-call-effect (RT6
scenario executed through the staged runtime; canonical payload
vs golden). Every artifact is schema-validated by the subset
validator before comparison.
Deviations and notes:

- §24's verbatim example uses leaf key `feature`, which §5.1 forbids
  (`^[A-Z][A-Za-z0-9]*$`). The kernel follows §5.1; the fixture uses
  `Feature`. **Spec decision needed** (§5.1 vs §24 example).
- `--severity` restricted-id rejection moved from the CLI to the
  lifecycle (CLI keeps syntax checks only) so tool errors always
  write §15.2 artifacts through one path: empty configs reject with
  the empty-config hash, non-empty runs in-pipeline with the lowered
  hash.
- The protocol generator consumes the fidelity schema's discriminated
  unions through a flat view (`flatDef`: merged variant properties,
  intersection-required) and maps `const`/nullable-ref/tuple nodes
  to primitive types, so every adapter's generated API is unchanged
  from the pre-union flat DTOs. Regenerated outputs are committed
  fresh (`gen-adapter-protocol.mjs --check` green).
- Dart replay needs writable Dart caches: under a write-restricted
  sandbox it hangs, so replays carry a 180s context timeout and fail
  fast with both streams. Run the harness unsandboxed (normal CI).
- Still pending: exit-code precedence as a kernel fixture (unit
  tested only), reserved composite keys, no-implicit-rules over
  cycles/orphans. (The hooks profile is deferred with the plugin
  flow.)
- Gate: `go test ./conformance/harness/` runs goldens for every
  implemented area; "every normative rule ≥ 1 kernel fixture" is
  the §24 bar.

### Schemas (Appendix A)

The freshness mechanism works (`internal/schemaemit` + `TestSchemasFresh`
passes); generated schemas now match Appendix A fidelity:

- **done** — `enum`/`const` emission from a registry keyed by Go type
  and JSON field (`irVersion: "1.0"`, severity/class/kind enums,
  protocol const 2, `build-constraints`, `true`-literal flags);
  `Pos` emits a tuple (`prefixItems`); required pointer fields are
  nullable (`Describe.toolchain`, `Read.sha256`); objects are closed
  (`additionalProperties: false`) except `BackboneConfig` (`x-*`
  keys); the dead root `Config.source` field is removed.
- **done** — adapter-protocol records are discriminated unions with
  per-variant required fields and `record` consts (synthesized in
  `Generate` from the flat wire DTOs). Residual deviation: the flat
  Go DTOs use `omitempty`, so adapters omit required zeros
  (`generated: false`, `end files: 0`); the kernel reads leniently.
  Proper fix is discriminated record types in the protocol SoT.
- **done** — byte-identical copies ship in `npm/backbone/schema/`
  (`files` field includes `schema`); `TestSchemasFresh` compares
  both copies. Gate: `TestSchemaFidelityAppendixA` pins
  enum/const/tuple/nullability/closed-object/union assertions.

## Phase 6 — runtime library (Part IV, RT1–RT6) — done

The runtime is implemented (`runtime/src/{types,node,schema,canon,
machine,harness,effect}.ts`, 23 unit tests):

- RT1: `defineNode` rejects handler-bearing nodes without `effect`
  and stamps `aclChain` by copying children subtrees at parent
  definition (one copy per parent); `Validator` transformer type;
  schema checks via the subset JSON Schema validator (`src/schema.ts`)
  or the host for `opaque` (no host validator → check fails).
- RT3: the state machine — Enter (depth, re-entry, missing
  evaluator, per-entry ACL in order), Validating (validators then
  `inputSchema`), Running (`handler({ input, auth, call })`, auth
  propagated unchanged), Finishing (`outputSchema`). Handler-less
  nodes pass the validated input through as output.
- RT4: all 11 codes with required `nodeId`/`atState`/`stack`;
  host failures as `host:error` causes; nested terminals nest via
  `cause` with `handler_failed` / "nested call failed" wrappers.
- RT5: effect policy before Enter (chain/immediate coincide on
  reachable stacks — entry checks make the distinguishing stack
  unreachable; `callAllowed` unit tests cover the stack algebra),
  visibility from `aclChain` ids (ancestor/descendant/sibling,
  `internal_call_denied`), callee terminals thrown as error values
  handlers may catch or propagate.
- RT6: `buildScenario` (stub handlers with `calls` bound by id,
  first-match ACL host defaulting to allow, `defineNode` stamping
  for composition children), `printScenario` canonical JSON.
  The `runtime-call-effect` conformance area executes the fixture
  end to end against the RT4 example payload.
- Notes: `frameOf` drops undefined ACL entries so the evaluator is
  only called for declared ACLs; the Go conformance harness builds
  a staged runtime copy (tsc from the repo root toolchain) and
  skips the area when that is unavailable.
- Gate met: per-state/code unit tests + the `call-effect`
  conformance fixture green. (Transports correctly do not exist,
  spec-optional; a Go runtime is "later" per the companion doc —
  deferred, not missing.)

Dart (§6.6, §9.5): resolved — the catalog was promoted to v0.0.1 by
decision (2026-12-15) and implemented (analyzer harvest, dart
selector categories), covered by the dart-catalog conformance
golden. See Locked for v0.0.1.


## Decisions recorded for v0.0.2

- License: MIT (`LICENSE`, `editors/vscode/LICENSE`).
- macOS: no macOS CI build job. Kernel and bridge cross-compile, and
  the darwin VSIXes build the Dart adapter on the client's Mac.
- String-prop references: the kernel does not follow string IDs in
  tracked props; consumers (mevzuat-rag `Calls`) switch to references.

## Deferred by spec v3.12 — not v0.0.1, not missing against v0.0.1

These are substantively correct in the code for v0.0.1; the work is
removing stale leftovers so nothing implies the feature exists, plus
the noted future-build inventories:

- Dart catalog (§9.5): resolved — promoted to v0.0.1 by decision
  (2026-12-15) and implemented (analyzer harvest + dart selector
  categories). See Locked for v0.0.1.
- §20 codegen + Appendix C builtins: no `generators` config, no
  `outputs`, no `codegen` command, `prep` == `check` — correct.
  Cleanup: seven stale `backbone/codegen/*` ids in
  `internal/diagnostics/codes.go`, the pending
  `codegen/catalog-json` fixture naming `builtin:catalog-json`, and
  CLI usage text promising generated outputs.
- §19+§21 plugin flow (deferred as one feature, corrected definition):
  commands are the kernel-side edge — the configured hook commands the
  kernel runs right after the IR is built and derived (S4), waking
  each plugin. The hook runner is the other edge — how the kernel
  listens on the plugin's stdout control channel (lines, tags,
  results). Plugins cannot trigger commands; results carry no
  `command` (§19.7 as corrected in v3.12). Neither edge is v0.0.1:
  no `hooks` config is honored, no commands run, no hook-stage IR,
  tags, or hook results exist. Future-build inventory when undeferred:
  §19.3 runner + S4 wiring (parallel start, tokens, env, logs, runIn),
  §19.2 config validation, §19.4 channel completeness, §19.5 lifecycle
  and timeouts, §19.6 tag write side, §19.7 hook results through
  S6/S7, §19.9 limits, §19.10 file-change snapshot, §19.11 plugin
  health, §19.12 Windows process model, §19.8 determinism. Today:
  `internal/hooks` parses control lines (tested), `Run` is a stub
  with zero callers, lifecycle goes derive (S3) straight to rules
  (S6), and stale `backbone/hook/*` / `backbone/plugin/*` registry rows
  plus the `ClassHook` constant exist with no producer.
- Adapter bridge as plugin host (later version): the bridge
  (`adapter-bridge/`, today the single native launcher staged as
  `backbone-adapter-<lang>`) is kept separate from the adapters
  because it is kernel-side staging machinery, not an adapter.
  When the plugin flow (§19+§21) is undeferred, extend the bridge
  to also accept plugins for other language adapters, so
  third-party adapters and plugins share the kernel's
  Locate/describe/harvest contract without bespoke packaging.
  The router half of that model already shipped early (next
  item): the bridge is a single entry point routing on the
  language argument. What remains later is only the plugin half:
  accepting config-declared names in that same routing argument
  and mapping them to third-party payloads, instead of the
  built-in language table. Not v0.0.1.
  Config-declared adapter plugins belong to the same item: the
  config declares third-party adapters/plugins (name and where
  the payload lives), and the kernel tells the bridge about the
  declaration so the bridge can route a staged name that is not
  one of the built-in three. Today the kernel tells the bridge
  nothing — the bridge learns its language only from its own
  executable name, and `Locate` knows only `go`/`ts`/`dart` plus
  `BACKBONE_ADAPTER_<LANG>`. The future work is therefore three
  pieces: a config key for adapter declarations, `Locate`
  resolving declared names, and a kernel-to-bridge channel (env,
  argv, or a staging manifest beside the bridge) carrying the
  name-to-payload mapping the bridge cannot hardcode.
- Kernel–bridge boundary: **done** (implemented ahead of its
  original later-version slot, as the permanent structure).
  Config directory entries declare `languages`; the kernel scans
  itself, groups filepaths by language (declared, else
  extension), locates only the bridge, and sends one routed
  request per language group. The bridge is a pure router
  (`adapter-bridge <language> <op>`, payloads under `adapters/<lang>/`,
  stdio forwarded unchanged); adapters read what they can and
  ignore the rest; assembly stays kernel-side over records. The
  kernel names no adapter, binary, or payload path. This
  supersedes the §6.4 per-language location text and the former
  argv0 three-name dispatch; the spec text is left unamended and
  the deviation is recorded here and in Phase 1 §6.4. Remaining
  later work is only the plugin half (previous item): routing
  config-declared adapter names through the same bridge.
- Appendix B presets: no presets key — correct. Cleanup: stale
  `preset-*` ids, the `Qualify()` preset helper in
  `internal/rules/rules.go`, a "built-in presets" comment in
  `internal/config/evaluate.go`.
- §13.8 import rules / §13.7.3 `extends`: correctly absent (ordinary
  `on: "import"` rules instead; governing entry alone decides).
  Residual ambiguity only: nested unknown keys such as `extends` are
  silently ignored by lowering, where §4.1 mandates `unknown-key`
  only at the top level — decide whether nested rejection is wanted.
- Cross-language edges and imports-in-graph-visualisation: correctly
  absent (single-language protocol; graph built from IR edges only).
- §23 cache: not deferred — locked for v0.0.1 despite the spec's
  general permission to skip a cache (see top and Phase 4).

## Implemented anchors — do not rebuild

Verified present; each phase's gate should regression-run the existing
tests rather than re-derive these:

- §3.1 repo root, §3.3 managed `.gitignore` block, §3.5 housekeeping
  skip, §4.6 `configHash` + canonical JSON (modulo the §4.4 dedup
  caveat), §5.1 node-type tree flattening (core), §13.7.2 specificity
  and tie-breaking, §14.2 ignore matching, §15.7 exit-code core
  (modulo §15.4), §17 evaluation shape/order mechanism (modulo the
  §17 tie-break fix), §18 vertex/edge forms, §18.2/§18.3 exact forms,
  §18.4 empty graph, §22.1 console text/json, RT5 step 1 effect
  policy, schema freshness mechanism (modulo Appendix A fidelity),
  §8.5 backbone-id escaping, §10.6 unresolved declared targets,
  §9.3 Go name forms and §7.5 tracked-constructor core (modulo the
  Phase 2 deviations).

## Known unknowns (not verified in this audit)

- LSP internals beyond the lifecycle wiring spans: full `internal/lsp`
  body, lock platform bodies, VS Code test/smoke scripts, overlay
  caller-key formation. Phase 5 LSP items rest on wiring + cited spans.
- §24 fixture lowering rejection for `helper-collapse`/
  `recommended-silent` is inferred from `lower.go`, not executed; no
  kernel fixture was run. §23 performance targets are unmeasured.
- Go multi-module/no-module loads via the single `loaderDir` are
  untested by execution; `FuncDecl.Pos()` doc-exclusion rests on
  `go/ast` semantics.
- Dart protocol 1-vs-2 incompatibility and npm package
  typecheck/dist freshness were inferred from constants and sources,
  not executed.
- Spec ambiguities to resolve in the spec, not the code: §5.1 root
  `nodeTypes: {}` empty-vs-invalid; §13.7.2 anchored-depth sentinel
  1244 (text) vs 1249 (example — code follows the example); §25's
  missing `backbone/go/type` row; §4.1 nested unknown-key rejection.
- Provenance: this audit covers the on-disk working tree (substantial
  uncommitted work on top of the initial commit), not a committed base.

## Suggested sequencing

1. Phase 0 decision (adapter transport), then Phase 1 scan fixes +
   §6.4 wiring — these are broken-today bugs (`governing == nil`
   inclusion, `.gitignore` loading) independent of the transport call.
2. Phase 2 edge/IR fixes with the new assemble/derive test suites;
   the §11.3 `irVersion` and §12 `indirect` fixes are one-liners that
   unblock goldens.
3. Phase 3 §15.4/§15.5 (fault aggregation + crash writer) and §15.6
   severity defaults — small, load-bearing, and they make exit codes
   honest.
4. Phase 4 cache build (locked v0.0.1, on Phase 1 `unit`/`reads`
   records) with its benchmark harness.
5. Phase 5 harness goldens early (they become the regression net for
   everything after), LSP fixes, schema fidelity.
6. Phase 6 runtime RT3 → RT5 → RT6 whenever the library is staffed;
   Dart deferred-behavior records with the Phase 1 transport work.
7. After v0.0.1: plugin flow (§19+§21, both edges together) and
   codegen (§20) when the spec undeferrs them.





