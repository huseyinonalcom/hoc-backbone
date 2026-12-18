export default {
  nodeTypes: {
    Functionality: { type: "Functionality" },
    Public: { type: "languagePrimitives.ts.function.exported" },
    Restricted: { type: "languagePrimitives.ts.function.unexported" },
  },
  directories: [
    { id: "src", path: "src", canNotContain: [] },
  ],
  rules: [
    {
      id: "only-tracked",
      subject: "Restricted",
      condition: { canBeCalledBy: ["Functionality"], edges: ["call"] },
      result: { message: "'{id}' may only be called from Functionality.", severity: "error" },
    },
    {
      id: "ban-callers",
      subject: "Restricted",
      condition: { canBeCalledBy: [], edges: ["call"] },
      result: { message: "'{id}' cannot be called.", severity: "error" },
    },
  ],
};
