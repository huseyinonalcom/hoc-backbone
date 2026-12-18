// Package version is the kernel build identity recorded in artifact meta (§11.12).
package version

// Name is the kernel name in meta.kernel.name.
const Name = "backbone"

// Version is the canonical release version (single source of truth,
// mirrored by the root VERSION file). scripts/check-versions.mjs
// enforces that VERSION, this constant, every package manifest, and
// the adapter describe literals all agree.
const Version = "0.0.1"
