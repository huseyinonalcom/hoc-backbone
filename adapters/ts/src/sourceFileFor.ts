import * as path from "node:path";

import { toPosix } from "./toPosix.js";
import type { Node } from "./tsRuntime.js";

export function sourceFileFor(program: any, root: string, rel: string): Node | undefined {
  const abs = toPosix(path.join(root, rel));
  const names: string[] = program.getSourceFileNames?.() ?? [];
  const found = names.find((n) => toPosix(path.resolve(String(n))) === toPosix(path.resolve(abs)));
  if (!found) return undefined;
  return program.getSourceFile(found);
}
