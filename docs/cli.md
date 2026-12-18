---
title: CLI reference
---

# CLI reference

```
backbone <command> [flags]
```

| Command | Effect |
|---|---|
| `check` | Evaluate and write artifacts (§16.2). |
| `prep` | Write generated outputs, then evaluate. |
| `report` | `check`, and write `.backbone/reports/`. |
| `ir` | Print the final IR as one line of canonical JSON. |
| `ignore list` | List ignore entries (§14.5). |
| `lsp` | Language server over stdio (§22.3). |
| `schema` | Regenerate `schema/*.json` from the Go types. |

`backbone --help` prints the same table.

## Common flags

| Flag | Effect |
|---|---|
| `--root <dir>` | Repository root (§3.1). Defaults to the working directory. |
| `--no-housekeeping` | Skip `.gitignore` and config creation (§3.5). Also `BACKBONE_NO_HOUSEKEEPING`. |
| `--no-cache` | Ignore the harvest cache; cold adapter runs (§23). |
| `--fail-on <level>` | `error` (default), `warning`, or `info` (§15.7). |

For `check`, `prep`, `report`, and `ignore list`:

| Flag | Effect |
|---|---|
| `--severity <id>=<level\|off>` | Repeatable per-diagnostic severity override (§5.6). |
| `--format text\|json` | Output format (default text, §22.1). |
| `--file <mask>`, `--node <idGlob>` | Filter output. |
| `--show-suppressed` | Include suppressed diagnostics. |

`ignore list` also accepts `--rule <id>` and `--stale`.

## Exit codes

- `0` — no diagnostics at or above the `--fail-on` level.
- `1` — diagnostics at or above the `--fail-on` level.
- `2` — tool/config errors (usage, invalid config, adapter failures).

## Artifacts

Runs write under `.backbone/`: `artifacts/config/`, `artifacts/ir/`,
`artifacts/graph/`, `artifacts/eval/`, plus `cache/` (harvest store)
and `lock/`. `report` adds `reports/`. See
[Getting started](getting-started.md).
