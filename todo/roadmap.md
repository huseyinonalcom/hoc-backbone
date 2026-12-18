# HOC Backbone roadmap â€” spec v3.12 work not yet implemented

Status: audit of the working tree against `spec-v3.md` (Draft v3.12)
and `spec-v3-runtime.md` (Part IV, RT1â€“RT6), 2026-12-15.
The kernel in the working tree is far ahead of the committed starter:
config parsing and
lowering, scan, the in-process Go harvest, assembly, derived facts,
rules, suppression, exit codes, graph rendering, reports, and a
functional LSP server exist. What follows is only what is missing or
partial against the normative v3.12 text, phased by dependency.

Reading guide:

- **Missing** â€” no implementation; only types, table rows, or a stub.
- **Partial** â€” implemented with named deviations from the spec.
- **Deferred by spec** â€” v3.12 itself defers it (Â§19â€“Â§21 plugin flow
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
library with no kernel dependency. The plugin flow (Â§19+Â§21) is not in
this chain: it is deferred with codegen (Â§20), after v0.0.1.

## Locked for v0.0.1

**Status (2026-12-15): implemented.** NDJSON transport (binary locate,
describe gating, timeouts, crash-keeps-records) for the Go, TypeScript
(7.1.1-rc), and Dart adapters; the TS `parse` operation; the Â§23 cache
(`UnitKey`, per-unit store, warm emit, `--no-cache`); generalized assemble
over unit records. **Dart catalog (Â§9.5): implemented** (promoted into
v0.0.1 by decision 2026-12-15) â€” analyzer-based harvest emitting
declarations (function/class/mixin/enum/type/extension/const/var per
name, privacy-based exported flags), references, imports, library
units and reads; kernel selectors accept `languagePrimitives.dart.*`.
The plugin flow (Â§19+Â§21) and
codegen (Â§20) remain planned for later, explicitly not v0.0.1. The
kernel parses config itself (Â§4.2): a dedicated in-kernel
static-subset parser is the only config evaluator, and language
adapters are never involved in config evaluation (the former
TS-adapter `parse` route and its fallback were removed; what was
designed as the fallback is now the sole path).

Only two workstreams are v0.0.1 blockers. Everything else in Phases 1â€“6
is sequenced after them, and the plugin flow is not v0.0.1 at all:

- **Adapter transport (Â§6.4â€“Â§6.5) must finish in v0.0.1.** The NDJSON
  protocol (locate/describe gating, harvest `scope`/`emit`/settings/
  overlays, ordered records, `parse` for config) for TS, Go, and Dart â€”
  see Phase 0 for the one remaining implementation choice and Phase 1
  for the item list. No v0.0.1 claim about TS, caching, LSP file-local
  results, or conformance replay holds without it.
- **Harvest cache (Â§23) must finish in v0.0.1.** Â§23 permits an
  implementation to skip any cache in general; this implementation
  does not exercise that permission. The cache ships, built on the
  transport's `unit`/`reads` records (Phase 4). `--no-cache` is a real
  switch (cold run), not a no-op.

Explicitly **not** v0.0.1: the plugin flow (Â§19 hooks + Â§21 commands,
one deferred feature â€” commands are the kernel waking plugins right
after the IR is built, the hook runner is the kernel listening, and
plugins trigger nothing) and codegen (Â§20). Both sit in the deferred
section at the end, with the corrected definition. The Â§19.2â€“Â§19.12
work previously listed under Phase 4 lives there now.

## Phase 0 â€” adapter transport shape, settled before Phase 1

Transport must ship in v0.0.1 (see above). One implementation fork
remains, and it should be settled first:

- **Adapter transport (Â§6.4â€“Â§6.5).** Today Go harvest runs in-process
  (`adapters/go/harvest`, consumed directly by `internal/lifecycle`),
  while the external NDJSON transport is a stub on both sides
  (`internal/adapterclient` `Harvest`/`Parse` return `stub.TODO`;
  `adapters/ts/src/cli.ts` and
  `adapters/go/main.go` exit 1). Either (a) implement
  the Â§6.5 NDJSON protocol for real and move Go behind it too, or
  (b) amend the spec to bless the in-process library path for Go and
  keep NDJSON only where a process boundary exists (TS, Dart).
  Everything in Â§23 caching and the Â§24 adapter-fixture layer depends
  on this choice. Recommendation: (a) for TS/Dart now, and keep the Go
  library as the harvest core behind a thin protocol shell, so units,
  reads, and emit sets (needed by Â§23) have one producer.

## Phase 1 â€” config, scan, adapters

### Configuration and housekeeping (Â§2â€“Â§5)

- Â§2.3: **done** â€” a non-empty config with no non-ignore directory
  entry emits `backbone/config/no-directories` (target key
  `directories`) from `runPipeline`, alongside the Â§3.7 note;
  entries matching no files emit neither. Gate:
  `TestNoDirectoriesWarningAndNote`. `IsTemplate` is now exact-bytes
  only (no-trailing-LF variants no longer match).
- Â§3.2/Â§15.5: **done** â€” `NewRunID` returns 32 random hex
  characters (`internal/artifacts/write.go`); no ULID remains.
- Â§3.4/Â§4.3: **done** â€” `ResolveBackbonePackage` uses full Â§4.3
  package resolution (nearest `node_modules/backbone/package.json`
  in ancestors, exports/main entry must resolve), via the shared
  free `findPackage`. Gate: `TestResolveBackbonePackage` plus
  `TestEmptyConfigCheck` (nearest-wins pin) and exports fixtures.
- Â§3.7: **done** â€” `NOTE.md` bytes now match the spec exactly
  (`internal/housekeeping/templates.go`). Gate: exact-bytes
  assertion in `TestNoDirectoriesWarningAndNote`.
- Â§3.8: **done** â€” `lock_other.go` is an exclusive-create sentinel
  lock for exotic targets (plan9, js/wasm, wasip1), documented as
  not self-releasing on holder death. Gate: cross-builds for
  plan9/js/wasm/wasip1 compile `internal/housekeeping`;
  `TestAcquireBlocksUntilRelease` covers unix/windows.
- Â§4.1: **done (root)** â€” root `name` now yields
  `backbone/config/invalid` (checked before the unknown-key sweep).
  Residual: nested unknown keys are still silently ignored
  (`internal/config/lower.go`) â€” decide rejection vs tolerance
  (see Â§13.7.3 ambiguity note in Deferred). Gate:
  `TestLowerEmptyAndUnknownKey` incl. the `name` case.
- Â§4.2: **done** â€” the kernel's own lexer/parser (`lex.go`,
  `parse.go`) is the sole config evaluator; no adapter is consulted
  (`tree_eval.go` and the TS probe path are deleted, and the
  fallback-parser residuals were closed when the tests were ported:
  per-entry `type` imports are now discarded instead of resolved as
  values). Residuals to re-verify in the sole parser: heuristic
  `skipType`, destructuring classification (`syntax-error` vs
  `not-static`), `0b`/`0o` literals. Gate: `TestEvaluate*` in
  `internal/config`.
