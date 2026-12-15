# Config simplification — TODO (pre-plan, not implemented)

Status: **Part 1 and Part 2 are implemented.** Part 2 landed as
spec v3.10 (breaking, v0.0.1): the `scan` block, presets, slots,
edges config, owners/groups/effects, `select`, generators/codegen,
`overrides`, and `ignorePolicy` are deleted; node types are a tree
of tracked type signatures and `languagePrimitives.…` leaves; node
identity is the structural `backbone-id`; edge kinds are `call` and
`contains`; `caller`/`callee` aggregates and `rule.subjects`
operands (with `containsOnce`) replace the dropped derived facts;
the location invariant (§17.4), JSON Schemas generated from the Go
types under `schema/` with a freshness test, a functional LSP
(§22.3), and fix commands (§21) are in. The mevzuat-rag config was
rewritten explicitly in full against this shape and checks 0/0
(10 suppressed); every rewritten rule was mutation-proven. The
source draft is mevzuat-rag `backbone.config.draft.mts` ("do not
delete this, I am drafting a config shape here"), superseded by
`backbone.config.mts`.

**Addendum (spec v3.11).** Directory entries lost `imports`,
`extends`, `severity`, `message`, and `command`: containment is
decided by the governing entry alone (§13.7.3), results carry the
fixed severity `error` and the fixed message
`'{name}' is not allowed in '{file}' ({rule}).`, and import
restrictions are ordinary rules with `on: "import"` (§13.8). The
commands mechanism was removed from v0.0.1 entirely and deferred
with plugins (§21): no `commands` configuration, no command on
results, no `backbone fix` command, no LSP quickfix actions. The
kernel implementation (`backbone fix`, `internal/fix`, result
`command`) was deleted; generated schemas were regenerated.
Mevzuat's three directory `imports.forbid` blocks were re-expressed
as import rules (`features-no-private-imports`,
`host-no-private-imports`, `kernel-no-feature-imports`) and
mutation-proven; the check stays 0/0 (10 suppressed). Open,
pre-existing: hooks (§19) are not yet wired into runs.

## Part 1 — signature tracking (done)

Implemented and spec-amended (§5 merge row, §6 tracked-types
bullet, §8.1 `type` row and constructor rule, Appendix A):

- A node type may declare `type`: a return-type signature. Bare
  name matches any package's type of that name, pointer or not;
  `[*]<import path>.<TypeName>` matches exactly, leading `*`
  requiring a pointer result.
- After loading packages, the Go adapter synthesizes a
  constructor entry for every top-level function without a
  receiver whose single result matches. Call sites of those
  functions become nodes of the type. `propsArg` is the first
  struct-typed parameter, else 0. No `defaultProps`.
- An explicit constructor entry for the same function wins over
  the tracked match (mevzuat keeps explicit `DefineEntry` /
  `DefineAutomationEntry` entries with different `Kind`
  defaults; everything else tracks by `type`).
- A type with `select` that is also named by a constructor
  (explicit or tracked) is `backbone/config/invalid`.
- Mevzuat config migrated: `type` on Feature, Functionality,
  DbFunction, Validator, Util, Artifact; `factoryReturnTypes`
  removed; check green (211 nodes; 3 spurious factory nodes
  gone). Dead `APIEntry` helpers deleted from four feature
  `types.go` files.

## Node shape — locked for v0.0.1

Per-node IR after the simplification (decided 2026-12-14):

```ts
Node {
  "backbone-id": string
  type: string
  file: string
  range: { start: [line, col], end: [line, col] }
  props?: { [field: string]: JSON }
  tags?: { [hook: string]: JSON }
  derived: {
    callers: { count: number, ids: string[] }
    callees: { count: number, ids: string[] }
    callDepth: number
    inCycle: boolean
    cycleId?: string
  }
}
```

- `backbone-id` replaces `id`: kernel-generated, ephemeral,
  structural (declaration id, or nested props path). Authored
  ids from props fields (such as `ID`) are plain props data.
- `type` is the tracked-signature leaf key. `file`, `range`,
  `props`, `tags` as in §11.6.
- Props are opaque to the kernel (no field-name semantics;
  `$expr` ref/node/function forms still resolve structurally).
  Props, tags, type, and derived are all rule-readable data.
- Removed concepts: effect (slot, fact, `effects` config,
  §8.9), owner and ownership (`owner` slot and field,
  `owners`/`owned`/`ownerEffect` facts, `subtreeOwned`),
  groups (`group` field, `sameGroupCount`, `groupKnown`,
  `groups` config, `group:` selector), entry roots (`entry`
  flag, §8.8, `reachableFromEntry`, `depthFromEntry`),
  `declaration` field (encoded in backbone-id), `isLeaf`
  (sugar over callees count), `parents` pending edge kinds.
- `callees.ids` added for symmetry with `callers.ids`.
  Derived facts are stamped once at derivation.
- Pending decisions: migration-added facts
  (`foreignImports.count`, `subtreeCalls.count`,
  `subtreeDeclaredCalls.count` — in kernel, not in spec) and
  the fate of the `owns`/`composes` edge kinds (decides
  `parents` and the nested-containment edge kind). String-prop
  references (such as `Calls`, `Target`) no longer resolve to
  edges once authored ids are gone; observed call edges still
  resolve through declarations.

## Agreed direction

1. **Track by function signature.** Declare what the backbone
   tracks by the type the producing function returns. The simplest
   declaration is the type name as a string; no constructor list.
   Example: `DefineEntry` and `DefineAutomationEntry` both track
   through the `EntryPoint` type entry.
2. **Nestable nodeTypes tree.** `nodeTypes` is an arbitrarily deep
   grouping tree (`nodeTypes.go.api.v1`). A leaf is an object with
   a `type` string. Intermediate nodes are groups only. Flattening
   at load yields the type set.
3. **Type entries are values.** A leaf (`nodeTypes.api.DbFunction`)
   used where a type is expected means that type. A subtree
   (`nodeTypes.api`) means all leaves under it. Uses: rule
   `subjects` (plural), directory `canNotContain`.
4. **No ownership concept in the kernel.** Remove the owner slot
   and the ownership derived facts (`owners`, `owned`,
   `subtreeOwned`). Config checks declaration instead: a
   DbFunction's caller must list it in a declared prop (for
   example `DBFunctions`). Single-caller becomes a caller rule:
   count 1, caller type Functionality. Orphan becomes purely
   caller count 0.
