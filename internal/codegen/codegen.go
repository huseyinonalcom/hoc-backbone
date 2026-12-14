// Package codegen plans and applies generators (§20, Appendix C).
package codegen

import "github.com/hoc/backbone/internal/stub"

// Builtin is one Appendix C generator kind.
type Builtin struct {
	Kind    string
	Profile string
	Select  bool
	Output  string
}

// Builtins is the Appendix C table. codegen-core kinds are catalog-json and copy.
var Builtins = []Builtin{
	{Kind: "builtin:catalog-json", Profile: "codegen-core", Select: true, Output: "canonical JSON of selected nodes"},
	{Kind: "builtin:copy", Profile: "codegen-core", Select: false, Output: "byte copies of inputs.files"},
	{Kind: "builtin:inventory-json", Profile: "optional", Select: false, Output: "JSON of IR files"},
	{Kind: "builtin:docs-json", Profile: "optional", Select: true, Output: "documentation props keyed by node id"},
	{Kind: "builtin:missing-docs-stubs", Profile: "optional", Select: true, Output: "one Markdown file per group key"},
	{Kind: "builtin:go-blank-imports", Profile: "optional", Select: true, Output: "Go file blank-importing selected packages"},
	{Kind: "builtin:go-register-tests", Profile: "optional", Select: true, Output: "per-group register_test.go"},
	{Kind: "builtin:go-chi-adapters", Profile: "optional", Select: true, Output: "chi route mounts"},
	{Kind: "builtin:grpc-compose", Profile: "optional", Select: true, Output: "gRPC compose list"},
}

// Plan builds the codegen plan (§20).
//
// TODO(§20.2): placeholders, headers, freshness, feedsHarvest.
// TODO(§20.5): fresh, stale, missing, orphan, unchecked.
// TODO(§20.6): command generators and the gen cache.
// TODO(§20.7): external generators with freshness none.
func Plan(generatorIDs []string) error {
	return stub.TODO("§20", "codegen plan")
}
