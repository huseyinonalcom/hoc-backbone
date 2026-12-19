# Migration: mevzuat-rag old backbone → HOC Backbone (spec v3.9)

> **Historical.** This records the spec v3.9 pilot. Presets, generators,
> codegen, and hooks described below were removed or deferred in spec
> v3.12 and do not exist in v0.0.1. Current state (2026-12-19):
> mevzuat-rag runs the HOC Backbone composite GitHub Action in CI with
> a signature-only `backbone.config.mts` (no presets, generators, or
> hooks), and the check is green. Follow-up work (switching `Calls`
> from ID strings to references) is tracked in mevzuat-rag's own TODO.

Status: pilot v2 running (2026-12-14). Baseline: mevzuat-rag HEAD `0dc3696`,
old gate green (`ok: true`). The §6–§20 kernel slices are implemented in
hoc-backbone; mevzuat-rag has an additive `backbone.config.mts` (preset +
capitalised Go prop overrides + kernel import ban + custom rules +
11 ignore entries + `databaseReceivers`/`dbToolTypes` + two generators)
and passes the new `check` with 0 errors (2 constructor-unmatched
warnings, 11 suppressed). Spine definitions in the 7 feature packages
bind to package vars so Feature nodes exist (spec R2).

Parity proofs (mutation fires in both gates; `.gotmp/mutate2.ps1` +
`runmut.ps1` in hoc-backbone): bogus `Calls` id; handler DB access
(`handler-db` ↔ `handler_owned_db`); effect call policy; effect
ownership (old gate surfaces it wrapped in `catalog_freshness`);
untyped exported function; caller ownership; orphan functionality;
single-caller util (old gate needs `prep` first — its registry gates
read the stored catalog). Codegen (§20) is implemented: plan/apply via
`prep`, `codegen --list/--run`, S7 reharvest, headers, freshness,
orphans. Pilot generators `feature-aggregator` (go-blank-imports) and
`register-tests` reproduce the current generated files' imports exactly;
`recommended/codegen-stale` is overridden off until migration rewrites
the generated files with kernel headers. Remaining: fix (§21), hooks
(§19), LSP, chi adapters (§20 builtin not implemented), mevzuat code
migration (entry `Target`, inline factories, literal ACLs, docs
summaries in code), then old-module removal. Note: generated files in
the pilot tree are LF (the old gate byte-compares `all/all.go`).

## 0. Interpretation

"Replace the backbone" means replace the **static gate tool** in mevzuat-rag
(`/backbone` Go module: `prep`/`check`/`report`, 31 gate codes) with the
spec-v3 kernel in this repo, configured by `backbone.config.mts` in
mevzuat-rag to cover the same rules. The **runtime kernel**
(`internal/backbone/` in mevzuat-rag: `DefineFunctionality`, ACL/effect/
visibility, `RunFunctionality` pipeline) stays. It is the code being
analysed; its `Define*` functions become Go constructor entries (§7.5).

Out of scope for this migration: the spec-v3 runtime companion (Part IV,
`runtime/` skeleton). It is a TypeScript execution model; mevzuat handlers
run on the Go runtime kernel. Replacing that is a separate decision.

End state: mevzuat-rag has `backbone.config.mts`, no `/backbone` module, no
`allowlist.json`, no `*_baseline.txt`. `make backbone` runs this kernel.
Migration is additive until parity is proven per gate; the old tool stays
until the last gate has a proven replacement, then it is deleted in one step.

## 1. What exists today

### 1.1 mevzuat-rag old backbone (two layers)

