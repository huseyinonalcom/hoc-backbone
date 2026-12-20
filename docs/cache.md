---
title: Harvest cache
---

# Harvest cache

Harvesting is the slow part of a run, so the server caches each
adapter unit (a Go package, a TypeScript program unit, a Dart library)
under `.backbone/cache/harvest/` and replays units whose inputs have
not changed.

## Unit keys

A unit's key is a SHA-256 over:

- its read set: every file (and directory listing) the adapter read to
  produce the unit, with content hashes, minus reads under the
  adapter's immutable roots (`GOROOT` and the Go module cache, the
  pinned TypeScript package, the Dart SDK), which the toolchain
  version already covers;
- which of the files it read are scanned (so scanning an unrelated
  file keeps the key);
- the canonical lowered config;
- the environment variables `CI`, `GOROOT`, `GOPATH`, `GOMODCACHE`,
  `GOFLAGS`, `GOWORK` and every `BACKBONE_*` variable (`PATH` is left
  out: the toolchain it selects is keyed by its version);
- the absolute repository root;
- the server, adapter and toolchain versions, and the adapter build
  hash that the bridge's `--payload-hash` reports.

Units whose read set the adapter cannot fully observe (for example, Go
packages with load errors) are marked uncacheable, and are always
harvested again.

## Warm runs

For each language, the server keeps a manifest
(`manifest-<lang>-<hash>.json`) listing the scanned files, the units
of the last run and their members. A warm run rehashes every manifest
unit's reads without calling the adapter. It then asks the adapter
only for the units that missed, the uncacheable ones, and scanned
files no unit holds yet, and makes one follow-up request if unit
membership moved. When files only left the scan, it makes one request
that emits nothing, to refresh the package and unit lists. A run where
nothing changed makes no adapter calls at all.

## File-local runs

While you type, the editor's file-local runs harvest the open buffers.
They read the cache but never write to it: units that touch a changed
buffer, and changed files that no cached unit covers, are harvested
from the buffer contents, and every other unit is replayed. Without a
manifest (before the first full run), a file-local run harvests in
full.

## Housekeeping

The cache is safe to delete: the next full run rebuilds it.
`.backbone/` is gitignored by the managed `.gitignore` block (see
[Getting started](getting-started.md#what-backbone-writes)). Every full
run deletes entries that no run has written or loaded for seven days,
so the caches of branches you switch between regularly survive.
