import { spawn } from "child_process";
import * as crypto from "crypto";
import * as fs from "fs";
import * as path from "path";
import { withBuildLock } from "./buildLock";
import { storageServerPath } from "./serverPath";

/**
 * On-client adapter builds. The packaged VSIX ships only the kernel
 * and bridge binaries plus adapter sources (staged by
 * scripts/build-server.js); on first activation this module assembles
 * a server tree in global storage and builds each needed adapter
 * payload there, lazily per language present in the workspace:
 *
 *   <storage>/backbone/
 *     backbone-server[.exe]     copied from the bundled server
 *     adapter-bridge[.exe]       copied from the bundled bridge
 *     adapters/go/   backbone-adapter-go[.exe] (go build)
 *     adapters/ts/   dist/ + node_modules (tsc build)
 *     adapters/dart/ compiled exe (dart compile) + sources
 *     .backbone-built.json         build marker (cache / retry state)
 *
 * The bridge binary sits beside the kernel and routes to the sibling
 * adapters/ payloads, exactly like the release-tree layout. Successful
 * builds are cached in the marker; failures are remembered with a
 * descriptive error and rebuilt only on retry (or when the resolved
 * toolchain path changes). The marker also records a hash of each
 * adapter's bundled sources, so an update or reinstall at the same
 * version rebuilds the adapters whose sources changed instead of
 * reusing stale payloads; the kernel and bridge refresh by content
 * comparison on every activation. A missing toolchain is reported,
 * never fatal to the other languages.
 */

export type AdapterLang = "go" | "ts" | "dart";

export const ADAPTER_LANGS: AdapterLang[] = ["go", "ts", "dart"];

export type AdapterBuildStatus =
  | "built"
  | "cached"
  | "failed"
  | "no-toolchain"
  | "not-needed";

export interface AdapterBuildResult {
  lang: AdapterLang;
  status: AdapterBuildStatus;
  /** Resolved toolchain executable used (or attempted via settings). */
  toolchain?: string;
  /** Assembled payload produced by the build. */
  payloadPath?: string;
  /** Descriptive failure (failed builds and no-toolchain). */
  error?: string;
  /** Non-fatal degradation (e.g. dart compile fell back to sources). */
  warning?: string;
  /** Hash of the bundled adapter sources this result was built from. */
  sourceHash?: string;
}

export interface ProcessResult {
  code: number;
  stdout: string;
  stderr: string;
}

export type ProcessRunner = (
  exe: string,
  args: string[],
  opts: { cwd?: string; env?: NodeJS.ProcessEnv }
) => Promise<ProcessResult>;

export interface EnsureServerTreeOptions {
  extensionPath: string;
  /** Extension global storage directory. */
  storagePath: string;
  version: string;
  platform: string;
  arch: string;
  needed: Record<AdapterLang, boolean>;
  /** Resolved toolchains keyed by adapter language (ts uses the node executable). */
  toolchains: Partial<Record<AdapterLang, string>>;
  /** Rebuild every needed adapter. */
  forceAll?: boolean;
  /** Rebuild only this adapter (others keep their cached state). */
  forceLang?: AdapterLang;
  log?: (message: string) => void;
  /** Called as each adapter reaches a terminal state (status UI). */
  onResult?: (result: AdapterBuildResult) => void;
  /** Injectable process runner (tests). */
  runner?: ProcessRunner;
}

interface MarkerEntry {
  status: "built" | "failed" | "no-toolchain";
  toolchain?: string;
  payloadPath?: string;
  error?: string;
  warning?: string;
  /** Hash of the bundled sources the payload was built from. */
  sourceHash?: string;
}

interface BuildMarker {
  version: string;
  platform: string;
  arch: string;
  results: Partial<Record<AdapterLang, MarkerEntry>>;
}

const LABELS: Record<AdapterLang, string> = {
  go: "Go",
  ts: "TypeScript (Node.js)",
  dart: "Dart",
};

const SETTING_KEYS: Record<AdapterLang, string> = {
  go: "backbone.toolchain.go",
  ts: "backbone.toolchain.node",
  dart: "backbone.toolchain.dart",
};

