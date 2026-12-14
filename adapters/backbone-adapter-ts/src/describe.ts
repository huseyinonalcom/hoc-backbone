import type { DescribeInfo } from "./protocol.js";

export const adapterVersion = "0.0.0-starter";

/** tsgo is not bundled in this starter, so toolchain is null (§6.4). */
export function describe(): DescribeInfo {
  return {
    adapter: "backbone-adapter-ts",
    adapterVersion,
    protocol: 1,
    language: "ts",
    toolchain: null,
  };
}
