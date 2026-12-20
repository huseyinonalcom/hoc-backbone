import type { Range } from "./protocol.js";
import type { Node } from "./tsRuntime.js";

function codePointColumn(lineText: string, utf16Col: number): number {
  return [...lineText.slice(0, utf16Col)].length + 1;
}

function positionOf(sf: Node, pos: number): [number, number] {
  const lc = sf.getLineAndCharacterOfPosition(pos);
  const lineStart = sf.getPositionOfLineAndCharacter(lc.line, 0);
  const nl = sf.text.indexOf("\n", lineStart);
  const lineEnd = nl < 0 ? sf.text.length : nl;
  const lineText = sf.text.slice(lineStart, lineEnd);
  return [lc.line + 1, codePointColumn(lineText, lc.character)];
}

export function rangeOf(sf: Node, node: Node, start?: number, end?: number): Range {
  const s = start ?? node.getStart();
  const e = end ?? node.end;
  return { start: positionOf(sf, s), end: positionOf(sf, e) };
}
