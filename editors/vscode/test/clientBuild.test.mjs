import { test } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { ensureServerTree } = require("../out/clientBuild.js");

const PLATFORM = process.platform;
const ARCH = process.arch;
const EXT = PLATFORM === "win32" ? ".exe" : "";
const TARGET = `${PLATFORM}-${ARCH}`;
const VERSION = "0.0.2";

function writeTree(root, files) {
  for (const [rel, content] of Object.entries(files)) {
    const p = path.join(root, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, content);
  }
}

// Minimal fake extension install: bundled kernel+bridge beside the
// (empty) adapters layout, plus packaged sources mirroring the repo.
function fakeExtension(t) {
  const extRoot = fs.mkdtempSync(path.join(os.tmpdir(), "bb-ext-"));
  const storage = fs.mkdtempSync(path.join(os.tmpdir(), "bb-storage-"));
  t.after(() => {
    fs.rmSync(extRoot, { recursive: true, force: true });
    fs.rmSync(storage, { recursive: true, force: true });
  });
  writeTree(extRoot, {
    [`bin/${TARGET}/backbone-server${EXT}`]: "kernel",
    [`bin/${TARGET}/adapter-bridge${EXT}`]: "bridge",
    [`sources/${TARGET}/adapters/go/go.mod`]: "module fake\n",
    [`sources/${TARGET}/adapters/go/cmd/backbone-adapter-go/main.go`]:
      "package main\n",
    [`sources/${TARGET}/adapters/ts/src/cli.ts`]: "export {};\n",
    [`sources/${TARGET}/adapters/ts/tsconfig.json`]: "{}\n",
    [`sources/${TARGET}/adapters/ts/package.json`]: "{}\n",
    [`sources/${TARGET}/adapters/ts/node_modules/typescript/package.json`]:
      "{}\n",
    [`sources/${TARGET}/adapters/dart/bin/backbone_adapter_dart.dart`]:
      "void main() {}\n",
    [`sources/${TARGET}/adapters/dart/lib/harvest.dart`]: "// harvest\n",
    [`sources/${TARGET}/adapters/dart/pubspec.yaml`]: "name: fake\n",
    [`sources/${TARGET}/node_modules/typescript/bin/tsc`]: "// tsc\n",
  });
  return { extRoot, storage };
}

// Fake toolchain runner: records calls and materializes the outputs
// the real builds would produce.
function fakeRunner(state) {
  const calls = [];
  const runner = async (exe, args, opts = {}) => {
    calls.push({ exe, args, cwd: opts.cwd });
    if (exe === "fake-go" && state.failGo) {
      return { code: 1, stdout: "", stderr: "boom-go\nsecond line\n" };
    }
    if (args[0] === "build") {
      const out = args[args.indexOf("-o") + 1];
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, "fake go adapter");
      return { code: 0, stdout: "", stderr: "" };
    }
    if (String(args[0]).includes(`${path.sep}typescript${path.sep}bin${path.sep}tsc`)) {
      const outDir = args[args.indexOf("--outDir") + 1];
      fs.mkdirSync(outDir, { recursive: true });
      fs.writeFileSync(path.join(outDir, "cli.js"), "// cli\n");
      return { code: 0, stdout: "", stderr: "" };
    }
    if (args[0] === "pub" && args[1] === "get") {
      return { code: 0, stdout: "", stderr: "" };
    }
    if (args[0] === "compile" && args[1] === "exe") {
      const out = args[args.indexOf("-o") + 1];
      fs.writeFileSync(path.join(opts.cwd, out), "fake dart adapter");
      return { code: 0, stdout: "", stderr: "" };
    }
    return { code: 0, stdout: "", stderr: "" };
  };
  return { runner, calls };
}

function baseOpts(extRoot, storage, runner, extra = {}) {
  return {
    extensionPath: extRoot,
    storagePath: storage,
    version: VERSION,
    platform: PLATFORM,
    arch: ARCH,
    needed: { go: true, ts: true, dart: true },
    toolchains: { go: "fake-go", ts: "fake-node", dart: "fake-dart" },
    runner,
    ...extra,
  };
}

const byLang = (results) => Object.fromEntries(results.map((r) => [r.lang, r]));