- Â§4.3: **done** â€” exports wildcards (longest-prefix, `*`
  substitution) and array fallbacks resolve in order;
  extensionless exact files never resolve (the resolved file must
  carry `.mts/.ts/.mjs/.js`); the root module is keyed by its
  symlink-resolved path so self-imports cycle immediately. Gate:
  `TestExportsWildcardAndArray`, `TestExtensionlessExactFileRejected`.
- Â§4.4: **done** â€” installs dedupe by source id (first in
  resolution order wins; differing bytes are
  `backbone/config/invalid`); a value already carrying another
  module's source keeps it, so re-exports never steal the binding;
  a `package.json` qualifies for `npm:` identity only with both
  name and version. Gate: `TestSameVersionInstallsDedupeAndConflict`,
  `TestReExportKeepsOriginIdentity`.
- Â§4.5: **partially done** â€” per-section validation now covers the
  Appendix A.1 enumerations consumers silently diverge on
  (`failures.brokenCode`/`kernelFault` closed sets, Â§15.6).
  Residual: full per-section shape validation against A.1 (nested
  unknown keys remain ignored; see Â§4.1 residual in Deferred).
  Gate: `TestIDValidationBatch` (failures cases).
- Â§5.1: **done (decided)** â€” the root object is a group, so
  `nodeTypes: {}` (a group with no leaves) is
  `backbone/config/invalid`, decided over the Â§4.5 empty-drop.
  Gate: `TestEmptyNodeTypesInvalid`.
- Â§5.2: **done** â€” declaration (tree) order is tracked by the
  evaluator (`EvalResult.Order`) and used by flattening and
  expansion; unknown type values expand to nothing and raise the
  selector unknown-type validation at lowering; single-object
  `canContain`/`canNotContain` expand like one-element lists.
  Gate: `TestExpansionOrderUnknownAndSingleObject`.
- Â§5.3: **done** â€” ignore-entry ids follow the rule-id shape;
  `backbone`/`hook` first segments are reserved in every namespace
  (hooks cannot be named `backbone`/`hook`); meta-entry targets
  resolving nowhere are `backbone/config/unknown-reference`.
  Gate: `TestIDValidationBatch`.
- Â§5.4: **done** â€” `--severity` applies to diagnostic warning ids
  in `DiagnosticResults`; restricted ids are `backbone/tool/usage`
  and unknown ids raise `stale-reference` at the pipeline level
  (Â§15.6 above). Broken-code/kernel-fault ids are deliberately not
  CLI-settable (Â§5.4 step 3). Empty configurations skip severity
  validation, per Â§2.3. Gate: rules + lifecycle severity tests.
- Â§5.5: **done (identity)** â€” re-exports keep the origin module's
  source (see Â§4.4); rule and directory results carry `Source`
  (kernel diagnostics carry none, per spec). Residual cosmetic:
  scalar values have no identity (containers, which carry every
  attributed item, do). Gate: `TestReExportKeepsOriginIdentity`.
- Â§3.6: **done (verified)** â€” `RepoNames` merging narrows
  `NodeTypeName`/`HookName` as designed: with the generated
  augmentation `"Feature"`/`"Util"` compile and `"Nope"` is
  rejected (TS2322); without it the fallback is plain `string`.
  Verified by hand with the pinned TS 7.1.1-rc against a built
  `npm/backbone`; no committed tsc gate (the package has no local
  typescript install).

### Scan (Â§6.1â€“Â§6.3)

The scan suite now exists (`internal/scan/scan_test.go`) and gates
every item below.

- Â§6.1â€“Â§6.3: **done** â€” scan-set membership requires a governing
  non-ignore entry (Â§6.1 rules 1â€“2; walked-only files stay out),
  `*.types.*` normalises to `**/*.types.*` (Â§13.7.1) before
  matching and ranking, symlinked walk roots walk nothing and emit
  `backbone/config/directory-symlink`, `Walked` includes entered
  directories, rule 2â€“3 removals, preloaded `.gitignore` files and
  the `go.mod` probe, a `.backbone` walk root is
  `backbone/config/directories-invalid`, the Â§6.2 opt-in disregard
  filter drops ancestor patterns matching the walk root (or its
  `/**` prefix) during preload, and the Â§6.3 preload loads the
  root-to-parent chain for every walk root (the old `baseDir="."`
  dead-rule bug is gone). Gate: `go test ./internal/scan/`.
  Residual cosmetic only: the `Tier` constants in `tiers.go` are
  still unused by callers.

### Adapter wiring and transport (Â§6.4â€“Â§6.5)

- Â§6.4: **done with a recorded deviation** â€” the kernel locates
  only the bridge (`LocateBridge`: `BACKBONE_ADAPTER_BRIDGE`,
  `adapter-bridge[.exe]` beside the kernel, PATH with
  PATHEXT) and gates each language through the bridge's routed
  `--describe` (protocol 2, language, toolchain). The Â§6.4 text's
  per-language executable location is superseded by the bridge
  boundary (see Deferred, kernelâ€“bridge boundary); the spec text
  is not amended here. Enabled languages are the routing groups
  present in the scan (declared per directory, else extension).
  Adapter-missing uses `backbone/adapter/missing|incompatible`.
  Gate: adapterclient, lifecycle transport, and staged-layout
  smoke tests.
- Â§6.5 (missing transport): kernel `Harvest`/`Parse` stub; TS and Go
  binaries exit 1. Missing: stdin JSON + cwd, NDJSON record order
  (sorted packages â†’ units â†’ emitted files â†’ diagnostics â†’ single
  `end` with count), violation â†’ `backbone/adapter/crash`, scope/emit
  validation, the settings builder, overlay sending. Gate: TS harvest
  fixture NDJSON replay (recorded in Phase 5).
