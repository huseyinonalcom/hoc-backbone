package diagnostics

import "testing"

// §25: ids absent from the spec §25 table (and never emitted) are not
// registered; they must not count as known result ids (§14.3) or as
// restricted severity ids (§5.4).
func TestPhantomIDsNotRegistered25(t *testing.T) {
	phantoms := []string{
		"backbone/node/invalid-id",
		"backbone/node/duplicate-id",
		"backbone/node/unresolved-owner",
		"backbone/config/constructor-unmatched",
		"backbone/config/preset-cycle",
		"backbone/config/preset-name-conflict",
		"backbone/config/preset-conflict",
		"backbone/codegen/path-conflict",
		"backbone/codegen/path-invalid",
		"backbone/codegen/overwrites-source",
		"backbone/codegen/unchecked-required",
		"backbone/codegen/conflict",
		"backbone/codegen/command-failed",
		"backbone/codegen/unsupported",
	}
	for _, id := range phantoms {
		if IsKnownResultID(id) {
			t.Errorf("%s must not be a known result id", id)
		}
		if RestrictedSeverityID(id) {
			t.Errorf("%s must not be a restricted severity id", id)
		}
	}
}

// §25/§15.3: real ids stay known; tool-error ids are never known
// result ids; backbone/go/type is kept (code follows §15.3).
func TestKnownResultIDs25(t *testing.T) {
	known := []string{
		"backbone/ts/ts2307",
		"backbone/dart/bad_code",
		"backbone/go/type",
		"backbone/go/syntax",
		"backbone/harvest/unreadable",
		"backbone/kernel-fault",
		"backbone/config/stale-reference",
		"backbone/adapter/missing",
	}
	for _, id := range known {
		if !IsKnownResultID(id) {
			t.Errorf("%s must be a known result id", id)
		}
	}
	if IsKnownResultID("backbone/tool/usage") {
		t.Error("tool-error ids must not be known result ids")
	}
	if IsKnownResultID("backbone/config/rule-invalid") {
		t.Error("tool-error ids must not be known result ids")
	}
	// Deferred-plugin ids remain registered (§25 lists them).
	if !IsKnownResultID("backbone/hook/timeout") {
		t.Error("backbone/hook/timeout must stay registered")
	}
}
