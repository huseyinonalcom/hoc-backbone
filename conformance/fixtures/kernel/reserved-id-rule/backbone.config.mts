export default {
  nodeTypes: { Fn: { type: "Fn" } },
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  rules: [{ id: "backbone", subject: "Fn", condition: { canBeCalledBy: [], edges: ["call"] }, result: { message: "x", severity: "error" } }],
};
