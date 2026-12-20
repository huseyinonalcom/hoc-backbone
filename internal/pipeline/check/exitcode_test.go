package check

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/exitcode"
)

func TestExitCodeDecide(t *testing.T) {
	broken := exitcode.Result{Class: "brokenCode", Severity: "error"}
	brokenWarn := exitcode.Result{Class: "brokenCode", Severity: "warning"}
	fault := exitcode.Result{Class: "kernelFault", Severity: "error"}
	faultWarn := exitcode.Result{Class: "kernelFault", Severity: "warning"}
	rule := exitcode.Result{Class: "rule", Severity: "error"}
	suppressedFault := exitcode.Result{Class: "kernelFault", Severity: "error", Suppressed: true}
	suppressedBroken := exitcode.Result{Class: "brokenCode", Severity: "error", Suppressed: true}

	cases := []struct {
		name    string
		tool    bool
		failOn  string
		results []exitcode.Result
		want    int
	}{
		{"clean", false, "", nil, exitcode.OK},
		{"tool error beats kernel fault", true, "error", []exitcode.Result{fault}, exitcode.ToolError},
		{"kernel fault at threshold is 3", false, "error", []exitcode.Result{fault, broken}, exitcode.KernelFault},
		{"broken code alone is 1", false, "error", []exitcode.Result{broken}, exitcode.Findings},
		{"rule error is 1", false, "error", []exitcode.Result{rule}, exitcode.Findings},
		{"broken warning below error threshold", false, "error", []exitcode.Result{brokenWarn}, exitcode.OK},
		{"kernel fault warning below error threshold", false, "error", []exitcode.Result{faultWarn}, exitcode.OK},
		{"kernel fault warning meets warning threshold", false, "warning", []exitcode.Result{faultWarn}, exitcode.KernelFault},
		{"broken warning meets warning threshold", false, "warning", []exitcode.Result{brokenWarn}, exitcode.Findings},
		{"suppressed kernel fault ignored", false, "error", []exitcode.Result{suppressedFault}, exitcode.OK},
		{"suppressed broken code ignored", false, "error", []exitcode.Result{suppressedBroken}, exitcode.OK},
		{"info meets info threshold as findings", false, "info", []exitcode.Result{{Class: "diagnostic", Severity: "info"}}, exitcode.Findings},
		{"kernel fault below threshold does not hide another finding", false, "error", []exitcode.Result{faultWarn, rule}, exitcode.Findings},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decide(tc.tool, tc.failOn, tc.results)
			if got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
}