| Layer | Where | Size |
|---|---|---|
| Runtime kernel | `internal/backbone/` (24 Go files), used by all handlers | `Define*` constructors, registry, catalog export, pipeline `RunFunctionality` |
| Static gate tool | `/backbone/` module `mevzuat-backbone` (`cmd/backbone`, `internal/check|prep|report|genimports|dag|catalog`) | 38 Go files, ~62 files / 281 KB with kernel |
| Gate inputs | `backbone/catalog.generated.json`, `docs.tenant.generated.json`, `inventory.generated.json`, `allowlist.json`, 4 baseline files | catalog from live registry via `cmd/backbone-catalog` |
| App shape | `internal/features/<7 features>/<fn>`: one `var Fn = DefineFunctionality(...)` per package (~56 Fns, incl. children-capable tree, none nested today) | self-registers via `OwnerFeatureID` |

Gate codes (31): `kernel_import_ban`, `spine_integrity`, `orphan_functionality`
(AST-defined vs registry) + reachability variant, `system_helpers_rationale`,
`leaf_db_backing`, `non_db_leaf_rationale`, `tool_ownership`, `tool_dual_owner`,
`single_caller_should_be_util`, `vacuous_dag`, `dag_cycle`, `undeclared_call`,
`unused_call_edge`, `caller_ownership`, `untyped_exported_function`,
`one_functionality_per_package`, `pipeline_integrity`, `rest_adapter_bypass`,
`composition_root_domain_ban`, `foreign_feature_private_import`,
`handler_owned_db`, `catalog_freshness`, `nested_acl_subset`,
`effect_policy_call`, `effect_policy_ownership`, `catalog_docs_parity`,
`docs_audience`, `docs_bidirectional`, `automation_entry_system_acl`,
`artifact_kind`, `path_layer_vertical`, `inventory_coverage`, `allowlist_stale`,
`generated_imports_stale`.

Current exceptions are small: all four `*_baseline.txt` files are empty
(headers only). `allowlist.json` has `legacy_path_prefixes: []`,
`system_helpers` (7 corpus Fns, each with rationale) and `non_db_leaf`
(16 Fns, each with rationale). Those become §14 ignore entries with reasons.

Prep today: regenerate `internal/features/all/all.go` and per-feature
`register_test.go` (definition scan), run `cmd/backbone-catalog` (live
registry dump), merge co-located `docs.md`, write catalog + tenant docs +
inventory, write missing-docs stubs.

### 1.2 hoc-backbone today

Implemented: CLI shell, empty-configuration lifecycle (S0/S1/S11), JCS
canonical JSON, housekeeping (`.gitignore` block, lock on Unix only),
exit-code precedence, hook control-line parser, Appendix B preset as data,
A.1/A.2 types, `--describe` for Go/TS adapters.

Stubbed (each returns a named-spec-section error): config static evaluation
and lowering (§4.2–§5), scan (§6.1–§6.3), adapter client + Go harvest
(§6.5; adapter does not call `go/packages`), classification (§7), nodes/
props/edges (§8–§10), derived facts (§12), rules (§13), ignore (§14),
hooks execution (§19), codegen (§20), fix (§21), LSP (§22.3), cache (§23),
graph rendering for non-empty IR (§18). Tests fail on Windows: the advisory
lock is a Unix-only stub (`internal/housekeeping/lock_other.go`).

No `tsgo` on the dev box; TS adapter is a skeleton. The Go-first slice below
therefore uses a kernel-side config-subset parser (§4.2 literals only,
documented deviation, replaceable by the TS adapter `parse` op later) and
the §6.4 option of linking the Go adapter into the kernel process, with the
standalone `backbone-adapter-go` speaking the same protocol.

## 2. Kernel work, in dependency order

Each step ends with `go test ./...` green (hoc-backbone) plus a fixture run.

1. **Windows lock** (§3.8): `LockFileEx`/`UnlockFileEx` via `golang.org/x/sys`
   or a create-and-hold file with existence semantics matching the Unix
   flock contract used by `lock.go`. Unblocks all Windows runs and tests.
2. **Config evaluation subset** (§4.2): parse `backbone.config.mts` literals
   (imports incl. `backbone/presets/<name>`, top-level `const`, `export
   default`, wrappers, spread, templates without substitutions). Anything
   else is `backbone/config/not-static`.
