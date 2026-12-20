import * as fs from "fs";
import * as path from "path";

import { compareNewest } from "./compareNewest";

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