test("builds all needed adapters beside the kernel, bridge not under adapters/", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner } = fakeRunner(state);
  const { serverPath, results } = await ensureServerTree(
    baseOpts(extRoot, storage, runner)
  );
  const serverRoot = path.join(storage, "backbone");
  assert.equal(serverPath, path.join(serverRoot, `backbone-server${EXT}`));
  assert.ok(fs.existsSync(serverPath), "kernel copied");
  assert.ok(
    fs.existsSync(path.join(serverRoot, `adapter-bridge${EXT}`)),
    "bridge beside kernel"
  );
  assert.ok(
    !fs.existsSync(path.join(serverRoot, "trees")),
    "no trees/ folder in the assembled tree"
  );
  assert.ok(
    !fs.existsSync(path.join(serverRoot, "adapters", `adapter-bridge${EXT}`)),
    "bridge not staged inside adapters/"
  );
  assert.ok(
    fs.existsSync(
      path.join(serverRoot, "adapters", "go", `backbone-adapter-go${EXT}`)
    ),
    "go payload"
  );
  assert.ok(
    fs.existsSync(
      path.join(serverRoot, "adapters", "ts", "dist", "cli.js")
    ),
    "ts payload dist"
  );
  assert.ok(
    fs.existsSync(
      path.join(serverRoot, "adapters", "ts", "node_modules", "typescript", "package.json")
    ),
    "ts payload node_modules"
  );
  assert.ok(
    fs.existsSync(
      path.join(serverRoot, "adapters", "dart", `backbone-adapter-dart${EXT}`)
    ),
    "dart payload exe"
  );
  const r = byLang(results);
  assert.equal(r.go.status, "built");
  assert.equal(r.ts.status, "built");
  assert.equal(r.dart.status, "built");
  assert.ok(fs.existsSync(path.join(serverRoot, ".backbone-built.json")));
});

test("updated bundled kernel/bridge refresh the storage copies (same version)", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner } = fakeRunner(state);
  await ensureServerTree(baseOpts(extRoot, storage, runner));
  const serverRoot = path.join(storage, "backbone");
  const kernelDest = path.join(serverRoot, `backbone-server${EXT}`);
  const bridgeDest = path.join(serverRoot, `adapter-bridge${EXT}`);
  assert.equal(fs.readFileSync(kernelDest, "utf8"), "kernel");

  // Simulate an extension update at the same version: bundled
  // binaries change, storage copies must follow.
  fs.writeFileSync(path.join(extRoot, `bin/${TARGET}/backbone-server${EXT}`), "kernel-v2");
  fs.writeFileSync(path.join(extRoot, `bin/${TARGET}/adapter-bridge${EXT}`), "bridge-v2");
  await ensureServerTree(baseOpts(extRoot, storage, runner));
  assert.equal(fs.readFileSync(kernelDest, "utf8"), "kernel-v2");
  assert.equal(fs.readFileSync(bridgeDest, "utf8"), "bridge-v2");
});

test("changed bundled adapter sources rebuild at the same version", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner, calls } = fakeRunner(state);
  await ensureServerTree(baseOpts(extRoot, storage, runner));

  calls.length = 0;
  await ensureServerTree(baseOpts(extRoot, storage, runner));
  assert.equal(calls.length, 0, "unchanged sources stay cached");

  // Simulate an extension update at the same version: every
  // adapter's bundled sources change; no payload may be reused.
  fs.writeFileSync(
    path.join(extRoot, `sources/${TARGET}/adapters/go/cmd/backbone-adapter-go/main.go`),
    "package main\n// v2\n"
  );
  fs.writeFileSync(
    path.join(extRoot, `sources/${TARGET}/adapters/ts/src/cli.ts`),
    "export {};\n// v2\n"
  );
  fs.writeFileSync(
    path.join(extRoot, `sources/${TARGET}/adapters/dart/lib/harvest.dart`),
    "// harvest v2\n"
  );
  calls.length = 0;
  const third = await ensureServerTree(baseOpts(extRoot, storage, runner));
  const r = byLang(third.results);
  assert.equal(r.go.status, "built", "go rebuilt after source change");
  assert.equal(r.ts.status, "built", "ts rebuilt after source change");
  assert.equal(r.dart.status, "built", "dart rebuilt after source change");

  calls.length = 0;
  const fourth = await ensureServerTree(baseOpts(extRoot, storage, runner));
  assert.equal(calls.length, 0, "rebuilt payloads cache again");
  for (const res of fourth.results) {
    assert.equal(res.status, "cached", `${res.lang} cached after rebuild`);
  }
});

