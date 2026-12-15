// Runs the extension-host smoke test (test/smoke.js) in a downloaded
// VS Code build via @vscode/test-electron.
import * as path from "node:path";
import { fileURLToPath } from "node:url";
import { runTests, downloadAndUnzipVSCode } from "@vscode/test-electron";

const here = path.dirname(fileURLToPath(import.meta.url));
const extRoot = path.join(here, "..");

const vscodeExecutablePath = await downloadAndUnzipVSCode("stable");
const fixture = path.join(extRoot, "test", "fixture");

await runTests({
  vscodeExecutablePath,
  extensionDevelopmentPath: extRoot,
  extensionTestsPath: path.join(extRoot, "test", "smoke.js"),
  launchArgs: ["--disable-workspace-trust"],
  extensionTestsEnv: { BB_FIXTURE: fixture },
});
console.log("smoke ok");
