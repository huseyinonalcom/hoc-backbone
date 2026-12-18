#!/usr/bin/env node
// Enforces the single version source of truth: the root VERSION file.
// Every package manifest, the kernel version constant, and the
// adapter describe literals must equal it. Run via
// `node scripts/check-versions.mjs` (also `make check-versions`).
import { execFileSync } from "node:child_process";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");
const read = (rel) => fs.readFileSync(path.join(root, rel), "utf8");
const canonical = read("VERSION").trim().replace(/^v/, "");

const failures = [];
const check = (label, actual) => {
  if (actual !== canonical) {
    failures.push(`${label}: ${JSON.stringify(actual)} != VERSION (${canonical})`);
  }
};

const versionGo = read("internal/version/version.go");
const m = versionGo.match(/const Version = "([^"]+)"/);
check("internal/version/version.go const Version", m?.[1]);

const harvestGo = read("adapters/go/internal/harvest/harvest.go");
check("adapters/go/internal/harvest const Version", harvestGo.match(/const Version = "([^"]+)"/)?.[1]);

for (const rel of [
  "adapters/ts/package.json",
  "runtime/package.json",
  "npm/backbone/package.json",
  "editors/vscode/package.json",
]) {
  check(`${rel} version`, JSON.parse(read(rel)).version);
}

const describeTs = read("adapters/ts/src/describe.ts");
check("adapters/ts adapterVersion", describeTs.match(/adapterVersion = "([^"]+)"/)?.[1]);

const pubspecDart = read("adapters/dart/pubspec.yaml");
check("adapters/dart pubspec version", pubspecDart.match(/^version:\s*(\S+)/m)?.[1]);

const protocolDart = read("adapters/dart/lib/describe.dart");
check("adapters/dart adapterVersion", protocolDart.match(/adapterVersion: '([^']+)'/)?.[1]);

// The TS/Dart protocol types are generated from
// schema/adapter-protocol.schema.json; fail if the committed
// generated files are stale relative to the schema.
try {
  execFileSync(process.execPath, [path.join(root, "scripts", "gen-adapter-protocol.mjs"), "--check"], {
    cwd: root,
    stdio: "pipe",
  });
} catch {
  failures.push("generated adapter protocol types are stale; run `node scripts/gen-adapter-protocol.mjs`");
}

if (failures.length) {
  console.error(`Version mismatch against VERSION (${canonical}):`);
  for (const f of failures) console.error(`  - ${f}`);
  process.exit(1);
}
console.log(`All versions match VERSION (${canonical}).`);