3. **Lowering** (§4.5, §5): preset expansion (depth-first, dedupe by source
   id), id qualification, merge rules, root overrides (`off`/severity),
   source tracking, empty-key dropping, `configHash`. Light validation
   (unknown keys, duplicate ids) first; full A.1 validation with the rules.
4. **Scan** (§6.1–§6.3, §13.7 masks): directory entries, specificity and
   `extends`, three tiers, `node_modules`/`.git`/vendor exclusions,
   `.gitignore` matching with precedence, output masks from generators.
5. **Go adapter harvest** (§6.5, §6.6, §7.4, §9.3): `go/packages` load
   (tests included, `p [p.test]` variants, fixed build context linux/amd64
   no-cgo), declarations, imports with resolved/external, references
   (§10.4 resolution rules 1–4 via `go/types` `Defs`/`Uses`), props
   extraction (§8.2 Go forms: struct/map/slice literals, const inlining
   incl. cross-file and typed consts, `$expr` kinds, `propRanges`),
   constructors (`package`+`func`, `package`+`type`), `factoryReturnTypes`,
   R5 named-implementation binding, R7 members, package records, units
   (reads can be reported coarsely; cache is deferrable, §23 allows none).
6. **Nodes and edges** (§8, §10): constructor nodes, nested nodes,
   primitive nodes, slots (`id`/`effect`/`owner`), groups, declared edges
   (§8.4), observed edges with chain rule and helper collapse (§10.4 BFS),
   edge assembly (§10.5), unresolved declared targets (§10.6).
7. **Derived facts** (§12): all rows (callers/callees, leaf, depth, cycle,
   reachability, owners/owned, groupKnown, ownerEffect, effect facts both
   immediate and chain, file/package/repo facts).
8. **Rules** (§13): selectors, predicates, condition forms, placeholders,
   directory containment + import rules, `on:` subjects; evaluation output
   (§17), console text (§22.1), exit codes (§15.7), graph (§18).
9. **Ignore** (§14): matching, downgrade, policy, entry facts (two-phase
   for `ignoreEntry` rules), `backbone ignore list`.
10. **Hooks** (§19): process execution (parallel, tokens, timeouts,
    Windows job objects simplified to process kill), control lines, tag
    merge, hook results, health warnings, file-change detection.
11. **Codegen** (§20, Appendix C): plan/apply/status, headers, `semantic`
    freshness; builtins `catalog-json`, `copy`, `go-blank-imports`,
    `go-register-tests`, `docs-json`, `missing-docs-stubs`,
    `inventory-json`; `command` generators (incl. cache keying, or
    `cache: false` first); `external` for completeness.
12. **Fix** (§21): builtin `prep` (needed by `codegen-stale` results),
    then `add-ignore`/`remove-ignore`.
13. **Lifecycle** (§16): wire S2–S11 for `check`, `prep`, `report`, `ir`,
    `codegen`, `ignore`, `fix`; S7 reharvest for `feedsHarvest`.
    LSP (§22.3) last; mevzuat does not depend on it.

## 3. Gate-by-gate mapping

Mechanism key: **preset** = `recommended` Appendix B rule; **custom** =
mevzuat root rule/directory entry; **dir** = `directories` entry;
**hook** = mevzuat hook command (§19); **codegen** = generator output
status; **diag** = kernel broken-code diagnostic; **amend** = spec change
proposed in §4.

