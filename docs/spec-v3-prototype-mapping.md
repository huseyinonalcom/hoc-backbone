# HOC Backbone Prototype Mapping (companion to Draft v3.8)

Status: draft. Date: 2026-12-14. Companion to `spec-v3.md`; section and appendix references (§n, Appendix X) point into that document.

## Mapping from the prototypes *(informative)*

| Prototype concept | Backbone |
|---|---|
| `allowlist.json` per-node lists and `*_meta` rationale | `ignore` entries (`node` subject, rule id, `reason`) |
| `allowlist.json` path lists (legacy, kernel, `cmd` prefixes, inventory gaps) | `directories` entries |
| `*_baseline.txt` files | One ignore entry per listed offender; fixed offenders show `status: "stale"` |
| Built-in gate codes (`effect_policy_call`, `dag_cycle`, `orphan_functionality`, `tool_dual_owner`, …) | Rules of the `recommended` preset over derived facts |
| `*_freshness` checks, `--check` codegen modes | `output.derived.status` plus `on: output` rules; `check` S6 |
| Registry, stub, adapter and catalog generators | Builtin or `command` generators; DB and `buf` codegen as `external` generators |
| `check-imports.ts` layer matrices (`skip`, `allow`) | `directories` with `imports.forbid` / `allow` and `extends`; `skip` as `ignore` entries |
| `untyped_function`, `untyped_exported_function` | `canNotContain: ["languagePrimitives.<lang>.function.exported"]` plus ignore entries for existing offenders |
| "same-file `define*` references capture implementations" | `bindNamedImplementations: true` (R5) |
| `one_functionality_per_package` | `on: package` rule (Appendix B) |
| `undeclared_call` / `unused_call_edge` | `on: edge` rules over `edge.sources` |
| `sql_outside_dbfunction`, `pipeline_integrity`, route exemptions | A repo hook (`hook/<name>` results or tags); route exemptions as ignore entries with `target: { kind: "route" }` |
| Call by id (`GetFunctionality`), plain errors, missing output validation | Runtime node values, `BackboneError`, Finishing state (Part IV) |
| Elevation and "cross-feature bridge" escapes | Removed. Restructure callers (make the callee exported or move it into the caller's composition subtree); interim cases become ignore entries on the visibility rule. |
| Immediate-caller effect checks | `effectMode: chain` and `effectAllowedChain` (or `immediate` deliberately) |
| `temp/backbone-report.*` | `.backbone/reports/`, `.backbone/artifacts/graph/` |
