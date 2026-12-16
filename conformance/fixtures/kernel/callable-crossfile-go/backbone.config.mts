export default {
  nodeTypes: {
    Fn: { type: "Fn" },
    Restricted: { type: "languagePrimitives.go.method.exported" },
  },
  directories: [
    { id: "src", path: "src", canNotContain: [] },
  ],
  rules: [
    {
      id: "only-tracked",
      subject: "Restricted",
      condition: { canBeCalledBy: ["Fn"], edges: ["call"] },
      result: { message: "'{id}' may only be called from Fn.", severity: "error" },
    },
  ],
};