| Old gate | New mechanism | Kernel work | Mevzuat work |
|---|---|---|---|
| `effect_policy_call` (immediate) | custom rule on `edge.derived.effectAllowedImmediate` (preset `effect-chain` is chain semantics; override it off) | §12 both facts | overrides |
| `effect_policy_ownership` | custom rule (preset `owned-effect` misses read-owner/telemetry-db) over `ownerEffect`+`props.effect` | §12, §13 | — |
| `dag_cycle` | preset `dag-cycle` (C∪composes; old is Calls-only DFS, first cycle only — new is stronger) | §12 SCC | severity override to error |
| `tool_ownership`, `tool_dual_owner` | preset `tool-single-owner` on factory/nested tool nodes; empty-id case impossible (fallback ids) | §8.5, §12 owners | factory nodes (below) |
| `tool-called-only-by-owner` (in `helper_ownership`) | preset rule | §10.5 kind assembly | edges config (capitalised Go props paths) |
| `leaf_db_backing` + `non_db_leaf*_rationale` | preset `leaf-db-backing` (warning→error) + 16 ignore entries with allowlist reasons; stale-entry status replaces rationale gates | §14 facts | ignore entries from `allowlist.json` |
| `orphan_functionality` (reachability) | custom rule approximating old semantics: no owned EntryPoint, `callers.count=0`, no parent; grouping-parent Fn (has Children) via one ignore entry. Preset `orphan-node` overridden off (transitive semantics differ) | §12 | ignore entry if needed |
| `orphan_functionality` (AST vs registry) | obsolete as stated: every scanned `DefineFunctionality` is a node; unregistered = missing from `all.go` → `codegen-stale` on `go-blank-imports` output | §20 | — |
| `system_helpers_rationale` | §14 requires non-empty `reason`; unknown Fn id → entry `unreachable` + `ignore-unreachable` rule | §14 | ignore entries only where still needed |
| `undeclared_call`, `unused_call_edge` | preset edge rules over `sources` (observed incl. helper-collapsed) | §10 | severity overrides |
| `one_functionality_per_package` | preset `on: package` rule (warning→error) | §11.9, §12 | overrides |
| `spine_integrity` | duplicate id → `diag` `backbone/node/duplicate-id`; owner≠group → custom rule (`props.OwnerFeatureID` vs `$ref node.group`, wrapped `not{equals}`); feature with no Fns/title → custom `where` on owned count + title prop | §8.6, §13 | — |
| `nested_acl_subset` | vacuous today (no nested Fns in features). Implement later via hook-tagged ACL facts + custom rule; needs ACL props (below) | §13 | — (defer, note risk) |
| `automation_entry_system_acl` | custom rule: Fn owning automation EntryPoint (`prop:kind=automation` via call form needs edge+predicate combo — use hook tag or `canCall` form with `where` on target kind) — needs entry nodes + ACL principal fact | §8.5, §13 | entry migration (below) |
| `artifact_kind` | custom rule on Artifact: `props.kind` not in closed list (`notIn`) | §13 | — |
| `catalog_docs_parity` | custom rule: docs-required (owns api EntryPoint, not platform-admin-only) and `documentation.summary` absent/empty. Summary empty-string case needs predicate (`equals ""` or-absent); admin-only needs ACL fact (below) | §13 | ACL/docs facts |
| `docs_audience` | tenant docs become a `command` generator output; audience check is hook comparing the generated file's ids to admin-only set, or generator computes the same set it writes (self-consistent). Decide after consumer audit (none found in repo) | §20 | command generator |
| `docs_bidirectional` | docs.md deleted (§4.3): unknown-ref half evaporates; routes⊆interfaces becomes custom `canCall` rule over EntryPoint→Fn `target` edges (`contains` + `$ref`) | §13 | move summaries into code, delete docs.md |
| `catalog_freshness` | `command` generator running `cmd/backbone-catalog -o $BACKBONE_OUT/...` with `freshness: semantic`; preset `codegen-stale` | §20.6 | keep `cmd/backbone-catalog` as generator script |
| `generated_imports_stale` | `builtin:go-blank-imports` → `internal/features/all/all.go` (`feedsHarvest`), `builtin:go-register-tests` → per-feature `register_test.go`; preset `codegen-stale`/`codegen-orphan` | §20 App. C | replace `genimports` byte formats with builtin formats (define once, update goldens) |
| `inventory_coverage`, `path_layer_vertical`, `allowlist_stale` | `dir` entries per area with `canContain` lists + `on: file` covered rule; artifact-claimed roots via file-mask ignore entries; stale entries surface as facts | §6, §13.7, §14 | directories + ignore entries in config |
| `kernel_import_ban` | `dir` `internal/backbone` with `imports.forbid` targets `internal/features/**`, `internal/host/**`, … (unresolved imports match nothing in §13.8 — noted divergence) | §13.8 | — |
| `composition_root_domain_ban`, `rest_adapter_bypass` (import half) | `dir` entries: `internal/host/httpapi` forbid `internal/features/*/domain|repo|private|pkg/**`; features entries forbid other features' private trees with per-feature `imports.allow` for own tree (more-specific allow wins) | §13.7.3, §13.8 | 7 feature `dir` entries |
| `foreign_feature_private_import` | same `dir` mechanism as above | §13.8 | — |
| `pipeline_integrity` (route binding, dup routes) | `builtin:go-chi-adapters` generated mounts (§4.4 item 4); dup routes = generator conflict; unmounted = `codegen-stale` | §20 App. C | migrate httpapi mounts to generated form |
| `handler_owned_db` | §12 amendment: DB-access facts from configured `databaseReceivers` (§4.4 item 2) | §6.5, §12 | `scan.languages.go.databaseReceivers` config |
| `caller_ownership`, `single_caller_should_be_util` | §12 amendment: declaration-level transitive caller facts (§4.4 item 1) | §12 | ignore entries if any (baseline empty) |
| `untyped_exported_function` | `dir` `internal/features/**` `canNotContain: [languagePrimitives.go.function.exported]` + ignore entries for legit factories/spines (`APIEntry`, `RegisterFeature` wrappers, dep accessors). Friction vs old auto-pass for factory returns — see §4 decision | §13.7 | ignore entries enumerated by first run |
| `vacuous_dag` | §12 amendment: group subtree-call facts (§4.4 item 3) | §12 | — |
| `allowlist_stale` (prefix shrink) | obsolete: directories are the config; stale ignore entries surface as `stale`/`unreachable` facts | §14 | — |
| report/DAG html | `backbone report` → `.backbone/reports/` + graph artifacts (`.mmd`/`.dot`/`.json`); HTML Call DAG viewer has no replacement (accepted loss, note in mevzuat README) | §18, §22.2 | Makefile targets |

