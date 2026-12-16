// Package diagnostics holds the §15 result classes and the §25 code table.
package diagnostics

import "strings"

// Classes from §15.1.
const (
	ClassRule        = "rule"
	ClassHook        = "hook"
	ClassBrokenCode  = "brokenCode"
	ClassKernelFault = "kernelFault"
	ClassDiagnostic  = "diagnostic"
)

// Entry is one row of the §25 code table. Ids that the spec writes without
// the backbone/ prefix are stored fully qualified.
type Entry struct {
	ID        string
	Class     string // result class, "kernel" for error-entry ids, or "tool"
	Severity  string // default; empty when the class default or "—" applies
	Ignorable bool
	Section   string
}

// Table is the consolidated code table (§25). Parametric ids keep a trailing
// pattern (backbone/ts/ts<N>, backbone/dart/<code>).
var Table = []Entry{
	{ID: "backbone/ts/ts<N>", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§15.3"},
	{ID: "backbone/go/syntax", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§15.3"},
	{ID: "backbone/go/type", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§15.3"},
	{ID: "backbone/go/load", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§15.3"},
	{ID: "backbone/dart/<code>", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§15.3"},
	{ID: "backbone/harvest/unreadable", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§6.7"},
	{ID: "backbone/harvest/dependency-missing", Class: ClassBrokenCode, Severity: "warning", Ignorable: true, Section: "§6.7"},
	{ID: "backbone/kernel-fault", Class: ClassKernelFault, Severity: "error", Ignorable: false, Section: "§15.4"},
	{ID: "backbone/adapter/crash", Class: "kernel", Section: "§15.4"},
	{ID: "backbone/kernel/invariant", Class: "kernel", Section: "§15.4"},
	{ID: "backbone/graph/render-failed", Class: "kernel", Section: "§15.4"},
	{ID: "backbone/hook/failed", Class: ClassDiagnostic, Severity: "error", Ignorable: true, Section: "§19.5"},
	{ID: "backbone/hook/timeout", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.5"},
	{ID: "backbone/hook/wait-timeout", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.5"},
	{ID: "backbone/hook/token-invalid", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.4"},
	{ID: "backbone/hook/control-malformed", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.4"},
	{ID: "backbone/hook/tag-target-unknown", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.6"},
	{ID: "backbone/hook/tag-size-exceeded", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.9"},
	{ID: "backbone/hook/files-changed", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.10"},
	{ID: "backbone/plugin/not-registered", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.11"},
	{ID: "backbone/plugin/may-not-be-functional", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§19.11"},
	{ID: "backbone/adapter/missing", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§6.4"},
	{ID: "backbone/adapter/incompatible", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§6.4"},
	{ID: "backbone/config/rule-vacuous", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§13.3"},
	{ID: "backbone/config/directories-tie", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§13.7.2"},
	{ID: "backbone/config/no-directories", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§2.3"},
	{ID: "backbone/config/node-type-overlap", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§8.1"},
	{ID: "backbone/config/stale-reference", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§5.3"},
	{ID: "backbone/config/directory-symlink", Class: ClassDiagnostic, Severity: "warning", Ignorable: true, Section: "§6.1"},
	{ID: "backbone/config/invalid", Class: "tool", Section: "§4"},
	{ID: "backbone/config/unknown-key", Class: "tool", Section: "§4.1"},
	{ID: "backbone/config/not-static", Class: "tool", Section: "§4.2"},
	{ID: "backbone/config/syntax-error", Class: "tool", Section: "§6.5"},
	{ID: "backbone/config/import-cycle", Class: "tool", Section: "§4.3"},
	{ID: "backbone/config/import-not-found", Class: "tool", Section: "§4.3"},
	{ID: "backbone/config/parser-missing", Class: "tool", Section: "§6.4"},
	{ID: "backbone/config/duplicate-id", Class: "tool", Section: "§5.4"},
	{ID: "backbone/config/unknown-reference", Class: "tool", Section: "§5.3"},
	{ID: "backbone/config/rule-invalid", Class: "tool", Section: "§13"},
	{ID: "backbone/config/predicate-invalid", Class: "tool", Section: "§13"},
	{ID: "backbone/config/selector-invalid", Class: "tool", Section: "§13"},
	{ID: "backbone/config/selector-unknown-type", Class: "tool", Section: "§13"},
	{ID: "backbone/config/directories-mode-invalid", Class: "tool", Section: "§13.7"},
	{ID: "backbone/config/directories-duplicate", Class: "tool", Section: "§13.7"},
	{ID: "backbone/config/directories-case-conflict", Class: "tool", Section: "§13.7"},
	{ID: "backbone/config/directories-invalid", Class: "tool", Section: "§6.2"},
	{ID: "backbone/config/ignore-invalid", Class: "tool", Section: "§14.1"},
	{ID: "backbone/ignore/forbidden", Class: "tool", Section: "§14.3"},
	{ID: "backbone/gitignore/markers-invalid", Class: "tool", Section: "§3.3"},
	{ID: "backbone/tool/io", Class: "tool", Section: "§15.2"},
	{ID: "backbone/tool/usage", Class: "tool", Section: "§15.2"},
	{ID: "backbone/tool/crash", Class: "tool", Section: "§15.2"},
}

// ToolError is a run-stopping error (§15.2). It is not a result.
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

// All returns this error followed by its More siblings.
func (e *ToolError) All() []*ToolError {
	if e == nil {
		return nil
	}
	out := make([]*ToolError, 0, len(e.More)+1)
	out = append(out, e)
	out = append(out, e.More...)
	return out
}

// Format is the stderr line(s): optional path:line:col prefix, then
// "backbone: error <id>: <message>". Each entry in More formats on
// its own following line.
func (e *ToolError) Format() string {
	msg := "backbone: error " + e.ID + ": " + e.Message
	if e.File != "" && e.Line > 0 {
		msg = e.File + ":" + itoa(e.Line) + ":" + itoa(e.Col) + " " + msg
	}
	for _, m := range e.More {
		msg += "\n" + m.Format()
	}
	return msg
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// IsKnownResultID reports whether id can name a result (§14.3): a §25
// row that is not a tool error, or a parametric broken-code pattern
// (§15.3). Tool-error ids never become results, so an ignore entry
// naming one references a stale id.
func IsKnownResultID(id string) bool {
	for _, e := range Table {
		if e.Class == "tool" {
			continue
		}
		if e.ID == id {
			return true
		}
		if strings.HasSuffix(e.ID, "<N>") && strings.HasPrefix(id, strings.TrimSuffix(e.ID, "<N>")) {
			return true
		}
		if strings.HasSuffix(e.ID, "<code>") && strings.HasPrefix(id, strings.TrimSuffix(e.ID, "<code>")) {
			return true
		}
	}
	return strings.HasPrefix(id, "backbone/ts/ts") || strings.HasPrefix(id, "backbone/dart/")
}

// IsToolError reports whether id is a §25 tool-error id.
// backbone/hook/timeout is not included: in --severity it means
// the diagnostic form (§5.4).
func IsToolError(id string) bool {
	for _, e := range Table {
		if e.Class == "tool" && e.ID == id {
			return true
		}
	}
	return false
}

// RestrictedSeverityID reports ids that --severity must not set
// (§5.4 step 3): kernel-fault, broken-code ids, and tool-error ids.
func RestrictedSeverityID(id string) bool {
	if id == "backbone/kernel-fault" || IsToolError(id) {
		return true
	}
	if strings.HasPrefix(id, "backbone/ts/ts") || strings.HasPrefix(id, "backbone/dart/") {
		return true
	}
	switch id {
	case "backbone/go/syntax", "backbone/go/type", "backbone/go/load",
		"backbone/harvest/unreadable", "backbone/harvest/dependency-missing":
		return true
	default:
		return false
	}
}
