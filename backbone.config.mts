// Backbone on the backbone: this repository checks itself with the
// architecture in ROADMAP.md (milestone 1). A unit is a Go package, a
// TypeScript module or a Dart library; each exports one function and
// no methods. Types and constants may be exported anywhere. Layers
// import only downwards: cmd -> frontend -> pipeline -> stage -> lib
// -> model.
const nodeTypes = {
  GoExportedFn: { type: "languagePrimitives.go.function.exported" },
  TsExportedFn: { type: "languagePrimitives.ts.function.exported.toplevel" },
  DartExportedFn: { type: "languagePrimitives.dart.function.exported.toplevel" },
};

const go = ["languagePrimitives.go.all"];
const ts = ["languagePrimitives.ts.all"];
const dart = ["languagePrimitives.dart.all"];

export default {
  version: 1,
  nodeTypes,
  directories: [
    // Tests and fixtures are exempt.
    { id: "cmd-tests", path: "cmd/**/*_test.go", ignore: true },
    { id: "internal-tests", path: "internal/**/*_test.go", ignore: true },
    { id: "protocol-tests", path: "protocol/**/*_test.go", ignore: true },
    { id: "bridge-tests", path: "adapter-bridge/**/*_test.go", ignore: true },
    { id: "adapter-go-tests", path: "adapters/go/**/*_test.go", ignore: true },
    { id: "adapter-ts-tests", path: "adapters/ts/test", ignore: true },
    { id: "adapter-dart-tests", path: "adapters/dart/test", ignore: true },
    { id: "vscode-tests", path: "editors/vscode/test", ignore: true },
    { id: "conformance", path: "conformance", ignore: true },
    // Generated wire types.
    { id: "ts-protocol", path: "adapters/ts/src/protocol.ts", ignore: true },
    { id: "dart-protocol", path: "adapters/dart/lib/protocol.dart", ignore: true },
    { id: "go-protocol", path: "adapters/go/internal/protocol/protocol.go", ignore: true },

    { id: "cmd", path: "cmd", canContain: go },
    { id: "internal", path: "internal", canContain: go },
    { id: "model", path: "internal/model", canNotContain: [nodeTypes.GoExportedFn] },
    { id: "protocol", path: "protocol", canContain: go },
    { id: "adapter-bridge", path: "adapter-bridge", canContain: go },
    { id: "adapter-go", path: "adapters/go", canContain: go },
    { id: "adapter-ts", path: "adapters/ts", canContain: ts },
    { id: "adapter-dart", path: "adapters/dart", canContain: dart },
    { id: "vscode", path: "editors/vscode", canContain: ts },
    { id: "npm", path: "npm/hoc-backbone", canContain: ts },
  ],
  rules: [
    {
      id: "one-export-per-package",
      on: "package",
      condition: { where: { operand: "package.derived.nodesByType.GoExportedFn", op: "gt", value: 1 } },
      result: { message: "Package '{id}' exports {value:package.derived.nodesByType.GoExportedFn} functions.", severity: "error" },
    },
    {
      id: "no-exported-methods",
      on: "declaration",
      subject: "languagePrimitives.go.method.exported",
      condition: {
        where: {
          not: {
            operand: "declaration.name",
            op: "matches",
            value: { regex: "\\.(Error|Unwrap|String|MarshalJSON|UnmarshalJSON|Write|Len|Less|Swap)$" },
          },
        },
      },
      result: { message: "Exported method {name}: make it a function in its own package.", severity: "error" },
    },
    {
      id: "one-export-per-ts-module",
      on: "file",
      condition: { where: { operand: "file.derived.nodesByType.TsExportedFn", op: "gt", value: 1 } },
      result: { message: "Module '{file}' exports {value:file.derived.nodesByType.TsExportedFn} functions.", severity: "error" },
    },
    {
      id: "one-export-per-dart-library",
      on: "file",
      condition: { where: { operand: "file.derived.nodesByType.DartExportedFn", op: "gt", value: 1 } },
      result: { message: "Library '{file}' exports {value:file.derived.nodesByType.DartExportedFn} functions.", severity: "error" },
    },
    {
      id: "unplaced-package",
      on: "package",
      condition: {
        where: {
          allOf: [
            { operand: "package.path", op: "matches", value: { regex: "^internal/" } },
            { not: { operand: "package.path", op: "matches", value: { regex: "^internal/(model|lib|stage|pipeline|frontend)/" } } },
          ],
        },
      },
      result: { message: "Package '{id}' is in no layer (model, lib, stage, pipeline, frontend).", severity: "error" },
    },
    {
      id: "layer-model",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^internal/model/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "/hoc-backbone/internal/(lib|stage|pipeline|frontend)(/|$)" } },
          ],
        },
      },
      result: { message: "Model file '{file}' imports {value:import.specifier}; models import only models.", severity: "error" },
    },
    {
      id: "layer-lib",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^internal/lib/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "/hoc-backbone/internal/(stage|pipeline|frontend)(/|$)" } },
          ],
        },
      },
      result: { message: "Lib file '{file}' imports {value:import.specifier}; lib imports only lib and model.", severity: "error" },
    },
    {
      id: "layer-stage",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^internal/stage/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "/hoc-backbone/internal/(stage|pipeline|frontend)(/|$)" } },
          ],
        },
      },
      result: { message: "Stage file '{file}' imports {value:import.specifier}; stages import only lib and model.", severity: "error" },
    },
    {
      id: "layer-pipeline",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^internal/pipeline/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "/hoc-backbone/internal/frontend(/|$)" } },
          ],
        },
      },
      result: { message: "Pipeline file '{file}' imports {value:import.specifier}.", severity: "error" },
    },
    {
      id: "layer-frontend",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^internal/frontend/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "/hoc-backbone/internal/(frontend|stage)(/|$)" } },
          ],
        },
      },
      result: { message: "Frontend file '{file}' imports {value:import.specifier}; frontends go through the pipeline.", severity: "error" },
    },
    {
      id: "module-isolation",
      on: "import",
      condition: {
        where: {
          allOf: [
            { operand: "import.file", op: "matches", value: { regex: "^(protocol|adapter-bridge|adapters)/" } },
            { operand: "import.specifier", op: "matches", value: { regex: "^github\\.com/huseyinonalcom/hoc-backbone/internal/" } },
          ],
        },
      },
      result: { message: "'{file}' imports the root module ({value:import.specifier}).", severity: "error" },
    },
    {
      id: "ignore-stale",
      on: "ignoreEntry",
      condition: { where: { operand: "ignoreEntry.status", op: "equals", value: "stale" } },
      result: { message: "Ignore entry '{id}' matches nothing.", severity: "warning" },
    },
  ],
  ignore: [
    {
      id: "vscode-entry-point",
      file: "editors/vscode/src/extension.ts",
      rules: ["one-export-per-ts-module"],
      reason: "VS Code requires an extension module to export both activate and deactivate.",
    },
  ],
};