- Â§6.5/Â§6.6 Go in-process deviations: no `unit`/`reads`/`uncacheable`
  records; package records missing for all-skipped directories; overlay
  text ignored for hash/text/ranges (disk bytes are used); `Skipped`
  value `unreadable` is outside the A.6 enum; diagnostics unsorted; a
  single common-prefix `loaderDir` instead of per-module dirs
  (`adapters/go/harvest/*`). Gate: `go test ./adapters/go/harvest/`
  extended (overlay, ranges, modules, diagnostics order).
- Â§6.4 Go binary: `--describe` version `0.0.0-starter` vs library
  `0.1.0`; neither emits `immutableRoots`; no adapter timeout; load
  failure becomes `backbone/go/load` instead of per-file
  `backbone/adapter/crash` with partial records kept
  (`adapters/go/main.go`). Gate: unified describe
  test, timeout/crash tests.

### TypeScript adapter (Â§6.6, Â§7.2, Â§7.3, Â§9.2) â€” largely done

The TS adapter harvests (tsconfig discovery, first-program
assignment, fallback program, tracked-by-return-type). Verified and
fixed against the spec this pass:

- Â§9.2 name forms all probed: namespaces (`A.B`, types-onlyâ†’`type`),
  destructuring, overloads (merged, first-signature-to-implementation
  range), declaration merging `@k` (now by name across categories,
  including getter/setter member pairs), `export default` (named and
  anonymousâ†’`default`), `export =`, `module:`/`global`,
  `import:` incl. `require`, `reexport:`, `directive:`,
  `statement:<n>`, member `container.key`.
- Â§7.3 catalog: interface = `type`; components flagged on JSX
  returns. Â§10.4: rule 2 (namespace-member plain identifier),
  JSX/decorator occurrences (`via: call`), type positions skipped,
  defining constructor callee excluded, `fromNested` props paths.
- Â§11.8: imports/reexports resolve (repo/`outside:`/external package
  name, linked-workspace realpath), `typeOnly` and `reexport` set,
  bare-unresolved â†’ `external` + `unresolved`; `import = require()`
  is an import record, `import = A.B` is not.
- Â§8.2 extraction: nested tracked calls emit the Â§6.5
  `constructor`+`props` payload; `bigint`/`undefined`/`template`/
  `regex`/`jsx`/`new` kinds; `$`-key escaping; unary minus only on
  numeric literals; `$dynamic` appends instead of overwriting.
- Â§6.7: TS `dependency-missing` and syntactic-only diagnostics have
  producers.
Gates: `adapters/ts/test/smoke.test.mjs` (6 tests). Residuals:
Â§11.14 example IR golden (Phase 5), extraction
property-access-into-inlined-object navigation, `propRanges`
precision (Â§8.2 SHOULD; kernel falls back to $expr ranges).

### Â§6.7 kernel side â€” done

- First-per-(language, specifier) dedupe for `dependency-missing`
  results now lives in `internal/rules/rules.go`
  `DiagnosticResults` (path/range order, specifier unwrapped from
  the TS `Cannot resolve 'â€¦'` detail); the TS adapter also dedupes
  within a file.
- Go `dependency-missing` now fires for in-repo error-package
  (External) imports too (`modulePackageDirInRepo` in
  `adapters/go/internal/harvest/decls.go`).
- Kernel UTF-8/unreadable gate covers every language:
  `checkKernelFile` in `internal/assemble/assemble.go` replaces the
  dead `other`-only gate; IR paths, masks, config sets, and
  gitignore patterns are NFC-normalized (`golang.org/x/text`), and
  file/package sort keys use `ir.StringLess` (Â§11.13 invariant
  ordering). Gate: `TestScanNormalizesPathsToNFC`,
  `TestDependencyMissingDedupeAndMessage15_3`.

## Phase 2 â€” nodes, edges, IR, derived facts (Â§7â€“Â§12)

Exit criteria for this phase: new test suites under `internal/assemble`,
`internal/graph`, and `internal/derive` (none exist today), and the
Â§11.14 example IR producible end to end.

### Go classification and tracked constructors (Â§7.4, Â§7.5, Â§9.3â€“Â§9.4)

- Â§7.4: **done** â€” `func init()` is the `init` category
  (`init@2`, â€¦ via `finalName`).
- Â§7.2 R3 (Go): verified OK â€” parens + `&` is all Â§7.2 R3 asks of Go.
  R7: **done** â€” unkeyed struct fields yield members under their
  declared field names, and the member index is keyed by the full
  member name so slice/map elements no longer overwrite each other
  (refs resolve `V[i].F`/`V[k].F` by constant index, Â§10.4 rule 3).
- Â§7.5: **done** â€” `trackedMatch` unwraps aliases alternately with
  pointers (`types.Unalias` loop, so `Alias = *Thing` and `*Alias`
  both match); qualified forms split at the last `.` so slash-less
  paths (`*time.Time`) match; the qualified pointer marker is exact
  (pointer-ness must agree); the callee lookup requires a
  receiver-less `*types.Func`. Composite literals no longer become
  nodes (calls only). Gates: `TestHarvestTrackedTypes`,
  `TestHarvestTrackedCallRules`.
- Â§9.3/Â§9.4: **done** â€” a lone import takes the whole `GenDecl`
  range (keyword included); member ranges are the keyed (or
  unkeyed) element. The multi-name alphabetical order is Â§11.13
  (`range.start`, `name`), not a defect. Gate:
  `TestHarvestInitImportAndMemberRanges`.

### Nodes and props (Â§8)

- Â§8.1: **done** â€” kernel `anythingbutfunction` excludes `function`
  and `method` for Go (Â§7.4), `function` only for TS (Â§7.3);
  `go.init` is now a valid selector category. Gate:
  `TestGoAnythingButFunction`.
- Â§8.2: **done** â€” unary minus on numeric literals is plain
  (`negatedBasicLit`); integers outside Â±2^53 are `bigint` $exprs
  (tri-state `basicLitValue`); the kernel transform stores
  `$dynamic` in props (no `Unsupported` entries) and remaps stored
  `ref`/`call` references from declaration id to node backbone-id
  (`remapExprRefs` after `mapDeclarations`); `calleeRef` resolves
  method callees via `Selections`. Gates:
  `TestHarvestPropsNumericLiterals`, `TestHarvestPropsMethodCalleeRef`,
  `TestTransformKeepsDynamic`, `TestRemapExprRefs`.
- Â§8.3/Â§10.2: declared edges now see the kept `$dynamic` refs and
  the remapped targets (the walk already resolved via
  `declNodeID`). Node-kind calls inside `$dynamic` are demoted to
  `call` (not nodes, Â§8.4). Gate: `TestTransformKeepsDynamic`.
