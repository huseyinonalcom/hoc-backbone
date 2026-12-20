---
title: Code generation
---

# Code generation

A generator renders one template per matching node into one output
file, such as a docs page per functionality. Backbone knows no output
format: templates, token names and tag delimiters are all
configuration, so generators work the same for Go, TypeScript and
Dart code, and for any kind of output.

The editor keeps outputs up to date. Every full run of the language
server (at startup, on save, and when a watched file changes) writes
missing and stale outputs. File-local runs while you type never
write. The CI check only reports, so CI can verify that the outputs
and the code agree.

## Configuration

```ts
export default {
  // ...
  codegen: {
    globalConfig: { tokenShape: { start: "{{", end: "}}" } },
    generators: [
      {
        id: "functionality-docs",
        subject: "Functionality",
        where: { operand: "node.props.Entries", op: "exists" },
        template: "docs/templates/functionality.md",
        output: "docs/functionalities/{{feature}}/{{node.props.ID}}.md",
        fill: { start: "<!-- fill {{key}} -->", end: "<!-- /fill {{key}} -->" },
        tokens: {
          feature: { path: "node.props.Feature.props.Title", transform: "slug" },
          roles: { path: "node.props.Roles", join: ", ", empty: "everyone" },
        },
        severity: "warning",
      },
    ],
  },
};
```

| Key | Meaning |
|---|---|
| `id` | Generator id. It shares the rule id namespace, so ignore entries can name it. |
| `subject`, `where` | Which nodes get an output: a selector and an optional predicate, as for node rules. `languagePrimitives.` terms are not allowed. |
| `template` | Repo-relative path of the template file. |
| `output` | The output path, rendered per node. |
| `tokenShape` | `{ start, end }` tag delimiters. A generator's shape replaces `globalConfig.tokenShape`. |
| `fill` | Fill-region markers, which may use only the `{{key}}` tag. Required when the template has fill regions. |
| `unfilled` | Optional predicate deciding when a fill region still needs writing (see [Fill regions and results](#fill-regions-and-results)). Requires `fill`. |
| `tokens` | Named values: a path string, or `{ path, join?, empty?, transform? }`. |
| `severity` | Severity of the generator's results: `error` (default), `warning` or `info`. |

A token's `join` separates array values (default `", "`). `empty` is
used when the value is absent or empty, and is applied before
`transform`. `transform` is `lower`, `upper`, or `slug` (lower case,
with every run of other characters collapsed to `-`).

Any delimiters work: `{ start: "[[", end: "]]" }`,
`{ start: "<%", end: "%>" }`, and so on. Without any token shape, the
generator replaces token names literally wherever they appear in the
text, longest name first, and has no blocks or fill regions.

### Paths that are refused

The template path must be clean and repo-relative: no backslashes, no
absolute or drive-letter paths, no `..`, and not
`backbone.config.mts`. Otherwise the config is the tool error
`backbone/config/generator-invalid`.

A rendered output path is `backbone/codegen/output-invalid`, and
nothing is written, when it:

- is empty, contains a backslash, or is absolute (including drive
  letters);
- is not clean (`.`, `..` or `//` segments) or leaves the repository;
- points into `.backbone/` or `.git/`;
- is `backbone.config.mts` or any generator's template;
- is rendered by two nodes.

## Templates

With a token shape, a tag is the trimmed text between `start` and
`end`:

- `{{name}}`: a token, or a path such as `{{node.props.ID}}`. Paths
  use the node-rule roots `node`, `caller`, `declaration`, `file` and
  `repo`.
- `{{#each path}}` … `{{/each}}`: repeats the body for each array
  element, or for each object entry in sorted key order, with `key`,
  `value` and `index` bound.
- `{{fill "summary"}}` … `{{/fill}}`: a region a person writes. The
  key is a list of JSON strings and paths, concatenated, such as
  `{{fill "field-" value.name}}`. The body is the default text. Keys
  must be unique within an output and must not render empty, and fill
  regions cannot nest.

The output path may use tokens and paths, but not `#each` or `fill`.

Absent values render empty, strings as-is, code expressions as their
source text, arrays joined with `join`, and other values as JSON.

Paths follow references. If a node's props hold a reference to
another node or a type, the next path segment reads from the
referenced node, or from the type's declaration. For example,
`node.props.Feature.props.Title` reads the title of the referenced
feature node. With `Schema: SchemaOf[Input]()` in Go (or
`schemaOf<Input>()` in TypeScript),
`node.props.Schema.typeArgs[0].fields` is the list of fields of
`Input`. Each field has a `name`, a `type`, an `optional` flag and
the parsed struct `tags` (Go).

```md
# {{node.props.Title}}

Roles: {{roles}}

{{fill "summary"}}Describe what this functionality does.{{/fill}}

## Input

{{#each node.props.Schema.typeArgs[0].fields}}
- `{{value.name}}` ({{value.type}}): {{fill "field-" value.name}}TODO{{/fill}}
{{/each}}
```

## Fill regions and results

Writing an output keeps whatever has been written between a region's
markers and regenerates everything else. A region is **unfilled**
when the generator's `unfilled` predicate holds for it; without
`unfilled`, no region is reported. The predicate is evaluated for each
region with the node-rule roots plus `fill`:

| Path | Value |
|---|---|
| `fill.key` | The region key, such as `field-IDToken`. |
| `fill.content` | What is written in the region, trimmed. |
| `fill.default` | The template's default text for the region, trimmed. |

To report regions that are empty or still hold the template's
default text:

```ts
unfilled: { anyOf: [
  { operand: "fill.content", op: "equals", value: "" },
  { operand: "fill.content", op: "equals", value: { $ref: "fill.default" } },
] },
```

To report only input and output regions that still mention TODO:

```ts
unfilled: { allOf: [
  { operand: "fill.key", op: "matches", value: { regex: "^(input|output)-" } },
  { operand: "fill.content", op: "matches", value: { regex: "TODO" } },
] },
```

| Code | Where | Meaning |
|---|---|---|
| `backbone/codegen/missing` | The node | A node has no output yet. The CI check reports it; the editor writes the output instead. |
| `backbone/codegen/stale` | The output | The output no longer matches the code, for example after a field was added. The CI check reports it; the editor rewrites the output instead. |
| `backbone/codegen/unfilled` | The region's start marker | A fill region still needs writing. |
| `backbone/codegen/orphan` | The file | A file matches the output pattern, but no node renders it, for example after the node was removed. Only outputs whose path has tags can have orphans. Orphans are never deleted. |
| `backbone/codegen/output-invalid` | The node | The output path is refused (see [Paths that are refused](#paths-that-are-refused)). |

The orphan search honours `.gitignore` the way the scan does, and
always skips `.git`, `.backbone` and `node_modules`, so an output
directory that is gitignored never has orphans.
Template errors, such as a tag that is neither a token nor a path on
an available root, or an unclosed block, are the
tool error `backbone/config/generator-invalid`.
