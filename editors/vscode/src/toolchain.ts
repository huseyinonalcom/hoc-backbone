import * as fs from "fs";
import * as os from "os";
import * as path from "path";

/**
 * Toolchain discovery for on-client adapter builds. Pure (no vscode
 * import) so it is unit-testable: settings path first, then the
 * newest version-manager install (Volta, nvm, fnm, asdf, mise for
 * Node; FVM for Dart), then PATH, then common install locations.
 * GUI-launched editors often miss the shell PATH (nvm, FVM,
 * Homebrew), hence the manager and common-location scans; when all
 * of that fails the extension wizard asks the user to locate the
 * executable and stores it in settings (see extension.ts).
 */

export type ToolchainKind = "go" | "node" | "dart";

export interface ToolchainEnv {
  PATH?: string;
  HOME?: string;
  USERPROFILE?: string;
  LOCALAPPDATA?: string;
  APPDATA?: string;
  ProgramFiles?: string;
  VOLTA_HOME?: string;
  NVM_HOME?: string;
  NVM_DIR?: string;
  FNM_DIR?: string;
  FVM_CACHE?: string;
}

export interface FindToolchainOptions {
  platform: string;
  env: ToolchainEnv;
  homeDir?: string;
  /** Explicit user setting (backbone.toolchain.<kind>); wins when it exists. */
  settingsPath?: string;
  /** Override for the common-location dirs (tests); "*" segments are glob-expanded. */
  commonDirs?: string[];
}

export function executableNames(kind: ToolchainKind, platform: string): string[] {
  if (platform === "win32") {
    if (kind === "dart") {
      return ["dart.exe", "dart.bat", "dart.cmd"];
    }
    return [`${kind}.exe`];
  }
  return [kind];
}

/**
 * The version encoded in a candidate path: the deepest path
 * segment shaped like an optional-`v` semver (Volta image dirs,
 * nvm `vX.Y.Z` dirs, FVM version dirs). Null when no segment
 * parses, which sorts below every versioned candidate.
 */
interface VersionSegment {
  key: number[];
  prerelease: boolean;
}

function versionSegmentOf(p: string): VersionSegment | null {
  const segments = p.split(/[\\/]/);
  for (let i = segments.length - 1; i >= 0; i--) {
    const m = /^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$/.exec(segments[i]);
    if (m) {
      return {
        key: [Number(m[1]), Number(m[2]), Number(m[3])],
        prerelease: segments[i].includes("-"),
      };
    }
  }
  return null;
}

export function versionKey(p: string): number[] | null {
  const seg = versionSegmentOf(p);
  return seg ? seg.key : null;
}

/**
 * Newest first: numeric semver comparison, then lexical fallback.
 * Prerelease segments (27.0.0-alpha nightlies managers may hold)
 * rank below every stable, so the newest stable wins.
 */
export function compareNewest(a: string, b: string): number {
  const va = versionSegmentOf(a);
  const vb = versionSegmentOf(b);
  if (va && vb) {
    if (va.prerelease !== vb.prerelease) {
      return va.prerelease ? 1 : -1;
    }
    for (let i = 0; i < 3; i++) {
      if (va.key[i] !== vb.key[i]) {
        return vb.key[i] - va.key[i];
      }
    }
  } else if (va || vb) {
    return va ? -1 : 1;
  }
  return b > a ? 1 : b < a ? -1 : 0;
}

function isFile(p: string): boolean {
  try {
    return fs.statSync(p).isFile();
  } catch {
    return false;
  }
}

/** Expand a path whose segments may contain "*" against the filesystem. */
export function expandGlobDir(pattern: string): string[] {
  const { root } = path.parse(pattern);
  const segments = pattern
    .slice(root.length)
    .split(path.sep)
    .filter((s) => s !== "");
  let current: string[] = [root === "" ? "." : root];
  for (const segment of segments) {
    const next: string[] = [];
    if (segment.includes("*")) {
      const rx = new RegExp(
        "^" + segment.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*") + "$"
      );
      for (const base of current) {
        let entries: string[] = [];
        try {
          entries = fs.readdirSync(base);
        } catch {
          entries = [];
        }
        // Newest version first (nvm version dirs, fvm versions):
        // numeric semver, so 24.12.0 beats 24.9.0.
        for (const entry of entries
          .filter((e) => rx.test(e))
          .sort((x, y) => compareNewest(x, y))) {
          next.push(path.join(base, entry));
        }
      }
    } else {
      for (const base of current) {
        next.push(path.join(base, segment));
      }
    }
    current = next;
  }
  return current;
}

