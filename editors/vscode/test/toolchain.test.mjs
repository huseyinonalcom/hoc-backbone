import { test } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { findToolchain, executableNames, expandGlobDir } =
  require("../out/toolchain.js");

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
