// Builds a self-contained backbone tree for the HOST platform into
// an output directory, for use in CI (see action.yml):
//
//   <out>/
//     backbone[.exe], adapter-bridge[.exe]
//     adapters/go/backbone-adapter-go[.exe]
//     adapters/ts/{dist,node_modules,package.json}        (node payload)
//     adapters/dart/{backbone-adapter-dart[.exe],bin,lib,pubspec.*}
//
// Only the requested adapters are built. Usage:
//
//   node scripts/build-for-ci.mjs --out <dir> [--adapters auto|go,ts,dart]
//                                 [--workspace <consumer repo root>]
//
// --adapters auto (default) detects languages in the workspace:
// go.mod -> go, tsconfig.json/package.json -> ts, pubspec.yaml -> dart
// (searched to depth 3, skipping node_modules/.git). An explicit list
// overrides detection. Every adapter follows the same contract: build
// its payload under <out>/adapters/<lang>/ where adapter-bridge looks
// for it. To support a new language, add its routing entry to
// adapter-bridge, a builder case below, and a detection marker.
import { spawnSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const exe = process.platform === "win32" ? ".exe" : "";
const winShell = process.platform === "win32";
const SUPPORTED = ["go", "ts", "dart"];

function parseArgs(argv) {
  const out = { adapters: "auto", workspace: process.cwd(), outDir: "" };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--adapters") out.adapters = argv[++i] ?? "";
    else if (a === "--workspace") out.workspace = argv[++i] ?? out.workspace;
    else if (a === "--out") out.outDir = argv[++i] ?? "";
    else throw new Error(`unknown argument ${a}`);
  }
  if (!out.outDir) throw new Error("--out <dir> is required");
  out.workspace = resolve(out.workspace);
  out.outDir = resolve(out.outDir);
  return out;
}

function run(cmd, args, opts = {}) {
  const res = spawnSync(cmd, args, { stdio: "inherit", ...opts });
  if (res.error) throw res.error;
  if (res.status !== 0) throw new Error(`${cmd} ${args.join(" ")} exited ${res.status}`);
  return res;
}

function goBuild(cwd, out, pkg) {
  run("go", ["build", "-buildvcs=false", "-o", out, pkg], {
    cwd: join(root, cwd),
    env: { ...process.env, CGO_ENABLED: "0" },
  });
}

// detectAdapters walks the workspace (depth <= 3) for language markers.
function detectAdapters(workspace) {
  const found = new Set();
  const skip = new Set(["node_modules", ".git", ".backbone", "bin", "dist", "build", ".dart_tool"]);
  const walk = (dir, depth) => {
    let entries;
    try {
      entries = readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of entries) {
      if (e.isDirectory()) {
        if (depth < 3 && !skip.has(e.name)) walk(join(dir, e.name), depth + 1);
        continue;
      }
      if (e.name === "go.mod") found.add("go");
      else if (e.name === "tsconfig.json" || e.name === "package.json") found.add("ts");
      else if (e.name === "pubspec.yaml") found.add("dart");
    }
  };
  walk(workspace, 0);
  return SUPPORTED.filter((l) => found.has(l));
}

function resolveAdapters(spec, workspace) {
  if (spec === "auto" || spec === "") return detectAdapters(workspace);
  const list = spec.split(/[\s,]+/).filter(Boolean);
  for (const l of list) {
    if (!SUPPORTED.includes(l)) {
      throw new Error(
        `unknown adapter ${l} (supported: ${SUPPORTED.join(", ")}); ` +
          `add its bridge route and a builder case in scripts/build-for-ci.mjs`,
      );
    }
  }
  return SUPPORTED.filter((l) => list.includes(l));
}

function hostTsPkg() {
  const os = { win32: "win32", linux: "linux", darwin: "darwin" }[process.platform];
  const arch = { x64: "x64", arm64: "arm64" }[process.arch];
  return os && arch ? `typescript-${os}-${arch}` : "";
}