Severity parity: old check fails on any violation. Preset severities are
mixed (error/warning/info). Mevzuat config sets `overrides.rules` to `error`
for every preset rule whose old gate failed the build, `off` for superseded
ones (`effect-chain`, `orphan-node`, `docs-summary`), and `failures.
brokenCode: error` so diagnostics fail too (§15.7 threshold).

## 4. Decisions (2026-12-14) and required spec amendments

Decided with the repo owner: **static gates only** (§0); **migrate mevzuat
code to spec shape** (no §8.4/§8.8 amendments); **kernel-native coverage,
no hooks in mevzuat** — the old tool stays for a gate until the kernel
covers it natively. §19 hook execution therefore drops off the critical
path (kernel still needs it for spec conformance later; mevzuat config
declares no hooks).

### 4.1 Entries and DB factories: migrate mevzuat code to spec shape

- Entries become top-level EntryPoint nodes pointing at their Fn: the
  runtime `EntryPoint` gains a `Target *Functionality` (set from
  `DefineEntryInput.Target`), each API entry is a package-level var
  (`var PlansEntry = backbone.DefineEntry(...)` with `Target: Fn`), and
  `Fn.Entries` keeps listing the same vars during transition so the old
  gate and `cmd/backbone-catalog` output do not change. Spec-side this is
  already expressible: preset `EntryPoint` edges `{target: call}`, entry
  roots reach Fns through R. The 24 `APIEntry` slice-factory sites are
  replaced by these vars (the `id` parameter was already ignored).
  Automation entries already inline `DefineAutomationEntry`; they gain
  `Target` the same way (`defaultProps.kind` distinguishes them).
