import { loadTypescript, runtime } from "./tsRuntime.js";

/** A TypeScript API session rooted at cwd. */
export async function newAPI(cwd: string): Promise<any> {
  await loadTypescript();
  return new runtime.apiCtor({ cwd });
}
