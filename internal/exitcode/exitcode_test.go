package exitcode

import "testing"

func TestDecide(t *testing.T) {
	broken := Result{Class: "brokenCode", Severity: "error"}
	brokenWarn := Result{Class: "brokenCode", Severity: "warning"}
	fault := Result{Class: "kernelFault", Severity: "error"}
	faultWarn := Result{Class: "kernelFault", Severity: "warning"}
	rule := Result{Class: "rule", Severity: "error"}
	suppressedFault := Result{Class: "kernelFault", Severity: "error", Suppressed: true}
	suppressedBroken := Result{Class: "brokenCode", Severity: "error", Suppressed: true}

	cases := []struct {
		name    string
		tool    bool
		failOn  string
		results []Result
		want    int
	}{
		{"clean", false, "", nil, OK},
		{"tool error beats kernel fault", true, "error", []Result{fault}, ToolError},
		{"kernel fault at threshold is 3", false, "error", []Result{fault, broken}, KernelFault},
		{"broken code alone is 1", false, "error", []Result{broken}, Findings},
		{"rule error is 1", false, "error", []Result{rule}, Findings},
		{"broken warning below error threshold", false, "error", []Result{brokenWarn}, OK},
		{"kernel fault warning below error threshold", false, "error", []Result{faultWarn}, OK},
		{"kernel fault warning meets warning threshold", false, "warning", []Result{faultWarn}, KernelFault},
		{"broken warning meets warning threshold", false, "warning", []Result{brokenWarn}, Findings},
		{"suppressed kernel fault ignored", false, "error", []Result{suppressedFault}, OK},
		{"suppressed broken code ignored", false, "error", []Result{suppressedBroken}, OK},
		{"info meets info threshold as findings", false, "info", []Result{{Class: "diagnostic", Severity: "info"}}, Findings},
		{"kernel fault below threshold does not hide another finding", false, "error", []Result{faultWarn, rule}, Findings},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(tc.tool, tc.failOn, tc.results)
			if got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
}
