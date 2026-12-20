export default {
  nodeTypes: { Fn: { type: "Fn" } },
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  rules: [],
  codegen: {
    generators: [{ id: "backbone", subject: "Fn", template: "t.md", output: "out/{{node.props.ID}}.md" }],
  },
};