- Â§8.4: **done** â€” an invalid constructor index strips the adapter
  `constructor`/`props` payload instead of leaking it. Gate:
  `TestTransformInvalidCtorIndexStripped`.

### Edges (Â§10)

- Â§10.3 (+ Â§10.1 endpoint mapping, Â§7.2 R5 kernel side): **done** â€”
  `nodeAtPath` descends plain objects/arrays and crosses nested-node
  boundaries for both R5 binding (`Validators.0`) and source
  attribution (`Input.Sub`); wire `float64` indices address arrays
  (`ir.GetPath`); members of node containers resolve source and
  target through the container. Gate: `TestNodeAtPathDescent`.
- Â§10.4: **done** â€” rule-3 member resolution uses the constant
  index/key (`TestHarvestMemberIndexRefs`); chain ids are renumbered
  0-based dense and references sorted by `range.start` in
  `normalizeRefs`; TS rule 2, JSX, decorators, and `import =`
  verified in the TS batch.
- Â§10.5/Â§12: **done** â€” the dead `internal/graph` `Collapse`/
  `Assemble` stubs are deleted (the BFS collapse in
  `internal/assemble/edges.go` is the implementation); the Â§10.5
  H1/H2 worked example passes end to end at assemble level
  (direct+indirect merge, shortest-path through). Gate:
  `TestHelperCollapse10_5`.

### IR (Â§11) and derived facts (Â§12)

- Â§11.1: **done** â€” `canon.CanonicalBody` strips top-level `meta`,
  kernel `detail` members, `toolError.message`, and the
  brokenCode/kernelFault/diagnostic result messages; `props`,
  `$expr` contents, and tag values pass through as user data. The
  Â§23 input closure is implemented in the cache keys (Phase 4).
  Conformance wiring is Phase 5. Gate: `TestCanonicalBody`.
- Â§11.2: **done** â€” numbers serialize per ECMAScript
  `Number::toString` (RFC 8785) in `internal/canon`; present empty
  map/`false`/`0` props survive `omitempty` (`Node.Props` is `any`).
  Gates: `TestNumberFormatting`, `TestPresentPropsSerialization`.
- Â§11.3: **done** â€” assembly sets `ir.IRVersion` (`"1.0"`) like the
  empty IR and the evaluation/graph documents. Gate: lifecycle and
  schemaemit suites.
- Â§11.4â€“Â§11.9: mostly stale â€” Go `Skipped` is only
  `"build-constraints"` (`"unreadable"` is the legal `contentHash`);
  TS and Dart adapters both harvest; assembly copies `component`;
  `tags` arrive with hooks (Â§19, deferred); files/packages and
  imports sort `StringLess` (Â§11.13). Remaining: TS
  imports/reexports/`typeOnly` (TS batch, Â§9.2). Gate: assemble
  file/package tests still to add.
- Â§11.11â€“Â§11.13: stale â€” meta adapters come from bridge
  `--describe` per language with scanned files and now sort by
  language; diagnostic records carry no class in Â§6.5, so the
  kernel's `code` classification is by construction. Gate: assemble
  order/meta tests still to add.
- Â§11.15: the hook-stage IR (`stage: "hooks"`, `ir.hooks.json` without
  tags) is missing â€” only the final IR is written and `doc.Tags` is
  never set. Deferred with the plugin flow (Â§19, S4) â€” not v0.0.1 work.
- Â§12: derived facts are otherwise implemented (callers/callees counts
  and ids, `callDepth` via SCC, `inCycle`/`cycleId`, file/package/repo
  counts). The mixed-edge `indirect` bug is **fixed**: the fact is
  present on edges with any `through` location and true exactly when
  every location has one. Gate: `internal/derive` tests (new suite)
  incl. mixed indirect; `covered` still awaits its own coverage test
  (and depended on the Â§6.1 governing fix, now done).
- Â§1 (paths): **done** â€” scan paths, masks, config sets, and
  gitignore patterns are NFC-normalized. Gate:
  `TestScanNormalizesPathsToNFC`. (LSP UTF-16 output is Phase 5.)

## Phase 3 â€” rules, directories, ignore, diagnostics (Â§13â€“Â§17)

### Rules and predicates (Â§13.3â€“Â§13.6)

- Â§13.3: **done** â€” unknown `condition.source` is `rule-invalid` in
  `evalNodeCondition`; placeholder validation runs before the vacuous
  `canNotCall` return; `on: "edge"` predicates are root-validated
  against `{caller, callee, edge, file, repo}` in `evalEdgeRule`.
  Gates: `TestSourceAndVacuousPlaceholder13_5`,
  `TestEdgePlaceholders13_6`.
- Â§13.4: **done** â€” term splitting is quote-aware (`prop:["a+b"]=5`);
  `edgeTo` validates against lowered node types at lowering
  (`selector-unknown-type`); `scalarEquals` compares canonical JSON
  (Â§11.2); dead `id:`/`node:`/`group:` kinds removed (unresolved
  edge targets match nothing); member/node `languagePrimitives`
  matching verified. Gates: `TestQuotedPlusAndScalarCanon`,
  `TestLangPrimMemberAndNodeMatching`, `TestIgnoreEdgeToUnknownType`.
- Â§13.5: **done** â€” combinators are presence-checked (`!= nil`), so
  empty `allOf` is true and empty `anyOf` is false; exactly-one-form
  is enforced; `contains` requires rhs-present; array projection was
  removed from `walkSegs`; `caller.ids` resolves over the always-set
  caller view list (`caller.count` is `0` when uncalled); `rule.id`
  is set in node/edge contexts; node subjects sort by (file,
  range.start, backbone-id) for `rule.subjects`. Gates:
  `TestPredicateForms13_5`, `TestContainsAbsentRef13_5`,
  `TestNoArrayProjection13_5`, `TestCallerViews13_5`.
- Â§13.6: **done** â€” placeholders are validated for every rule kind
  with per-kind simple-key allowlists (`validatePlaceholders`);
  available-but-unset simple keys render empty; `on: "edge"` `{name}`
  is the edge key and `{type}` renders empty. Gates:
  `TestEdgePlaceholders13_6`, `TestPlaceholderAvailability13_6`.

### Directories (Â§13.7)

- Â§13.7 mode table: **done** â€” presence-counted on the evaluated map
  in lowering (`ignore: false` counts as a mode and fails MUST-be-true);
  `backbone/config/directories-mode-invalid` emitted. Gate:
  `TestDirectoryModeInvalid`.
