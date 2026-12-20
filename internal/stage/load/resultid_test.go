package load

import "testing"

// Ids absent from the code table (and never emitted) are not known
// result ids.
func TestPhantomIDsNotKnown(t *testing.T) {
	phantoms := []string{
		"backbone/node/invalid-id",
		"backbone/node/duplicate-id",
		"backbone/node/unresolved-owner",
		"backbone/config/constructor-unmatched",
		"backbone/config/preset-cycle",
		"backbone/codegen/path-conflict",
		"backbone/codegen/unsupported",
	}
	for _, id := range phantoms {
		if isKnownResultID(id) {
			t.Errorf("%s must not be a known result id", id)
		}
	}
}

// Real ids stay known; tool-error ids are never known result ids.
func TestKnownResultIDs(t *testing.T) {
	known := []string{
		"backbone/ts/ts2307",
		"backbone/dart/bad_code",
		"backbone/go/syntax",
		"backbone/harvest/unreadable",
		"backbone/kernel-fault",
		"backbone/config/stale-reference",
		"backbone/adapter/missing",
	}
	for _, id := range known {
		if !isKnownResultID(id) {
			t.Errorf("%s must be a known result id", id)
		}
	}
	for _, id := range []string{"backbone/tool/usage", "backbone/config/rule-invalid", "backbone/hook/timeout"} {
		if isKnownResultID(id) {
			t.Errorf("%s must not be a known result id", id)
		}
	}
}
