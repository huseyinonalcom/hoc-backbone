export default {
  version: 1,
  nodeTypes: { Thing: { type: "*Thing" } },
  directories: [{ id: "src", path: "src/**", canNotContain: [] }],
  rules: [
    { id: "no-thing", on: "node", subject: "Thing",
      condition: { where: { operand: "node.type", op: "equals", value: "Thing" } },
      result: { message: "thing found" } },
  ],
};