- Â§13.7.1: **done** â€” `mask.NormalizeDirectoryMask` (NFC + `**/`
  prefix) shared by scan and lowering; `directories-duplicate` and
  `directories-case-conflict` validated in lowering; `mask.Compile`
  rejects `?`, character classes, and braces. Gates:
  `TestDirectoryMaskDuplicateAndCaseConflict`, `TestNormalizeDirectoryMask`,
  `TestCompileRejectsUnsupported`. Specificity and tie-breaking
  (Â§13.7.2) were already implemented.

### Ignore list (Â§14)

- Â§14.1: **done** â€” `validateEntry` rejects a `downgradeTo` other
  than `warning`/`info`, an empty declaration file/name, a target
  without a kind, and a keyless non-`repo` target (all
  `backbone/config/ignore-invalid`, now registered in the Â§25 code
  table; the spec table still lacks the row â€” deviation for the
  Batch E Â§25 reconciliation). Gates: `TestValidateEntry14_1`.
  (Â§14.2 matching is implemented.)
- Â§14.3: **done** â€” the stale-reference key is `ignore[<i>].rules`;
  known-id checks use `diagnostics.IsKnownResultID` (non-tool Â§25
  rows plus broken-code patterns), so tool-error ids are stale;
  per-entry kernel-fault results cannot be named
  (`backbone/kernel-fault` is forbidden in `ignore.Match`, on top of
  the Â§15.4 aggregation). Gates: `TestIgnoreStaleReferenceKey14_3`,
  `TestForbiddenKernelFault14_3`.
- Â§14.4: **done** â€” `runPipeline` takes a partial flag (`--file` /
  `--node`, LSP buffer runs): `ignore.Match` omits stale from the
  status list and `on:"ignoreEntry"` rules are not evaluated.
  Gate: `TestPartialRunSkipsStale14_4`.
- Â§14.5: **done** â€” `ignore list` honours `--rule` and
  `--format json` (canonical array of `{id, status, matched}` rows);
  the listing is always a full run, so every entry carries a
  computed status (`-` only if a status is genuinely absent).
  Gate: `TestIgnoreListFlags14_5`.

### Diagnostics, faults, exit codes (Â§15, Â§17, Â§25)

- Â§15.2: **done** â€” `runPipeline` returns a partial output carrying
  the pipeline run id and configHash on post-lowering errors;
  `fail()` writes the tool-error evaluation with both (hash omitted
  only pre-lowering); an uncontained panic in the pipeline becomes
  `backbone/tool/crash` and `fail()` writes its crash report.
  Gates: `TestToolErrorEvaluationConfigHash15_2`,
  `TestToolCrashWritesCrashReport15_2`. Residual: panics during
  artifact emission (S8) are not contained.
- Â§15.3: **done** â€” broken-code results synthesize the message per
  id kind (`TypeScript reports TS<N> here.`, Go/Dart/harvest
  generics) and carry the toolchain text in `Detail`; the
  `dependency-missing` first-per-(language, specifier) dedupe is in
  `DiagnosticResults`. Gate:
  `TestDependencyMissingDedupeAndMessage15_3`.
- Â§15.4: **done (aggregation)** â€” kernel faults aggregate into
  exactly one `backbone/kernel-fault` result (class `kernelFault`,
  no subjects, fixed message, count+version+crash-path detail,
  non-ignorable via `ignore.Match`); per-entry results are gone.
  Gate: `TestKernelFaultAggregation`. Residual: the minimal-IR
  total-failure path has no producer today (`assemble.Build` and
  `derive.Derive` do not error), so an outside-file fault during
  IR building still surfaces as a tool error; build the minimal-IR
  writer when a producer exists.
- Â§15.5: **done** â€” `writeCrashReport` (lifecycle emit) writes
  `.backbone/artifacts/crash/<runId>.json` for runs with kernel
  faults: faults sorted by (file, range.start, id) with absent
  values first, canonical body, run id only in meta + filename,
  adapter info attached to `backbone/adapter/crash` faults. Gate:
  `TestWriteCrashReport` (schema validation of the fixture lands
  with the Phase 5 conformance goldens).
- Â§15.6: **done** â€” `brokenCode` defaults to `warning`; `"off"`
  drops broken-code results (IR entries remain); `kernelFault`
  defaults to `error`. CLI `--severity` applies to diagnostic
  warning ids; naming a restricted id (kernel-fault, broken-code,
  tool-error) is `backbone/tool/usage`; an unknown id is a
  `stale-reference` with a `cli` target (Â§5.4 step 3). Gate:
  `TestFailureSeverities`, `TestCliSeverityOnWarnings`,
  `TestSeverityRestrictedAndUnknown`. (Â§15.7 exit-code core was
  already implemented and unit-tested.)
- Â§16.1 S6: **done** â€” `evalTopRule` checks the off state before any
  dispatch or validation; `evalDirectories` skips selector
  compilation for off entries; the pre-v3.10 `RuleOverrides` /
  `ApplyOverrides` dead code is deleted (overrides were removed in
  spec v3.10). Gate: `TestOffRuleSkipped16_1`.
- Â§17: **done** â€” the message key applies to rule/hook results only;
  the final tie-break is the JCS form of the canonical part
  (`canon.CanonicalBody`, meta stripped). Kernel-fault results carry
  no subjects (Â§15.4) and adapter warnings carry
  `{kind: "adapter", key: "<language>"}` (Â§6.4). Gates:
  `TestSortMessageKeyRuleOnly17`, `TestSortCanonicalPartTieBreak17`,
  `TestSortAdapterTargets17`, `TestSortAbsentFirst17`.
- Â§25: **done** â€” phantom registrations removed from
  `diagnostics.Table`: `backbone/node/invalid-id|duplicate-id|
  unresolved-owner`, `backbone/config/constructor-unmatched`,
  `backbone/config/preset-*`, and `backbone/codegen/*` (deferred Â§20;
  re-add when codegen lands). They no longer count as known for
  stale-reference or severity restriction; deferred-plugin ids
  (`backbone/hook/*`, `backbone/plugin/*`) stay, as spec Â§25 lists
  them. `backbone/go/type` stays registered (code follows Â§15.3; the
  spec Â§25 first row omission is a spec-side inconsistency to fix
  there). Gates: `TestPhantomIDsNotRegistered25`,
  `TestKnownResultIDs25`.

## Phase 4 â€” harvest cache (Â§23, locked for v0.0.1)

