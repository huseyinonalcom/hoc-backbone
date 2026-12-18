// Copies the Dart SDK library directory into <dest>/lib so the
// compiled Dart adapter (whose analyzer reads SDK library sources
// from disk) runs without a Dart SDK installed on the machine.
//
// Usage: node scripts/vendor-dart-sdk.mjs <dest-dart-sdk-dir>
// Locates the SDK via DART_SDK, then `dart` on PATH (ancestor walk,
// including the Flutter bin/cache/dart-sdk layout). Warns and exits
// 0 when no SDK is found, so build steps can treat it as optional.
import { cpSync, existsSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

const dest = process.argv[2];
if (!dest) {
  console.error("usage: node scripts/vendor-dart-sdk.mjs <dest-dart-sdk-dir>");
  process.exit(1);
}

function looksLikeSdk(dir) {
  return existsSync(join(dir, "lib", "_internal", "sdk_library_metadata", "lib", "libraries.dart"));
}

function sdkFromCandidate(candidate) {
  let dir = dirname(candidate);
  for (let i = 0; i < 4; i++) {
    if (looksLikeSdk(dir)) return dir;
    for (const sub of ["bin/cache/dart-sdk", "cache/dart-sdk"]) {
      const nested = join(dir, sub);
      if (looksLikeSdk(nested)) return nested;
    }
    dir = dirname(dir);
  }
  return null;
}

function findSdk() {
  const env = process.env.DART_SDK;
  if (env && looksLikeSdk(env)) return env;
  const sep = process.platform === "win32" ? ";" : ":";
  for (const entry of (process.env.PATH ?? "").split(sep)) {
    if (!entry.trim()) continue;
    for (const name of ["dart", "dart.exe", "dart.bat"]) {
      const candidate = join(entry.trim(), name);
      if (!existsSync(candidate)) continue;
      const sdk = sdkFromCandidate(candidate);
      if (sdk) return sdk;
    }
  }
  return null;
}

const sdk = findSdk();
if (!sdk) {
  console.warn("warning: Dart SDK not found; compiled Dart adapter will need a discoverable SDK at run time");
  process.exit(0);
}
const destAbs = resolve(dest);
rmSync(join(destAbs, "lib"), { recursive: true, force: true });
cpSync(join(sdk, "lib"), join(destAbs, "lib"), { recursive: true });
console.log(`vendored Dart SDK lib from ${sdk} to ${destAbs}`);
