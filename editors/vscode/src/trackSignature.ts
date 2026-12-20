import * as vscode from "vscode";
import type { LanguageClient } from "vscode-languageclient/node";
import { deriveNodeTypeName } from "./deriveNodeTypeName";
import { findNodeTypesInsert } from "./trackSignatureCore";

interface SignatureResult {
  signature?: string;
}

/**
 * "Track Functions With This Signature" (editor context menu):
 * resolve the tracked signature of the function at the
 * cursor through the language server, then insert the matching
 * node type leaf into backbone.config.mts. The signature is the
 * function's result type, never its name.
 */
export async function trackFunctionsWithSignature(
  client: LanguageClient | undefined
): Promise<void> {
  const fail = (msg: string): void => {
    void vscode.window.showErrorMessage(`Backbone: ${msg}`);
  };
  const editor = vscode.window.activeTextEditor;
  if (!editor) {
    fail("open a source file first");
    return;
  }
  if (!client) {
    fail("language server is not running");
    return;
  }
  const doc = editor.document;
  const pos = editor.selection.active;
  let signature: string | undefined;
  try {
    const res = await client.sendRequest<SignatureResult>(
      "backbone/signatureAt",
      {
        textDocument: { uri: doc.uri.toString() },
        position: { line: pos.line, character: pos.character },
      }
    );
    signature = res?.signature;
  } catch (e) {
    fail(e instanceof Error ? e.message : String(e));
    return;
  }
  if (!signature) {
    fail("no trackable function at the cursor");
    return;
  }
  const name = await vscode.window.showInputBox({
    prompt: `Backbone node type name for signature ${signature}`,
    value: deriveNodeTypeName(signature),
    validateInput: (v) =>
      /^[A-Z][A-Za-z0-9]*$/.test(v.trim())
        ? undefined
        : "Use PascalCase letters and digits, starting with a capital letter.",
  });
  if (!name) {
    return;
  }
  const leafName = name.trim();
  const snippet = `${leafName}: { type: ${JSON.stringify(signature)} }`;
  const folder = vscode.workspace.getWorkspaceFolder(doc.uri);
  const uris = await vscode.workspace.findFiles(
    "**/backbone.config.mts",
    "**/node_modules/**",
    10
  );
  const cfgUri =
    uris.find((u) => folder && u.path.startsWith(folder.uri.path + "/")) ??
    uris[0];
  if (!cfgUri) {
    fail(
      `no backbone.config.mts found in the workspace; add manually: ${snippet}`
    );
    return;
  }
  const cfgDoc = await vscode.workspace.openTextDocument(cfgUri);
  const found = findNodeTypesInsert(cfgDoc.getText());
  if (!found) {
    fail(
      `could not find a nodeTypes object literal in backbone.config.mts; add manually: ${snippet}`
    );
    await vscode.window.showTextDocument(cfgDoc);
    return;
  }
  if (found.keys.has(leafName)) {
    fail(`node type ${leafName} already exists in backbone.config.mts`);
    await vscode.window.showTextDocument(cfgDoc);
    return;
  }
  const insertPos = cfgDoc.positionAt(found.index);
  const edit = new vscode.WorkspaceEdit();
  edit.insert(
    cfgUri,
    insertPos,
    `\n${found.indent}${leafName}: { type: ${JSON.stringify(signature)} },`
  );
  const ok = await vscode.workspace.applyEdit(edit);
  if (!ok) {
    fail("could not edit backbone.config.mts");
    return;
  }
  const shown = await vscode.window.showTextDocument(cfgDoc);
  shown.selection = new vscode.Selection(insertPos, insertPos);
  shown.revealRange(new vscode.Range(insertPos.line, 0, insertPos.line + 1, 0));
}