5. **`caller`, not `derived.callers`.** Rules read caller context
   as `caller.count` and `caller.nodeType`. Multi-caller semantics
   (list fact vs per-caller evaluation) is still open.
6. **No presets yet.** When presets return, names are descriptive
   of content, never `recommended`.
7. **No overrides block.** A field explicitly written in a config
   overrides the same preset field. Severity lives on the rule.
8. **Scan block goes away.** Constructors collapse into nodeTypes
   (point 1). Database receivers and adapterPaths still need a
   home; candidates are beside nodeTypes (receivers are type
   strings) and on the owning directory (adapterPaths).
9. **Closed vocabularies belong to the language type system.**
   The draft's db-effect rule is removed once the runtime
   validates `Effect` in its constructors (precedent: `Target`
   validation panics in mevzuat `internal/backbone`).
10. **Rule result placement is fixed.** `result` sits at rule
    level. Nesting it inside `where` in the draft was a mistake.

## Open decisions

- Slot/edge inference for `{type}`-only leaves: infer from the
  constructor props struct (ID/id, Effect, OwnerFeatureID; node
  slices own, string slices and Target call) or keep explicit
  slots/edges with `{type}` as label only.
- Caller semantics with multiple callers of different types.
- Compatibility: keep flat `nodeTypes`, singular `subject`, and
  string `canNotContain` working alongside the tree forms, or a
  breaking change.
- Homes for database receivers and adapterPaths after the scan
  block is removed.

## When implementing

- Amend `todo/spec-v3.md` first (nodeTypes tree, subjects,
  caller context, ownership removal, preset/override rules, scan
  replacement), then kernel schema, lowering, derive, and rules.
