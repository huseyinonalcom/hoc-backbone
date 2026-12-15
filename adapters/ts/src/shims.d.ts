// Type shims for the TypeScript 7.1.1-rc programmatic API surface
// (typescript/sync, typescript/ast). The RC package's subpath exports
// carry no "types" condition consumable by the workspace TypeScript
// 5.7 build, and the API is used dynamically here; the spike probes
// (probe6) verified this surface at runtime against the pinned RC.

declare module "typescript/sync" {
  export const API: any;
  export const ModuleKind: any;
  export const SyntaxKind: any;
}

declare module "typescript/ast" {
  export const SyntaxKind: Record<string, number>;
}

declare module "typescript" {
  const ts: { version: string; versionMajorMinor: string };
  export default ts;
}
