// Package exitcode implements the §15.7 exit-code precedence, including the
// split between brokenCode (exit 1 at the fail threshold) and kernelFault
// (exit 3 at the fail threshold).
package exitcode

// Codes from §15.7.
const (
	OK          = 0
	Findings    = 1
	ToolError   = 2
	KernelFault = 3
)

// Result is one evaluation result after suppression (§17). Severity is final.
type Result struct {
	Class      string // rule, hook, brokenCode, kernelFault, diagnostic (§15.1)
	Severity   string // error, warning, info
	Suppressed bool
}

// Decide returns the process exit code.
//
//  1. 2 if a tool error occurred;
//  2. otherwise 3 if the unsuppressed backbone/kernel-fault result is at or
//     above the fail threshold;
//  3. otherwise 1 if any unsuppressed result is at or above the threshold;
//  4. otherwise 0.
//
// Suppressed results never affect the code. failOn defaults to "error" when
// empty. brokenCode results use step 3; only class kernelFault uses step 2.
func Decide(toolError bool, failOn string, results []Result) int {
	if toolError {
		return ToolError
	}
	if failOn == "" {
		failOn = "error"
	}
	for _, r := range results {
		if r.Suppressed || r.Class != "kernelFault" {
			continue
		}
		if Meets(r.Severity, failOn) {
			return KernelFault
		}
	}
	for _, r := range results {
		if r.Suppressed {
			continue
		}
		if Meets(r.Severity, failOn) {
			return Findings
		}
	}
	return OK
}

// Meets reports whether severity is at or above the fail threshold.
func Meets(severity, threshold string) bool {
	rs, rok := rank(severity)
	rt, tok := rank(threshold)
	if !rok || !tok {
		return false
	}
	return rs >= rt
}

func rank(s string) (int, bool) {
	switch s {
	case "info":
		return 1, true
	case "warning":
		return 2, true
	case "error":
		return 3, true
	default:
		return 0, false
	}
}