test("locked storage kernel falls back to backbone-server-next beside the bridge", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner } = fakeRunner(state);
  await ensureServerTree(baseOpts(extRoot, storage, runner));

  // Simulate the destination being unrefreshable (a running server
  // locks it on Windows) by replacing the copy with a directory,
  // and ship a new bundled kernel at the same version.
  const serverRoot = path.join(storage, "backbone");
  const kernelDest = path.join(serverRoot, `backbone-server${EXT}`);
  fs.rmSync(kernelDest, { force: true });
  fs.mkdirSync(kernelDest);
  fs.writeFileSync(path.join(extRoot, `bin/${TARGET}/backbone-server${EXT}`), "kernel-v2");

  const { serverPath } = await ensureServerTree(baseOpts(extRoot, storage, runner));
  const nextPath = path.join(serverRoot, `backbone-server-next${EXT}`);
  assert.equal(serverPath, nextPath, "launches the fallback copy");
  assert.equal(fs.readFileSync(nextPath, "utf8"), "kernel-v2");
  // Bridge still lands beside the fallback kernel's directory.
  assert.equal(fs.readFileSync(path.join(serverRoot, `adapter-bridge${EXT}`), "utf8"), "bridge");
});

test("second run is cached; forceLang rebuilds only that adapter", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner, calls } = fakeRunner(state);
  await ensureServerTree(baseOpts(extRoot, storage, runner));

  calls.length = 0;
  const second = await ensureServerTree(baseOpts(extRoot, storage, runner));
  assert.equal(calls.length, 0, "no toolchain invocations when cached");
  for (const r of second.results) {
    assert.equal(r.status, "cached", `${r.lang} cached`);
  }

  calls.length = 0;
  const third = await ensureServerTree(
    baseOpts(extRoot, storage, runner, { forceLang: "dart" })
  );
  const r = byLang(third.results);
  assert.equal(r.dart.status, "built");
  assert.equal(r.go.status, "cached");
  assert.equal(r.ts.status, "cached");
  assert.ok(calls.length > 0 && calls.every((c) => c.exe === "fake-dart"));
});

test("missing toolchain is reported per language, others still build", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = {};
  const { runner } = fakeRunner(state);
  const { results } = await ensureServerTree(
    baseOpts(extRoot, storage, runner, {
      toolchains: { ts: "fake-node", dart: "fake-dart" },
      needed: { go: true, ts: true, dart: true },
    })
  );
  const r = byLang(results);
  assert.equal(r.go.status, "no-toolchain");
  assert.match(r.go.error, /backbone\.toolchain\.go/);
  assert.equal(r.ts.status, "built");
  assert.equal(r.dart.status, "built");
});

test("failed build is remembered until retry; toolchain change rebuilds", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const state = { failGo: true };
  const { runner, calls } = fakeRunner(state);

  const first = await ensureServerTree(baseOpts(extRoot, storage, runner));
  let r = byLang(first.results);
  assert.equal(r.go.status, "failed");
  assert.match(r.go.error, /boom-go/);
  assert.match(r.go.error, /Retry/);

  // Same toolchain: remembered failure, no rebuild attempted.
  state.failGo = false;
  calls.length = 0;
  const second = await ensureServerTree(baseOpts(extRoot, storage, runner));
  r = byLang(second.results);
  assert.equal(r.go.status, "failed");
  assert.match(r.go.warning ?? "", /Retry/);
  assert.ok(!calls.some((c) => c.exe === "fake-go"), "go not rerun");

  // Explicit retry rebuilds just Go.
  const third = await ensureServerTree(
    baseOpts(extRoot, storage, runner, { forceLang: "go" })
  );
  r = byLang(third.results);
  assert.equal(r.go.status, "built");

  // A changed toolchain path invalidates the cached Go build.
  calls.length = 0;
  const fourth = await ensureServerTree(
    baseOpts(extRoot, storage, runner, {
      toolchains: { go: "fake-go", ts: "fake-node", dart: "fake-dart" },
    })
  );
  r = byLang(fourth.results);
  assert.equal(r.go.status, "cached");
  const fifth = await ensureServerTree(
    baseOpts(extRoot, storage, runner, {
      toolchains: { go: "fake-go-2", ts: "fake-node", dart: "fake-dart" },
    })
  );
  r = byLang(fifth.results);
  assert.equal(r.go.status, "built");
  assert.equal(r.go.toolchain, "fake-go-2");
});

test("a run that needs no adapters keeps earlier builds cached", async (t) => {
  const { extRoot, storage } = fakeExtension(t);
  const { runner, calls } = fakeRunner({});
  await ensureServerTree(baseOpts(extRoot, storage, runner, { needed: { go: true, ts: false, dart: false } }));
  const none = await ensureServerTree(baseOpts(extRoot, storage, runner, { needed: { go: false, ts: false, dart: false } }));
  assert.equal(byLang(none.results).go.status, "not-needed");
  const before = calls.length;
  const again = await ensureServerTree(baseOpts(extRoot, storage, runner, { needed: { go: true, ts: false, dart: false } }));
  assert.equal(byLang(again.results).go.status, "cached");
  assert.equal(calls.length, before, "no rebuild");
});