import type { Range } from "./protocol.js";
import type { Node } from "./tsRuntime.js";

export interface DeclWork {
  node: Node;
  sf: Node;
  rel: string;
  name: string;
  primitive: string;
  exported: boolean;
  range: Range;
  member?: true;
  container?: string;
  component?: true;
  trackedIndex: number;
  trackedCall?: Node;
  init?: Node;
  id: string;
}

export interface FileWork {
  rel: string;
  abs: string;
  sf: Node;
  program: any;
  checker: any;
  decls: DeclWork[];
  nameNodes: Set<Node>;
}
