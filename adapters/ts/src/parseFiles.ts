import * as path from "node:path";

import { rangeOf } from "./rangeOf.js";
import { sourceFileFor } from "./sourceFileFor.js";
import { syntacticDiagnostics } from "./syntacticDiagnostics.js";
import { toPosix } from "./toPosix.js";
import { FALLBACK_OPTIONS, K, type Node } from "./tsRuntime.js";
import type { FileWork } from "./work.js";

export function parseFiles(api: any, root: string, files: string[]): any[] {
  const program = api.createProgram(files.map((f) => toPosix(path.join(root, f))), FALLBACK_OPTIONS);
  const out: any[] = [];
  const kindNames = new Map<number, string>();
  for (const [name, value] of Object.entries(K)) {
    if (typeof value === "number" && !kindNames.has(value)) kindNames.set(value, name);
  }
  // Syntax trees carry the generic ESTree-like shape (type/loc/name/
  // value/children) plus explicit fields for the shapes the kernel
  // static evaluator consumes, so it never has to guess child
  // positions (type annotations, question-dot tokens, and modifiers
  // also appear as children).
  const toTree = (node: Node, sf: Node, depth: number): any => {
    if (!node || depth > 200) return null;
    const t: any = { type: kindNames.get(node.kind) ?? String(node.kind) };
    try { t.loc = rangeOf(sf, node); } catch { /* ignore */ }
    if (node.kind === K.Identifier) t.name = node.text;
    if (typeof node.text === "string" && (node.kind === K.StringLiteral || node.kind === K.NumericLiteral || node.kind === K.NoSubstitutionTemplateLiteral)) t.value = node.text;
    const mods: Node[] = node.modifiers ?? [];
    if (mods.length) {
      t.isExport = mods.some((m: Node) => m.kind === K.ExportKeyword);
      t.isDeclare = mods.some((m: Node) => m.kind === K.DeclareKeyword);
    }
    const children: any[] = [];
    node.forEachChild?.((c: Node) => {
      const ct = toTree(c, sf, depth + 1);
      if (ct) children.push(ct);
    });
    if (children.length) t.children = children;
    const sub = (n: Node) => (n ? toTree(n, sf, depth + 1) : null);
    switch (node.kind) {
      case K.SourceFile:
        t.statements = children.filter((c: any) => c.type !== "EndOfFile" && c.type !== "EndOfFileToken");
        break;
      case K.ImportDeclaration: {
        t.source = typeof node.moduleSpecifier?.text === "string" ? node.moduleSpecifier.text : null;
        t.hasClause = !!node.importClause;
        t.typeOnly = !!node.importClause?.isTypeOnly;
        t.specifiers = [];
        const clause = node.importClause;
        if (clause) {
          if (clause.name) t.specifiers.push({ local: clause.name.text, imported: "default", kind: "default", typeOnly: false });
          const nb = clause.namedBindings;
          if (nb?.kind === K.NamespaceImport) {
            t.specifiers.push({ local: nb.name.text, imported: "*", kind: "namespace", typeOnly: false });
          } else if (nb?.elements) {
            for (const el of nb.elements) {
              t.specifiers.push({
                local: el.name.text,
                imported: el.propertyName?.text ?? el.name.text,
                kind: "named",
                typeOnly: !!el.isTypeOnly,
              });
            }
          }
        }
        break;
      }
      case K.VariableStatement: {
        const flags = node.declarationList?.flags ?? 0;
        t.declKind = flags & 2 ? "const" : flags & 1 ? "let" : "var";
        t.declarations = (node.declarationList?.declarations ?? []).map((d: Node) => ({
          name: d.name?.kind === K.Identifier ? d.name.text : null,
          initializer: sub(d.initializer),
        }));
        break;
      }
      case K.ExportAssignment:
        t.expression = sub(node.expression);
        t.isExportEquals = !!node.isExportEquals;
        break;
      case K.ExportDeclaration: {
        t.typeOnly = !!node.isTypeOnly;
        t.moduleSpecifier = typeof node.moduleSpecifier?.text === "string" ? node.moduleSpecifier.text : null;
        const clause = node.exportClause;
        t.isNamespace = !clause || clause.kind === K.NamespaceExport;
        t.elements = clause?.elements
          ? clause.elements.map((el: Node) => ({
              local: el.propertyName?.text ?? el.name.text,
              exported: el.name.text,
              typeOnly: !!el.isTypeOnly,
            }))
          : null;
        break;
      }
      case K.PropertyAssignment: {
        const nameNode = node.name;
        const keyKind = nameNode?.kind === K.ComputedPropertyName ? "computed"
          : nameNode?.kind === K.StringLiteral ? "string"
          : nameNode?.kind === K.NumericLiteral ? "number" : "identifier";
        t.key = { kind: keyKind, value: typeof nameNode?.text === "string" ? nameNode.text : "" };
        t.initializer = sub(node.initializer);
        break;
      }
      case K.ShorthandPropertyAssignment:
        t.initializer = sub(node.objectAssignmentInitializer);
        break;
      case K.SpreadAssignment:
      case K.SpreadElement:
        t.expression = sub(node.expression);
        break;
      case K.ObjectLiteralExpression:
        t.properties = children;
        break;
      case K.ArrayLiteralExpression:
        t.items = (node.elements ?? []).map((el: Node) => (el.kind === K.OmittedExpression ? null : sub(el)));
        break;
      case K.PropertyAccessExpression:
        t.object = sub(node.expression);
        t.property = typeof node.name?.text === "string" ? node.name.text : "";
        t.optional = !!node.questionDotToken;
        break;
      case K.ElementAccessExpression:
        t.object = sub(node.expression);
        t.argument = sub(node.argumentExpression);
        t.optional = !!node.questionDotToken;
        break;
      case K.PrefixUnaryExpression:
        t.operator = kindNames.get(node.operator) ?? String(node.operator);
        t.operand = sub(node.operand);
        break;
      case K.BinaryExpression:
        t.operator = kindNames.get(node.operatorToken?.kind) ?? "";
        break;
      case K.ParenthesizedExpression:
      case K.AsExpression:
      case K.SatisfiesExpression:
      case K.NonNullExpression:
      case K.TypeAssertionExpression:
        t.expression = sub(node.expression);
        break;
      default:
        break;
    }
    return t;
  };
  for (const rel of files) {
    const sf = sourceFileFor(program, root, rel);
    if (!sf) {
      out.push({ record: "syntax", path: rel, tree: null, errors: [] });
      continue;
    }
    const fw: FileWork = { rel, abs: toPosix(path.join(root, rel)), sf, program, checker: program.checker, decls: [], nameNodes: new Set() };
    const errors = syntacticDiagnostics(fw, rel).map((d) => ({
      range: d.range ?? { start: [1, 1], end: [1, 1] }, message: d.detail ?? "",
    }));
    out.push({ record: "syntax", path: rel, tree: toTree(sf, sf, 0), errors });
  }
  out.push({ record: "end", files: files.length });
  return out;
}
