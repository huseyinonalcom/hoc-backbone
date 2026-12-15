# Todo

Working notes for unfinished spec work. User documentation lives in
[`../docs`](../docs/index.md); the normative spec is
[`spec-v3.md`](spec-v3.md).

- [roadmap.md](roadmap.md) — audit of spec v3.12 work not yet
  implemented, phased, with the v0.0.1 lock at the top.
- [config-simplification-todo.md](config-simplification-todo.md) —
  config simplification pre-plan and status notes.
- [migration-mevzuat-rag.md](migration-mevzuat-rag.md) — mevzuat-rag
  migration pilot notes.

## Immediate release steps

- Commit the working tree and tag `v0.0.1` (version source of truth:
  root `VERSION` file, enforced by `scripts/check-versions.mjs`).
- Rebuild the VS Code `.vsix` so it bundles the current server,
  adapters, and icon.

## Planned later (explicitly not v0.0.1)

- Plugin flow (§19 hook runner + §21 post-IR commands).
- Codegen (§20 + Appendix C builtins).
- Runtime library phases (Part IV, RT1–RT6 beyond the skeleton).
- Conformance goldens beyond harness presence checks (§24).
- Preset cleanup and other roadmap Phase 1–6 residuals.
