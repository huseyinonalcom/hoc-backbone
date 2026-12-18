// Extension-host smoke test (run by scripts/smoke.mjs via
// @vscode/test-electron). Opens the fixture workspace, activates the
// extension, and waits for Backbone diagnostics on the Go file.
const assert = require("assert");
const path = require("path");
const vscode = require("vscode");

async function run() {
  const fixture = process.env.BB_FIXTURE;
  assert.ok(fixture, "BB_FIXTURE is not set");
  vscode.workspace.updateWorkspaceFolders(0, 0, {
    uri: vscode.Uri.file(fixture),
    name: "backbone-fixture",
  });

  const ext = vscode.extensions.getExtension("huseyinonalcom.backbone");
  assert.ok(ext, "extension huseyinonalcom.backbone not found");

  const docPath = path.join(fixture, "src", "a.go");
  const doc = await vscode.workspace.openTextDocument(docPath);
  await vscode.window.showTextDocument(doc);
  await ext.activate();

  const deadline = Date.now() + 60000;
  let diags = [];
  while (Date.now() < deadline) {
    diags = vscode.languages.getDiagnostics(doc.uri);
    if (diags.some((d) => String(d.code) === "no-thing")) {
      break;
    }
    await new Promise((r) => setTimeout(r, 500));
  }
  const fs = require("fs");
  const irPath = path.join(fixture, ".backbone", "artifacts", "ir", "ir.json");
  const cmds = await vscode.commands.getCommands(true);
  assert.ok(
    diags.some((d) => String(d.code) === "no-thing"),
    `expected a no-thing diagnostic, got: ${JSON.stringify(diags)}; ` +
      `active=${ext.isActive} fixCmd=${cmds.includes("backbone.fix")} ` +
      `irWritten=${fs.existsSync(irPath)}`
  );

  if (typeof ext.deactivate === "function") {
    await ext.deactivate();
  }
}

module.exports = { run };
