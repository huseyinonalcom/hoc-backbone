import type { DiagnosticRecord } from "./protocol.js";
import { rangeOf } from "./rangeOf.js";
import type { FileWork } from "./work.js";

export function syntacticDiagnostics(fw: FileWork, rel: string): DiagnosticRecord[] {
  const out: DiagnosticRecord[] = [];
  let diags: any[] = [];
  try {
    diags = fw.program.getSyntacticDiagnostics?.(fw.abs) ?? fw.program.getSyntacticDiagnostics?.(fw.sf) ?? [];
  } catch {
    diags = [];
  }
  for (const d of diags ?? []) {
    const code = d.code ?? "";
    const rec: DiagnosticRecord = { record: "diagnostic", id: code ? `backbone/ts/ts${code}` : "backbone/ts/ts1005", path: rel, syntax: true };
    if (d.start !== undefined && d.length !== undefined) {
      rec.range = rangeOf(fw.sf, fw.sf, d.start, d.start + d.length);
    }
    rec.detail = typeof d.messageText === "string" ? d.messageText : d.messageText?.messageText ?? "";
    out.push(rec);
  }
  return out;
}
