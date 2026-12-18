// Stages the packaged extension payload for one target (or all
// targets with --all). Usage: node scripts/build-server.js
// [win32-x64|darwin-arm64|...] [--all]
//
// Per target the VSIX carries:
//
//   bin/<platform>-<arch>/
//     backbone[.exe]          kernel (cross-compiled)
//     adapter-bridge[.exe]    bridge, beside the kernel (cross-compiled)
//     adapters/               empty; adapter payloads are built here
//                               on the client (see src/clientBuild.ts)
//
//   sources/<platform>-<arch>/
//     adapters/go/            Go adapter sources (built on the client)
//     adapters/ts/            TS adapter sources + vendored typescript
//                               shim and native platform package
//     adapters/dart/          Dart adapter sources
//     node_modules/           typescript compiler + @types/node for
//                               the client-side TS build
//
// Packaging builds ONLY the kernel and bridge. Adapter binaries are
// never built here, so packaging does not fail when adapter binaries
// or toolchains (go/node/dart beyond the kernel build) are missing
// or stale on the packaging machine; missing vendored dependencies
// warn loudly instead.
"use strict";

const { execFileSync } = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");

const ALL = [
  ["win32", "x64"],
  ["win32", "arm64"],
  ["darwin", "x64"],
  ["darwin", "arm64"],
  ["linux", "x64"],
  ["linux", "arm64"],
];

const GOOS = { win32: "windows", darwin: "darwin", linux: "linux" };
const GOARCH = { x64: "amd64", arm64: "arm64" };

function targets() {
  const args = process.argv.slice(2);
  if (args.includes("--all")) {
    return ALL;
  }
  const named = args.find((a) => a.includes("-"));
  if (named) {
    const [platform, arch] = named.split("-");
    return [[platform, arch]];
  }
  // vsce runs this script as vscode:prepublish with no arguments;
  // BACKBONE_VSIX_TARGET lets per-target packaging stage that target
  // instead of the host (release.yml sets it per VSIX).
  const envTarget = process.env.BACKBONE_VSIX_TARGET;
  if (envTarget) {
    const [platform, arch] = envTarget.split("-");
    return [[platform, arch]];
  }
  return [[process.platform, process.arch]];
}

function goBuild(repoRoot, out, pkg, env, cwd) {
  execFileSync("go", ["build", "-buildvcs=false", "-o", out, pkg], {
    cwd: cwd || repoRoot,
    stdio: "inherit",
    env,
  });
}

function firstExisting(candidates) {
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) {
      return candidate;
    }
  }
  return undefined;
}

