// Package diagnostics holds the result classes and the code table.
package diagnostics

// Classes
const (
	ClassRule        = "rule"
	ClassBrokenCode  = "brokenCode"
	ClassKernelFault = "kernelFault"
	ClassDiagnostic  = "diagnostic"
)

// Entry is one row of the code table. Ids are stored fully qualified.
type Entry struct {
	ID        string
	Class     string // result class, "kernel" for error-entry ids, or "tool"
	Severity  string // default; empty when the class default or "—" applies
	Ignorable bool
}

// Table is the consolidated code table. Parametric ids keep a trailing
// pattern (backbone/ts/ts<N>, backbone/dart/<code>).
var Table = []Entry{
	{ID: "backbone/ts/ts<N>", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/go/syntax", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/go/load", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/dart/<code>", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/harvest/unreadable", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/harvest/dependency-missing", Class: ClassBrokenCode, Severity: "warning", Ignorable: true},
	{ID: "backbone/kernel-fault", Class: ClassKernelFault, Severity: "error", Ignorable: false},
	{ID: "backbone/adapter/crash", Class: "kernel"},
	{ID: "backbone/kernel/invariant", Class: "kernel"},
	{ID: "backbone/graph/render-failed", Class: "kernel"},
	{ID: "backbone/adapter/missing", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/adapter/incompatible", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/rule-vacuous", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/directories-tie", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/no-directories", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/node-type-overlap", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/stale-reference", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/directory-symlink", Class: ClassDiagnostic, Severity: "warning", Ignorable: true},
	{ID: "backbone/config/invalid", Class: "tool"},
	{ID: "backbone/config/unknown-key", Class: "tool"},
	{ID: "backbone/config/not-static", Class: "tool"},
	{ID: "backbone/config/syntax-error", Class: "tool"},
	{ID: "backbone/config/import-cycle", Class: "tool"},
	{ID: "backbone/config/import-not-found", Class: "tool"},
	{ID: "backbone/config/duplicate-id", Class: "tool"},
	{ID: "backbone/config/unknown-reference", Class: "tool"},
	{ID: "backbone/config/rule-invalid", Class: "tool"},
	{ID: "backbone/config/predicate-invalid", Class: "tool"},
	{ID: "backbone/config/selector-invalid", Class: "tool"},
	{ID: "backbone/config/selector-unknown-type", Class: "tool"},
	{ID: "backbone/config/directories-mode-invalid", Class: "tool"},
	{ID: "backbone/config/directories-duplicate", Class: "tool"},
	{ID: "backbone/config/directories-case-conflict", Class: "tool"},
	{ID: "backbone/config/directories-invalid", Class: "tool"},
	{ID: "backbone/config/ignore-invalid", Class: "tool"},
	{ID: "backbone/config/generator-invalid", Class: "tool"},
	{ID: "backbone/ignore/forbidden", Class: "tool"},
	{ID: "backbone/gitignore/markers-invalid", Class: "tool"},
	{ID: "backbone/tool/io", Class: "tool"},
	{ID: "backbone/tool/usage", Class: "tool"},
	{ID: "backbone/tool/crash", Class: "tool"},
}

// ToolError is a run-stopping error. It is not a result.
// More carries additional independent errors found in the same
// pass (for example every invalid directories entry), reported
// together with this one instead of stopping at the first.
type ToolError struct {
	ID      string
	Message string
	File    string
	Line    int
	Col     int
	Detail  string
	More    []*ToolError
}

func (e *ToolError) Error() string { return e.Message }
