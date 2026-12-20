import type { ToolchainKind } from "./toolchain";

/** The executable file names of a toolchain on platform. */
export function executableNames(kind: ToolchainKind, platform: string): string[] {
  if (platform === "win32") {
    if (kind === "dart") {
      return ["dart.exe", "dart.bat", "dart.cmd"];
    }
    return [`${kind}.exe`];
  }
  return [kind];
}