The plugin flow (Â§19+Â§21) is not in this phase and not in v0.0.1: it is
one deferred feature (kernel runs configured commands right after the
IR is built, waking plugins; the hook runner listens on their control
channel; plugins trigger nothing). Its remaining work â€” runner stub
`internal/hooks` `Run` with zero callers, S4 wiring, control-channel
completeness, tags/results write side, limits, file-change snapshot,
plugin health, Windows process model â€” is inventoried in the deferred
section at the end, to be built when the spec undeferrs Â§19.

The cache (Â§23) is the other v0.0.1 lock (see top). It is committed
work, not an option: Â§23 permits skipping a cache in general, and
v0.0.1 does not skip.

- Â§23 cache build (locked): **done** â€” `cache.UnitKey` hashes the
  re-hashed read set, sorted scan set, lowered config, Â§11.1 env,
  repo root, and kernel/adapter/toolchain versions; the kernel
  probes with empty `emit`, loads hit units, emits changed/missing
  units, and stores freshly harvested units
  (`internal/lifecycle/harvest.go`). `--no-cache` is a real cold-run
  switch. Gates: `TestUnitKeyDeterministic`,
  `TestUnitKeyChangesWithRead`, `TestStoreRoundTrip`,
  `TestTransportWarmEqualsCold` (warm artifacts byte-identical to
  cold, incl. request-level records). Warm-hit verified by mtime
  probe: cache entries are not rewritten on a hit.
- Â§23 perf targets (10k files: warm â‰¤ 10 s, cold â‰¤ 2 min, LSP
  â‰¤ 300 ms, < 2 GB): benchmark harness added
  (`internal/lifecycle/cache_bench_test.go`; `BACKBONE_BENCH_FILES`
  overrides the 10 000 default). Two superlinear hot spots found by
  profiling and fixed: (1) the Go adapter loaded by per-file
  `file=` patterns (one `go list` per query in the go/packages
  driver; measured 58.9 s vs 0.47 s for one directory pattern at
  200 files) â€” now directory patterns with a `file=` fallback for
  uncovered files; (2) rule evaluation rebuilt JSON views of every
  subject and linearly scanned all declarations per edge context
  (106 s of 124 s at 3000 files) â€” views are now memoized on the
  evaluator. Cold at 3000 files: 124 s â†’ 8.8 s. Remaining gap:
  warm still pays a full probe load (the adapter harvests every
  file before filtering by `emit`), and LSP overlay runs re-harvest
  the whole scope (cache disabled), so the warm â‰¤ 10 s and LSP
  â‰¤ 300 ms targets need probe/emit short-circuiting (Phase 5
  watching work). Measured on the dev machine (i5-10600K, Windows)
  at 10 000 files: cold 70.6 s (target â‰¤ 2 min: met), warm 125.5 s
  (target â‰¤ 10 s: missed â€” probe re-harvests internally plus
  read-set rehashing), LSP local 2.0 s (target â‰¤ 300 ms: missed â€”
  overlay runs re-harvest the full scope), kernel heap ~100 MB
  (target < 2 GB incl. adapters: kernel side only measured).

## Phase 5 â€” lifecycle emit, graph, LSP, reports, conformance (Â§16, Â§18, Â§22, Â§24, Appendix A)

### Lifecycle and commands (Â§16)

- Â§16.1 S5/S8: **done** â€” graphs render at S5 inside `runPipeline`
  (before rule evaluation, so render faults aggregate per Â§15.4);
  S8 writes the pre-rendered bytes. The crash write landed in
  Phase 3 (Â§15.2/Â§15.5). (`run/<runId>/` deletion + hook termination
  arrive with the deferred plugin flow, Â§19 S4/S8.)
- Â§16.2: **done** â€” an invalid `--file` mask is a usage error at both
  the CLI and `lifecycle.Run`. Gates: `TestInvalidFileMaskCLI16_2`,
  `TestInvalidFileMaskUsage16_2`.
