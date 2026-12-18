export default {
  nodeTypes: {
    Fn: { type: "Fn" },
    Public: { type: "languagePrimitives.go.function.exported" },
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
    {
      id: "ban-callers",
      subject: "Restricted",
      condition: { canBeCalledBy: [], edges: ["call"] },
      result: { message: "'{id}' cannot be called.", severity: "error" },
    },
  ],
};
