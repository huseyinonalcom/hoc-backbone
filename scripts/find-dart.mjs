// Prints the newest Dart executable this machine offers, or
// nothing. Mirrors the VS Code extension's toolchain precedence
// (editors/vscode/src/toolchain.ts) for the Makefile: DART_SDK,
// then version-manager installs (FVM) and common SDK locations,
// then PATH — newest --version wins across all of them. The
// Makefile's `command -v dart` check missed GUI/PowerShell
// sessions whose PATH lacks FVM or Flutter installs.
//
// Usage: node scripts/find-dart.mjs   (prints one path, maybe empty)

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { spawnSync } from "node:child_process";

const win = process.platform === "win32";
const exeNames = win ? ["dart.exe", "dart.bat", "dart.cmd"] : ["dart"];
const home = os.homedir();

function candidateDirs() {
  const dirs = [];
  const add = (d) => {
    if (d && !dirs.includes(d)) dirs.push(d);
  };
  if (process.env.DART_SDK) add(path.join(process.env.DART_SDK, "bin"));

  // FVM caches: every installed Flutter version.
  const fvmRoots = [];
  if (process.env.FVM_CACHE) fvmRoots.push(process.env.FVM_CACHE);
  fvmRoots.push(path.join(home, "fvm"), path.join(home, ".fvm"));
  for (const root of fvmRoots) {
    const versions = path.join(root, "versions");
    let entries = [];
    try {
      entries = fs.readdirSync(versions, { withFileTypes: true });
    } catch {
      entries = [];
    }
    for (const e of entries) {
      if (!e.isDirectory()) continue;
      // The inner SDK binary answers --version directly and
      // pub/compile through it skip Flutter's wrapper startup;
      // use the wrapper bin only when no inner binary exists, so
      // the two never compete on mismatched version scales.
      const inner = path.join(
        versions,
        e.name,
        "bin",
        "cache",
        "dart-sdk",
        "bin"
      );
      const hasInner = exeNames.some((n) => {
        try {
          return fs.statSync(path.join(inner, n)).isFile();
        } catch {
          return false;
        }
      });
      add(hasInner ? inner : path.join(versions, e.name, "bin"));
    }
  }

  // Common standalone and Flutter installs.
  add(path.join(home, "flutter", "bin"));
  add(path.join(home, "development", "flutter", "bin"));
  add("C:\\src\\flutter\\bin");
  add("C:\\flutter\\bin");
  add("C:\\tools\\dart-sdk\\bin");
  add(path.join(home, "scoop", "apps", "flutter", "current", "bin"));
  add(path.join(home, "scoop", "apps", "dart-sdk", "current", "bin"));
  add("/opt/dart-sdk/bin");
  add("/usr/lib/dart/bin");
  add("/snap/flutter/current/flutter/bin");

  // PATH last: a pinned shim may lag a newer manager install, and
  // --version comparison below decides either way.
  const sep = win ? ";" : ":";
  for (const dir of (process.env.PATH ?? "").split(sep)) {
    if (dir.trim() !== "") add(dir);
  }
  return dirs;
}

function dartVersion(exe) {
  const needsShell = win && /\.(bat|cmd)$/i.test(exe);
  // Batch shims (Flutter's dart.bat) only run through cmd, and
  // passing an argv array with shell:true drops the arguments;
  // invoke one quoted command string instead.
  const r = needsShell
    ? spawnSync(`"${exe}" --version`, {
        encoding: "utf8",
        shell: true,
        timeout: 5000,
      })
    : spawnSync(exe, ["--version"], { encoding: "utf8", timeout: 5000 });
  const text = `${r.stdout ?? ""}${r.stderr ?? ""}`;
  const m = /version:\s*(\d+)\.(\d+)\.(\d+)/i.exec(text);
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

function compareVersion(a, b) {
  for (let i = 0; i < 3; i++) {
    if (a[i] !== b[i]) return a[i] - b[i];
  }
  return 0;
}

// Fallback version from the deepest semver path segment (FVM
// version dirs). Flutter's dart.bat can be slow to answer
// --version on first run; the segment still orders managers
// correctly against each other and against SDK installs.
function pathVersion(p) {
  const segments = p.split(/[\\/]/);
  for (let i = segments.length - 1; i >= 0; i--) {
    const m = /^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$/.exec(segments[i]);
    if (m) {
      return [Number(m[1]), Number(m[2]), Number(m[3])];
    }
  }
  return null;
}

const found = [];
for (const dir of candidateDirs()) {
  for (const name of exeNames) {
    const candidate = path.join(dir, name);
    let isFile = false;
    try {
      isFile = fs.statSync(candidate).isFile();
    } catch {
      isFile = false;
    }
    if (!isFile) continue;
    found.push({
      path: candidate,
      version: dartVersion(candidate) ?? pathVersion(candidate),
    });
    break; // first preferred name per dir (exe over bat over cmd)
  }
}

found.sort((a, b) => {
  if (a.version && b.version) return compareVersion(b.version, a.version);
  if (a.version) return -1;
  if (b.version) return 1;
  return 0;
});

if (found.length > 0) {
  console.log(found[0].path);
}
