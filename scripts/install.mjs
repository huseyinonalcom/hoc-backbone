// Copies the staged bin/ tree into PREFIX so `backbone` runs from there:
// PREFIX/backbone with PREFIX/adapter-bridge and PREFIX/adapters/...
// beside it, no repository needed.
import { cpSync, existsSync, mkdirSync, rmSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const prefix = process.argv[2];
if (!prefix) {
  console.error("usage: node scripts/install.mjs <prefix>");
  process.exit(1);
}

const dest = resolve(prefix);
const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const src = resolve(root, "bin");

const refused =
  dest === root ||
  dest === src ||
  dest.startsWith(src + "/") ||
  dest.startsWith(src + "\\") ||
  dest === resolve(dest, "..");
if (refused) {
  console.error(`refusing to install into ${dest}`);
  process.exit(1);
}
if (!existsSync(src)) {
  console.error(`no staged build at ${src}; run 'make build' first`);
  process.exit(1);
}

rmSync(dest, { recursive: true, force: true });
mkdirSync(dest, { recursive: true });
cpSync(src, dest, { recursive: true });
console.log(`installed backbone to ${dest}`);
console.log(`add ${dest} to your PATH to run 'backbone' from anywhere`);
