import { test } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { findToolchain } = require("../out/toolchain.js");
const { executableNames } = require("../out/executableNames.js");
const { expandGlobDir } = require("../out/expandGlobDir.js");

function tmpDir(t, prefix) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function touchExe(dir, name) {
  fs.mkdirSync(dir, { recursive: true });
  const p = path.join(dir, name);
  fs.writeFileSync(p, "");
  return p;
}

test("executable names per platform", () => {
  assert.deepEqual(executableNames("go", "win32"), ["go.exe"]);
  assert.deepEqual(executableNames("node", "win32"), ["node.exe"]);
  assert.deepEqual(executableNames("dart", "win32"), [
    "dart.exe",
    "dart.bat",
    "dart.cmd",
  ]);
  assert.deepEqual(executableNames("go", "linux"), ["go"]);
  assert.deepEqual(executableNames("dart", "darwin"), ["dart"]);
});

test("settings path wins, missing settings falls through to PATH", (t) => {
  const emptyHome = tmpDir(t, "bb-home-");
  const pathDir = tmpDir(t, "bb-path-");
  const onPath = touchExe(pathDir, "go.exe");
  const settingsExe = touchExe(tmpDir(t, "bb-settings-"), "go.exe");
  const base = {
    platform: "win32",
    env: { PATH: pathDir },
    homeDir: emptyHome,
    commonDirs: [],
  };
  assert.equal(
    findToolchain("go", { ...base, settingsPath: settingsExe }),
    settingsExe
  );
  assert.equal(
    findToolchain("go", { ...base, settingsPath: path.join(pathDir, "nope.exe") }),
    onPath
  );
  assert.equal(findToolchain("go", { ...base, settingsPath: "  " }), onPath);
});

test("PATH search honors platform names and dart shim order", (t) => {
  const emptyHome = tmpDir(t, "bb-home-");
  const winDir = tmpDir(t, "bb-win-");
  const batOnly = touchExe(winDir, "dart.bat");
  assert.equal(
    findToolchain("dart", {
      platform: "win32",
      env: { PATH: winDir },
      homeDir: emptyHome,
      commonDirs: [],
    }),
    batOnly
  );
  const exe = touchExe(winDir, "dart.exe");
  assert.equal(
    findToolchain("dart", {
      platform: "win32",
      env: { PATH: winDir },
      homeDir: emptyHome,
      commonDirs: [],
    }),
    exe
  );

  // Linux PATH entries are ":"-separated, so use a relative dir here
  // (an absolute Windows path contains a drive colon).
  const linuxDir = fs.mkdtempSync(path.join(process.cwd(), ".tmp-bb-linux-"));
  t.after(() => fs.rmSync(linuxDir, { recursive: true, force: true }));
  touchExe(linuxDir, "go");
  const relativeDir = path.relative(process.cwd(), linuxDir);
  assert.equal(
    findToolchain("go", {
      platform: "linux",
      env: { PATH: relativeDir },
      homeDir: emptyHome,
      commonDirs: [],
    }),
    path.join(relativeDir, "go")
  );
});

test("common locations and glob expansion", (t) => {
  const emptyHome = tmpDir(t, "bb-home-");
  const base = tmpDir(t, "bb-common-");
  const nodeExe = touchExe(
    path.join(base, "versions", "v20.0.0", "bin"),
    "node.exe"
  );
  assert.deepEqual(expandGlobDir(path.join(base, "versions", "*", "bin")), [
    path.join(base, "versions", "v20.0.0", "bin"),
  ]);
  assert.equal(
    findToolchain("node", {
      platform: "win32",
      env: { PATH: "" },
      homeDir: emptyHome,
      commonDirs: [path.join(base, "versions", "*", "bin")],
    }),
    nodeExe
  );
});

test("volta images: newest semver wins over PATH and lexical order", (t) => {
  const home = tmpDir(t, "bb-volta-");
  const mk = (ver) =>
    touchExe(
      path.join(home, ".volta", "tools", "image", "node", ver, "bin"),
      "node"
    );
  mk("22.14.0");
  const newest = mk("24.12.0");
  mk("24.9.0"); // lexical reverse-order would wrongly pick this
  mk("27.0.0-alpha.0.3.0"); // prerelease nightly ranks below stables
  const pathDir = tmpDir(t, "bb-path-");
  touchExe(pathDir, "node");
  assert.equal(
    findToolchain("node", {
      platform: "linux",
      env: { PATH: pathDir },
      homeDir: home,
      commonDirs: [],
    }),
    newest
  );
  // Explicit settings still win over every manager.
  const settingsExe = touchExe(tmpDir(t, "bb-settings-"), "node");
  assert.equal(
    findToolchain("node", {
      platform: "linux",
      env: { PATH: pathDir },
      homeDir: home,
      commonDirs: [],
      settingsPath: settingsExe,
    }),
    settingsExe
  );
});

test("nvm versions and cross-manager newest wins", (t) => {
  const home = tmpDir(t, "bb-nvm-");
  const nvmDir = tmpDir(t, "bb-nvmroot-");
  const mkNvm = (ver) =>
    touchExe(path.join(nvmDir, "versions", "node", ver, "bin"), "node");
  mkNvm("v20.0.0");
  const nvmNewest = mkNvm("v24.1.0");
  touchExe(
    path.join(home, ".volta", "tools", "image", "node", "22.14.0", "bin"),
    "node"
  );
  assert.equal(
    findToolchain("node", {
      platform: "linux",
      env: { PATH: "", NVM_DIR: nvmDir },
      homeDir: home,
      commonDirs: [],
    }),
    nvmNewest
  );
});

test("fvm versions: newest flutter dart wins", (t) => {
  const home = tmpDir(t, "bb-fvm-");
  const mk = (ver) =>
    touchExe(path.join(home, "fvm", "versions", ver, "bin"), "dart");
  mk("3.47.2");
  const newest = mk("3.50.1");
  mk("3.9.0"); // lexical reverse-order would wrongly pick this
  assert.equal(
    findToolchain("dart", {
      platform: "linux",
      env: { PATH: "" },
      homeDir: home,
      commonDirs: [],
    }),
    newest
  );
});

test("nothing found returns undefined", (t) => {
  const emptyHome = tmpDir(t, "bb-home-");
  for (const kind of ["go", "node", "dart"]) {
    assert.equal(
      findToolchain(kind, {
        platform: "linux",
        env: { PATH: "" },
        homeDir: emptyHome,
        commonDirs: [],
      }),
      undefined
    );
  }
});