// Stages the typescript native platform package for one target beside
// the shim in tsDst. A local root install carries only the host
// platform package, so cross targets fetch the pinned version with
// `npm pack` (the same fallback scripts/build-binaries.mjs uses);
// that is what lets any host build every target. Returns false when
// neither source works.
function stagePlatformPkg(pkgName, repoRoot, tsDst) {
  const dest = path.join(tsDst, "node_modules", "@typescript", pkgName);
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  const local = path.join(repoRoot, "node_modules", "@typescript", pkgName);
  if (fs.existsSync(local)) {
    fs.cpSync(local, dest, { recursive: true });
    return true;
  }
  const tsVersion = JSON.parse(
    fs.readFileSync(path.join(repoRoot, "adapters", "ts", "package.json"), "utf8"),
  ).dependencies.typescript;
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "backbone-ts-pkg-"));
  try {
    execFileSync("npm", ["pack", `@typescript/${pkgName}@${tsVersion}`, "--pack-destination", tmp], {
      cwd: tmp,
      stdio: "inherit",
      shell: process.platform === "win32",
    });
    const tgz = fs.readdirSync(tmp).find((f) => f.endsWith(".tgz"));
    if (!tgz) {
      return false;
    }
    const out = path.join(tmp, "pkg");
    fs.mkdirSync(out, { recursive: true });
    execFileSync("tar", ["-xzf", path.join(tmp, tgz), "-C", out], { stdio: "inherit" });
    fs.cpSync(path.join(out, "package"), dest, { recursive: true });
    return true;
  } catch {
    return false;
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

// Stages the adapter sources the extension builds on the client.
// The layout mirrors the repository (adapters/ts beside a root
// node_modules carrying the compiler and @types/node) so the
// client's tsc invocation resolves types exactly like a repo build.
function stageSources(platform, arch, repoRoot, extRoot) {
  const srcRoot = path.join(extRoot, "sources", `${platform}-${arch}`);
  fs.rmSync(srcRoot, { recursive: true, force: true });
  fs.mkdirSync(srcRoot, { recursive: true });

  // Go adapter sources (exclude any local build cache).
  fs.cpSync(path.join(repoRoot, "adapters", "go"), path.join(srcRoot, "adapters", "go"), {
    recursive: true,
    filter: (src) => !src.split(path.sep).includes(".gocache"),
  });

  // TypeScript adapter sources. src/protocol.ts is regenerated into
  // the repo before staging (see the gen step in main), so the
  // staged sources compile fresh on the client.
  const tsSrc = path.join(repoRoot, "adapters", "ts");
  const tsDst = path.join(srcRoot, "adapters", "ts");
  fs.mkdirSync(tsDst, { recursive: true });
  fs.cpSync(path.join(tsSrc, "src"), path.join(tsDst, "src"), { recursive: true });
  fs.copyFileSync(path.join(tsSrc, "tsconfig.json"), path.join(tsDst, "tsconfig.json"));
  fs.copyFileSync(path.join(tsSrc, "package.json"), path.join(tsDst, "package.json"));

  const rcShim = path.join(tsSrc, "node_modules", "typescript");
  if (!fs.existsSync(rcShim)) {
    console.warn("adapters/ts/node_modules/typescript missing; running npm install in adapters/ts");
    try {
      execFileSync("npm", ["install"], {
        cwd: tsSrc,
        stdio: "inherit",
        shell: process.platform === "win32",
      });
    } catch {
      console.warn("npm install in adapters/ts failed; TS adapter sources staged without the typescript shim");
    }
  }
  if (fs.existsSync(rcShim)) {
    fs.cpSync(rcShim, path.join(tsDst, "node_modules", "typescript"), { recursive: true });
  } else {
    console.warn(`warning: ${rcShim} missing; staged TS adapter needs it at harvest time (run npm install in adapters/ts)`);
  }
  // The typescript shim resolves its native platform package at
  // harvest time; stage this target's package beside the shim.
  const platformPkgName = `typescript-${platform}-${arch}`;
  if (!stagePlatformPkg(platformPkgName, repoRoot, tsDst)) {
    console.warn(`warning: TS adapter on the client needs @typescript/${platformPkgName}; could not stage it (run npm install at the repo root, or check npm/network for the npm pack fallback)`);
  }

  // Dart adapter sources (pub get + compile happen on the client).
  const dartSrc = path.join(repoRoot, "adapters", "dart");
  const dartDst = path.join(srcRoot, "adapters", "dart");
  for (const name of ["bin", "lib"]) {
    fs.cpSync(path.join(dartSrc, name), path.join(dartDst, name), { recursive: true });
  }
  fs.copyFileSync(path.join(dartSrc, "pubspec.yaml"), path.join(dartDst, "pubspec.yaml"));
  const lock = path.join(dartSrc, "pubspec.lock");
  if (fs.existsSync(lock)) fs.copyFileSync(lock, path.join(dartDst, "pubspec.lock"));
  // Staged copies have no resolved package config; exclude them from
  // editor analysis so workspace-wide Dart analysis stays quiet. The
  // client copies this file into the assembled Dart payload.
  fs.writeFileSync(
    path.join(dartDst, "analysis_options.yaml"),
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

  // Compiler + types for the client-side TS build: the repository
  // build compiles adapters/ts with the root typescript (5.x), so
  // stage that compiler (the extension's own typescript is the same
  // major when the root install is missing).
  const compilerSrc = firstExisting([
    path.join(repoRoot, "node_modules", "typescript"),
    path.join(extRoot, "node_modules", "typescript"),
  ]);
  if (compilerSrc) {
    fs.cpSync(compilerSrc, path.join(srcRoot, "node_modules", "typescript"), { recursive: true });
  } else {
    console.warn("warning: no typescript compiler found (root or extension node_modules); the client-side TS build needs one (run npm install at the repo root)");
  }
  const typesSrc = firstExisting([
    path.join(repoRoot, "node_modules", "@types", "node"),
    path.join(extRoot, "node_modules", "@types", "node"),
  ]);
  if (typesSrc) {
    fs.cpSync(typesSrc, path.join(srcRoot, "node_modules", "@types", "node"), { recursive: true });
  } else {
    console.warn("warning: @types/node not found (root or extension node_modules); the client-side TS build needs it for tsconfig types:[\"node\"]");
  }
}

function buildOne(platform, arch) {
  const goos = GOOS[platform];
  const goarch = GOARCH[arch];
  if (!goos || !goarch) {
    throw new Error(`unsupported target ${platform}-${arch}`);
  }
  const exe = platform === "win32" ? ".exe" : "";
  const extRoot = path.join(__dirname, "..");
  const repoRoot = path.join(extRoot, "..", "..");
  const outDir = path.join(extRoot, "bin", `${platform}-${arch}`);
  // Drop stale payloads (old trees/ layout) from earlier
  // packaging so they never leak into the VSIX.
  fs.rmSync(outDir, { recursive: true, force: true });
  fs.mkdirSync(outDir, { recursive: true });
  const out = path.join(outDir, `backbone${exe}`);
  console.log(`building ${platform}-${arch} -> ${path.relative(repoRoot, out)}`);
  // Go requires GOTMPDIR to already exist; tests mkdir .gotmp, a fresh
  // checkout does not, so packaging creates it before go build.
  const goTmp = process.env.GOTMPDIR || path.join(repoRoot, ".gotmp");
  const goCache = process.env.GOCACHE || path.join(repoRoot, ".gotmp", ".gocache");
  fs.mkdirSync(goTmp, { recursive: true });
  fs.mkdirSync(goCache, { recursive: true });
  const env = {
    ...process.env,
    CGO_ENABLED: "0",
    GOOS: goos,
    GOARCH: goarch,
    GOTMPDIR: goTmp,
    GOCACHE: goCache,
  };
  goBuild(repoRoot, out, "./cmd/backbone", env);
  goBuild(
    repoRoot,
    path.join(outDir, `adapter-bridge${exe}`),
    "./cmd/adapter-bridge",
    env,
    path.join(repoRoot, "adapter-bridge"),
  );
  fs.mkdirSync(path.join(outDir, "adapters"), { recursive: true });
  stageSources(platform, arch, repoRoot, extRoot);
}

const repoRootMain = path.join(__dirname, "..", "..", "..");
// Regenerate adapter protocol types into the repo sources once, so
// the staged TS/Dart/Go sources carry fresh protocol types.
execFileSync("node", [path.join(repoRootMain, "scripts", "gen-adapter-protocol.mjs")], {
  cwd: repoRootMain,
  stdio: "inherit",
});

for (const [platform, arch] of targets()) {
  buildOne(platform, arch);
}
