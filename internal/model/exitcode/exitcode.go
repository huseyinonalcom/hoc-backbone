// Package exitcode implements the exit-code precedence, including the
// split between brokenCode (exit 1 at the fail threshold) and kernelFault
// (exit 3 at the fail threshold).
package exitcode

// Codes
const (
	OK          = 0
	Findings    = 1
	ToolError   = 2
	KernelFault = 3
)

// Result is one evaluation result after suppression. Severity is final.
type Result struct {
	Class      string // rule, brokenCode, kernelFault, diagnostic
	Severity   string // error, warning, info
	Suppressed bool
}