function voltaHomeOf(
  platform: string,
  env: ToolchainEnv,
  home: string,
  localAppData: string
): string {
  return (
    env.VOLTA_HOME ??
    (platform === "win32"
      ? path.join(localAppData, "Volta")
      : path.join(home, ".volta"))
  );
}

/**
 * Directory patterns (same glob convention as common dirs) for
 * version-manager installs of one toolchain. The newest existing
 * binary across all of them wins in findToolchain. Go has no
 * popular version manager in scope and returns no patterns.
 */
function managerDirs(
  kind: ToolchainKind,
  platform: string,
  env: ToolchainEnv,
  home: string
): string[] {
  if (kind === "go") {
    return [];
  }
  const localAppData = env.LOCALAPPDATA ?? path.join(home, "AppData", "Local");
  const appData =
    env.APPDATA ?? path.join(home, "AppData", "Roaming");
  const win = platform === "win32";
  const bin = (...parts: string[]): string =>
    win ? path.join(...parts) : path.join(...parts, "bin");

  if (kind === "node") {
    const voltaHome = voltaHomeOf(platform, env, home, localAppData);
    const fnmDir =
      env.FNM_DIR ??
      (win
        ? path.join(localAppData, "fnm")
        : path.join(home, ".local", "share", "fnm"));
    const dirs = [
      // Volta image installs mirror a prefix: bin/node (POSIX) or
      // node.exe at the version root (Windows).
      bin(path.join(voltaHome, "tools", "image", "node", "*")),
      // fnm installations: node-versions/<ver>/installation[/bin].
      bin(path.join(fnmDir, "node-versions", "*", "installation")),
      bin(path.join(home, ".fnm", "node-versions", "*", "installation")),
      // asdf and mise install trees.
      bin(path.join(home, ".asdf", "installs", "nodejs", "*")),
      bin(
        path.join(
          win ? path.join(localAppData, "mise") : path.join(home, ".local", "share", "mise"),
          "installs",
          "node",
          "*"
        )
      ),
    ];
    if (win) {
      // nvm-windows: version dirs hold node.exe directly.
      const nvmHome = env.NVM_HOME ?? path.join(appData, "nvm");
      dirs.push(path.join(nvmHome, "*"));
    } else {
      const nvmDir = env.NVM_DIR ?? path.join(home, ".nvm");
      dirs.push(path.join(nvmDir, "versions", "node", "*", "bin"));
    }
    return dirs;
  }

  // dart: FVM caches hold full Flutter SDKs per version.
  const fvmCache = env.FVM_CACHE;
  const dirs: string[] = [];
  if (fvmCache) {
    dirs.push(path.join(fvmCache, "versions", "*", "bin"));
  }
  dirs.push(
    path.join(home, "fvm", "versions", "*", "bin"),
    path.join(home, ".fvm", "versions", "*", "bin")
  );
  return dirs;
}