- DB factories inline into Fn props: `DBFunctions: []*backbone.DBFunction{
  backbone.DefineDBFunction(...)}` (nested DbFunction nodes, §8.5). The
  factory funcs stay during transition for handler-body `.Execute` calls
  (same Execute func value; catalog tool identity comes from the Fn
  listing, unchanged); they are deleted once the old tool is, with handler
  bodies switched to `Fn.DBFunctions[i].Execute(...)`.
  `factoryReturnTypes` is then not needed for mevzuat.

  **Status (2026-12-14): steps A (runtime `Target`), B (entries as
  package vars with `Target`, inline automation/REST targets), D (ACL
  literals, incl. the one local `platformSystemACL` helper), and E
  (summaries as literals, `docs.md` deleted, catalogs regenerated by old
  `prep`) are done; both gates green after each. Step C is DEFERRED to
  the removal stage: the old gate's `handler_owned_db` exec-zone scan
  only understands the factory-func shape (a var-form `DefineDBFunction`
  initializer is scanned as a handler), and the factory form already
  passes both gates (factory decl = DbFunction node, owned via the Fn
  listing). Inline at removal together with the old tool.

### 4.2 ACL facts: literal ACLs in mevzuat code (spec-native extraction)

Rewrite the ~56 Fn ACL sites from `host.PublicACL()`/`UserACL()`/… calls to
literal `backbone.AclDeclaration{Requirements: host.HostAclRequirements{
Principal: ..., Roles: []string{...}}}` so §8.2 extraction yields plain
props (`props.ACL.Requirements.Principal/Roles`). Old catalog export reads
the same struct/map form, so the old gate stays green through the rewrite;
values must match the constructors exactly (checked by catalog diff).
The host constructors remain for non-Fn callers and tests. Role-set drift
is accepted: `codegen` freshness no longer guards it, but the ACL rules
below read the literals directly.

With literal ACLs: `automation_entry_system_acl` and the admin-only half
of docs-required become plain predicates. `nested_acl_subset` still needs
subset logic over roles (predicates cannot quantify over arrays vs the
parent); it is vacuous today (no nested Fns) and gets a §12 amendment
candidate (see §4.4) before nested Fns are allowed.

### 4.3 Docs: summaries in code, docs.md deleted

