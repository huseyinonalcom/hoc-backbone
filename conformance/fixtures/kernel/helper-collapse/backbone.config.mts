export default {
  nodeTypes: { Fn: { slots: { id: "id" } } },
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  scan: {
    languages: {
      ts: {
        constructors: [{ module: "./src/define", export: "defineFn", nodeType: "Fn" }],
      },
    },
  },
};