function buildTsAdapter(outDir) {
  const tsDir = join(root, "adapters", "ts");
  const cli = join(tsDir, "dist", "cli.js");
  if (!existsSync(cli) || !existsSync(join(tsDir, "node_modules", "typescript"))) {
    // Root install lays out the npm workspaces (adapters/ts is one);
    // the workspace build runs the protocol generation and tsc.
    run("npm", ["ci"], { cwd: root, shell: winShell });
    run("npm", ["run", "build", "--workspace=backbone-adapter-ts"], { cwd: root, shell: winShell });
  }
  if (!existsSync(cli)) throw new Error("adapters/ts/dist/cli.js missing after workspace build");
  const tsOut = join(outDir, "adapters", "ts");
  mkdirSync(tsOut, { recursive: true });
  cpSync(join(tsDir, "dist"), join(tsOut, "dist"), { recursive: true });
  cpSync(join(tsDir, "node_modules"), join(tsOut, "node_modules"), { recursive: true });
  cpSync(join(tsDir, "package.json"), join(tsOut, "package.json"));
  // The typescript shim spawns its native platform package from
  // node_modules/@typescript/<pkg>; ensure the host package is beside
  // it (root workspace install may hoist it outside adapters/ts).
  const pkg = hostTsPkg();
  const dest = join(tsOut, "node_modules", "@typescript", pkg);
  if (pkg && !existsSync(dest)) {
    const local = join(root, "node_modules", "@typescript", pkg);
    if (existsSync(local)) {
      mkdirSync(join(tsOut, "node_modules", "@typescript"), { recursive: true });
      cpSync(local, dest, { recursive: true });
    }
  }
  const describe = spawnSync(process.execPath, [join(tsOut, "dist", "cli.js"), "--describe"], {
    encoding: "utf8",
  });
  if (describe.status !== 0) throw new Error("staged TS adapter --describe failed");
  const d = JSON.parse(describe.stdout);
  if (d.protocol !== 2 || d.language !== "ts") throw new Error("staged TS adapter describe mismatch");
}

function buildDartAdapter(outDir) {
  const dartSrc = join(root, "adapters", "dart");
  const dartOut = join(outDir, "adapters", "dart");
  mkdirSync(dartOut, { recursive: true });
  run("dart", ["pub", "get"], { cwd: dartSrc, shell: winShell, stdio: "ignore" });
  const binary = join(dartOut, `backbone-adapter-dart${exe}`);
  run("dart", ["compile", "exe", "bin/backbone_adapter_dart.dart", "-o", binary], {
    cwd: dartSrc,
    shell: winShell,
  });
  // Sources ride along as the bridge fallback payload.
  cpSync(join(dartSrc, "bin"), join(dartOut, "bin"), { recursive: true });
  cpSync(join(dartSrc, "lib"), join(dartOut, "lib"), { recursive: true });
  cpSync(join(dartSrc, "pubspec.yaml"), join(dartOut, "pubspec.yaml"));
  if (existsSync(join(dartSrc, "pubspec.lock"))) {
    cpSync(join(dartSrc, "pubspec.lock"), join(dartOut, "pubspec.lock"));
  }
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
  const describe = spawnSync(binary, ["--describe"], { encoding: "utf8" });
  if (describe.status !== 0) throw new Error(`compiled Dart adapter --describe failed: ${describe.stderr}`);
  const d = JSON.parse(describe.stdout);
  if (d.adapter !== "backbone-adapter-dart" || d.language !== "dart") {
    throw new Error("compiled Dart adapter describe mismatch");
  }
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const adapters = resolveAdapters(args.adapters, args.workspace);
  console.log(`backbone CI build: adapters=[${adapters.join(", ") || "none"}] out=${args.outDir}`);

  rmSync(args.outDir, { recursive: true, force: true });
  mkdirSync(join(args.outDir, "adapters"), { recursive: true });

  goBuild(".", join(args.outDir, `backbone${exe}`), "./cmd/backbone");
  goBuild("adapter-bridge", join(args.outDir, `adapter-bridge${exe}`), "./cmd/adapter-bridge");

  for (const lang of adapters) {
    const langOut = join(args.outDir, "adapters", lang);
    mkdirSync(langOut, { recursive: true });
    if (lang === "go") {
      goBuild("adapters/go", join(langOut, `backbone-adapter-go${exe}`), "./cmd/backbone-adapter-go");
    } else if (lang === "ts") {
      buildTsAdapter(args.outDir);
    } else if (lang === "dart") {
      buildDartAdapter(args.outDir);
    }
    console.log(`  built ${lang} adapter`);
  }

  // Sanity: the kernel binary runs and reports its version line.
  const probe = spawnSync(join(args.outDir, `backbone${exe}`), ["--help"], { encoding: "utf8" });
  if (probe.status !== 0 || !/backbone/.test(probe.stdout + probe.stderr)) {
    throw new Error("built backbone binary did not respond to --help");
  }
  console.log(`done: ${args.outDir} (workspace ${args.workspace}, ${statSync(args.outDir).isDirectory() ? "ok" : "?"})`);
}

main();
