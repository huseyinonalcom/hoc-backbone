import * as path from "path";

/**
 * The on-client assembled server binary: the extension copies the
 * bundled server and bridge into global storage and builds adapter
 * payloads beside them (see clientBuild.ts), laid out as
 * <storage>/backbone/backbone-server[.exe]. The build marker inside
 * tracks the extension version, so a version change rebuilds in place.
 */
export function storageServerPath(
  storageRoot: string,
  platform: string
): string {
  const exe = platform === "win32" ? "backbone-server.exe" : "backbone-server";
  return path.join(storageRoot, "backbone", exe);
}
