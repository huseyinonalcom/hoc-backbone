// Package selector compiles selector strings (§13.4).
package selector

import "github.com/hoc/backbone/internal/stub"

// Selector is a compiled selector. The grammar covers node-type names,
// languagePrimitives.<lang>.…, prop:<path>=<value>, relation:ancestor |
// descendant | sibling | owner, and the combinations §13.4 allows.
type Selector struct {
	Raw string
}

// Compile parses one selector.
//
// TODO(§13.4): full grammar and backbone/config/selector-invalid.
func Compile(raw string) (Selector, error) {
	return Selector{}, stub.TODO("§13.4", "selector "+raw)
}
