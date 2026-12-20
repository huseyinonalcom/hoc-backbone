#!/usr/bin/env node
// Builds the VS Code extension VSIX for one target from this checkout,
// and optionally installs it into an editor.
//
//   node scripts/build-vsix.mjs [target] [--out <file>] [--install [editor]]
//
//   target     win32-x64 | win32-arm64 | linux-x64 | linux-arm64 |
//              darwin-x64 | darwin-arm64 (default: this machine)
//   --out      VSIX path (default: dist/vsix/backbone-<version>-<target>.vsix)
//   --install  run `<editor> --install-extension <vsix> --force`
//              afterwards; editor defaults to `code` (also: cursor,
//              codium, windsurf, or any CLI with that flag)
//
// Needs Go (the kernel and bridge are compiled into the VSIX) and
// Node.js/npm. Adapters are built by the extension on first activation,
// so Dart is not needed to package.
import { execFileSync, execSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const TARGETS = ["win32-x64", "win32-arm64", "linux-x64", "linux-arm64", "darwin-x64", "darwin-arm64"];

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const ext = join(root, "editors", "vscode");
const version = readFileSync(join(root, "VERSION"), "utf8").trim().replace(/^v/, "");

const args = process.argv.slice(2);
let target = `${process.platform}-${process.arch}`;
let out;
let editor;
for (let i = 0; i < args.length; i++) {
  const a = args[i];
  if (a === "--out") {
    out = args[++i];
  } else if (a === "--install") {
    editor = args[i + 1] && !args[i + 1].startsWith("-") ? args[++i] : "code";
  } else if (a === "-h" || a === "--help") {
    console.log(readFileSync(fileURLToPath(import.meta.url), "utf8").split("\n").slice(1, 16).map((l) => l.replace(/^\/\/ ?/, "")).join("\n"));
    process.exit(0);
  } else if (TARGETS.includes(a)) {
    target = a;
  } else {
    console.error(`unknown argument ${a}; targets: ${TARGETS.join(", ")}`);
    process.exit(2);
  }
}
if (!TARGETS.includes(target)) {
  console.error(`unsupported host target ${target}; pass one of: ${TARGETS.join(", ")}`);
  process.exit(2);
}
out = resolve(out ?? join(root, "dist", "vsix", `backbone-${version}-${target}.vsix`));

// npm, npx, and editor CLIs are .cmd shims on Windows, which need a
// shell; quote arguments with spaces for it.
const shell = process.platform === "win32";
const run = (cmd, argv, cwd, env = process.env) => {
  const line = [cmd, ...argv.map((a) => (/\s/.test(a) ? `"${a}"` : a))].join(" ");
  console.log(`> ${line}`);
  if (shell) {
    execSync(line, { cwd, stdio: "inherit", env });
  } else {
    execFileSync(cmd, argv, { cwd, stdio: "inherit", env });
  }
};

// build-server.js stages the root typescript compiler and @types/node
// into the VSIX, so the root install must exist.
if (!existsSync(join(root, "node_modules", "typescript"))) run("npm", ["ci"], root);
if (!existsSync(join(ext, "node_modules", "@vscode", "vsce"))) run("npm", ["ci"], ext);

// The vscode:prepublish hook vsce runs stages BACKBONE_VSIX_TARGET;
// stale payloads from another target must not leak into this VSIX.
rmSync(join(ext, "bin"), { recursive: true, force: true });
rmSync(join(ext, "sources"), { recursive: true, force: true });
mkdirSync(dirname(out), { recursive: true });
run("npx", ["vsce", "package", "--target", target, "--out", out], ext, {
  ...process.env,
  BACKBONE_VSIX_TARGET: target,
});
console.log(`built ${out}`);

if (editor) {
  run(editor, ["--install-extension", out, "--force"], root);
  console.log(`installed into ${editor}; reload the editor window to activate it`);
}
