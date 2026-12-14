package rules

import "testing"

func TestQualify(t *testing.T) {
	if got := Qualify("recommended", "dag-cycle"); got != "recommended/dag-cycle" {
		t.Fatal(got)
	}
	if got := Qualify("recommended", "recommended/dag-cycle"); got != "recommended/dag-cycle" {
		t.Fatal(got)
	}
	if got := Qualify("", "local"); got != "local" {
		t.Fatal(got)
	}
}
