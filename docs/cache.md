---
title: Harvest cache
---

# Harvest cache

The §23 harvest cache stores per-unit adapter records under
`.backbone/cache/harvest/`, keyed by a unit key computed from:

- adapter identity and version, language, settings, scan environment;
- the unit's read set: every `path + SHA-256` the adapter reported.

Immutable-root paths (for example the TypeScript package directory)
are deliberately not part of the key; the pinned toolchain version
is.

## Warm runs

A warm run first probes adapters with an empty `emit`, receiving
fresh `unit` and `reads` records without file records. It rehashes
each read file, computes unit keys, and only asks adapters to emit
records for units whose key changed. Unchanged units replay their
stored file records and diagnostics. Cold, warm, and `--no-cache`
runs produce identical IR (asserted in lifecycle tests).

## `--no-cache`

`--no-cache` forces cold harvesting: every unit is emitted fresh and
the store is not consulted. Use it when adapter output is suspect or
when debugging cache behavior.

## Honesty limits

Some reads are not fully observable: the Go adapter cannot see every
file `go list` opened in subprocesses, so affected units are marked
uncacheable rather than risking stale hits. Overlay (unsaved-buffer)
contents participate through content hashes when LSP-driven runs
supply them.