function defaultCommonDirs(
  kind: ToolchainKind,
  platform: string,
  env: ToolchainEnv,
  home: string
): string[] {
  const localAppData = env.LOCALAPPDATA ?? path.join(home, "AppData", "Local");
  const userProfile = env.USERPROFILE ?? home;
  const programFiles = env.ProgramFiles ?? "C:\\Program Files";
  const voltaHome = voltaHomeOf(platform, env, home, localAppData);

  if (platform === "win32") {
    if (kind === "go") {
      return [
        path.join(localAppData, "Programs", "Go", "bin"),
        "C:\\Go\\bin",
        path.join(userProfile, "sdk", "go*", "bin"),
      ];
    }
    if (kind === "node") {
      return [
        path.join(programFiles, "nodejs"),
        path.join(localAppData, "Programs", "nodejs"),
        path.join(voltaHome, "bin"),
        path.join(localAppData, "fnm_multishells", "*"),
        path.join(userProfile, ".fnm", "aliases", "default", "bin"),
      ];
    }
    return [
      path.join(localAppData, "Pub", "Cache", "bin"),
      path.join(userProfile, "fvm", "default", "bin"),
      path.join(userProfile, "fvm", "versions", "*", "bin"),
      path.join(userProfile, "flutter", "bin"),
      path.join(localAppData, "flutter", "bin"),
      "C:\\flutter\\bin",
      path.join(userProfile, "development", "flutter", "bin"),
    ];
  }

  if (platform === "darwin") {
    if (kind === "go") {
      return [
        "/usr/local/go/bin",
        "/opt/homebrew/bin",
        path.join(home, "go", "bin"),
        path.join(home, "sdk", "go*", "bin"),
        "/usr/local/bin",
      ];
    }
    if (kind === "node") {
      return [
        "/usr/local/bin",
        "/opt/homebrew/bin",
        path.join(voltaHome, "bin"),
        path.join(home, ".nvm", "versions", "node", "*", "bin"),
        path.join(home, ".fnm", "aliases", "default", "bin"),
        path.join(home, ".asdf", "shims"),
        path.join(home, ".local", "bin"),
      ];
    }
    return [
      "/opt/homebrew/bin",
      "/usr/local/bin",
      path.join(home, ".pub-cache", "bin"),
      path.join(home, "fvm", "default", "bin"),
      path.join(home, "fvm", "versions", "*", "bin"),
      path.join(home, "flutter", "bin"),
      path.join(home, "development", "flutter", "bin"),
      path.join(home, ".asdf", "shims"),
    ];
  }

  // linux and everything else
  if (kind === "go") {
    return [
      "/usr/local/go/bin",
      path.join(home, "go", "bin"),
      path.join(home, "sdk", "go*", "bin"),
      "/usr/lib/go/bin",
      "/snap/bin",
      "/usr/local/bin",
    ];
  }
  if (kind === "node") {
    return [
      "/usr/local/bin",
      path.join(voltaHome, "bin"),
      path.join(home, ".nvm", "versions", "node", "*", "bin"),
      path.join(home, ".fnm", "aliases", "default", "bin"),
      path.join(home, ".asdf", "shims"),
      path.join(home, ".local", "bin"),
      "/snap/bin",
    ];
  }
  return [
    "/usr/local/bin",
    path.join(home, ".pub-cache", "bin"),
    path.join(home, "fvm", "default", "bin"),
    path.join(home, "fvm", "versions", "*", "bin"),
    path.join(home, "flutter", "bin"),
    path.join(home, "development", "flutter", "bin"),
    path.join(home, ".asdf", "shims"),
    "/snap/bin",
  ];
}

/**
 * Finds a toolchain executable: explicit settings path, then the
 * newest version-manager install, then PATH, then common
 * locations. Returns undefined when nothing exists.
 */
export function findToolchain(
  kind: ToolchainKind,
  opts: FindToolchainOptions
): string | undefined {
  const home = opts.homeDir ?? os.homedir();
  const names = executableNames(kind, opts.platform);

  const settings = (opts.settingsPath ?? "").trim();
  if (settings !== "" && isFile(settings)) {
    return settings;
  }

  // Version managers: newest existing binary across every manager
  // root wins on the version encoded in its path. A merely pinned
  // PATH shim (Volta) can lag the newest installed version, so
  // managers outrank PATH; an explicit setting above overrides both.
  const managed: string[] = [];
  for (const dir of managerDirs(kind, opts.platform, opts.env, home)) {
    const expanded = dir.includes("*") ? expandGlobDir(dir) : [dir];
    for (const expandedDir of expanded) {
      for (const name of names) {
        const candidate = path.join(expandedDir, name);
        if (isFile(candidate)) {
          managed.push(candidate);
        }
      }
    }
  }
  if (managed.length > 0) {
    managed.sort(compareNewest);
    return managed[0];
  }

  const delimiter = opts.platform === "win32" ? ";" : ":";
  const pathEnv = opts.env.PATH ?? "";
  for (const dir of pathEnv.split(delimiter)) {
    if (dir.trim() === "") {
      continue;
    }
    for (const name of names) {
      const candidate = path.join(dir, name);
      if (isFile(candidate)) {
        return candidate;
      }
    }
  }

  const dirs =
    opts.commonDirs ?? defaultCommonDirs(kind, opts.platform, opts.env, home);
  for (const dir of dirs) {
    const expanded = dir.includes("*") ? expandGlobDir(dir) : [dir];
    for (const expandedDir of expanded) {
      for (const name of names) {
        const candidate = path.join(expandedDir, name);
        if (isFile(candidate)) {
          return candidate;
        }
      }
    }
  }
  return undefined;
}
