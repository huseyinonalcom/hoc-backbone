// Builds self-contained release trees under binaries/:
//
//   binaries/<platform>/
//     backbone[.exe], adapter-bridge[.exe]   (versioned in git)
//   binaries/adapters/<platform>/
//     go/backbone-adapter-go[.exe]
//     ts/{dist,node_modules,package.json}
//     dart/{backbone-adapter-dart[.exe],bin,lib,pubspec.*}
//                                          (built locally; gitignored)
//
// Usage: node scripts/build-binaries.mjs [platform ...]
// Platforms: windows-x64 linux-x64 macos-x64 macos-arm64 (default: all).
// Requires Go and Node.js. adapters/ts/dist must already be built
// (`make build` does that). The TS tree vendors the complete
// typescript dependencies, including the native platform package the
// shim resolves at harvest time. A Deno-compiled TS adapter was tried
// and dropped: typescript/sync spawns its native server over a named
// pipe, which Deno cannot connect to, so the adapter ships as
// JavaScript and runs on Node.js. The bridge still prefers a compiled
// backbone-adapter-ts binary when a tree carries one.
// The host platform tree is verified by running its TS adapter
// (--describe plus a one-file harvest) before the build passes.
import { spawnSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const TARGETS = {
  "windows-x64": { goos: "windows", goarch: "amd64", exe: ".exe", platformPkg: "typescript-win32-x64", dartOs: "windows", dartArch: "x64" },
  "linux-x64": { goos: "linux", goarch: "amd64", exe: "", platformPkg: "typescript-linux-x64", dartOs: "linux", dartArch: "x64" },
  "macos-x64": { goos: "darwin", goarch: "amd64", exe: "", platformPkg: "typescript-darwin-x64", dartOs: "macos", dartArch: "x64" },
  "macos-arm64": { goos: "darwin", goarch: "arm64", exe: "", platformPkg: "typescript-darwin-arm64", dartOs: "macos", dartArch: "arm64" },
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
  if (res.status !== 0) {
    throw new Error(`${cmd} ${args.join(" ")} exited ${res.status}`);
  }
  return res;
}

function goBuild(cwd, out, pkg, target) {
  run("go", ["build", "-buildvcs=false", "-o", out, pkg], {
    cwd: join(root, cwd),
    env: { ...process.env, GOOS: target.goos, GOARCH: target.goarch, CGO_ENABLED: "0" },
  });
}

function verifyTsTree(tsTree) {
  const cli = join(tsTree, "dist", "cli.js");
  const describe = spawnSync(process.execPath, [cli, "--describe"], { encoding: "utf8" });
  if (describe.status !== 0) throw new Error("staged TS adapter --describe failed");
  const d = JSON.parse(describe.stdout);
  if (d.protocol !== 2 || d.language !== "ts") {
    throw new Error(`staged TS adapter describe mismatch: ${describe.stdout.slice(0, 200)}`);
  }
  const fixture = mkdtempSync(join(tmpdir(), "backbone-ts-fixture-"));
  try {
    mkdirSync(join(fixture, "src"), { recursive: true });
    writeFileSync(
      join(fixture, "tsconfig.json"),
      JSON.stringify({ compilerOptions: { module: "esnext", moduleResolution: "bundler" }, include: ["src"] }),
    );
    writeFileSync(join(fixture, "src", "a.ts"), "export const probe = 1;\n");
    const req = {
      protocol: 2, op: "harvest", repoRoot: fixture, language: "ts",
      scope: ["src/a.ts"], emit: ["src/a.ts"], settings: { trackedTypes: [] },
    };
    const res = spawnSync(process.execPath, [cli, "harvest"], {
      input: JSON.stringify(req), encoding: "utf8", cwd: fixture, maxBuffer: 64 * 1024 * 1024,
    });
    if (res.status !== 0) throw new Error(`staged TS adapter harvest failed: ${res.stderr}`);
    const records = res.stdout.trim().split("\n").map((l) => JSON.parse(l));
    const file = records.find((r) => r.record === "file" && r.path === "src/a.ts");
    if (!file?.declarations?.some((x) => x.name === "probe")) {
      throw new Error("staged TS adapter harvest missing probe declaration");
    }
    if (records[records.length - 1].record !== "end") {
      throw new Error("staged TS adapter harvest missing end record");
    }
  } finally {
    rmSync(fixture, { recursive: true, force: true });
  }
}

function stageTsAdapter(tsTree, target, name) {
  const tsDir = join(root, "adapters", "ts");
  if (!existsSync(join(tsDir, "dist", "cli.js"))) {
    throw new Error("adapters/ts/dist/cli.js missing; run 'make build' first");
  }
  cpSync(join(tsDir, "dist"), join(tsTree, "dist"), { recursive: true });
  cpSync(join(tsDir, "node_modules"), join(tsTree, "node_modules"), { recursive: true });
  cpSync(join(tsDir, "package.json"), join(tsTree, "package.json"));
  // The typescript shim resolves @typescript/<platformPkg> at harvest
  // time and spawns its native binary, so the vendored tree must carry
  // that package beside the shim, not only in the repo root.
  const pkgDest = join(tsTree, "node_modules", "@typescript", target.platformPkg);
  mkdirSync(join(tsTree, "node_modules", "@typescript"), { recursive: true });
  const local = join(root, "node_modules", "@typescript", target.platformPkg);
  if (existsSync(local)) {
    cpSync(local, pkgDest, { recursive: true });
  } else {
  // Cross target: fetch the platform package at the pinned version.
  const tsVersion = JSON.parse(readFileSync(join(tsDir, "package.json"), "utf8")).dependencies.typescript;
  const tmp = mkdtempSync(join(tmpdir(), "backbone-ts-pkg-"));
  try {
    run("npm", ["pack", `@typescript/${target.platformPkg}@${tsVersion}`, "--pack-destination", tmp], { cwd: tmp });
    const tgz = readdirSync(tmp).find((f) => f.endsWith(".tgz"));
    if (!tgz) throw new Error(`npm pack produced no tarball for @typescript/${target.platformPkg}@${tsVersion}`);
    const out = join(tmp, "pkg");
    mkdirSync(out, { recursive: true });
    run("tar", ["-xzf", join(tmp, tgz), "-C", out]);
    cpSync(join(out, "package"), pkgDest, { recursive: true });
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
  }
  if (name === hostPlatform()) {
    verifyTsTree(tsTree);
    console.log(`    verified staged TS adapter on host`);
  }
}

let dartPubGetDone = false;

function stageDartAdapter(dartOut, target, name) {
  const dartSrc = join(root, "adapters", "dart");
  cpSync(join(dartSrc, "bin"), join(dartOut, "bin"), { recursive: true });
  cpSync(join(dartSrc, "lib"), join(dartOut, "lib"), { recursive: true });
  cpSync(join(dartSrc, "pubspec.yaml"), join(dartOut, "pubspec.yaml"));
  // Staged copies have no resolved package config; exclude them from
  // editor analysis so workspace-wide Dart analysis stays quiet.
  writeFileSync(
    join(dartOut, "analysis_options.yaml"),
    [
      "# Generated staged copy: excluded from editor analysis.",
      "# The real package in adapters/dart carries its own analysis_options.yaml.",
      "analyzer:",
      "  exclude:",
      '    - "bin/**"',
      '    - "lib/**"',
      '    - "test/**"',
      "",
    ].join("\n"),
  );
  if (existsSync(join(dartSrc, "pubspec.lock"))) {
    cpSync(join(dartSrc, "pubspec.lock"), join(dartOut, "pubspec.lock"));
  }
  // shell on Windows so the fvm-style dart.bat shim resolves.
  const dartShell = process.platform === "win32";
  const probe = spawnSync("dart", ["--version"], { encoding: "utf8", shell: dartShell });
  if (probe.status !== 0) {
    console.log("    dart SDK missing: Dart tree ships sources only");
    return;
  }
  if (!dartPubGetDone) {
    run("dart", ["pub", "get"], { cwd: dartSrc, stdio: "ignore", shell: dartShell });
    dartPubGetDone = true;
  }
  const host = name === hostPlatform();
  const out = join(dartOut, `backbone-adapter-dart${target.exe}`);
  const args = ["compile", "exe"];
  if (!host) args.push("--target-os", target.dartOs, "--target-arch", target.dartArch);
  args.push("bin/backbone_adapter_dart.dart", "-o", out);
  run("dart", args, { cwd: dartSrc, shell: dartShell });
  if (host) {
    const res = spawnSync(out, ["--describe"], { encoding: "utf8" });
    if (res.status !== 0) throw new Error(`compiled Dart adapter --describe failed: ${res.stderr}`);
    const d = JSON.parse(res.stdout);
    if (d.adapter !== "backbone-adapter-dart" || d.language !== "dart") {
      throw new Error(`compiled Dart adapter describe mismatch: ${res.stdout.slice(0, 200)}`);
    }
    console.log("    verified compiled Dart adapter on host");
  }
  // Package configs embed build-machine paths; the fallback sources
  // resolve their own on first run, so do not ship .dart_tool.
  rmSync(join(dartOut, ".dart_tool"), { recursive: true, force: true });
}

function buildPlatform(name) {
  const target = TARGETS[name];
  const tree = join(root, "binaries", name);
  const adapters = join(root, "binaries", "adapters", name);
  console.log(`==> ${name}: ${tree}`);
  rmSync(tree, { recursive: true, force: true });
  rmSync(adapters, { recursive: true, force: true });
  mkdirSync(join(adapters, "go"), { recursive: true });
  mkdirSync(join(adapters, "ts"), { recursive: true });
  mkdirSync(join(adapters, "dart"), { recursive: true });

  goBuild(".", join(tree, `backbone${target.exe}`), "./cmd/backbone", target);
  goBuild("adapter-bridge", join(tree, `adapter-bridge${target.exe}`), "./cmd/adapter-bridge", target);
  goBuild(
    "adapters/go",
    join(adapters, "go", `backbone-adapter-go${target.exe}`),
    "./cmd/backbone-adapter-go",
    target,
  );

  stageTsAdapter(join(adapters, "ts"), target, name);

  stageDartAdapter(join(adapters, "dart"), target, name);
  console.log(`    done: ${tree}`);
}

const requested = process.argv.slice(2);
const platforms = requested.length ? requested : Object.keys(TARGETS);
for (const name of platforms) {
  if (!TARGETS[name]) {
    console.error(`unknown platform ${name}; expected one of ${Object.keys(TARGETS).join(", ")}`);
    process.exit(1);
  }
}
for (const name of platforms) {
  buildPlatform(name);
}
console.log("binaries built under binaries/");
