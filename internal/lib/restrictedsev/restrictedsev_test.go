package restrictedsev

import "testing"

func TestRestrictedSeverityID(t *testing.T) {
	for _, id := range []string{"backbone/kernel-fault", "backbone/tool/usage", "backbone/ts/ts2307", "backbone/go/load"} {
		if !Restricted(id) {
			t.Errorf("%s must be restricted", id)
		}
	}
	for _, id := range []string{"backbone/adapter/missing", "backbone/codegen/conflict", "my-rule"} {
		if Restricted(id) {
			t.Errorf("%s must not be restricted", id)
		}
	}
}
