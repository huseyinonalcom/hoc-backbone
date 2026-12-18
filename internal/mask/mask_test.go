package mask

import "testing"

// §13.7.1: only * and ** are wildcards; ?, character classes and
// braces are unsupported.
func TestCompileRejectsUnsupported(t *testing.T) {
	for _, raw := range []string{"src/?.ts", "src/[ab].ts", "src/{a,b}.ts", "src/*.ts"} {
		_, err := Compile(raw)
		wantErr := raw != "src/*.ts"
		if wantErr && err == nil {
			t.Errorf("Compile(%q) accepted, want error", raw)
		}
		if !wantErr && err != nil {
			t.Errorf("Compile(%q) rejected: %v", raw, err)
		}
	}
}

func TestNormalizeDirectoryMask(t *testing.T) {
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
		if got := NormalizeDirectoryMask(in); got != want {
			t.Errorf("NormalizeDirectoryMask(%q) = %q, want %q", in, got, want)
		}
	}
}
