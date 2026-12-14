import recommended from "backbone/presets/recommended";

export default {
  presets: [recommended],
  directories: [{ id: "src", path: "src", canNotContain: [] }],
  scan: {
    languages: {
      ts: {
        constructors: [
          { module: "./src/backbone/define", export: "defineFeature", nodeType: "Feature" },
          { module: "./src/backbone/define", export: "defineArtifact", nodeType: "Artifact" },
          { module: "./src/backbone/define", export: "defineDbFunction", nodeType: "DbFunction" },
          { module: "./src/backbone/define", export: "defineFunctionality", nodeType: "Functionality" },
          { module: "./src/backbone/define", export: "defineEntryPoint", nodeType: "EntryPoint" },
        ],
      },
    },
  },
};