function quoteToken(token: string): string {
  if (/[\s"]/.test(token)) {
    return '"' + token.replace(/"/g, '\\"') + '"';
  }
  return token;
}

/** Default runner: direct spawn, with a shell only for .bat/.cmd shims on Windows. */
const defaultRunner: ProcessRunner = (exe, args, opts) =>
  new Promise<ProcessResult>((resolve, reject) => {
    const useShell = /\.(bat|cmd)$/i.test(exe);
    const child = useShell
      ? spawn([exe, ...args].map(quoteToken).join(" "), {
          cwd: opts.cwd,
          env: opts.env,
          shell: true,
        })
      : spawn(exe, args, { cwd: opts.cwd, env: opts.env });
    let stdout = "";
    let stderr = "";
    const cap = (chunk: Buffer, current: string) => {
      const next = current + chunk.toString("utf8");
      return next.length > 65536 ? next.slice(-65536) : next;
    };
    child.stdout?.on("data", (c: Buffer) => {
      stdout = cap(c, stdout);
    });
    child.stderr?.on("data", (c: Buffer) => {
      stderr = cap(c, stderr);
    });
    child.on("error", reject);
    child.on("close", (code) => resolve({ code: code ?? -1, stdout, stderr }));
  });

function tail(text: string, maxLines = 12): string {
  const lines = text
    .split(/\r?\n/)
    .filter((l) => l.trim() !== "");
  return lines.slice(-maxLines).join("\n");
}

function failureError(what: string, exe: string, res: ProcessResult): string {
  const detail = tail(res.stderr || res.stdout);
  const head = `${what} failed (${exe} exited ${res.code})`;
  return detail === "" ? head : `${head}:\n${detail}`;
}

function collectSourceFiles(root: string, out: string[]): void {
  let entries: fs.Dirent[];
  try {
    entries = fs.readdirSync(root, { withFileTypes: true });
  } catch {
    return;
  }
  entries.sort((a, b) => a.name.localeCompare(b.name));
  for (const e of entries) {
    if (e.name === ".gocache") {
      continue;
    }
    const p = path.join(root, e.name);
    if (e.isDirectory()) {
      collectSourceFiles(p, out);
    } else if (e.isFile()) {
      out.push(p);
    }
  }
}

// adapterSourceHash hashes the bundled source files that feed one
// adapter's on-client build. The marker records it per language,
// so an extension update or reinstall at the same version — where
// the version-keyed marker alone would reuse stale payloads —
// rebuilds exactly the adapters whose sources changed. A marker
// written before source hashing has no hash and never matches, so
// those payloads rebuild once and record it.
function adapterSourceHash(sourcesDir: string, lang: AdapterLang): string {
  const files: string[] = [];
  const walk = (rel: string): void =>
    collectSourceFiles(path.join(sourcesDir, rel), files);
  const one = (rel: string): void => {
    const p = path.join(sourcesDir, rel);
    if (fs.existsSync(p)) {
      files.push(p);
    }
  };
  if (lang === "go") {
    walk(path.join("adapters", "go"));
  } else if (lang === "ts") {
    walk(path.join("adapters", "ts", "src"));
    one(path.join("adapters", "ts", "tsconfig.json"));
    one(path.join("adapters", "ts", "package.json"));
    one(path.join("adapters", "ts", "node_modules", "typescript", "package.json"));
    one(path.join("node_modules", "typescript", "package.json"));
  } else {
    walk(path.join("adapters", "dart", "bin"));
    walk(path.join("adapters", "dart", "lib"));
    one(path.join("adapters", "dart", "pubspec.yaml"));
    one(path.join("adapters", "dart", "pubspec.lock"));
  }
  files.sort();
  const h = crypto.createHash("sha256");
  for (const f of files) {
    h.update(path.relative(sourcesDir, f).split(path.sep).join("/"));
    h.update("\0");
    try {
      h.update(fs.readFileSync(f));
    } catch {
      // Vanished mid-walk: the path alone still perturbs the hash.
    }
    h.update("\0");
  }
  return h.digest("hex");
}

// sameFileBytes compares by size, then SHA-256.
function sameFileBytes(a: string, b: string): boolean {
  try {
    if (fs.statSync(a).size !== fs.statSync(b).size) {
      return false;
    }
    const ha = crypto.createHash("sha256").update(fs.readFileSync(a)).digest("hex");
    const hb = crypto.createHash("sha256").update(fs.readFileSync(b)).digest("hex");
    return ha === hb;
  } catch {
    return false;
  }
}

type RefreshOutcome = "current" | "copied" | "failed";

// refreshBundledBinary copies src over dest when dest is missing
// or its contents differ. A failed copy (typically a running
// server locking the destination on Windows) logs a warning and
// reports "failed" so the caller can fall back to another path
// instead of launching the stale copy.
function refreshBundledBinary(
  src: string,
  dest: string,
  label: string,
  log: (message: string) => void
): RefreshOutcome {
  if (fs.existsSync(dest) && sameFileBytes(src, dest)) {
    return "current";
  }
  try {
    fs.copyFileSync(src, dest);
    return "copied";
  } catch (err) {
    log(
      `warning: could not refresh the bundled ${label} at ${dest} ` +
        `(${err instanceof Error ? err.message : String(err)}); ` +
        `a running Backbone server may hold it`
    );
    return "failed";
  }
}

function chmodExecutable(p: string, platform: string): void {
  if (platform === "win32") {
    return;
  }
  try {
    fs.chmodSync(p, 0o755);
  } catch {
    // best effort; copy mode usually carried the bit already
  }
}

function readMarker(markerPath: string): BuildMarker | undefined {
  try {
    const parsed = JSON.parse(fs.readFileSync(markerPath, "utf8")) as BuildMarker;
    if (parsed && typeof parsed === "object" && parsed.results) {
      return parsed;
    }
  } catch {
    // missing or corrupt marker: treat as never built
  }
  return undefined;
}

/**
 * Assembles (or reuses) the on-client server tree and returns the
 * kernel path plus one result per adapter language. Throws only when
 * the bundled kernel/bridge binaries or the packaged sources are
 * missing (a broken extension install); per-adapter failures are
 * reported in the results. Windows sharing the storage build one at a
 * time.
 */
export async function ensureServerTree(
  opts: EnsureServerTreeOptions
): Promise<{ serverPath: string; results: AdapterBuildResult[] }> {
  return withBuildLock(opts.storagePath, () => assemble(opts), opts.log);
}

async function assemble(
  opts: EnsureServerTreeOptions
): Promise<{ serverPath: string; results: AdapterBuildResult[] }> {
  const { platform, arch, version } = opts;
  const ext = platform === "win32" ? ".exe" : "";
  const runner = opts.runner ?? defaultRunner;
  const log = (m: string) => opts.log?.(m);

  const serverDirName = "backbone";
  const serverRoot = path.join(opts.storagePath, serverDirName);
  const kernelDest = storageServerPath(opts.storagePath, platform);
  const bridgeDest = path.join(serverRoot, `adapter-bridge${ext}`);
  const markerPath = path.join(serverRoot, ".backbone-built.json");
  const buildRoot = path.join(opts.storagePath, "build");
  const sourcesDir = path.join(
    opts.extensionPath,
    "sources",
    `${platform}-${arch}`
  );
  const bundledDir = path.join(
    opts.extensionPath,
    "bin",
    `${platform}-${arch}`
  );

  fs.mkdirSync(opts.storagePath, { recursive: true });
  // Drop legacy versioned trees (backbone-<version>/, build-<version>/)
  // from older extension builds; the plain backbone/ and build/ dirs
  // are reused in place and rebuilt when the marker version changes.
  try {
    for (const name of fs.readdirSync(opts.storagePath)) {
      if (name.startsWith("backbone-") || name.startsWith("build-")) {
        fs.rmSync(path.join(opts.storagePath, name), { recursive: true, force: true });
      }
    }
  } catch {
    // stale cleanup is best effort
  }

  const rawMarker = readMarker(markerPath);
  const prev =
    rawMarker &&
    rawMarker.version === version &&
    rawMarker.platform === platform &&
    rawMarker.arch === arch
      ? rawMarker
      : undefined;

  // Base assembly: kernel + bridge beside each other, trees/ sibling.
  // The storage copies refresh whenever the bundled binaries'
  // contents change — an extension update at the same version (the
  // marker below keys on version) must not keep launching the
  // previously assembled kernel. A copy that fails because a
  // server from another window is running the destination keeps
  // the stale binary for this activation and logs a warning.
  const kernelSrc = path.join(bundledDir, `backbone-server${ext}`);
  const bridgeSrc = path.join(bundledDir, `adapter-bridge${ext}`);
  if (!fs.existsSync(kernelSrc) || !fs.existsSync(bridgeSrc)) {
    throw new Error(
      `bundled server binaries not found under ${bundledDir} ` +
        `(expected backbone-server${ext} and adapter-bridge${ext}); the extension install is incomplete`
    );
  }
  fs.mkdirSync(serverRoot, { recursive: true });
  fs.mkdirSync(path.join(serverRoot, "adapters"), { recursive: true });
  const kernelOutcome = refreshBundledBinary(kernelSrc, kernelDest, "kernel", log);
  const bridgeOutcome = refreshBundledBinary(bridgeSrc, bridgeDest, "bridge", log);
  if (kernelOutcome === "copied") {
    chmodExecutable(kernelDest, platform);
  }
  if (bridgeOutcome === "copied") {
    chmodExecutable(bridgeDest, platform);
  }
  if (kernelOutcome === "copied" || bridgeOutcome === "copied") {
    log(`assembled kernel + bridge in ${serverRoot}`);
  }
  // When the storage kernel cannot be replaced (a server in
  // another window is running it), launch a sibling fallback copy
  // instead: it sits beside the storage bridge, which routes to
  // the storage adapter payloads, so the update takes effect in
  // this window without waiting for every window to reload. The
  // primary name refreshes again on a later activation.
  let launchKernelPath = kernelDest;
  if (kernelOutcome === "failed") {
    const nextPath = path.join(serverRoot, `backbone-server-next${ext}`);
    if (refreshBundledBinary(kernelSrc, nextPath, "kernel (next)", log) !== "failed") {
      chmodExecutable(nextPath, platform);
      launchKernelPath = nextPath;
      log(
        `warning: launching ${path.basename(nextPath)} because ${path.basename(kernelDest)} ` +
          `could not be refreshed; close other windows or reload to consolidate`
      );
    }
  }

  const payloadDirFor = (lang: AdapterLang) =>
    path.join(serverRoot, "adapters", lang);

  const payloadExists = (lang: AdapterLang): boolean => {
    const dir = payloadDirFor(lang);
    if (lang === "go") {
      return fs.existsSync(path.join(dir, `backbone-adapter-go${ext}`));
    }
    if (lang === "ts") {
      return fs.existsSync(path.join(dir, "dist", "cli.js"));
    }
    return fs.existsSync(path.join(dir, "bin", "backbone_adapter_dart.dart"));
  };

  let buildRootStaged = false;
  const ensureBuildRoot = (): void => {
    if (buildRootStaged) {
      return;
    }
    if (!fs.existsSync(sourcesDir)) {
      throw new Error(
        `packaged adapter sources not found at ${sourcesDir}; the extension install is incomplete`
      );
    }
    fs.rmSync(buildRoot, { recursive: true, force: true });
    fs.cpSync(sourcesDir, buildRoot, { recursive: true });
    buildRootStaged = true;
    log(`staged adapter sources in ${buildRoot}`);
  };

  const runChecked = async (
    what: string,
    exe: string,
    args: string[],
    runOpts: { cwd?: string; env?: NodeJS.ProcessEnv }
  ): Promise<ProcessResult> => {
    log(`$ ${exe} ${args.join(" ")}`);
    const res = await runner(exe, args, runOpts);
    if (res.code !== 0) {
      throw new Error(failureError(what, exe, res));
    }
    return res;
  };

  const buildGo = async (toolchain: string): Promise<AdapterBuildResult> => {
    ensureBuildRoot();
    const dir = payloadDirFor("go");
    const exePath = path.join(dir, `backbone-adapter-go${ext}`);
    fs.rmSync(dir, { recursive: true, force: true });
    fs.mkdirSync(dir, { recursive: true });
    const env: NodeJS.ProcessEnv = { ...process.env, CGO_ENABLED: "0" };
    delete env.GOOS;
    delete env.GOARCH;
    await runChecked("go build (Go adapter)", toolchain, [
      "build",
      "-buildvcs=false",
      "-o",
      exePath,
      "./cmd/backbone-adapter-go",
    ], { cwd: path.join(buildRoot, "adapters", "go"), env });
    chmodExecutable(exePath, platform);
    return { lang: "go", status: "built", toolchain, payloadPath: exePath };
  };

  const buildTs = async (toolchain: string): Promise<AdapterBuildResult> => {
    ensureBuildRoot();
    const dir = payloadDirFor("ts");
    fs.rmSync(dir, { recursive: true, force: true });
    fs.mkdirSync(dir, { recursive: true });
    const tsc = path.join(buildRoot, "node_modules", "typescript", "bin", "tsc");
    await runChecked("tsc (TypeScript adapter)", toolchain, [
      tsc,
      "-p",
      path.join(buildRoot, "adapters", "ts", "tsconfig.json"),
      "--outDir",
      path.join(dir, "dist"),
    ], { cwd: buildRoot });
    fs.cpSync(
      path.join(buildRoot, "adapters", "ts", "node_modules"),
      path.join(dir, "node_modules"),
      { recursive: true }
    );
    fs.copyFileSync(
      path.join(buildRoot, "adapters", "ts", "package.json"),
      path.join(dir, "package.json")
    );
    return {
      lang: "ts",
      status: "built",
      toolchain,
      payloadPath: path.join(dir, "dist", "cli.js"),
    };
  };

  const buildDart = async (toolchain: string): Promise<AdapterBuildResult> => {
    ensureBuildRoot();
    const dir = payloadDirFor("dart");
    fs.rmSync(dir, { recursive: true, force: true });
    const src = path.join(buildRoot, "adapters", "dart");
    for (const name of ["bin", "lib"]) {
      fs.cpSync(path.join(src, name), path.join(dir, name), { recursive: true });
    }
    fs.copyFileSync(path.join(src, "pubspec.yaml"), path.join(dir, "pubspec.yaml"));
    const lock = path.join(src, "pubspec.lock");
    if (fs.existsSync(lock)) {
      fs.copyFileSync(lock, path.join(dir, "pubspec.lock"));
    }
    // Staged sources carry a generated analysis_options.yaml that
    // excludes the payload from editor analysis (no resolved package
    // config in staged copies); carry it into the assembled payload.
    const analysisOptions = path.join(src, "analysis_options.yaml");
    if (fs.existsSync(analysisOptions)) {
      fs.copyFileSync(analysisOptions, path.join(dir, "analysis_options.yaml"));
    }
    await runChecked("dart pub get (Dart adapter)", toolchain, ["pub", "get"], {
      cwd: dir,
    });
    let warning: string | undefined;
    const exeName = `backbone-adapter-dart${ext}`;
    log(`$ ${toolchain} compile exe bin/backbone_adapter_dart.dart -o ${exeName}`);
    const compile = await runner(
      toolchain,
      ["compile", "exe", "bin/backbone_adapter_dart.dart", "-o", exeName],
      { cwd: dir }
    );
    if (compile.code !== 0) {
      warning =
        `dart compile exe failed; the Dart adapter will run from sources ` +
        `and needs dart on PATH at harvest time:\n${failureError("dart compile exe (Dart adapter)", toolchain, compile)}`;
      log(`warning: ${warning}`);
    } else {
      chmodExecutable(path.join(dir, exeName), platform);
    }
    return {
      lang: "dart",
      status: "built",
      toolchain,
      payloadPath: path.join(dir, exeName),
      warning,
    };
  };

  const builders: Record<AdapterLang, (tc: string) => Promise<AdapterBuildResult>> = {
    go: buildGo,
    ts: buildTs,
    dart: buildDart,
  };

  const results: AdapterBuildResult[] = [];
  const markerResults: Partial<Record<AdapterLang, MarkerEntry>> = {};

  const record = (r: AdapterBuildResult): void => {
    results.push(r);
    const prevEntry = prev?.results[r.lang];
    if (r.status === "built" || r.status === "cached") {
      // Carry over any previous warning for cached entries.
      markerResults[r.lang] = {
        status: "built",
        toolchain: r.toolchain ?? prevEntry?.toolchain,
        payloadPath: r.payloadPath ?? prevEntry?.payloadPath,
        warning: r.warning ?? prevEntry?.warning,
        sourceHash: r.sourceHash ?? prevEntry?.sourceHash,
      };
    } else if (r.status === "failed") {
      markerResults[r.lang] = {
        status: "failed",
        toolchain: r.toolchain,
        error: r.error,
        sourceHash: r.sourceHash ?? prevEntry?.sourceHash,
      };
    } else if (r.status === "no-toolchain") {
      markerResults[r.lang] = { status: "no-toolchain", error: r.error };
    }
    const detail =
      r.status === "built" || r.status === "cached"
        ? `built with ${r.toolchain ?? "?"} -> ${r.payloadPath ?? "?"}`
        : r.error ?? r.status;
    log(`[${r.lang}] ${r.status}: ${detail}`);
    opts.onResult?.(r);
  };

  for (const lang of ADAPTER_LANGS) {
    if (!opts.needed[lang]) {
      const kept = prev?.results[lang];
      if (kept) {
        markerResults[lang] = kept;
      }
      record({ lang, status: "not-needed" });
      continue;
    }
    const toolchain = opts.toolchains[lang];
    const prevEntry = prev?.results[lang];
    const forced =
      opts.forceAll === true || opts.forceLang === lang;
    const sourceHash = adapterSourceHash(sourcesDir, lang);
    const sourcesUnchanged = prevEntry?.sourceHash === sourceHash;

    if (
      !forced &&
      prevEntry?.status === "built" &&
      toolchain !== undefined &&
      toolchain === prevEntry.toolchain &&
      sourcesUnchanged &&
      payloadExists(lang)
    ) {
      record({
        lang,
        status: "cached",
        toolchain: prevEntry.toolchain,
        payloadPath: prevEntry.payloadPath,
        warning: prevEntry.warning,
        sourceHash,
      });
      continue;
    }

    // Remembered failures stay failed until an explicit retry, a
    // changed toolchain path, or changed bundled sources, so
    // activation does not re-run a broken build (and re-prompt) on
    // every window open, while an update still gets its retry.
    if (
      !forced &&
      prevEntry &&
      prevEntry.status !== "built" &&
      toolchain !== undefined &&
      toolchain === prevEntry.toolchain &&
      sourcesUnchanged
    ) {
      record({
        lang,
        status: prevEntry.status === "no-toolchain" ? "no-toolchain" : "failed",
        toolchain: prevEntry.toolchain,
        error: prevEntry.error,
        warning: "Kept from the previous build; use Retry to rebuild.",
        sourceHash,
      });
      continue;
    }

    if (toolchain === undefined) {
      record({
        lang,
        status: "no-toolchain",
        error:
          `${LABELS[lang]} toolchain not found. Install it, put it on PATH, ` +
          `or set ${SETTING_KEYS[lang]} to its executable (the Backbone Adapters ` +
          `view and the Retry action can fix this).`,
      });
      continue;
    }

    try {
      const built = await builders[lang](toolchain);
      built.sourceHash = sourceHash;
      record(built);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      record({
        lang,
        status: "failed",
        toolchain,
        payloadPath: payloadDirFor(lang),
        sourceHash,
        error:
          `${LABELS[lang]} adapter build failed. ` +
          `See the Backbone Adapters output for the full log; ` +
          `use Retry in the Backbone Adapters view to try again.\n${message}`,
      });
    }
  }

  const marker: BuildMarker = {
    version,
    platform,
    arch,
    results: markerResults,
  };
  fs.mkdirSync(serverRoot, { recursive: true });
  fs.writeFileSync(markerPath, JSON.stringify(marker, null, 2) + "\n", "utf8");

  return { serverPath: launchKernelPath, results };
}