`Documentation.Summary` must be statically extractable props (consts inline
per §8.2; co-located `docs.md` merge has no spec equivalent without hooks).
Migrate: move every `docs.md` summary into code (per-feature `DocsMD`
consts already exist for some features; per-Fn consts where needed),
delete the `docs.md` files. `docs_bidirectional` then splits: unknown-id
references in docs.md evaporate with the files; the routes⊆interfaces half
becomes a custom `canCall` rule (`edges: [owns]` to EntryPoint targets —
after §4.1 entries are top-level, so the rule runs on EntryPoint nodes
with `target` = route and `caller` = Fn via the `target: call` edge:
`where` = not-contains(route in caller's `Documentation.Interfaces.API`)
with exists-guard). Tenant docs (`docs_audience`) become a `command`
generator output computed from IR; with no in-repo consumer (audit
pending), shape parity is nice-to-have, not load-bearing.

### 4.4 Kernel amendments still required (no hooks)

These extend spec-v3 in this repo, each with conformance fixtures. Until
each lands, its old gate keeps running from the old tool.

1. **Declaration-level caller facts (§12).** For `caller_ownership`:
   transitive constructor-node callers of every function/method
   declaration (helpers included), propagated through helper bodies with
   the §10.4 occurrence graph, plus a same-package-as-callers fact.
   Type-agnostic formulation: seeds are constructor-based nodes;
   propagation follows occurrences whose target is a primitive
   function/method declaration (whether or not it is a primitive node).
   Rules then read counts/booleans; baselined accessors (none today)
   become ignore entries.
2. **Database-access facts (§6.5/§12).** For `handler_owned_db`: Go adapter
   reports occurrences resolving to methods of configured receiver types
   (new `scan.languages.go.databaseReceivers` list, e.g. pgxpool types),
   and the kernel derives which declarations perform DB access outside a
   DbFunction exec zone (exec zone = `Execute` field / factory return of a
   DbFunction constructor, matching the old gate's zones). Receiver
   tracking through params/assignments comes from `go/types`.
3. **Group subtree call facts (§12).** For `vacuous_dag`: distinct
   out-of-subtree callees of a node's owned subtree (generic fact, e.g.
   `derived.subtreeCalls.count`), plus the foreign-import condition from
   IR imports of owned files' packages. Exact old semantics re-checked
   against `wsk_gates.go` before implementation.
4. **Route binding (§20 App. C).** For `pipeline_integrity`: implement
   `builtin:go-chi-adapters` and migrate `internal/host/httpapi` route
   mounts to the generated form (entries from §4.1 carry route+target).
   Duplicate routes are a generator conflict; missing mounts are
   `codegen-stale`. Feasibility depends on how generic the current httpapi
   decode path is — read `internal/host/httpapi` first; if per-route typed
   decode is required, fall back to a narrow §12 fact (route literal
   present in scanned files of the entry's import target) proposal.

Inventory/path-layer (§3 rows) stays config-native: per-area `directories`
with `canContain` lists, an `on: file` rule over `file.derived.covered`,
file-mask ignore entries for artifact-claimed roots (Dart/prompts/tools/
scripts), and an ignore directory entry for `**/*_test.go`. No amendment
planned there.

## 5. Mevzuat-rag end state

- `backbone.config.mts` at root: `presets: [recommended]`, Go constructors
  for `DefineFeature|Functionality|Validator|DBFunction|Util|Entry|
  AutomationEntry|Artifact` (package `.../internal/backbone`, EntryPoint
  `defaultProps.kind`), `factoryReturnTypes` for `*backbone.DBFunction`
  (and Validator factories if any), nodeType edge/slot overrides for
  capitalised Go field names (`Calls`, `DBFunctions`, `Validators`,
  `Utils`, `Entries`, `Children`; slots `ID`, `Effect`, `OwnerFeatureID`),
  `directories` for `cmd`, `internal/backbone|host|platform`,
  `internal/features/**` + per-feature extends entries,
  `internal/host/httpapi`, `apps/client/lib` (dart disabled → `other`),
  `tools`, `prompts`, `scripts`; generators `feature-aggregator`
  (go-blank-imports, feedsHarvest), `register-tests` (go-register-tests),
  `catalog` (command, semantic), `tenant-docs`/`inventory` (command or
  builtin); hooks for ACL/docs bridge, pipeline, handler DB, caller
  ownership, inventory/path-layer, vacuous DAG; overrides for severities;
  ignore entries ported from `allowlist.json` (7 system helpers where still
  needed, 16 non-DB leaves).
- `Makefile`: `backbone-prep/check/backbone/backbone-rc` call the new
  kernel binary (adapter next to it or `BACKBONE_ADAPTER_GO` env).
- Deleted at the end: `backbone/` module, `BACKBONE.md` rewritten as a
  pointer to `backbone.config.mts` + this mapping, `temp/backbone-report.*`
  convention (now `.backbone/reports/`).
- `cmd/backbone-catalog` stays (it becomes the catalog command generator).

## 6. Verification per gate

For each gate: (1) new kernel green on mevzuat HEAD with old tool still
present; (2) mutation check — introduce the violation the old gate catches
(deliberate branch or fixture copy), confirm the new rule fires and the old
gate agrees; (3) `backbone ir` node/edge counts sanity vs catalog counts
(Fns ~56, tools, entries). Only then port the next gate. Final step runs
both tools on the mutated tree across all gates before deleting `/backbone`.

## 7. Parity sweep status (2026-12-14)

Kernel harvest bug found and fixed first: scan-produced `Abs` paths
(backslash, canonical case) missed loader file names (slash or
case-varied), so every file was skipped and the pilot ran vacuously.
Harvest now normalizes map keys (`normPath`: clean, slash, Windows case
fold) and derives the loader `Dir` from the scope paths' common
directory (`loaderDir`), because `go list` treats case-mismatched
`file=` patterns as outside the module. Regression test:
`TestHarvestSlashScopePaths`. Live IR now has 214 nodes / 334 edges.

Mutation-proven in both gates (exact codes): pipeline route-bound and
duplicate-route, unused_call_edge, undeclared_call, vacuous_dag (new
`subtreeDeclaredCalls` fact; old counts declared catalog Calls),
dag_cycle (old surfaces via registry validation), catalog_docs_parity,
artifact_kind, automation_entry_system_acl, handler_owned_db,
orphan_functionality, untyped_exported_function,
kernel_import_ban, composition_root_domain_ban + rest_adapter_bypass
(new host directory forbids), foreign_feature_private_import (new
features forbids; also bans own-feature private trees, of which the
repo has none), one_functionality_per_package.

New rules added in the pilot config for the sweep: artifact-kind,
automation-system-acl, spine-owner, spine-duplicate-id (new
`derived.idDuplicate` fact), spine-empty-feature, catalog-docs-parity,
docs-bidirectional-api, nested-acl-principal, plus directory import
forbids on `features` and `host`.

Known divergences (new gate stricter or differently scoped; clean tree
green in both): route-bound uses exact literals where old used
substring search over adapter texts; db-effect vocabulary is new-only
(old accepts a bogus DbFunction effect); spine-owner and
docs-bidirectional-api fire new-only (old checks are unreachable via
source: catalog export stamps OwnerFeature from the containing
feature and derives Interfaces.API from entries); spine-duplicate-id
fires new-side alongside a kernel duplicate-id diagnostic (duplicate
IDs also hard-fail codegen planning before rules print);
nested-acl-principal fires new-side while the old run went red via
orphan_functionality; leaf-db-backing semantics differ (old:
no-children + allowlist exemption; new: no callees + pure-effect
exemption + ignore entries) — convert the 16-entry non_db_leaf
allowlist to ignore entries at removal. Effect-policy call/ownership,
caller-ownership, and single-caller proofs predate this sweep and were
not re-run; their rules and facts are unchanged since.

Removal stage (done 2026-12-14): step C landed — 55 DB factories
inlined as package vars via AST transform in hoc `.gotmp/stepc`
(one snapshot in mevzuat `.gotmp/features-backup-stepc`), empty
`*_db.go` files deleted, imports pruned; mevzuat `go test
./internal/...` green, new gate green on the inlined tree. Old
`/backbone` module (baselines, allowlist, generated catalogs) and
`cmd/backbone-catalog` deleted — no consumers outside the old module.
`recommended/codegen-stale` enabled; new `prep` rewrote
`internal/features/all/all.go` and per-feature `register_test.go`
(header-only diffs) and converges on re-run. Scan directories gained
`cmd` and `canContain` sets (function/method/type/interface/const/
var/import/node), and a `path-layer-vertical` file rule
(covered == false under `internal/**` or `cmd/**`, GOOS-suffixed
files exempt) covers path_layer_vertical/inventory_coverage.
Allowlist conversion needed no new ignore entries: system_helpers
Fns own automation entries, skip_single_caller_util is empty, and
the non_db_leaf Fns are pure-effect or non-leaf under the new rule
(plans and gib_op already ignore-listed). Makefile backbone targets
now call `$(BACKBONE_BIN)`; BACKBONE.md is a pointer doc. Obsolete
with the old module: docs_audience and the docs.md half of
docs_bidirectional (tenant docs and docs.md are already gone).
Final state: new check and prep 0 errors (1 constructor-unmatched
warning for the unused DefineUtil entry), mevzuat vet/build/internal
tests green, hoc-backbone suite green. Changes are uncommitted in
both repos.
