import * as fs from "fs";
import * as os from "os";
import * as path from "path";

/**
 * Toolchain discovery for on-client adapter builds. Pure (no vscode
 * import) so it is unit-testable: settings path first, then PATH,
 * then common install locations. GUI-launched editors often miss the
 * shell PATH (nvm, FVM, Homebrew), hence the common locations; when
 * all of that fails the extension wizard asks the user to locate the
 * executable and stores it in settings (see extension.ts).
 */

export type ToolchainKind = "go" | "node" | "dart";

export interface ToolchainEnv {
  PATH?: string;
  HOME?: string;
  USERPROFILE?: string;
  LOCALAPPDATA?: string;
  ProgramFiles?: string;
  VOLTA_HOME?: string;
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
        // Newest-looking names first (nvm version dirs, fvm versions).
        for (const entry of entries.filter((e) => rx.test(e)).sort().reverse()) {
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

function defaultCommonDirs(
  kind: ToolchainKind,
  platform: string,
  env: ToolchainEnv,
  home: string
): string[] {
  const localAppData = env.LOCALAPPDATA ?? path.join(home, "AppData", "Local");
  const userProfile = env.USERPROFILE ?? home;
  const programFiles = env.ProgramFiles ?? "C:\\Program Files";
  const voltaHome =
    env.VOLTA_HOME ??
    (platform === "win32"
      ? path.join(localAppData, "Volta")
      : path.join(home, ".volta"));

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
 * Finds a toolchain executable: explicit settings path, then PATH,
 * then common locations. Returns undefined when nothing exists.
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
