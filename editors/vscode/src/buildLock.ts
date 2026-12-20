import * as fs from "fs";
import * as path from "path";

/** A lock older than this is abandoned (a crashed or killed window). */
const STALE_MS = 30 * 60 * 1000;
const POLL_MS = 250;

function holderAlive(lockPath: string): boolean {
  let raw: string;
  let mtimeMs: number;
  try {
    raw = fs.readFileSync(lockPath, "utf8");
    mtimeMs = fs.statSync(lockPath).mtimeMs;
  } catch {
    return false;
  }
  if (Date.now() - mtimeMs > STALE_MS) {
    return false;
  }
  const pid = Number.parseInt(raw.trim(), 10);
  if (!Number.isInteger(pid) || pid <= 0) {
    return true;
  }
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return (err as NodeJS.ErrnoException).code === "EPERM";
  }
}

/**
 * Runs fn while holding <dir>/build.lock, so editor windows sharing
 * one global storage never build adapters into it at the same time.
 * A lock whose process is gone, or that is older than 30 minutes, is
 * taken over.
 */
export async function withBuildLock<T>(
  dir: string,
  fn: () => Promise<T>,
  log?: (message: string) => void
): Promise<T> {
  fs.mkdirSync(dir, { recursive: true });
  const lockPath = path.join(dir, "build.lock");
  let waited = false;
  for (;;) {
    try {
      const fd = fs.openSync(lockPath, "wx");
      fs.writeSync(fd, String(process.pid));
      fs.closeSync(fd);
      break;
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== "EEXIST") {
        throw err;
      }
    }
    if (!holderAlive(lockPath)) {
      fs.rmSync(lockPath, { force: true });
      continue;
    }
    if (!waited) {
      waited = true;
      log?.("waiting for another window's adapter build to finish");
    }
    await new Promise((resolve) => setTimeout(resolve, POLL_MS));
  }
  try {
    return await fn();
  } finally {
    fs.rmSync(lockPath, { force: true });
  }
}
