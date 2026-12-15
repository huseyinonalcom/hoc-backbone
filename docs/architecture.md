---
title: Architecture
---

# Architecture

One pipeline, in spec order (§16):

1. **Housekeeping** — `.backbone/` layout, gitignore block, lock.
2. **Config** — `backbone.config.mts` parsed and evaluated by the
   kernel's own static-subset parser (§4.2), then lowered:
   node-type tree flattened, selectors compiled, stale references
   recorded as warnings.
3. **Scan** — repository files classified into tiers (§6.1–§6.3)
   and grouped by language (declared per directory, else by
   extension).
4. **Harvest** — filepaths handed to the adapter bridge, which
   routes each language group to its payload over NDJSON
   transport, with the §23 cache replaying unchanged units.
5. **Assemble** — declarations become nodes (tracked constructors,
   selected primitives), references and imports become edges,
   derived facts are computed (§7–§12).
6. **Evaluate** — rules, directories, ignore suppression produce
   diagnostics and exit codes (§13–§15, §25).
7. **Emit** — IR, graph (DOT/JSON/Mermaid), evaluation, and report
   artifacts under `.backbone/artifacts/`; canonical JSON output is
   deterministic.

## Determinism and schemas

`schema/*.json` files are generated from the Go types by
`internal/schemaemit` (`backbone schema`) and freshness-tested; the
schemas are frozen for v0.0.1 and change only with the types.
Canonical JSON (`internal/canon`) sorts keys so IR output is stable
across runs.

## Versioning

The root [VERSION](../VERSION) file is the single source of truth
for the release version. `node scripts/check-versions.mjs` enforces
that the kernel constant (`internal/version`), every package
manifest, and adapter describe literals agree with it.

## Layout

See the repository `README.md` for the package map. The normative
text is `todo/spec-v3.md`; unfinished-work tracking lives in
`todo/roadmap.md` in the repository (neither is part of this site).
