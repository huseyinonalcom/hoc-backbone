package masknorm

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"*.types.*":     "**/*.types.*",
		"**/*.types.*":  "**/*.types.*",
		"src":           "src",
		"src/app":       "src/app",
		"*":             "**/*",
		"src/**/*.ts":   "src/**/*.ts",
		"caf\u00e9.ts":  "caf\u00e9.ts",
		"cafe\u0301.ts": "caf\u00e9.ts", // NFD input normalizes to NFC
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
