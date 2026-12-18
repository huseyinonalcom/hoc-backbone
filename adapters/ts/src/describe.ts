import * as fs from "node:fs";
import { createRequire } from "node:module";
import * as path from "node:path";
import type { Describe } from "./protocol.js";

// Release version: keep in sync with the root VERSION file
// (enforced by scripts/check-versions.mjs).
export const adapterVersion = "0.0.1";

function platformPackageName(): string {
  const os = process.platform === "win32" ? "win32" : process.platform === "darwin" ? "darwin" : "linux";
  const arch = process.arch === "arm64" ? "arm64" : "x64";
  return `@typescript/typescript-${os}-${arch}`;
}

/**
 * Locates the vendored typescript package: resolved from node_modules
 * in normal builds, or beside the executable in bundled binaries
 * (SEA/Bun), where bare-specifier resolution from the snapshot fails.
 */
function typescriptPackageDir(): string | null {
  try {
    const require = createRequire(import.meta.url);
    const pkgJson = require.resolve("typescript/package.json");
    const pkgDir = path.dirname(pkgJson);
    if (fs.existsSync(pkgDir)) return pkgDir;
  } catch {
    // Bundled binary: use the vendored sidecar beside the executable.
  }
  const sidecar = path.join(path.dirname(process.execPath), "node_modules", "typescript");
  return fs.existsSync(sidecar) ? sidecar : null;
}

function typescriptVersion(): string {
  const dir = typescriptPackageDir();
  if (dir) {
    try {
      const pkg = JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8")) as { version?: string };
      if (pkg.version) return pkg.version;
    } catch {
      // Fall through to unknown.
    }
  }
  return "unknown";
}

/** Immutable roots: the TypeScript package dirs, fixed by the pin (§6.4, §23). */
function immutableRoots(): string[] {
  const roots: string[] = [];
  const pkgDir = typescriptPackageDir();
  if (pkgDir) {
    roots.push(pkgDir);
    const platformDir = path.join(
      path.dirname(pkgDir),
      "..",
      ...platformPackageName().split("/"),
    );
    if (fs.existsSync(platformDir)) roots.push(path.resolve(platformDir));
  }
  return roots;
}

/** Toolchain is the pinned TypeScript 7.1.1-rc package (§6.4). */
export function describe(): Describe {
  return {
    adapter: "backbone-adapter-ts",
    adapterVersion,
    protocol: 2,
    language: "ts",
    toolchain: { name: "typescript", version: typescriptVersion() },
    immutableRoots: immutableRoots(),
  };
}