- Rewrite dependent preset/pilot rules as prop-membership checks
  (tool-single-owner, owned-effect, caller-ownership).
- Migrate mevzuat-rag `backbone.config.mts` gate by gate, proving
  green plus one mutation per rewritten rule, as done for the
  first migration in `docs/migration-mevzuat-rag.md`.

## Part 2 completion record (2026-12-14)

Kernel: spec v3.10; config tree flattening and `languagePrimitives.`
expansion (§5); fixed language enablement and extensions (§6.4);
adapter protocol v2 (`trackedTypes`); structural backbone-ids
(top-level = declaration id, nested = parent + `~` + props path);
edges `call` + `contains` (declared contains from `$expr` refs);
derived trimmed to callers/callees {count, ids}, callDepth,
inCycle/cycleId; predicate array projection (`props.X.ref`) and
aggregate roots `caller` / `rule.subjects` with `count`, `nodeType`,
fan-out, and `containsOnce`; §13.7.2 specificity tuple; location
invariant at every emission site; `codegen` command removed
(§20 deferral); `schema` command regenerates `schema/*.json`;
LSP server (stdio, debounced full runs with supersede-cancellation,
250 ms file-local overlay diagnostics, freshness modes,
`backbone/irStatus`, quickfix actions); fix commands (cli argv,
builtin prep/add-ignore/remove-ignore with config-source editing,
dry-run diffs, `ir.fix.json`).

Mevzuat config rewritten in full (no presets, no scan block):
node types tracked by return-type signature under `nodeTypes.api`;
directories keep the proven primitive whitelists and import
forbids; rules re-expressed over props, caller aggregates, and
declared `contains` edges. Mutation-proven after the rewrite:
orphan-functionality, single-caller-tool, undeclared-call,
spine-duplicate-id, duplicate-route, leaf-db-backing,
effect-policy-ownership, db-effect, catalog-docs-parity.
One documented blind spot: reachability through `props.Calls`
strings is invisible to the kernel, so `corpus.write_processed`
carries an orphan ignore entry (its callers declare it by string).

### Dropped gates (not re-expressed)

Kernel concepts removed by design (v3.10): presets and the
`recommended` preset, `scan` block (explicit constructors,
database receivers, `dbToolTypes`, `adapterPaths`),
slots/edges/effects/groups/owners configuration, `select`,
generators and the `codegen` command, `overrides`, `ignorePolicy`,
per-type `rules`, derived facts `isLeaf`, `owned.*`, `owner*`,
`reachableFromEntry`, `foreignImports.count`,
`subtreeCalls.count`, `subtreeDeclaredCalls.count`,
`effectAllowed*`, `routeBound`/`routeDuplicate`, `idDuplicate`,
declaration caller/db-access facts (`caller-ownership`,
`handler-db` consumers), `parent` root.

Mevzuat gates that depended on them and were dropped rather than
rewritten: `effect-policy-call` (already off), `spine-owner`
(group concept gone; was new-only stricter),
`spine-empty-feature` (no cross-node aggregate join),
`vacuous-dag` (D2-dropped facts), `handler-db`,
`caller-ownership`, `nested-acl-principal` (no parent root),
`route-bound` (route facts gone; `duplicate-route` kept via D9),
`unused-call-edge` (declared call edges no longer exist),
`stale-call-ref` (Handler `$expr` refs to plain functions are
legitimate), preset `tool-single-owner`,
`tool-called-only-by-owner` (ownership removed),
`util-pure` (Util has no Effect prop), `unknown-group`,
preset `orphan-node` (superseded by `orphan-functionality`),
`codegen-*` (codegen deferred), and the already-off preset rules
`effect-chain`, `dbfunction-effect` (superseded by mevzuat
`db-effect`), `owned-effect` (superseded by
`effect-policy-ownership`), `schemas-declared`, `docs-summary`.
Preset rules kept and rewritten: `dag-cycle`,
`feature-executes-nothing`, `internal-visibility`,
`one-functionality-per-package`, `ignore-stale`,
`undeclared-call`.
