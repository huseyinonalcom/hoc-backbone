export default {
  nodeTypes: {
    Public: { type: "languagePrimitives.dart.function.exported" },
    Restricted: { type: "languagePrimitives.dart.function.unexported" },
  },
  directories: [
    { id: "lib", path: "lib", canNotContain: [] },
  ],
  rules: [
    {
      id: "only-public",
      subject: "Restricted",
      condition: { canBeCalledBy: ["Public"], edges: ["call"] },
      result: { message: "'{id}' may only be called from Public.", severity: "error" },
    },
    {
      id: "ban-callers",
      subject: "Restricted",
      condition: { canBeCalledBy: [], edges: ["call"] },
      result: { message: "'{id}' cannot be called.", severity: "error" },
    },
  ],
};