- Â§16.2: **done (decision recorded)** â€” the CLI pre-dispatches `lsp`
  to `lsp.Serve` (Â§16.2's server); `lifecycle.Run("lsp")` now returns
  a usage error instead of the discarded `parser-missing` stub. The
  dead `--list` flag (parsed, never in any flag set, never read) is
  removed. The `schema` command stays as the developer regeneration
  tool for `schema/*.json` â€” it is not a Â§16.2 user command; adding
  it to the Â§16.2 table is a spec-amend candidate for the user.
  Gate: `TestCLICommandTable16_2`.

### Graph artifacts (Â§18)

- Â§18.1: **done** â€” graph errors sort per Â§11.13 (file, range.start,
  class, id; absent first; JCS string order); the range sorts but is
  not emitted (`GraphError` stays `{class, id, file?}` per the Â§18.1
  schema). Gate: `TestGraphErrorOrder18_1`. (Vertex/edge forms and
  the empty graph are implemented.)
- Â§18.4: **done** â€” an unrenderable vertex (empty id) is omitted from
  all three files with a `backbone/graph/render-failed` document
  error flowing into the crash report and kernel-fault result, and
  stripped from ir.json at emit; a whole-graph marshal failure
  degrades to header-only files with the error lines (structural;
  unreachable with current value types). Gate:
  `TestRenderOmission18_4`, `TestEmptyGraph18_4`.

### Reports (Â§22.2)

- `backbone-report.json` carries `hooks: {}` â€” correct for v0.0.1,
  since the plugin flow is deferred; real hook summaries arrive with
  Â§19. The `.md` rendering now has locations (`file:line:col`),
  detail lines, a suppressed section, and ignore-entry facts
  (`writeReportResult` in `internal/lifecycle/nonempty.go`). Gate:
  `TestReportMarkdownLocations22_2` (hook summaries
  only when Â§19 undeferrs).

### LSP (Â§22.3)

The server exists and is wired (`internal/lsp`, `editors/vscode`).
Done: startup full run scheduled immediately (Â§22.3, not only on
`initialized`); `didChangeWatchedFiles` config-module trigger
(matches the last run's loaded config modules plus the root config
file, debounced full run); `FullRunLSP` takes the Â§3.8 lock before
loading configuration; cancellation stops harvest mid-flight
(bridge processes killed via context, between-language checks too),
not only at checkpoints; UTF-16/UTF-8 position conversion from
buffer lines with `positionEncodings` negotiation (utf-8 only when
offered); backbone-id-only results resolve file+range from the last
full IR's node/declaration; real `ageMs` aging with `irStatus` on
full-run completion and buffer open. Remaining deviations:

- File-local results still rerun the whole pipeline with the
  overlay (cache disabled while overlays are present) instead of
  overlay + last-full-IR evaluation (Â§22.3/Â§23 targets missed:
  whole-repo re-harvest per edit burst). Publishing filters to
  eligible classes, so results are correct but slow. Overlays are
  consumed by the Go and TS harvests (TS parses buffer text
  checker-less via `createSourceFile`); the Dart harvest still
  ignores overlays.
- A queued run blocked on the Â§3.8 lock cannot be cancelled while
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

### Conformance (Â§24)

**Done** â€” 15 implemented areas run goldens (record with `-update`,
verify without): empty-config for check/prep/report/ir/ignore-list
(canonical ir/evaluation/graph bodies, exact mmd/dot, `backbone ir`
stdout-vs-artifact), no-rules-no-results, helper-collapse (Go
fixture; golden pins the Â§10.5 collapsed edges Aâ†’B and Câ†’B) plus
its warm-edit and warm-delete properties (warm artifacts equal cold
artifacts on the final tree), tool-error-cleanup (Â§15.2: absent
ir/graph/crash/NOTE, tool-error evaluation with configHash),
ts-harvest replay (protocol 2), emit-independence (Â§6.5: subset
records byte-identical to all-emit records), dart-catalog replay
(Â§9.5 analyzer catalog), lsp-startup (scripted stdio session;
volatile irStatus fields zeroed, temp-root URIs normalized,
transient empty publishes filtered), runtime-call-effect (RT6
scenario executed through the staged runtime; canonical payload
vs golden). Every artifact is schema-validated by the subset
validator before comparison.
Deviations and notes:

- Â§24's verbatim example uses leaf key `feature`, which Â§5.1 forbids
  (`^[A-Z][A-Za-z0-9]*$`). The kernel follows Â§5.1; the fixture uses
  `Feature`. **Spec decision needed** (Â§5.1 vs Â§24 example).
- `--severity` restricted-id rejection moved from the CLI to the
  lifecycle (CLI keeps syntax checks only) so tool errors always
  write Â§15.2 artifacts through one path: empty configs reject with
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
  implemented area; "every normative rule â‰¥ 1 kernel fixture" is
  the Â§24 bar.

### Schemas (Appendix A)

The freshness mechanism works (`internal/schemaemit` + `TestSchemasFresh`
passes); generated schemas now match Appendix A fidelity:

- **done** â€” `enum`/`const` emission from a registry keyed by Go type
  and JSON field (`irVersion: "1.0"`, severity/class/kind enums,
  protocol const 2, `build-constraints`, `true`-literal flags);
  `Pos` emits a tuple (`prefixItems`); required pointer fields are
  nullable (`Describe.toolchain`, `Read.sha256`); objects are closed
  (`additionalProperties: false`) except `BackboneConfig` (`x-*`
  keys); the dead root `Config.source` field is removed.
- **done** â€” adapter-protocol records are discriminated unions with
  per-variant required fields and `record` consts (synthesized in
  `Generate` from the flat wire DTOs). Residual deviation: the flat
  Go DTOs use `omitempty`, so adapters omit required zeros
  (`generated: false`, `end files: 0`); the kernel reads leniently.
  Proper fix is discriminated record types in the protocol SoT.
- **done** â€” byte-identical copies ship in `npm/backbone/schema/`
  (`files` field includes `schema`); `TestSchemasFresh` compares
  both copies. Gate: `TestSchemaFidelityAppendixA` pins
  enum/const/tuple/nullability/closed-object/union assertions.

## Phase 6 â€” runtime library (Part IV, RT1â€“RT6) â€” done

The runtime is implemented (`runtime/src/{types,node,schema,canon,
machine,harness,effect}.ts`, 23 unit tests):

- RT1: `defineNode` rejects handler-bearing nodes without `effect`
  and stamps `aclChain` by copying children subtrees at parent
  definition (one copy per parent); `Validator` transformer type;
  schema checks via the subset JSON Schema validator (`src/schema.ts`)
  or the host for `opaque` (no host validator â†’ check fails).
- RT3: the state machine â€” Enter (depth, re-entry, missing
  evaluator, per-entry ACL in order), Validating (validators then
  `inputSchema`), Running (`handler({ input, auth, call })`, auth
  propagated unchanged), Finishing (`outputSchema`). Handler-less
  nodes pass the validated input through as output.
- RT4: all 11 codes with required `nodeId`/`atState`/`stack`;
  host failures as `host:error` causes; nested terminals nest via
  `cause` with `handler_failed` / "nested call failed" wrappers.
- RT5: effect policy before Enter (chain/immediate coincide on
  reachable stacks â€” entry checks make the distinguishing stack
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
  spec-optional; a Go runtime is "later" per the companion doc â€”
  deferred, not missing.)

Dart (§6.6, §9.5): resolved — the catalog was promoted to v0.0.1 by
decision (2026-12-15) and implemented (analyzer harvest, dart
selector categories), covered by the dart-catalog conformance
golden. See Locked for v0.0.1.


## Deferred by spec v3.12 â€” not v0.0.1, not missing against v0.0.1

These are substantively correct in the code for v0.0.1; the work is
removing stale leftovers so nothing implies the feature exists, plus
the noted future-build inventories:

- Dart catalog (Â§9.5): resolved â€” promoted to v0.0.1 by decision
  (2026-12-15) and implemented (analyzer harvest + dart selector
  categories). See Locked for v0.0.1.
- Â§20 codegen + Appendix C builtins: no `generators` config, no
  `outputs`, no `codegen` command, `prep` == `check` â€” correct.
  Cleanup: seven stale `backbone/codegen/*` ids in
  `internal/diagnostics/codes.go`, the pending
  `codegen/catalog-json` fixture naming `builtin:catalog-json`, and
  CLI usage text promising generated outputs.
- Â§19+Â§21 plugin flow (deferred as one feature, corrected definition):
  commands are the kernel-side edge â€” the configured hook commands the
  kernel runs right after the IR is built and derived (S4), waking
  each plugin. The hook runner is the other edge â€” how the kernel
  listens on the plugin's stdout control channel (lines, tags,
  results). Plugins cannot trigger commands; results carry no
  `command` (Â§19.7 as corrected in v3.12). Neither edge is v0.0.1:
  no `hooks` config is honored, no commands run, no hook-stage IR,
  tags, or hook results exist. Future-build inventory when undeferred:
  Â§19.3 runner + S4 wiring (parallel start, tokens, env, logs, runIn),
  Â§19.2 config validation, Â§19.4 channel completeness, Â§19.5 lifecycle
  and timeouts, Â§19.6 tag write side, Â§19.7 hook results through
  S6/S7, Â§19.9 limits, Â§19.10 file-change snapshot, Â§19.11 plugin
  health, Â§19.12 Windows process model, Â§19.8 determinism. Today:
  `internal/hooks` parses control lines (tested), `Run` is a stub
  with zero callers, lifecycle goes derive (S3) straight to rules
  (S6), and stale `backbone/hook/*` / `backbone/plugin/*` registry rows
  plus the `ClassHook` constant exist with no producer.
