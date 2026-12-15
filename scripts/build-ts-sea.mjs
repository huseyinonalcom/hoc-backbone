// Builds backbone-adapter-ts as a Node SEA (single executable)
// binary: the adapter CLI bundled by esbuild (typescript packages
// external, loaded from the vendored sidecar node_modules beside the
// executable at run time), injected into a Node binary with postject.
//
// Usage: node scripts/build-ts-sea.mjs <output-binary> [--target <platform>]
// Platforms: windows-x64 linux-x64 macos-x64 macos-arm64 (default: host).
// The host build copies the running Node binary. Cross builds download
// the Volta-pinned Node release for the target from nodejs.org.
// Requires esbuild/postject devDependencies and adapters/ts/dist built
// (`make build` does that).
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const TARGETS = {
  "windows-x64": { dist: "win-x64", archive: "zip", member: (v) => `node-v${v}-win-x64/node.exe` },
  "linux-x64": { dist: "linux-x64", archive: "tar.xz", member: (v) => `node-v${v}-linux-x64/bin/node` },
  "macos-x64": { dist: "darwin-x64", archive: "tar.xz", member: (v) => `node-v${v}-darwin-x64/bin/node` },
  "macos-arm64": { dist: "darwin-arm64", archive: "tar.xz", member: (v) => `node-v${v}-darwin-arm64/bin/node` },
};

function hostPlatform() {
  const os = { win32: "windows", linux: "linux", darwin: "macos" }[process.platform];
  const arch = { x64: "x64", arm64: "arm64" }[process.arch];
  const key = os && arch ? `${os}-${arch}` : "";
  return TARGETS[key] ? key : "";
}

function run(cmd, args, opts = {}) {
  const res = spawnSync(cmd, args, { stdio: "inherit", ...opts });
  if (res.error) throw res.error;
  if (res.status !== 0) throw new Error(`${cmd} ${args.join(" ")} exited ${res.status}`);
}

async function downloadNodeBinary(targetName) {
  const version = JSON.parse(readFileSync(join(root, "package.json"), "utf8")).volta?.node;
  if (!version) throw new Error("root package.json has no volta.node pin");
  const t = TARGETS[targetName];
  const archiveName = `node-v${version}-${t.dist}.${t.archive}`;
  const cacheDir = join(tmpdir(), "backbone-node-dist");
  mkdirSync(cacheDir, { recursive: true });
  const archive = join(cacheDir, archiveName);
  if (!existsSync(archive)) {
    const url = `https://nodejs.org/dist/v${version}/${archiveName}`;
    const res = await fetch(url);
    if (!res.ok) throw new Error(`download ${url} failed: HTTP ${res.status}`);
    writeFileSync(archive, Buffer.from(await res.arrayBuffer()));
  }
  const outDir = join(cacheDir, `extract-${targetName}-v${version}`);
  mkdirSync(outDir, { recursive: true });
  const member = t.member(version);
  const extracted = join(outDir, member);
  if (!existsSync(extracted)) {
    run("tar", ["-xf", archive, "-C", outDir, member]);
  }
  return extracted;
}

function postjectCli() {
  const pkgDir = join(root, "node_modules", "postject");
  const pkg = JSON.parse(readFileSync(join(pkgDir, "package.json"), "utf8"));
  const bin = typeof pkg.bin === "string" ? pkg.bin : pkg.bin?.postject;
  if (!bin) throw new Error("cannot locate postject CLI in node_modules/postject");
  return join(pkgDir, bin);
}

const args = process.argv.slice(2);
const output = args[0];
if (!output || output.startsWith("--")) {
  console.error("usage: node scripts/build-ts-sea.mjs <output-binary> [--target <platform>]");
  process.exit(1);
}
const targetIdx = args.indexOf("--target");
const targetName = targetIdx >= 0 ? args[targetIdx + 1] : hostPlatform();
if (!TARGETS[targetName]) {
  console.error(`unknown target ${targetName}; expected one of ${Object.keys(TARGETS).join(", ")}`);
  process.exit(1);
}
const cliJs = join(root, "adapters", "ts", "dist", "cli.js");
if (!existsSync(cliJs)) {
  console.error("adapters/ts/dist/cli.js missing; run 'make build' first");
  process.exit(1);
}

const stage = mkdtempSync(join(tmpdir(), "backbone-sea-"));
try {
  run(process.execPath, [
    join(root, "node_modules", "esbuild", "bin", "esbuild"),
    cliJs, "--bundle", "--platform=node", "--format=cjs", "--target=node22",
    "--external:typescript", "--external:typescript/*", "--external:@typescript/*",
    `--outfile=${join(stage, "bundle.cjs")}`,
  ]);
  writeFileSync(
    join(stage, "sea-config.json"),
    JSON.stringify({ main: "bundle.cjs", output: "sea-prep.blob", disableExperimentalSEAWarning: true }),
  );
  run(process.execPath, ["--experimental-sea-config", "sea-config.json"], { cwd: stage });

  const nodeBin = targetName === hostPlatform() ? process.execPath : await downloadNodeBinary(targetName);
  const outAbs = resolve(output);
  mkdirSync(dirname(outAbs), { recursive: true });
  cpSync(nodeBin, outAbs);
  if (targetName !== "windows-x64") {
    try { chmodSync(outAbs, 0o755); } catch { /* best effort */ }
  }
  run(process.execPath, [
    postjectCli(), outAbs, "NODE_SEA_BLOB", join(stage, "sea-prep.blob"),
    "--sentinel-fuse", "NODE_SEA_FUSE_fce680ab2cc467b6e072b8b5df1996b2",
  ]);
  console.log(`built SEA adapter: ${outAbs} (${targetName})`);
} finally {
  rmSync(stage, { recursive: true, force: true });
}
