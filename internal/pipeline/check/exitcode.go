package check

import "github.com/huseyinonalcom/hoc-backbone/internal/model/exitcode"

// decide returns the process exit code.
//
//  1. 2 if a tool error occurred;
//  2. otherwise 3 if the unsuppressed backbone/kernel-fault result is at or
//     above the fail threshold;
//  3. otherwise 1 if any unsuppressed result is at or above the threshold;
//  4. otherwise 0.
//
// Suppressed results never affect the code. failOn defaults to "error" when
// empty. brokenCode results use step 3; only class kernelFault uses step 2.
func decide(toolError bool, failOn string, results []exitcode.Result) int {
	if toolError {
		return exitcode.ToolError
	}
	if failOn == "" {
		failOn = "error"
	}
	for _, r := range results {
		if r.Suppressed || r.Class != "kernelFault" {
			continue
		}
		if meets(r.Severity, failOn) {
			return exitcode.KernelFault
		}
	}
	for _, r := range results {
		if r.Suppressed {
			continue
		}
		if meets(r.Severity, failOn) {
			return exitcode.Findings
		}
	}
	return exitcode.OK
}

// meets reports whether severity is at or above the fail threshold.
func meets(severity, threshold string) bool {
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