- Adapter bridge as plugin host (later version): the bridge
  (`adapter-bridge/`, today the single native launcher staged as
  `backbone-adapter-<lang>`) is kept separate from the adapters
  because it is kernel-side staging machinery, not an adapter.
  When the plugin flow (Â§19+Â§21) is undeferred, extend the bridge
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
  nothing â€” the bridge learns its language only from its own
  executable name, and `Locate` knows only `go`/`ts`/`dart` plus
  `BACKBONE_ADAPTER_<LANG>`. The future work is therefore three
  pieces: a config key for adapter declarations, `Locate`
  resolving declared names, and a kernel-to-bridge channel (env,
  argv, or a staging manifest beside the bridge) carrying the
  name-to-payload mapping the bridge cannot hardcode.
- Kernelâ€“bridge boundary: **done** (implemented ahead of its
  original later-version slot, as the permanent structure).
  Config directory entries declare `languages`; the kernel scans
  itself, groups filepaths by language (declared, else
  extension), locates only the bridge, and sends one routed
  request per language group. The bridge is a pure router
  (`adapter-bridge <language> <op>`, payloads under `adapters/<lang>/`,
  stdio forwarded unchanged); adapters read what they can and
  ignore the rest; assembly stays kernel-side over records. The
  kernel names no adapter, binary, or payload path. This
  supersedes the Â§6.4 per-language location text and the former
  argv0 three-name dispatch; the spec text is left unamended and
  the deviation is recorded here and in Phase 1 Â§6.4. Remaining
  later work is only the plugin half (previous item): routing
  config-declared adapter names through the same bridge.
- Appendix B presets: no presets key â€” correct. Cleanup: stale
  `preset-*` ids, the `Qualify()` preset helper in
  `internal/rules/rules.go`, a "built-in presets" comment in
  `internal/config/evaluate.go`.
- Â§13.8 import rules / Â§13.7.3 `extends`: correctly absent (ordinary
  `on: "import"` rules instead; governing entry alone decides).
  Residual ambiguity only: nested unknown keys such as `extends` are
  silently ignored by lowering, where Â§4.1 mandates `unknown-key`
  only at the top level â€” decide whether nested rejection is wanted.
- Cross-language edges and imports-in-graph-visualisation: correctly
  absent (single-language protocol; graph built from IR edges only).
- Â§23 cache: not deferred â€” locked for v0.0.1 despite the spec's
  general permission to skip a cache (see top and Phase 4).

## Implemented anchors â€” do not rebuild

Verified present; each phase's gate should regression-run the existing
tests rather than re-derive these:

- Â§3.1 repo root, Â§3.3 managed `.gitignore` block, Â§3.5 housekeeping
  skip, Â§4.6 `configHash` + canonical JSON (modulo the Â§4.4 dedup
  caveat), Â§5.1 node-type tree flattening (core), Â§13.7.2 specificity
  and tie-breaking, Â§14.2 ignore matching, Â§15.7 exit-code core
  (modulo Â§15.4), Â§17 evaluation shape/order mechanism (modulo the
  Â§17 tie-break fix), Â§18 vertex/edge forms, Â§18.2/Â§18.3 exact forms,
  Â§18.4 empty graph, Â§22.1 console text/json, RT5 step 1 effect
  policy, schema freshness mechanism (modulo Appendix A fidelity),
  Â§8.5 backbone-id escaping, Â§10.6 unresolved declared targets,
  Â§9.3 Go name forms and Â§7.5 tracked-constructor core (modulo the
  Phase 2 deviations).

## Known unknowns (not verified in this audit)

- LSP internals beyond the lifecycle wiring spans: full `internal/lsp`
  body, lock platform bodies, VS Code test/smoke scripts, overlay
  caller-key formation. Phase 5 LSP items rest on wiring + cited spans.
- Â§24 fixture lowering rejection for `helper-collapse`/
  `recommended-silent` is inferred from `lower.go`, not executed; no
  kernel fixture was run. Â§23 performance targets are unmeasured.
- Go multi-module/no-module loads via the single `loaderDir` are
  untested by execution; `FuncDecl.Pos()` doc-exclusion rests on
  `go/ast` semantics.
- Dart protocol 1-vs-2 incompatibility and npm package
  typecheck/dist freshness were inferred from constants and sources,
  not executed.
- Spec ambiguities to resolve in the spec, not the code: Â§5.1 root
  `nodeTypes: {}` empty-vs-invalid; Â§13.7.2 anchored-depth sentinel
  1244 (text) vs 1249 (example â€” code follows the example); Â§25's
  missing `backbone/go/type` row; Â§4.1 nested unknown-key rejection.
- Provenance: this audit covers the on-disk working tree (substantial
  uncommitted work on top of the initial commit), not a committed base.

## Suggested sequencing

1. Phase 0 decision (adapter transport), then Phase 1 scan fixes +
   Â§6.4 wiring â€” these are broken-today bugs (`governing == nil`
   inclusion, `.gitignore` loading) independent of the transport call.
2. Phase 2 edge/IR fixes with the new assemble/derive test suites;
   the Â§11.3 `irVersion` and Â§12 `indirect` fixes are one-liners that
   unblock goldens.
3. Phase 3 Â§15.4/Â§15.5 (fault aggregation + crash writer) and Â§15.6
   severity defaults â€” small, load-bearing, and they make exit codes
   honest.
4. Phase 4 cache build (locked v0.0.1, on Phase 1 `unit`/`reads`
   records) with its benchmark harness.
5. Phase 5 harness goldens early (they become the regression net for
   everything after), LSP fixes, schema fidelity.
6. Phase 6 runtime RT3 â†’ RT5 â†’ RT6 whenever the library is staffed;
   Dart deferred-behavior records with the Phase 1 transport work.
7. After v0.0.1: plugin flow (Â§19+Â§21, both edges together) and
   codegen (Â§20) when the spec undeferrs them.





