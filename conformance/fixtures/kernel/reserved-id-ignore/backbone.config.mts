export default {
  nodeTypes: { Fn: { type: "Fn" } },
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  rules: [{ id: "ban", subject: "Fn", condition: { canBeCalledBy: [], edges: ["call"] }, result: { message: "x", severity: "error" } }],
  ignore: [{ id: "backbone", file: "src/**", rules: ["ban"], reason: "x" }],
};
