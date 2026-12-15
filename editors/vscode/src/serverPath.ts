import * as path from "path";

/**
 * The bundled server binary for a platform/arch pair, laid out as
 * bin/<platform>-<arch>/backbone[.exe] under the extension root
 * (staged by scripts/build-server.js).
 */
export function bundledServerPath(
  platform: string,
  arch: string,
  extensionRoot: string
): string {
  const exe = platform === "win32" ? "backbone.exe" : "backbone";
  return path.join(extensionRoot, "bin", `${platform}-${arch}`, exe);
}

/**
 * The on-client assembled server binary: the extension copies the
 * bundled kernel and bridge into global storage and builds adapter
 * payloads beside them (see clientBuild.ts), laid out as
 * <storage>/backbone/backbone[.exe]. The build marker inside tracks
 * the extension version, so a version change rebuilds in place.
 */
export function storageServerPath(
  storageRoot: string,
  platform: string
): string {
  const exe = platform === "win32" ? "backbone.exe" : "backbone";
  return path.join(storageRoot, "backbone", exe);
}

/**
 * Resolves the server binary: an explicit non-empty override wins,
 * otherwise the bundled binary for this platform.
 */
export function resolveServerPath(
  override: string | undefined,
  platform: string,
  arch: string,
  extensionRoot: string
): string {
  const trimmed = (override ?? "").trim();
  if (trimmed !== "") {
    return trimmed;
  }
  return bundledServerPath(platform, arch, extensionRoot);
}
